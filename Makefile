BINARY_NAME := dop
MODULE := github.com/dop-engine/dop

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "0.1.0")
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "dev")
BUILD_TIME ?= $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')

LDFLAGS := -s -w \
	-X $(MODULE)/internal/version.Version=$(VERSION) \
	-X $(MODULE)/internal/version.Commit=$(COMMIT) \
	-X $(MODULE)/internal/version.BuildTime=$(BUILD_TIME)

PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
DOP_HOME ?= $(HOME)/.local/dop
DOP_HOST ?= 127.0.0.1
DOP_PORT ?= 8765
DOP_AUTH_TOKEN ?=
SKIP_SERVICE ?= 0

WEB_DIR := web
BIN_DIR := bin
BIN_PATH := $(BIN_DIR)/$(BINARY_NAME)

.PHONY: help build build-web build-go web-deps test vet fmt lint clean \
        dev-api dev-web install install-bin install-skill install-service \
        install-app uninstall uninstall-service uninstall-app

help: ## Show available make targets
	@echo "dop build & installation commands:"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

web-deps: ## Install frontend npm dependencies
	@npm --prefix $(WEB_DIR) install

build-web: ## Build the React Web UI into web/dist for embedding
	@if [ ! -d "$(WEB_DIR)/node_modules" ]; then npm --prefix $(WEB_DIR) install; fi
	@npm --prefix $(WEB_DIR) run build

build-go: ## Compile the Go binary (with embedded Web UI & Agent SKILL)
	@mkdir -p $(BIN_DIR)
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN_PATH) ./cmd/dop

build: build-web build-go ## Build frontend and single Go binary into bin/dop

test: ## Run Go unit and integration tests with race detector
	go test -race -v ./...

vet: ## Run go vet static analysis
	go vet ./...

fmt: ## Format Go source files
	gofmt -s -w cmd internal skills web/embed.go

lint: vet ## Run vet and check Go formatting
	@unformatted=$$(gofmt -l cmd internal skills web/embed.go); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files:"; echo "$$unformatted"; exit 1; \
	fi

dev-api: ## Run dop serve directly for local backend development
	go run ./cmd/dop serve --home $(DOP_HOME) --host $(DOP_HOST) --port $(DOP_PORT)

dev-web: ## Run Vite dev server with hot reload (proxies /api to dop serve)
	npm --prefix $(WEB_DIR) run dev

install-bin: build ## Build and install dop binary to $(BINDIR)/dop
	@mkdir -p $(BINDIR) $(DOP_HOME)/commands
	install -m 0755 $(BIN_PATH) $(BINDIR)/$(BINARY_NAME)
	@echo "Installed binary: $(BINDIR)/$(BINARY_NAME)"

install-skill: ## Install built-in Agent SKILL.md to ~/.agents/skills/dop/
	@if [ -x "$(BINDIR)/$(BINARY_NAME)" ]; then \
		$(BINDIR)/$(BINARY_NAME) skill install; \
	else \
		go run ./cmd/dop skill install; \
	fi

install-service: ## Install & start background service (launchd on macOS / systemd on Linux)
	@chmod +x scripts/install-service.sh
	@scripts/install-service.sh install \
		--bin "$(BINDIR)/$(BINARY_NAME)" \
		--home "$(DOP_HOME)" \
		--host "$(DOP_HOST)" \
		--port "$(DOP_PORT)" \
		--token "$(DOP_AUTH_TOKEN)"

uninstall-service: ## Stop & remove background service
	@chmod +x scripts/install-service.sh
	@scripts/install-service.sh uninstall

install-app: ## Create clickable desktop app shortcut (~/Applications/dop.app on macOS)
	@chmod +x scripts/install-app.sh
	@scripts/install-app.sh install --url "http://$(DOP_HOST):$(DOP_PORT)"

uninstall-app: ## Remove desktop app shortcut
	@chmod +x scripts/install-app.sh
	@scripts/install-app.sh uninstall

install: install-bin install-skill ## One-click install: build, install binary + skill + background service (SKIP_SERVICE=1 to skip service)
	@if [ "$(SKIP_SERVICE)" != "1" ]; then \
		$(MAKE) install-service BINDIR="$(BINDIR)" DOP_HOME="$(DOP_HOME)" DOP_HOST="$(DOP_HOST)" DOP_PORT="$(DOP_PORT)" DOP_AUTH_TOKEN="$(DOP_AUTH_TOKEN)"; \
	else \
		echo "Skipped background service installation (SKIP_SERVICE=1)."; \
	fi
	@echo ""
	@echo "dop installation complete! Ensure $(BINDIR) is in your PATH."

uninstall: uninstall-service ## Remove background service and installed dop binary
	rm -f $(BINDIR)/$(BINARY_NAME)
	@echo "Removed $(BINDIR)/$(BINARY_NAME). Workspace data at $(DOP_HOME) was preserved."

clean: ## Remove build artifacts
	rm -rf $(BIN_DIR)
