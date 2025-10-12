# Default target shows help
.DEFAULT_GOAL := help

# List of phony targets
.PHONY: help verify lint vulncheck release show-all-modules updates-all updates-direct updates-json \
        tidy fmt vet test build run upgrade upgrade-patch upgrade-toolchain tools \
        ensure-golangci ensure-govulncheck ensure-goreleaser ensure-jq \
        go-bin-dir go-tools-list go-tools-clear go-caches-clear go-nuke

# Help: prints available targets with descriptions
help: ## Show this help
	@awk 'BEGIN {FS = ":.*?## "}; /^[a-zA-Z0-9_.-]+:.*?## / {printf "  %-20s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

verify:
	@go version
	# typically 'auto' to auto-fetch pinned toolchain
	@go env GOTOOLCHAIN

lint: ensure-golangci ## Lint the source code
	@golangci-lint run

vulncheck: ensure-govulncheck ## Vulnerability checking
	@govulncheck ./...

release: ensure-goreleaser ## Release a new version
	@goreleaser --clean

show-all-modules: ## Show all modules (direct + indirect) with available updates
	@go list -m -u all

updates-all: ## Alias for show-all-modules
	@$(MAKE) show-all-modules

updates-direct: ## Show only direct dependencies and their available updates
	@go list -m -u -f '{{if not .Indirect}}{{.Path}} {{.Version}}{{if .Update}} -> {{.Update.Version}}{{end}}{{end}}' all

updates-json: ensure-jq ## JSON output of available updates, filtered with jq
	@go list -m -u -json all | jq 'select(.Update != null) | {Path, Version, Update: .Update.Version}'

tidy: ## Tidy go.mod and go.sum
	@go mod tidy

fmt: ## Format the code
	@go fmt ./...

vet: ## Run go vet
	@go vet ./...

test: ## Run tests
	@go test ./...

build: ## Build the project
	@go build ./...

run: ## Run the main package
	@go run .

upgrade: ## Update all direct deps to latest minor/patch and tidy
	@go get -u ./...
	@go mod tidy

upgrade-patch: ## Patch-only updates and tidy
	@go get -u=patch ./...
	@go mod tidy

upgrade-toolchain:
	# Set the module’s language version (major.minor only)
	@go mod edit -go=1.25
	# Pin exact toolchain (requires Go 1.21+)
	@go mod edit -toolchain=go1.25.2
	# Normalize dependencies
	@go mod tidy

tools: ## Install helper tools needed by some targets
	@echo "Installing Go-based tools..."
	@go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
	@go install golang.org/x/vuln/cmd/govulncheck@latest
	@go install github.com/goreleaser/goreleaser/v2@latest
	@echo "Note: jq is not a Go tool. Install via your package manager (e.g., brew install jq, apt-get install jq)."

# Tool checks (fail with a helpful message if missing)
ensure-golangci:
	@command -v golangci-lint >/dev/null 2>&1 || { echo "Error: golangci-lint not found. Run: make tools"; exit 1; }

ensure-govulncheck:
	@command -v govulncheck >/dev/null 2>&1 || { echo "Error: govulncheck not found. Run: make tools"; exit 1; }

ensure-goreleaser:
	@command -v goreleaser >/dev/null 2>&1 || { echo "Error: goreleaser not found. Run: make tools"; exit 1; }

ensure-jq:
	@command -v jq >/dev/null 2>&1 || { echo "Error: jq not found. Install via your package manager (e.g., brew install jq)"; exit 1; }

go-bin-dir:
	@BIN_DIR="$$(go env GOBIN)"; [ -z "$$BIN_DIR" ] && BIN_DIR="$$(go env GOPATH)/bin"; \
	echo "$$BIN_DIR"

go-tools-list:
	@BIN_DIR="$$(go env GOBIN)"; [ -z "$$BIN_DIR" ] && BIN_DIR="$$(go env GOPATH)/bin"; \
	echo "Go bin dir: $$BIN_DIR"; \
	ls -lh "$$BIN_DIR" || true

go-tools-clear:
	@BIN_DIR="$$(go env GOBIN)"; [ -z "$$BIN_DIR" ] && BIN_DIR="$$(go env GOPATH)/bin"; \
	echo "Removing ALL binaries in $$BIN_DIR"; \
	rm -f "$$BIN_DIR"/* || true

go-caches-clear:
	@go clean -modcache -cache -testcache -fuzzcache

go-nuke: go-tools-clear go-caches-clear
	@echo "All user-level Go tool binaries and caches removed."