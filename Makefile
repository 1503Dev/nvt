BIN_DIR ?= bin
GO      ?= go
VERSION ?= 1.0.0
LDFLAGS := -s -w -X main.version=$(VERSION)
# The node/npm/npx shim only needs the runtime part of internal/nvt. Installer
# files are excluded with this tag, which keeps the shim binary small.
SHIM_TAGS ?= shim

HOST_OS   := $(shell $(GO) env GOOS)
HOST_ARCH := $(shell $(GO) env GOARCH)
HOST_DIR  := $(BIN_DIR)/$(HOST_OS)/$(HOST_ARCH)
LINUX_ARM64_DIR := $(BIN_DIR)/linux/arm64
GOARM ?= 7

# Platforms with official Node.js builds (plus a few common extras).
PLATFORMS ?= \
	linux/amd64 linux/arm64 linux/arm linux/386 linux/ppc64le linux/s390x \
	darwin/amd64 darwin/arm64 \
	windows/amd64 windows/arm64 windows/386 \
	freebsd/amd64 aix/ppc64

.PHONY: all build node npm npx nvt test clean linux-arm64 all-platforms release

all: build

build: node npm npx nvt

$(HOST_DIR):
	mkdir -p $(HOST_DIR)

# Build the user-facing binary names directly. node, npm and npx are the same
# shim; it decides its mode from the executable name at runtime.
node: | $(HOST_DIR)
	$(GO) build -tags $(SHIM_TAGS) -trimpath -ldflags '$(LDFLAGS)' -o $(HOST_DIR)/node ./cmd/nvti

npm: | $(HOST_DIR)
	$(GO) build -tags $(SHIM_TAGS) -trimpath -ldflags '$(LDFLAGS)' -o $(HOST_DIR)/npm ./cmd/nvti

npx: | $(HOST_DIR)
	$(GO) build -tags $(SHIM_TAGS) -trimpath -ldflags '$(LDFLAGS)' -o $(HOST_DIR)/npx ./cmd/nvti

nvt: | $(HOST_DIR)
	$(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(HOST_DIR)/nvt ./cmd/nvtm

test:
	$(GO) test ./...
	$(GO) vet -tags $(SHIM_TAGS) ./cmd/nvti

# Statically linked Linux/arm64 binaries, emitted directly as node/npm/npx/nvt.
linux-arm64:
	mkdir -p $(LINUX_ARM64_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -tags $(SHIM_TAGS) -trimpath -ldflags '$(LDFLAGS)' -o $(LINUX_ARM64_DIR)/node ./cmd/nvti
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -tags $(SHIM_TAGS) -trimpath -ldflags '$(LDFLAGS)' -o $(LINUX_ARM64_DIR)/npm ./cmd/nvti
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -tags $(SHIM_TAGS) -trimpath -ldflags '$(LDFLAGS)' -o $(LINUX_ARM64_DIR)/npx ./cmd/nvti
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(LINUX_ARM64_DIR)/nvt ./cmd/nvtm

clean:
	rm -rf $(BIN_DIR)

# Cross-compile every supported platform into bin/<os>/<arch>/.
all-platforms: release

release:
	@set -e; \
	for platform in $(PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; \
		dir="$(BIN_DIR)/$$os/$$arch"; \
		ext=""; if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		goarm=""; if [ "$$arch" = "arm" ]; then goarm="$(GOARM)"; fi; \
		echo "==> $$os/$$arch"; \
		mkdir -p "$$dir"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch GOARM=$$goarm $(GO) build -tags $(SHIM_TAGS) -trimpath -ldflags '$(LDFLAGS)' -o "$$dir/node$$ext" ./cmd/nvti; \
		cp "$$dir/node$$ext" "$$dir/npm$$ext"; \
		cp "$$dir/node$$ext" "$$dir/npx$$ext"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch GOARM=$$goarm $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o "$$dir/nvt$$ext" ./cmd/nvtm; \
	done; \
	echo "built: $(PLATFORMS)"
