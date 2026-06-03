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
	@goreleaser release --clean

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
	@go mod edit -go=1.26
	# Pin exact toolchain (requires Go 1.21+)
	@go mod edit -toolchain=go1.26.4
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


# -----------------------------------------------------------------------------
# GitHub — CLI auth, local repo init, gh repo create, push (override as needed)
# -----------------------------------------------------------------------------

GITHUB_ORG  ?= devsolux
GITHUB_REPO ?= go-upgrade
GITHUB_FULL ?= $(GITHUB_ORG)/$(GITHUB_REPO)
# Fallback if you add origin by hand instead of gh repo create:
GIT_REMOTE_SSH ?= git@github.com:$(GITHUB_FULL).git

.PHONY: github-check github-auth git-init git-main github-initial-commit \
	github-repo-create github-remote-ssh github-verify github-push github-bootstrap

github-check:
	@command -v git >/dev/null 2>&1 || { echo "error: git is required"; exit 1; }
	@command -v gh >/dev/null 2>&1 || { echo "error: GitHub CLI (gh) is required — https://cli.github.com"; exit 1; }

# Interactive: authenticate gh with GitHub (run once per machine)
github-auth: github-check
	gh auth login

git-init:
	@if test -d .git; then \
		echo "Git repository already initialized (.git exists)."; \
	else \
		git init -b main; \
		echo "Initialized empty Git repository (branch: main)."; \
	fi

# Ensure current branch is named main (no-op if already main)
git-main:
	@git rev-parse --git-dir >/dev/null 2>&1 || { echo "error: not a git repository (run: make git-init)"; exit 1; }
	@BRANCH=$$(git symbolic-ref --short HEAD 2>/dev/null || true); \
	if [ -z "$$BRANCH" ]; then \
		git symbolic-ref HEAD refs/heads/main && echo "Default branch set to main (no commits yet)."; \
	elif [ "$$BRANCH" != "main" ]; then \
		git branch -M main && echo "Renamed branch to main."; \
	else \
		echo "Already on branch main."; \
	fi

# First commit only when there is no history yet
github-initial-commit:
	@git rev-parse --git-dir >/dev/null 2>&1 || { echo "error: not a git repository (run: make git-init)"; exit 1; }
	@if git rev-parse HEAD >/dev/null 2>&1; then \
		echo "Repository already has commits; skipping initial commit."; \
	else \
		git add -A && \
		if git diff --cached --quiet; then \
			echo "Nothing staged to commit; add files or adjust .gitignore, then commit manually."; \
			exit 1; \
		fi && \
		git commit -m "Initial commit" && \
		echo "Created initial commit."; \
	fi

# Create private repo on GitHub and set origin (skips if origin already exists)
github-repo-create: github-check
	@if git remote get-url origin >/dev/null 2>&1; then \
		echo "Remote origin already exists:"; \
		git remote -v; \
		echo "Skipping gh repo create. Run: make github-push"; \
	else \
		gh repo create $(GITHUB_FULL) --private --source=. --remote=origin --push; \
	fi

# Optional: add SSH remote by hand (only if origin is missing)
github-remote-ssh: github-check
	@if git remote get-url origin >/dev/null 2>&1; then \
		echo "Remote origin already set:"; git remote -v; exit 1; \
	fi
	git remote add origin "$(GIT_REMOTE_SSH)"
	@echo "Added origin $(GIT_REMOTE_SSH) — run: git push -u origin main"

github-verify:
	@echo "=== git remote -v ==="
	@git remote -v
	@echo ""
	@echo "=== git branch ==="
	@git branch -a

# Stages all changes, commits with message = short local datetime (YYYYMMDD-HHMMSS) if needed, then pushes.
# Custom message: make github-push GITHUB_COMMIT_MSG='wip'
GITHUB_COMMIT_MSG ?=

github-push: github-check
	@git rev-parse --git-dir >/dev/null 2>&1 || { echo "error: not a git repository"; exit 1; }
	@git remote get-url origin >/dev/null 2>&1 || { echo "error: no origin remote (run: make github-repo-create or github-remote-ssh)"; exit 1; }
	@# Guard against a stale lock left by an interrupted git operation.
	@if test -f .git/index.lock; then \
		echo "warning: found .git/index.lock; removing stale lock"; \
		rm -f .git/index.lock; \
	fi
	@STAMP=$$(date +%Y%m%d-%H%M%S); \
	git add -A; \
	if git diff --cached --quiet; then \
		echo "No changes to commit; pushing."; \
	else \
		if [ -n "$(GITHUB_COMMIT_MSG)" ]; then \
			git commit -m "$(GITHUB_COMMIT_MSG)" && echo "Committed (custom message)."; \
		else \
			git commit -m "$$STAMP" && echo "Committed: $$STAMP"; \
		fi; \
	fi
	git push -u origin main

# Full flow (sequential — safe with make -j): init → main → commit → gh create → verify
github-bootstrap:
	@$(MAKE) github-check
	@$(MAKE) git-init
	@$(MAKE) git-main
	@$(MAKE) github-initial-commit
	@$(MAKE) github-repo-create
	@$(MAKE) github-verify
