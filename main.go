package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"runtime/debug"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/devsolux/go-upgrade/v2/internal/app"
)

var (
	// Variables populated during the compilation phase
	version = "dev"
	commit  = ""
	date    = ""
	builtBy = ""
)

type appRunner func(context.Context, *app.AppEnv) error

func printVersion(cmd *cli.Command) error {
	root := cmd.Root()
	version := root.Version
	if commit != "" {
		version = fmt.Sprintf("%s\ncommit: %s", version, commit)
	}
	if date != "" {
		version = fmt.Sprintf("%s\nbuilt at: %s", version, date)
	}
	if builtBy != "" {
		version = fmt.Sprintf("%s\nbuilt by: %s", version, builtBy)
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		version = fmt.Sprintf("%s\nmodule version: %s", version, info.Main.Version)
	}
	_, err := fmt.Fprintf(
		root.Writer,
		"%s version %s\n",
		root.Name,
		version,
	)
	return err
}

func NewCommand(version string, out io.Writer, errOut io.Writer) *cli.Command {
	return newCommand(version, out, errOut, func(ctx context.Context, env *app.AppEnv) error {
		return env.Run(ctx)
	})
}

func newCommand(version string, out io.Writer, errOut io.Writer, run appRunner) *cli.Command {
	if out == nil {
		out = os.Stdout
	}
	if errOut == nil {
		errOut = os.Stderr
	}

	return &cli.Command{
		Name:                      "go-upgrade",
		Usage:                     "Update outdated Go dependencies interactively",
		Version:                   version,
		HideVersion:               true,
		DisableSliceFlagSeparator: true,
		Reader:                    os.Stdin,
		Writer:                    out,
		ErrWriter:                 errOut,
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:  "version",
				Usage: "Print the version",
			},
			&cli.IntFlag{
				Name:    "pagesize",
				Aliases: []string{"p"},
				Value:   10,
				Usage:   "Specify page size",
			},
			&cli.BoolFlag{
				Name:    "force",
				Aliases: []string{"f"},
				Value:   false,
				Usage:   "Force update all modules in non-interactive mode",
			},
			&cli.BoolFlag{
				Name:    "list",
				Aliases: []string{"l"},
				Value:   false,
				Usage:   "List available module upgrades without interactivity",
			},
			&cli.BoolFlag{
				Name:    "verbose",
				Aliases: []string{"v"},
				Value:   false,
				Usage:   "Verbose mode",
			},
			&cli.StringFlag{
				Name:  "hook",
				Usage: "Hook to execute for each updated module",
			},
			&cli.StringSliceFlag{
				Name:    "ignore",
				Aliases: []string{"i"},
				Usage:   "Ignore modules matching the given regular expression",
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Bool("version") {
				return printVersion(cmd)
			}
			root := cmd.Root()
			env := &app.AppEnv{
				Verbose:  cmd.Bool("verbose"),
				Force:    cmd.Bool("force"),
				List:     cmd.Bool("list"),
				PageSize: cmd.Int("pagesize"),
				Hook:     cmd.String("hook"),
				Ignore:   cmd.StringSlice("ignore"),
				In:       root.Reader,
				Out:      root.Writer,
				ErrOut:   root.ErrWriter,
			}
			return run(ctx, env)
		},
		UseShortOptionHandling: true,
		EnableShellCompletion:  true,
	}
}

func main() {
	logger := log.New(os.Stderr, "", log.LstdFlags)
	cmd := NewCommand(version, os.Stdout, os.Stderr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := cmd.Run(ctx, os.Args)
	stop()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			logger.Printf("upgrade failed: %v stderr=%s", err, strings.TrimSpace(string(exitErr.Stderr)))
		} else {
			logger.Printf("upgrade failed: %v", err)
		}
		os.Exit(1)
	}
}
