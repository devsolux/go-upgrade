package main

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/devsolux/go-upgrade/v2/internal/app"
)

func TestCommandParsesDocumentedFlags(t *testing.T) {
	var captured *app.AppEnv
	cmd := newCommand("test-version", io.Discard, io.Discard, func(_ context.Context, env *app.AppEnv) error {
		captured = env
		return nil
	})
	cmd.Reader = strings.NewReader("")

	err := cmd.Run(context.Background(), []string{
		"go-upgrade",
		"--pagesize", "25",
		"--force",
		"--list",
		"--verbose",
		"--hook", "hook-command",
		"--ignore", "^github\\.com/acme/",
		"--ignore", "^golang\\.org/x/",
		"--ignore", "a{1,2}",
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if captured == nil {
		t.Fatal("command action did not run")
	}
	if !captured.Force || !captured.List || !captured.Verbose {
		t.Fatalf("parsed bool flags = force:%t list:%t verbose:%t, want all true", captured.Force, captured.List, captured.Verbose)
	}
	if captured.PageSize != 25 {
		t.Fatalf("PageSize = %d, want 25", captured.PageSize)
	}
	if captured.Hook != "hook-command" {
		t.Fatalf("Hook = %q, want hook-command", captured.Hook)
	}
	wantIgnore := []string{`^github\.com/acme/`, `^golang\.org/x/`, "a{1,2}"}
	if strings.Join(captured.Ignore, "\n") != strings.Join(wantIgnore, "\n") {
		t.Fatalf("Ignore = %#v, want %#v", captured.Ignore, wantIgnore)
	}
}

func TestCommandShortVerboseDoesNotTriggerVersion(t *testing.T) {
	var out bytes.Buffer
	var captured *app.AppEnv
	cmd := newCommand("test-version", &out, io.Discard, func(_ context.Context, env *app.AppEnv) error {
		captured = env
		return nil
	})

	err := cmd.Run(context.Background(), []string{"go-upgrade", "-v", "--list"})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if captured == nil || !captured.Verbose {
		t.Fatalf("Verbose = %v, want true", captured != nil && captured.Verbose)
	}
	if strings.Contains(out.String(), "go-upgrade version") {
		t.Fatalf("output = %q, did not expect version output", out.String())
	}
}

func TestCommandVersionOutput(t *testing.T) {
	var out bytes.Buffer
	cmd := NewCommand("test-version", &out, io.Discard)

	err := cmd.Run(context.Background(), []string{"go-upgrade", "--version"})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !strings.Contains(out.String(), "go-upgrade version test-version") {
		t.Fatalf("version output = %q, want command version", out.String())
	}
}
