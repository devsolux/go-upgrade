package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/devsolux/go-upgrade/internal/module"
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

	if !shouldIgnore("github.com/acme/lib", "v1.0.0", "v1.1.0", patterns) {
		t.Fatal("shouldIgnore() = false, want true for matching module path")
	}
	if shouldIgnore("example.com/github.com/acme/lib", "v1.0.0", "v1.1.0", patterns) {
		t.Fatal("shouldIgnore() = true, want false for non-matching prefix")
	}
	if shouldIgnore("githubXcom/acme/lib", "v1.0.0", "v1.1.0", patterns) {
		t.Fatal("shouldIgnore() = true, want false for escaped dot")
	}
}

func TestRunListDoesNotInvokeSelector(t *testing.T) {
	var out bytes.Buffer
	env := testEnv("'github.com/acme/lib: v1.0.0 -> v1.1.0'\n")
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
	env := testEnv("'github.com/acme/lib: v1.0.0 -> v1.1.0'\n")
	env.Force = true
	env.Selector = func(context.Context, []module.Module, int, io.Reader, io.Writer) ([]module.Module, error) {
		t.Fatal("selector should not be invoked for --force")
		return nil, nil
	}

	if err := env.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	runner := env.Runner.(*fakeRunner)
	if got := runner.combinedCalls[0].String(); got != "go get -d github.com/acme/lib" {
		t.Fatalf("first CombinedOutput call = %q, want go get", got)
	}
}

func TestRunInteractiveSelectionRequiresTerminal(t *testing.T) {
	env := testEnv("'github.com/acme/lib: v1.0.0 -> v1.1.0'\n")
	env.TerminalCheck = func(io.Reader, io.Writer) bool { return false }

	err := env.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "interactive selection requires a terminal") {
		t.Fatalf("Run() error = %v, want non-interactive terminal error", err)
	}
}

func TestRunHookReceivesModuleVersions(t *testing.T) {
	var errOut bytes.Buffer
	env := testEnv("'github.com/acme/lib: v1.0.0 -> v1.1.0'\n")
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
		"go get -d github.com/acme/lib",
		"hook-command github.com/acme/lib 1.0.0 1.1.0",
	}
	if !reflect.DeepEqual(gotCalls, wantCalls) {
		t.Fatalf("CombinedOutput calls = %#v, want %#v", gotCalls, wantCalls)
	}
	if got := errOut.String(); got != "hook ok\n" {
		t.Fatalf("hook output = %q, want hook output on stderr", got)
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
	moduleList    string
	combinedCalls []commandCall
}

func (r *fakeRunner) Output(_ context.Context, _ []string, name string, args ...string) ([]byte, error) {
	if name != "go" {
		return nil, fmt.Errorf("unexpected command %s", name)
	}
	switch {
	case slices.Equal(args, []string{"env", "GOWORK"}):
		return []byte("off\n"), nil
	case slices.Equal(args, []string{"version"}):
		return []byte("go version go1.26.4 darwin/arm64\n"), nil
	case len(args) > 0 && args[0] == "list" && args[len(args)-1] == "tool":
		return []byte(""), nil
	case len(args) > 0 && args[0] == "list" && slices.Contains(args, "-mod=readonly"):
		return []byte(r.moduleList), nil
	default:
		return nil, fmt.Errorf("unexpected go args %v", args)
	}
}

func (r *fakeRunner) CombinedOutput(_ context.Context, _ []string, name string, args ...string) ([]byte, error) {
	call := commandCall{name: name, args: append([]string(nil), args...)}
	r.combinedCalls = append(r.combinedCalls, call)
	if name == "hook-command" {
		return []byte("hook ok\n"), nil
	}
	return nil, nil
}

type commandCall struct {
	name string
	args []string
}

func (c commandCall) String() string {
	parts := append([]string{c.name}, c.args...)
	return strings.Join(parts, " ")
}
