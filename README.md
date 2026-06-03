# go-upgrade

[![Build Status](https://github.com/devsolux/go-upgrade/actions/workflows/go.yaml/badge.svg)](https://github.com/devsolux/go-upgrade/actions/workflows/go.yaml)
[![License](https://img.shields.io/github/license/devsolux/go-upgrade)](/LICENSE)
[![Release](https://img.shields.io/github/v/release/devsolux/go-upgrade.svg)](https://github.com/devsolux/go-upgrade/releases/latest)

> Update outdated Go module dependencies interactively.

go-upgrade scans a Go module, shows available upgrades, and lets you apply updates interactively. It preserves
color-coded output to indicate update types and can run non-interactively for CI or scripted workflows.

Downloads

- Prebuilt binaries for Windows, macOS and Linux are available on the releases page:
  https://github.com/devsolux/go-upgrade/releases

Install (with Go)

- With the Go toolchain and modules enabled:

```bash
go install github.com/devsolux/go-upgrade@latest
go-upgrade --help
```

Quick check (no interactivity)

- To list available upgrades without entering the interactive UI:

```bash
go-upgrade --list
```

Color legend

- yellow — minor update
- green — patch update
- red — prerelease update

Global options

- Use these flags to control behavior (suitable for CI or local use):

```text
GLOBAL OPTIONS:
   --pagesize value, -p value  Specify page size (default: 10)
   --force, -f                 Force update all modules in non-interactive mode (default: false)
   --list, -l                  List available module upgrades without interactivity (default: false)
   --verbose, -v               Verbose mode (default: false)
   --hook value                Hook to execute for each updated module
   --ignore value, -i value    Ignore modules matching the given regular expression
   --help, -h                  Show help (default: false)
   --version                   Print the version (default: false)
```

Notes

- Use --force for automated updates in CI.
- Use --ignore to skip modules that should not be upgraded.
- Hooks allow custom scripts to run for each updated module.
- Interactive selection keys: up/down or k/j to move, space to toggle, a to toggle all, enter to confirm, q or esc to cancel.

## Helpful (macOS)

### BINARY

```bash
curl -L -o go-upgrade_0.1.0_darwin_arm64.tar.gz https://github.com/devsolux/go-upgrade/releases/download/v0.1.0/go-upgrade_0.1.0_darwin_arm64.tar.gz
tar -xzf go-upgrade_0.1.0_darwin_arm64.tar.gz
cd go-upgrade_0.1.0_darwin_arm64
sudo mv go-upgrade /usr/local/bin/go-upgrade
chmod +x /usr/local/bin/go-upgrade

which go-upgrade
go-upgrade --help
```

### GOPATH

```bash
echo 'export GOPATH="${GOPATH:-$HOME/go}"' >> ~/.zshrc
echo 'export PATH="$PATH:$GOPATH/bin"' >> ~/.zshrc
exec $SHELL -l
```

### CLI

```bash
# List installed tool binaries
ls -lh "$(go env GOPATH)/bin"

# Remove installed tool binaries
rm -rf "$(go env GOPATH)/bin"

# Clear module and build caches
go clean -modcache -cache -testcache -fuzzcache
```

### DOCTOR

```bash
which go
go env GOROOT GOPATH GOBIN
echo $PATH
ls -1 "$(go env GOPATH)/bin" | sed -n '1,10p'

which go-upgrade
$(go env GOPATH)/bin/go-upgrade --list
```

## License

This project is licensed under the terms described in the [LICENSE](LICENSE) file.
