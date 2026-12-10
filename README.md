# go-upgrade

[![Go workflow](https://github.com/devsolux/go-upgrade/actions/workflows/go.yaml/badge.svg?branch=main)](https://github.com/devsolux/go-upgrade/actions/workflows/go.yaml)
[![Latest release](https://img.shields.io/github/v/release/devsolux/go-upgrade)](https://github.com/devsolux/go-upgrade/releases/latest)
[![MIT license](https://img.shields.io/github/license/devsolux/go-upgrade)](LICENSE)

go-upgrade checks for newer versions of direct dependencies and declared tools in Go modules. Review the available updates, select which ones to apply, or apply them in a script.

## Installation

Download a prebuilt binary for Linux, macOS, or Windows from [GitHub Releases](https://github.com/devsolux/go-upgrade/releases/latest). Extract the archive and place the executable in a directory on your `PATH`. Each release includes a `checksums.txt` file for verifying downloads.

If you already use Go, install the latest published version from your terminal.

```sh
go install github.com/devsolux/go-upgrade@latest
go-upgrade --version
```

`go install` places the binary in `GOBIN` when set, or in the `bin` directory under the first entry in `GOPATH`. Add that directory to your `PATH` if your shell cannot find `go-upgrade`. Every installation needs the `go` command on `PATH` to inspect and update modules.

## Usage

Run these commands from a Go module or workspace.

```sh
go-upgrade --list
go-upgrade
go-upgrade --force
```

- `--list` shows available updates without applying them.
- Running `go-upgrade` opens the interactive picker. Use the arrow keys or `j` and `k` to move, Space to toggle an item, `a` to toggle all, Enter to confirm, or `q` or Esc to cancel.
- `--force` applies all eligible updates without prompting. Go resolves the selected versions together and may also adjust indirect dependencies.

The picker uses yellow for minor updates, green for patch updates, and red for prereleases. Go workspace members are processed individually. Dependencies with a `replace` directive in the member's `go.mod` are skipped.

### Options

| Option | Description |
| --- | --- |
| `--list`, `-l` | Show available updates. |
| `--force`, `-f` | Apply available updates without prompting. |
| `--ignore REGEX`, `-i REGEX` | Skip module paths that match a regular expression. Repeat the flag for multiple patterns. |
| `--hook EXECUTABLE` | Run an executable for each selected dependency after its module's updates succeed. |
| `--pagesize N`, `-p N` | Set the number of items shown per page. Defaults to 10. |
| `--verbose`, `-v` | Enable diagnostic logging. |
| `--version` | Print version information. |
| `--help`, `-h` | Show command help. |

This example shows available updates while skipping the Go extended libraries.

```sh
go-upgrade --list --ignore '^golang\.org/x/'
```

Hooks run in the directory where Go applies the update. They receive the dependency's module path, its previous version, and its selected version, in that order. Version arguments omit the leading `v`.

## Development

The current source requires Go 1.27.5 or later, as specified in [`go.mod`](go.mod). Run these commands from the repository root.

```sh
go build ./...
go test ./...
go vet ./...
```

The [Go workflow](.github/workflows/go.yaml) tests and builds on Linux, macOS, and Windows. It also checks formatting and runs the race detector on Linux. Maintainers can publish a release by dispatching the workflow with an existing `vMAJOR.MINOR.PATCH` tag.

## License

[MIT](LICENSE)
