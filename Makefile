GO      ?= go
BINARY  := bin/liltune
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
DIST    := dist/liltune-$(VERSION)

# Build one native binary for this machine.
.PHONY: build
build:
	@mkdir -p bin
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(BINARY) ./cmd/liltune

# Override these lists to build a subset of the release targets.
UNIX_TARGETS ?= linux-amd64 linux-arm64 darwin-amd64 darwin-arm64
WINDOWS_TARGETS ?= windows-amd64 windows-arm64

.PHONY: build-all
build-all:
	@mkdir -p bin
	@set -e; for t in $(UNIX_TARGETS) $(WINDOWS_TARGETS); do \
		suffix=""; case "$$t" in windows-*) suffix=".exe";; esac; \
		CGO_ENABLED=0 GOOS=$${t%-*} GOARCH=$${t#*-} $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o "bin/liltune-$$t$$suffix" ./cmd/liltune; \
	done

# Release archives: each platform tarball/zip carries the binary, the one-shot
# install script (auto-detects the OS and installs mpv) plus the README/config.
# .zip for Windows when zip(1) exists, .tar.gz otherwise (Windows 10+ ships
# tar.exe, so tgz works there too).
.PHONY: release
release: build-all
	@mkdir -p $(DIST)
	@set -e; for t in $(UNIX_TARGETS); do \
		mkdir -p "$(DIST)/stage-$$t" ; \
		cp "bin/liltune-$$t" "$(DIST)/stage-$$t/liltune" ; \
		cp install.sh README.md THIRD_PARTY_NOTICES.txt config.yaml.example "$(DIST)/stage-$$t/" ; \
		chmod +x "$(DIST)/stage-$$t/liltune" "$(DIST)/stage-$$t/install.sh" ; \
		tar -C "$(DIST)/stage-$$t" -czf "$(DIST)/liltune-$$t.tar.gz" . ; \
		rm -rf "$(DIST)/stage-$$t" ; \
	done
	@set -e; for t in $(WINDOWS_TARGETS); do \
		mkdir -p "$(DIST)/stage-$$t" ; \
		cp "bin/liltune-$$t.exe" "$(DIST)/stage-$$t/liltune.exe" ; \
		cp install.ps1 README.md THIRD_PARTY_NOTICES.txt config.yaml.example "$(DIST)/stage-$$t/" ; \
		if command -v zip >/dev/null 2>&1; then \
			(cd "$(DIST)/stage-$$t" && zip -q -r "../liltune-$$t.zip" .) ; \
		else \
			tar -C "$(DIST)/stage-$$t" -czf "$(DIST)/liltune-$$t.tar.gz" . ; \
		fi ; \
		rm -rf "$(DIST)/stage-$$t" ; \
	done
	@cp config.yaml.example README.md install.sh install.ps1 $(DIST)/
	@ls -lh $(DIST)

# Prove the tree still cross-compiles (catches accidental unix-only code).
.PHONY: verify
verify:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath -o /dev/null ./cmd/liltune
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 $(GO) build -trimpath -o /dev/null ./cmd/liltune
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 $(GO) build -trimpath -o /dev/null ./cmd/liltune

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
	$(GO) run ./cmd/liltune

clean:
	rm -rf bin dist

# Install into the per-user binary directory.
install: build
	@mkdir -p "$(HOME)/.local/bin"
	install -m 0755 $(BINARY) "$(HOME)/.local/bin/liltune"
	@echo "installed: $(HOME)/.local/bin/liltune"
