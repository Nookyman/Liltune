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

# Release archives: .zip for Windows when zip(1) exists, .tar.gz everywhere
# otherwise (Windows 10+ ships tar.exe, so tgz works there too).
.PHONY: release
release: build-all
	@mkdir -p $(DIST)
	@for t in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do \
		tar -C bin -czf "$(DIST)/netease-$$t.tar.gz" "netease-$$t" ; \
	done
	@for t in windows-amd64 windows-arm64; do \
		if command -v zip >/dev/null 2>&1; then \
			(cd bin && zip -q -j "../$(DIST)/netease-$$t.zip" "netease-$$t.exe") ; \
		else \
			tar -C bin -czf "$(DIST)/netease-$$t.tar.gz" "netease-$$t.exe" ; \
		fi ; \
	done
	@cp config.yaml.example README.md $(DIST)/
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
