package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/devsolux/go-upgrade/v2/internal/module"
)

func TestCompileIgnorePatterns(t *testing.T) {
	patterns, err := compileIgnorePatterns([]string{`^github\.com/acme/.*$`, `^golang\.org/x/`})
	if err != nil {
		t.Fatalf("compileIgnorePatterns() error = %v", err)
	}
	if len(patterns) != 2 {
		t.Fatalf("compileIgnorePatterns() returned %d patterns, want 2", len(patterns))
	}
}

func TestCompileIgnorePatternsRejectsInvalidRegex(t *testing.T) {
	_, err := compileIgnorePatterns([]string{`[`})
	if err == nil {
		t.Fatal("compileIgnorePatterns() error = nil, want invalid regex error")
	}
}

func TestShouldIgnoreUsesRegex(t *testing.T) {
	patterns, err := compileIgnorePatterns([]string{`^github\.com/acme/.*$`})
	if err != nil {
		t.Fatalf("compileIgnorePatterns() error = %v", err)
	}

	if !shouldIgnore("github.com/acme/lib", patterns) {
		t.Fatal("shouldIgnore() = false, want true for matching module path")
	}
	if shouldIgnore("example.com/github.com/acme/lib", patterns) {
		t.Fatal("shouldIgnore() = true, want false for non-matching prefix")
	}
	if shouldIgnore("githubXcom/acme/lib", patterns) {
		t.Fatal("shouldIgnore() = true, want false for escaped dot")
	}
}

func TestRunListDoesNotInvokeSelector(t *testing.T) {
	var out bytes.Buffer
	env := testEnv(libUpdate)
	env.List = true
	env.Out = &out
	env.Selector = func(context.Context, []module.Module, int, io.Reader, io.Writer) ([]module.Module, error) {
		t.Fatal("selector should not be invoked for --list")
		return nil, nil
	}

	if err := env.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !strings.Contains(out.String(), "github.com/acme/lib") {
		t.Fatalf("Run() output = %q, want listed module", out.String())
	}
}

func TestRunForceDoesNotInvokeSelector(t *testing.T) {
	env := testEnv(libUpdate)
	env.Force = true
	env.Selector = func(context.Context, []module.Module, int, io.Reader, io.Writer) ([]module.Module, error) {
		t.Fatal("selector should not be invoked for --force")
		return nil, nil
	}

	if err := env.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	runner := env.Runner.(*fakeRunner)
	if got := runner.combinedCalls[0].String(); got != "go get github.com/acme/lib@v1.1.0" {
		t.Fatalf("first CombinedOutput call = %q, want go get", got)
	}
}

func TestRunInteractiveSelectionRequiresTerminal(t *testing.T) {
	env := testEnv(libUpdate)
	env.TerminalCheck = func(io.Reader, io.Writer) bool { return false }

	err := env.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "interactive selection requires a terminal") {
		t.Fatalf("Run() error = %v, want non-interactive terminal error", err)
	}
}

func TestRunHookReceivesModuleVersions(t *testing.T) {
	var errOut bytes.Buffer
	env := testEnv(libUpdate)
	env.Force = true
	env.Hook = "hook-command"
	env.ErrOut = &errOut

	if err := env.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	runner := env.Runner.(*fakeRunner)
	gotCalls := make([]string, 0, len(runner.combinedCalls))
	for _, call := range runner.combinedCalls {
		gotCalls = append(gotCalls, call.String())
	}
	wantCalls := []string{
		"go get github.com/acme/lib@v1.1.0",
		"hook-command github.com/acme/lib 1.0.0 1.1.0",
	}
	if !reflect.DeepEqual(gotCalls, wantCalls) {
		t.Fatalf("CombinedOutput calls = %#v, want %#v", gotCalls, wantCalls)
	}
	if got := errOut.String(); got != "hook ok\n" {
		t.Fatalf("hook output = %q, want hook output on stderr", got)
	}
}

func TestRunWorkspaceUpdatesEachModuleIndependently(t *testing.T) {
	dir := t.TempDir()
	workFile := filepath.Join(dir, "go.work")
	if err := os.WriteFile(workFile, []byte("go 1.24.0\nuse (\n ./first\n ./second\n)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	env := testEnv(libUpdate + pkgUpdate)
	env.Force = true
	runner := env.Runner.(*fakeRunner)
	runner.gowork = workFile

	if err := env.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(runner.combinedCalls) != 2 {
		t.Fatalf("got %d update commands, want 2", len(runner.combinedCalls))
	}
	for i, member := range []string{"first", "second"} {
		got := runner.combinedCalls[i]
		if got.dir != filepath.Join(dir, member) || !slices.Equal(got.env, []string{"GOWORK=off"}) {
			t.Fatalf("update %d ran in %q with env %v", i, got.dir, got.env)
		}
		want := "go get github.com/acme/lib@v1.1.0 github.com/acme/pkg@v1.2.0-rc.1"
		if got.String() != want {
			t.Fatalf("update %d = %q, want %q", i, got.String(), want)
		}
	}
}

func TestRunIncludesToolModulesOnceAndSkipsOtherIndirectUpdates(t *testing.T) {
	goMod := filepath.Join(t.TempDir(), "go.mod")
	if err := os.WriteFile(goMod, []byte("module example.com/test\ngo 1.24.0\ntool github.com/acme/tool/cmd\n"), 0600); err != nil {
		t.Fatal(err)
	}
	root := fmt.Sprintf(`{"Main":true,"GoMod":%q}`+"\n", goMod)
	tool := `{"Path":"github.com/acme/tool","Version":"v1.0.0","Update":{"Version":"v1.1.0"},"Indirect":true}` + "\n"
	transitive := `{"Path":"github.com/acme/transitive","Version":"v1.0.0","Update":{"Version":"v1.1.0"},"Indirect":true}` + "\n"
	replaced := `{"Path":"github.com/acme/replaced","Version":"v1.0.0","Update":{"Version":"v1.1.0"},"Replace":{"Path":"./local"}}` + "\n"
	env := testEnv(root + libUpdate + tool + transitive + replaced)
	env.Force = true
	runner := env.Runner.(*fakeRunner)
	runner.tools = "github.com/acme/tool\ngithub.com/acme/tool\ngithub.com/acme/lib\n"

	if err := env.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := "go get github.com/acme/lib@v1.1.0 github.com/acme/tool@v1.1.0"
	if got := runner.combinedCalls; len(got) != 1 || got[0].String() != want {
		t.Fatalf("updates = %v, want %q", got, want)
	}
}

func TestLoggerDebugfHonorsVerboseFlag(t *testing.T) {
	var quiet bytes.Buffer
	NewLogger(false, &quiet).Debugf("hidden")
	if quiet.Len() != 0 {
		t.Fatalf("quiet logger wrote %q, want empty", quiet.String())
	}

	var verbose bytes.Buffer
	NewLogger(true, &verbose).Debugf("visible %s", "message")
	if !strings.Contains(verbose.String(), "visible message") {
		t.Fatalf("verbose logger wrote %q, want debug message", verbose.String())
	}
}

const (
	libUpdate = `{"Path":"github.com/acme/lib","Version":"v1.0.0","Update":{"Version":"v1.1.0"}}` + "\n"
	pkgUpdate = `{"Path":"github.com/acme/pkg","Version":"v1.0.0","Update":{"Version":"v1.2.0-rc.1"}}` + "\n"
)

func testEnv(moduleList string) *AppEnv {
	runner := &fakeRunner{moduleList: moduleList}
	return &AppEnv{
		PageSize:      10,
		In:            strings.NewReader(""),
		Out:           io.Discard,
		ErrOut:        io.Discard,
		Runner:        runner,
		TerminalCheck: func(io.Reader, io.Writer) bool { return true },
		Logger:        NewLogger(false, io.Discard),
	}
}

type fakeRunner struct {
	gowork        string
	moduleList    string
	tools         string
	combinedCalls []commandCall
}

func (r *fakeRunner) Output(_ context.Context, _ string, _ []string, name string, args ...string) ([]byte, error) {
	if name != "go" {
		return nil, fmt.Errorf("unexpected command %s", name)
	}
	switch {
	case slices.Equal(args, []string{"env", "GOWORK"}):
		return []byte(r.gowork + "\n"), nil
	case len(args) > 0 && args[0] == "list" && args[len(args)-1] == "tool":
		return []byte(r.tools), nil
	case slices.Equal(args, []string{"list", "-m", "-u", "-json", "-mod=readonly", "all"}):
		return []byte(r.moduleList), nil
	default:
		return nil, fmt.Errorf("unexpected go args %v", args)
	}
}

func (r *fakeRunner) CombinedOutput(_ context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	call := commandCall{dir: dir, env: slices.Clone(env), name: name, args: slices.Clone(args)}
	r.combinedCalls = append(r.combinedCalls, call)
	if name == "hook-command" {
		return []byte("hook ok\n"), nil
	}
	return nil, nil
}

type commandCall struct {
	dir  string
	env  []string
	name string
	args []string
}

func (c commandCall) String() string {
	parts := append([]string{c.name}, c.args...)
	return strings.Join(parts, " ")
}
