GO      ?= go
BINARY  := bin/netease
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
DIST    := dist/netease-$(VERSION)

# Build one native binary for this machine.
.PHONY: build
build:
	@mkdir -p bin
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(BINARY) ./cmd/netease

# Cross-compile every release target. All dependencies are pure Go (SQLite and
# the CDP client included), so no per-platform toolchain is required.
.PHONY: build-all
build-all:
	@mkdir -p bin
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/netease-linux-amd64        ./cmd/netease
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/netease-linux-arm64        ./cmd/netease
	CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/netease-darwin-amd64       ./cmd/netease
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/netease-darwin-arm64       ./cmd/netease
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/netease-windows-amd64.exe  ./cmd/netease
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o bin/netease-windows-arm64.exe  ./cmd/netease

# Release archives: each platform tarball/zip carries the binary, the one-shot
# install script (auto-detects the OS and installs mpv) plus the README/config.
# .zip for Windows when zip(1) exists, .tar.gz otherwise (Windows 10+ ships
# tar.exe, so tgz works there too).
.PHONY: release
release: build-all
	@mkdir -p $(DIST)
	@for t in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do \
		mkdir -p "$(DIST)/stage-$$t" ; \
		cp "bin/netease-$$t" "$(DIST)/stage-$$t/netease" ; \
		cp install.sh README.md config.yaml.example "$(DIST)/stage-$$t/" ; \
		chmod +x "$(DIST)/stage-$$t/netease" "$(DIST)/stage-$$t/install.sh" ; \
		tar -C "$(DIST)/stage-$$t" -czf "$(DIST)/netease-$$t.tar.gz" . ; \
		rm -rf "$(DIST)/stage-$$t" ; \
	done
	@for t in windows-amd64 windows-arm64; do \
		mkdir -p "$(DIST)/stage-$$t" ; \
		cp "bin/netease-$$t.exe" "$(DIST)/stage-$$t/netease.exe" ; \
		cp install.ps1 README.md config.yaml.example "$(DIST)/stage-$$t/" ; \
		if command -v zip >/dev/null 2>&1; then \
			(cd "$(DIST)/stage-$$t" && zip -q -r "../netease-$$t.zip" .) ; \
		else \
			tar -C "$(DIST)/stage-$$t" -czf "$(DIST)/netease-$$t.tar.gz" . ; \
		fi ; \
		rm -rf "$(DIST)/stage-$$t" ; \
	done
	@cp config.yaml.example README.md install.sh install.ps1 $(DIST)/
	@ls -lh $(DIST)

# Prove the tree still cross-compiles (catches accidental unix-only code).
.PHONY: verify
verify:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath -o /dev/null ./cmd/netease
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 $(GO) build -trimpath -o /dev/null ./cmd/netease
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 $(GO) build -trimpath -o /dev/null ./cmd/netease

.PHONY: fmt vet test check tidy run clean install
fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

check: fmt vet test verify

tidy:
	$(GO) mod tidy

run:
	$(GO) run ./cmd/netease

clean:
	rm -rf bin dist

# Install into the per-user binary directory.
install: build
	@mkdir -p "$(HOME)/.local/bin"
	install -m 0755 $(BINARY) "$(HOME)/.local/bin/netease"
	@echo "installed: $(HOME)/.local/bin/netease"
