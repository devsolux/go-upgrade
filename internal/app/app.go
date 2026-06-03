package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	stdlog "log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/briandowns/spinner"
	"golang.org/x/mod/modfile"
	"golang.org/x/term"

	"github.com/devsolux/go-upgrade/internal/module"
	"github.com/devsolux/go-upgrade/internal/ui"
)

const defaultPageSize = 10

type CommandRunner interface {
	Output(ctx context.Context, env []string, name string, args ...string) ([]byte, error)
	CombinedOutput(ctx context.Context, env []string, name string, args ...string) ([]byte, error)
}

type SelectorFunc func(context.Context, []module.Module, int, io.Reader, io.Writer) ([]module.Module, error)

type TerminalChecker func(io.Reader, io.Writer) bool

type Logger struct {
	verbose bool
	logger  *stdlog.Logger
}

func NewLogger(verbose bool, out io.Writer) *Logger {
	if out == nil {
		out = io.Discard
	}
	return &Logger{
		verbose: verbose,
		logger:  stdlog.New(out, "", stdlog.LstdFlags),
	}
}

func (l *Logger) Debugf(format string, args ...any) {
	if l == nil || !l.verbose {
		return
	}
	l.logger.Printf(format, args...)
}

type AppEnv struct {
	Verbose  bool
	Force    bool
	List     bool
	PageSize int
	Hook     string
	Ignore   []string

	In     io.Reader
	Out    io.Writer
	ErrOut io.Writer

	Runner        CommandRunner
	Selector      SelectorFunc
	TerminalCheck TerminalChecker
	Logger        *Logger
}

type execRunner struct{}

func (execRunner) Output(ctx context.Context, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = env
	return cmd.Output()
}

func (execRunner) CombinedOutput(ctx context.Context, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = env
	return cmd.CombinedOutput()
}

func (app *AppEnv) Run(ctx context.Context) error {
	app.setDefaults()

	ignorePatterns, err := compileIgnorePatterns(app.Ignore)
	if err != nil {
		return err
	}

	paths, gowork, err := app.modulePaths(ctx)
	if err != nil {
		return err
	}

	for _, path := range paths {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}

		dir := path
		if !filepath.IsAbs(path) {
			dir = filepath.Join(filepath.Dir(gowork), path)
		}

		app.Logger.Debugf("using directory dir=%s", dir)
		if err := os.Chdir(dir); err != nil {
			return err
		}

		runErr := app.runCurrentModule(ctx, ignorePatterns)
		restoreErr := os.Chdir(cwd)
		if runErr != nil {
			return runErr
		}
		if restoreErr != nil {
			return restoreErr
		}
	}

	return nil
}

func (app *AppEnv) setDefaults() {
	if app.PageSize == 0 {
		app.PageSize = defaultPageSize
	}
	if app.In == nil {
		app.In = os.Stdin
	}
	if app.Out == nil {
		app.Out = os.Stdout
	}
	if app.ErrOut == nil {
		app.ErrOut = os.Stderr
	}
	if app.Runner == nil {
		app.Runner = execRunner{}
	}
	if app.Selector == nil {
		app.Selector = ui.SelectUpdates
	}
	if app.TerminalCheck == nil {
		app.TerminalCheck = isInteractiveTerminal
	}
	if app.Logger == nil {
		app.Logger = NewLogger(app.Verbose, app.ErrOut)
	}
}

func (app *AppEnv) modulePaths(ctx context.Context) ([]string, string, error) {
	gw, err := app.Runner.Output(ctx, nil, "go", "env", "GOWORK")
	if err != nil {
		return nil, "", err
	}

	gowork := strings.TrimSpace(string(gw))
	if gowork == "" || gowork == "off" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, "", err
		}
		return []string{cwd}, gowork, nil
	}

	app.Logger.Debugf("workspace mode gowork=%s", gowork)
	content, err := os.ReadFile(gowork)
	if err != nil {
		return nil, "", err
	}
	work, err := modfile.ParseWork("go.work", content, nil)
	if err != nil {
		return nil, "", err
	}

	paths := make([]string, 0, len(work.Use))
	for _, use := range work.Use {
		if use != nil {
			paths = append(paths, use.Path)
		}
	}
	return paths, gowork, nil
}

func (app *AppEnv) runCurrentModule(ctx context.Context, ignorePatterns []*regexp.Regexp) error {
	modules, err := app.discoverModules(ctx, ignorePatterns)
	if err != nil {
		return err
	}

	supported, err := app.toolsSupported(ctx)
	if err != nil {
		return err
	}
	app.Logger.Debugf("tool support supported=%t", supported)
	if supported {
		toolModules, err := app.discoverTools(ctx, ignorePatterns)
		if err != nil {
			return err
		}
		modules = append(modules, toolModules...)
	}

	if len(modules) == 0 {
		_, err := fmt.Fprintln(app.Out, "All modules are up to date")
		return err
	}

	switch {
	case app.List:
		return listModules(app.Out, modules)
	case app.Force:
		app.Logger.Debugf("updating all modules in non-interactive mode")
		return app.update(ctx, modules)
	default:
		if !app.TerminalCheck(app.In, app.Out) {
			return errors.New("interactive selection requires a terminal; use --list or --force for non-interactive runs")
		}
		selected, err := app.Selector(ctx, modules, app.PageSize, app.In, app.Out)
		if errors.Is(err, ui.ErrCanceled) {
			return nil
		}
		if err != nil {
			return err
		}
		return app.update(ctx, selected)
	}
}

func (app *AppEnv) discoverModules(ctx context.Context, ignorePatterns []*regexp.Regexp) ([]module.Module, error) {
	s, err := newSpinner(app.ErrOut, " Discovering modules...")
	if err != nil {
		return nil, err
	}
	s.Start()

	args := []string{
		"list",
		"-u",
		"-mod=readonly",
		"-f",
		"'{{if (and (not (or .Main .Indirect)) .Update)}}{{.Path}}: {{.Version}} -> {{.Update.Version}}{{end}}'",
		"-m",
		"all",
	}

	list, err := app.Runner.Output(ctx, goWorkOffEnv(), "go", args...)
	stopSpinner(app.ErrOut, s)
	if err != nil {
		return nil, fmt.Errorf("error running go command to discover modules: %w", err)
	}

	split := strings.Split(string(list), "\n")
	modules := []module.Module{}
	re := regexp.MustCompile(`'(.+): (.+) -> (.+)'`)
	for _, x := range split {
		if x == "''" || x == "" {
			continue
		}

		matched := re.FindStringSubmatch(x)
		if len(matched) < 4 {
			return nil, fmt.Errorf("couldn't parse module %s", x)
		}
		name, from, to := matched[1], matched[2], matched[3]
		app.Logger.Debugf("found module name=%s from=%s to=%s", name, from, to)
		if shouldIgnore(name, from, to, ignorePatterns) {
			app.Logger.Debugf("ignored module name=%s from=%s to=%s", name, from, to)
			continue
		}

		fromVersion, err := semver.NewVersion(from)
		if err != nil {
			return nil, err
		}
		toVersion, err := semver.NewVersion(to)
		if err != nil {
			return nil, err
		}
		modules = append(modules, module.Module{
			Name: name,
			From: fromVersion,
			To:   toVersion,
		})
	}
	return modules, nil
}

func (app *AppEnv) discoverTools(ctx context.Context, ignorePatterns []*regexp.Regexp) ([]module.Module, error) {
	s, err := newSpinner(app.ErrOut, " Discovering tool modules...")
	if err != nil {
		return nil, err
	}
	s.Start()

	toolsArgs := []string{
		"list",
		"-f",
		"{{if .Module}}{{.Module.Path}} {{.Module.Version}}{{end}}",
		"tool",
	}
	toolsOutput, err := app.Runner.Output(ctx, goWorkOffEnv(), "go", toolsArgs...)
	stopSpinner(app.ErrOut, s)

	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && strings.Contains(string(exitErr.Stderr), "matched no packages") {
			return []module.Module{}, nil
		}
		return nil, fmt.Errorf("error listing tools: %w", err)
	}

	var modules []module.Module
	tools := strings.Split(strings.TrimSpace(string(toolsOutput)), "\n")
	for _, tool := range tools {
		if tool == "" {
			continue
		}

		parts := strings.Fields(tool)
		if len(parts) == 1 {
			continue
		}
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid tool format: %s", tool)
		}
		toolPath, currentVersion := parts[0], parts[1]

		updateArgs := []string{
			"list",
			"-m",
			"-f",
			"{{if .Update}}{{.Update.Version}}{{end}}",
			"-u",
			toolPath,
		}
		updateOutput, err := app.Runner.Output(ctx, goWorkOffEnv(), "go", updateArgs...)
		if err != nil {
			app.Logger.Debugf("tool update check failed tool=%s error=%v", toolPath, err)
			continue
		}

		newVersion := strings.TrimSpace(string(updateOutput))
		if newVersion == "" || newVersion == currentVersion {
			continue
		}

		fromVersion, err := semver.NewVersion(currentVersion)
		if err != nil {
			return nil, fmt.Errorf("invalid tool version: %s -> %s: %w", toolPath, currentVersion, err)
		}
		toVersion, err := semver.NewVersion(newVersion)
		if err != nil {
			return nil, fmt.Errorf("invalid tool update version: %s -> %s: %w", toolPath, newVersion, err)
		}
		app.Logger.Debugf("found tool module update tool=%s from=%s to=%s", toolPath, currentVersion, newVersion)
		if shouldIgnore(toolPath, currentVersion, newVersion, ignorePatterns) {
			app.Logger.Debugf("ignored tool module tool=%s from=%s to=%s", toolPath, currentVersion, newVersion)
			continue
		}
		modules = append(modules, module.Module{
			Name: toolPath,
			From: fromVersion,
			To:   toVersion,
		})
	}

	return modules, nil
}

func (app *AppEnv) toolsSupported(ctx context.Context) (bool, error) {
	gv, err := app.Runner.Output(ctx, nil, "go", "version")
	if err != nil {
		return false, err
	}

	version := strings.TrimSpace(string(gv))
	re := regexp.MustCompile(`go version go([\d\.]+)(rc.+)?`)
	matched := re.FindStringSubmatch(version)
	if len(matched) < 2 {
		return false, fmt.Errorf("couldn't parse go version %s", version)
	}

	goVersion, err := semver.NewVersion(matched[1])
	if err != nil {
		return false, err
	}
	app.Logger.Debugf("go version major=%d minor=%d", goVersion.Major(), goVersion.Minor())
	return goVersion.Major() > 1 || (goVersion.Major() == 1 && goVersion.Minor() >= 24), nil
}

func compileIgnorePatterns(ignoreNames []string) ([]*regexp.Regexp, error) {
	patterns := make([]*regexp.Regexp, 0, len(ignoreNames))
	for _, pattern := range ignoreNames {
		compiled, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("invalid ignore regular expression %q: %w", pattern, err)
		}
		patterns = append(patterns, compiled)
	}
	return patterns, nil
}

func shouldIgnore(name, _, _ string, ignorePatterns []*regexp.Regexp) bool {
	for _, pattern := range ignorePatterns {
		if pattern.MatchString(name) {
			return true
		}
	}
	return false
}

func listModules(out io.Writer, modules []module.Module) error {
	maxName := 0
	maxFrom := 0
	for _, x := range modules {
		maxName = max(maxName, len(x.Name))
		maxFrom = max(maxFrom, len(x.From.String()))
	}
	for _, x := range modules {
		from := x.FormatFrom(maxFrom)
		if _, err := fmt.Fprintf(out, "%s %s -> %s\n", x.FormatName(maxName), from, x.FormatTo()); err != nil {
			return err
		}
	}
	return nil
}

func (app *AppEnv) update(ctx context.Context, modules []module.Module) error {
	for _, x := range modules {
		if _, err := fmt.Fprintf(app.Out, "Updating %s to version %s...\n", x.FormatName(len(x.Name)), x.FormatTo()); err != nil {
			return err
		}
		out, err := app.Runner.CombinedOutput(ctx, nil, "go", "get", "-d", x.Name)
		if err != nil {
			return fmt.Errorf("error updating module %s: %w: %s", x.Name, err, strings.TrimSpace(string(out)))
		}
		if app.Hook == "" {
			continue
		}

		out, err = app.Runner.CombinedOutput(ctx, nil, app.Hook, x.Name, x.From.String(), x.To.String())
		if err != nil {
			return fmt.Errorf("error executing hook %q for module %s: %w: %s", app.Hook, x.Name, err, strings.TrimSpace(string(out)))
		}
		if len(out) > 0 {
			if _, err := app.ErrOut.Write(out); err != nil {
				return err
			}
		}
	}
	return nil
}

func newSpinner(out io.Writer, suffix string) (*spinner.Spinner, error) {
	options := []spinner.Option{spinner.WithWriter(io.Discard)}
	if file, ok := out.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		options = []spinner.Option{spinner.WithWriterFile(file)}
	}
	s := spinner.New(spinner.CharSets[14], 100*time.Millisecond, options...)
	if err := s.Color("yellow"); err != nil {
		return nil, err
	}
	s.Suffix = suffix
	return s, nil
}

func stopSpinner(out io.Writer, s *spinner.Spinner) {
	s.Stop()
	file, ok := out.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return
	}
	fmt.Fprintf(out, "\r%s\r", strings.Repeat(" ", len(s.Suffix)+1))
}

func goWorkOffEnv() []string {
	return append(os.Environ(), "GOWORK=off")
}

func isInteractiveTerminal(in io.Reader, out io.Writer) bool {
	inFile, inOK := in.(interface{ Fd() uintptr })
	outFile, outOK := out.(interface{ Fd() uintptr })
	return inOK && outOK && term.IsTerminal(int(inFile.Fd())) && term.IsTerminal(int(outFile.Fd()))
}

func max(x, y int) int {
	if x > y {
		return x
	}
	return y
}
