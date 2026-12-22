# Playnux Makefile
# Fast workflow for building, testing, and running Playnux on Linux.

APP_NAME ?= playnux
BUILD_DIR ?= ./bin
UI_DIR ?= ./ui
FRONTEND_DIR ?= ./ui/frontend
CORE_DIR ?= ./core
GO_BIN_DIR := $(shell go env GOBIN 2>/dev/null)
ifeq ($(strip $(GO_BIN_DIR)),)
GO_BIN_DIR := $(shell go env GOPATH 2>/dev/null)/bin
endif
WAILS ?= $(shell command -v wails3 2>/dev/null || printf '%s/wails3' '$(GO_BIN_DIR)')
PLAYNUX_SYSROOT ?=
RELEASE_ARCH := $(shell go env GOARCH)
RELEASE_VERSION := $(shell cat VERSION)
RELEASE_NAME := playnux-$(RELEASE_VERSION)-linux-$(RELEASE_ARCH)

-include .playnux-build.mk

# A local sysroot can be useful for cross builds, but .playnux-build.mk may
# outlive a sysroot created under /tmp. Ignore that stale local override so
# normal host builds can use the system development packages installed by setup.
ifneq ($(strip $(PLAYNUX_SYSROOT)),)
ifeq ($(wildcard $(PLAYNUX_SYSROOT)),)
ifeq ($(origin PLAYNUX_SYSROOT),file)
$(warning Ignoring missing local PLAYNUX_SYSROOT '$(PLAYNUX_SYSROOT)')
override PLAYNUX_SYSROOT :=
else
$(error PLAYNUX_SYSROOT '$(PLAYNUX_SYSROOT)' does not exist)
endif
endif
endif

ifneq ($(strip $(PLAYNUX_SYSROOT)),)
export PKG_CONFIG_SYSROOT_DIR := $(abspath $(PLAYNUX_SYSROOT))
export PKG_CONFIG_PATH := $(PKG_CONFIG_SYSROOT_DIR)/usr/lib64/pkgconfig:$(PKG_CONFIG_SYSROOT_DIR)/usr/lib/pkgconfig:$(PKG_CONFIG_SYSROOT_DIR)/usr/share/pkgconfig
endif

.PHONY: all setup build sync-version build-bindings build-frontend build-ui package-linux test test-core test-ui check-ui-deps run clean dev dev-view dev-isolated help

help:
	@echo "Playnux Build System"
	@echo "===================="
	@echo "make build          - Build complete frontend and native binary"
	@echo "make setup          - Install Linux build libraries and download Go/npm dependencies"
	@echo "make run            - Build and launch Playnux"
	@echo "make test           - Run all unit tests (core + ui)"
	@echo "make build-frontend - Compile Vite/TypeScript frontend bundle"
	@echo "make build-ui       - Compile Go/WebKitGTK binary to $(BUILD_DIR)/$(APP_NAME)"
	@echo "make package-linux  - Build Linux RPM, DEB and binary archive with checksums"
	@echo "make dev            - Build and launch the isolated native app"
	@echo "make dev-view       - Open the browser UI with mock data"
	@echo "make clean          - Clean build artifacts"

all: test build

# ── Build Dependencies ───────────────────────────────────────────────────────
setup:
	@command -v go >/dev/null || { echo "Install Go 1.26 or newer first." >&2; exit 1; }
	@command -v node >/dev/null || { echo "Install Node.js 22.12 or newer first." >&2; exit 1; }
	@command -v npm >/dev/null || { echo "Install npm first." >&2; exit 1; }
	@echo "▶ Installing Linux build libraries..."
	@if command -v pkg-config >/dev/null 2>&1 && pkg-config --exists x11 gtk+-3.0 webkit2gtk-4.1 gdk-3.0 && command -v cc >/dev/null 2>&1; then \
		echo "✓ GTK3, WebKitGTK, X11, and a C compiler are already installed."; \
	elif command -v dnf >/dev/null 2>&1; then \
		sudo dnf install -y gcc gcc-c++ pkgconf-pkg-config gtk3-devel webkit2gtk4.1-devel libX11-devel; \
	elif command -v apt-get >/dev/null 2>&1; then \
		sudo apt-get update && sudo apt-get install -y build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev libx11-dev; \
	else \
		echo "Unsupported package manager. Install GTK3, WebKitGTK 4.1, X11, pkg-config, and a C compiler manually." >&2; exit 1; \
	fi
	@echo "▶ Downloading Wails CLI and Go modules..."
	@cd $(CORE_DIR) && go mod download
	@cd $(UI_DIR) && go mod download
	@go install -tags gtk3 github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0
	@echo "▶ Installing frontend packages..."
	@cd $(FRONTEND_DIR) && npm ci
	@echo "✓ Build dependencies are ready. Run make build or make package-linux."

# ── Frontend Build ───────────────────────────────────────────────────────────
build-bindings: check-ui-deps
	@mkdir -p $(UI_DIR)/frontend/dist
	@test -n "$$(ls -A $(UI_DIR)/frontend/dist)" || touch $(UI_DIR)/frontend/dist/.gitkeep
	@cd $(UI_DIR) && $(WAILS) generate bindings -f '-tags gtk3' -ts -i -clean=true .

build-frontend: build-bindings
	@echo "▶ Building frontend assets (Vite/TypeScript)..."
	@cd $(FRONTEND_DIR) && npm run build

check-ui-deps:
	@command -v pkg-config >/dev/null || { echo "Install pkg-config to compile the interface." >&2; exit 1; }
	@pkg-config --exists --print-errors x11 gtk+-3.0 webkit2gtk-4.1 gdk-3.0 || { \
		echo "On Fedora/Nobara, install libX11-devel, gtk3-devel, and webkit2gtk4.1-devel." >&2; \
		echo "To use extracted dependencies, run make build PLAYNUX_SYSROOT=/path/to/sysroot." >&2; exit 1; }

# ── Go/UI Binary Build ───────────────────────────────────────────────────────
sync-version:
	@node ui/build/sync-version.mjs

build-ui: sync-version check-ui-deps
	@echo "▶ Compiling Playnux native binary (GTK3)..."
	@mkdir -p $(BUILD_DIR)
	@cd $(UI_DIR) && GOFLAGS="-trimpath -tags=gtk3,production" go build -o ../$(BUILD_DIR)/$(APP_NAME) .
	@echo "✓ Binary generated at $(BUILD_DIR)/$(APP_NAME)"

# ── Full Build ───────────────────────────────────────────────────────────────
build: check-ui-deps build-frontend
	@$(MAKE) build-ui

package-linux: build
	@mkdir -p $(BUILD_DIR)/release
	@cd $(UI_DIR) && GOARCH="$(RELEASE_ARCH)" PLAYNUX_PACKAGE_VERSION="$(RELEASE_VERSION)" PLAYNUX_PACKAGE_BINARY="$(abspath $(BUILD_DIR)/$(APP_NAME))" $(WAILS) tool package -name "$(RELEASE_NAME)" -format rpm -config build/linux/nfpm/nfpm.yaml -out "$(abspath $(BUILD_DIR)/release)"
	@cd $(UI_DIR) && GOARCH="$(RELEASE_ARCH)" PLAYNUX_PACKAGE_VERSION="$(RELEASE_VERSION)" PLAYNUX_PACKAGE_BINARY="$(abspath $(BUILD_DIR)/$(APP_NAME))" $(WAILS) tool package -name "$(RELEASE_NAME)" -format deb -config build/linux/nfpm/nfpm.yaml -out "$(abspath $(BUILD_DIR)/release)"
	@stage=$$(mktemp -d); trap 'rm -rf "$$stage"' EXIT; \
		mkdir "$$stage/$(RELEASE_NAME)"; \
		install -m 755 "$(BUILD_DIR)/$(APP_NAME)" "$$stage/$(RELEASE_NAME)/playnux" && \
		install -m 755 "$(UI_DIR)/build/linux/install.sh" "$$stage/$(RELEASE_NAME)/install.sh" && \
		install -m 644 "$(UI_DIR)/build/linux/desktop" "$$stage/$(RELEASE_NAME)/playnux.desktop" && \
		install -m 644 "$(UI_DIR)/build/appicon.png" "$$stage/$(RELEASE_NAME)/playnux.png" && \
		cp LICENSE.md CREDITS.md "$$stage/$(RELEASE_NAME)/" && \
		tar -czf "$(BUILD_DIR)/release/$(RELEASE_NAME).tar.gz" -C "$$stage" "$(RELEASE_NAME)"
	@cd $(BUILD_DIR)/release && sha256sum "$(RELEASE_NAME).rpm" "$(RELEASE_NAME).deb" "$(RELEASE_NAME).tar.gz" > SHA256SUMS

# ── Test Suite ───────────────────────────────────────────────────────────────
test-core:
	@echo "▶ Running Core test suite..."
	@cd $(CORE_DIR) && go test ./...

test-ui: sync-version check-ui-deps
	@echo "▶ Running UI host test suite..."
	@cd $(UI_DIR) && GOFLAGS="-tags=gtk3" go test ./...

test: test-core test-ui
	@echo "✓ All tests passed!"

# ── Run Application ─────────────────────────────────────────────────────────
run: build
	@echo "▶ Launching Playnux..."
	@sh "$(UI_DIR)/build/linux/run-local.sh" "$(abspath $(BUILD_DIR)/$(APP_NAME))" "$(abspath $(UI_DIR)/build/appicon.png)"

# ── Frontend Dev Mode ───────────────────────────────────────────────────────
dev-view:
	@cd $(FRONTEND_DIR) && npm run dev -- --mode dev-view --open

# ── Isolated Local Test (App + External Plugins) ────────────────────────────
DEV_COPY_DB ?= 1

dev-isolated:
	@rm -rf /tmp/playnux-dev
	@$(MAKE) dev DEV_COPY_DB=0

dev:
	@if [ -d "../Playnux-Plugins" ]; then \
		echo "▶ Building external plugins (../Playnux-Plugins)..."; \
		rm -rf ../Playnux-Plugins/dist; \
		go -C ../Playnux-SDK run ./cmd/playnux-sdk release --project "$(abspath ../Playnux-Plugins)" --core "$(abspath $(CORE_DIR))" --sdk-source "$(abspath ../Playnux-SDK)" --key-id official-2026 --include-existing --allow-dirty; \
	fi
	@$(MAKE) build
	@echo "▶ Preparing an isolated database and plugin directory (/tmp/playnux-dev)..."
	@rm -rf /tmp/playnux-dev
	@mkdir -p /tmp/playnux-dev/plugins /tmp/playnux-dev/themes /tmp/playnux-dev/catalog
	@if [ "$(DEV_COPY_DB)" = "1" ]; then \
		source_db=""; \
		for candidate in \
			"$${XDG_CONFIG_HOME:-$$HOME/.config}/playnux/playnux.db" \
			"$${XDG_DATA_HOME:-$$HOME/.local/share}/playnux/playnux.db"; do \
			if [ -s "$$candidate" ]; then source_db="$$candidate"; break; fi; \
		done; \
		if [ -n "$$source_db" ]; then \
			if command -v sqlite3 >/dev/null 2>&1; then \
				sqlite3 "$$source_db" ".backup '/tmp/playnux-dev/playnux.db'"; \
			else \
				cp -- "$$source_db" /tmp/playnux-dev/playnux.db; \
			fi; \
			if [ -f "$$source_db.key" ]; then cp -- "$$source_db.key" /tmp/playnux-dev/playnux.db.key; fi; \
			if [ -d "$${source_db%/*}/artwork" ]; then cp -a "$${source_db%/*}/artwork" /tmp/playnux-dev/artwork; fi; \
			echo "✓ Isolated database copied from $$source_db."; \
		else \
			echo "✓ No existing profile found; the isolated database will start empty."; \
		fi; \
	else \
		echo "✓ Starting with a clean empty database (/tmp/playnux-dev)."; \
	fi
	@if [ -d "../Playnux-Plugins/dist" ]; then \
		python3 "$(UI_DIR)/build/dev-catalog.py" ../Playnux-Plugins/dist /tmp/playnux-dev/catalog /tmp/playnux-dev/plugins /tmp/playnux-dev/themes; \
	fi
	@echo "✓ Local catalog ready. Plugins/themes come from local zips (install from Store in the app)."
	@python3 -m http.server 18923 --bind 127.0.0.1 --directory /tmp/playnux-dev/catalog >/dev/null 2>&1 & \
		SERVER_PID=$$!; \
		trap "kill $$SERVER_PID 2>/dev/null || true" EXIT; \
		sleep 0.5; \
		PLAYNUX_DB_PATH=/tmp/playnux-dev/playnux.db \
		PLAYNUX_PLUGIN_DIR=/tmp/playnux-dev/plugins \
		PLAYNUX_CATALOG_URL=http://127.0.0.1:18923/registry.json \
		PLAYNUX_DEV_UNSIGNED_CATALOG=1 \
		sh "$(UI_DIR)/build/linux/run-local.sh" "$(abspath $(BUILD_DIR)/$(APP_NAME))" "$(abspath $(UI_DIR)/build/appicon.png)"

# ── Clean ───────────────────────────────────────────────────────────────────
clean:
	@echo "▶ Cleaning build directories..."
	@rm -rf $(BUILD_DIR)
	@rm -rf $(FRONTEND_DIR)/dist
	@echo "✓ Clean complete."
