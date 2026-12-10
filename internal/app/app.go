package app

import (
	"bytes"
	"context"
	"encoding/json"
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

	"github.com/devsolux/go-upgrade/v2/internal/module"
	"github.com/devsolux/go-upgrade/v2/internal/ui"
)

const defaultPageSize = 10

type CommandRunner interface {
	Output(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error)
	CombinedOutput(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error)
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

func (execRunner) Output(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), env...)
	return cmd.Output()
}

func (execRunner) CombinedOutput(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), env...)
	return cmd.CombinedOutput()
}

var moduleEnv = []string{"GOWORK=off"}

func (app *AppEnv) Run(ctx context.Context) error {
	app.setDefaults()

	ignorePatterns, err := compileIgnorePatterns(app.Ignore)
	if err != nil {
		return err
	}

	dirs, err := app.moduleDirs(ctx)
	if err != nil {
		return err
	}

	for _, dir := range dirs {
		app.Logger.Debugf("using directory dir=%s", dir)
		err := app.runModule(ctx, dir, ignorePatterns)
		if errors.Is(err, ui.ErrCanceled) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: %w", dir, err)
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

func (app *AppEnv) moduleDirs(ctx context.Context) ([]string, error) {
	gw, err := app.Runner.Output(ctx, "", nil, "go", "env", "GOWORK")
	if err != nil {
		return nil, fmt.Errorf("read Go workspace setting: %w", err)
	}

	gowork := strings.TrimSpace(string(gw))
	if gowork == "" || gowork == "off" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		return []string{cwd}, nil
	}

	app.Logger.Debugf("workspace mode gowork=%s", gowork)
	content, err := os.ReadFile(gowork)
	if err != nil {
		return nil, err
	}
	work, err := modfile.ParseWork(gowork, content, nil)
	if err != nil {
		return nil, err
	}

	dirs := make([]string, 0, len(work.Use))
	for _, use := range work.Use {
		dir := use.Path
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(filepath.Dir(gowork), dir)
		}
		dirs = append(dirs, dir)
	}
	return dirs, nil
}

func (app *AppEnv) runModule(ctx context.Context, dir string, ignorePatterns []*regexp.Regexp) error {
	modules, err := app.discoverModules(ctx, dir, ignorePatterns)
	if err != nil {
		return err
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
		return app.update(ctx, dir, modules)
	default:
		if !app.TerminalCheck(app.In, app.Out) {
			return errors.New("interactive selection requires a terminal; use --list or --force for non-interactive runs")
		}
		selected, err := app.Selector(ctx, modules, app.PageSize, app.In, app.Out)
		if err != nil {
			return err
		}
		return app.update(ctx, dir, selected)
	}
}

func (app *AppEnv) discoverModules(ctx context.Context, dir string, ignorePatterns []*regexp.Regexp) ([]module.Module, error) {
	s, err := newSpinner(app.ErrOut, " Discovering modules...")
	if err != nil {
		return nil, err
	}
	s.Start()
	defer stopSpinner(app.ErrOut, s)

	list, err := app.Runner.Output(ctx, dir, moduleEnv, "go", "list", "-m", "-u", "-json", "-mod=readonly", "all")
	if err != nil {
		return nil, fmt.Errorf("list module updates: %w", err)
	}

	type listedModule struct {
		Path, Version, GoMod string
		Main, Indirect       bool
		Replace              *struct{}
		Update               *struct{ Version string }
	}
	var mainGoMod string
	var candidates []listedModule
	hasIndirect := false
	decoder := json.NewDecoder(bytes.NewReader(list))
	for {
		var mod listedModule
		err := decoder.Decode(&mod)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("decode module list: %w", err)
		}
		if mod.Main {
			mainGoMod = mod.GoMod
			continue
		}
		if mod.Replace != nil || mod.Update == nil || shouldIgnore(mod.Path, ignorePatterns) {
			continue
		}
		candidates = append(candidates, mod)
		hasIndirect = hasIndirect || mod.Indirect
	}

	var tools map[string]bool
	if hasIndirect {
		tools, err = app.toolModules(ctx, dir, mainGoMod)
		if err != nil {
			return nil, err
		}
	}

	var modules []module.Module
	for _, mod := range candidates {
		if mod.Indirect && !tools[mod.Path] {
			continue
		}
		fromVersion, err := semver.NewVersion(mod.Version)
		if err != nil {
			return nil, fmt.Errorf("parse %s version %q: %w", mod.Path, mod.Version, err)
		}
		toVersion, err := semver.NewVersion(mod.Update.Version)
		if err != nil {
			return nil, fmt.Errorf("parse %s update %q: %w", mod.Path, mod.Update.Version, err)
		}
		app.Logger.Debugf("found module name=%s from=%s to=%s", mod.Path, mod.Version, mod.Update.Version)
		modules = append(modules, module.Module{
			Name: mod.Path,
			From: fromVersion,
			To:   toVersion,
		})
	}

	return modules, nil
}

func (app *AppEnv) toolModules(ctx context.Context, dir, goMod string) (map[string]bool, error) {
	data, err := os.ReadFile(goMod)
	if err != nil {
		return nil, err
	}
	file, err := modfile.Parse(goMod, data, nil)
	if err != nil {
		return nil, err
	}
	if len(file.Tool) == 0 {
		return nil, nil
	}
	out, err := app.Runner.Output(ctx, dir, moduleEnv, "go", "list", "-find", "-mod=readonly",
		"-f", "{{with .Module}}{{.Path}}{{end}}", "tool")
	if err != nil {
		return nil, fmt.Errorf("list tool modules: %w", err)
	}
	paths := strings.Fields(string(out))
	tools := make(map[string]bool, len(paths))
	for _, path := range paths {
		tools[path] = true
	}
	return tools, nil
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

func shouldIgnore(name string, ignorePatterns []*regexp.Regexp) bool {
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

func (app *AppEnv) update(ctx context.Context, dir string, modules []module.Module) error {
	if len(modules) == 0 {
		return nil
	}

	args := make([]string, 1, len(modules)+1)
	args[0] = "get"
	for _, mod := range modules {
		if _, err := fmt.Fprintf(app.Out, "Updating %s to version %s...\n", mod.FormatName(len(mod.Name)), mod.FormatTo()); err != nil {
			return err
		}
		args = append(args, mod.Name+"@"+mod.To.Original())
	}
	// Resolve all selected versions together so one update cannot undo another.
	out, err := app.Runner.CombinedOutput(ctx, dir, moduleEnv, "go", args...)
	if err != nil {
		return fmt.Errorf("apply module updates: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if app.Hook == "" {
		return nil
	}

	var hookErr error
	for _, mod := range modules {
		if err := ctx.Err(); err != nil {
			return errors.Join(hookErr, err)
		}
		out, err := app.Runner.CombinedOutput(ctx, dir, nil, app.Hook, mod.Name, mod.From.String(), mod.To.String())
		if err != nil {
			hookErr = errors.Join(hookErr, fmt.Errorf("execute hook %q for %s: %w: %s", app.Hook, mod.Name, err, strings.TrimSpace(string(out))))
			continue
		}
		if len(out) > 0 {
			if _, err := app.ErrOut.Write(out); err != nil {
				hookErr = errors.Join(hookErr, err)
			}
		}
	}
	return hookErr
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

func isInteractiveTerminal(in io.Reader, out io.Writer) bool {
	inFile, inOK := in.(interface{ Fd() uintptr })
	outFile, outOK := out.(interface{ Fd() uintptr })
	return inOK && outOK && term.IsTerminal(int(inFile.Fd())) && term.IsTerminal(int(outFile.Fd()))
}
