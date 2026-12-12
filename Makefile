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
	@mkdir -p "bin"
	@set -e; for t in $(UNIX_TARGETS) $(WINDOWS_TARGETS); do \
		suffix=""; case "$$t" in windows-*) suffix=".exe";; esac; \
		CGO_ENABLED=0 GOOS=$${t%-*} GOARCH=$${t#*-} $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o "bin/liltune-$$t$$suffix" ./cmd/liltune; \
	done

# Build directly in a temporary staging directory so releases only leave archives.
.PHONY: release
release:
	@mkdir -p "$(DIST)"
	@set -e; stage=$$(mktemp -d); trap 'rm -rf "$$stage"' EXIT; \
	for target in $(UNIX_TARGETS) $(WINDOWS_TARGETS); do \
		os=$${target%-*}; arch=$${target#*-}; dir="$$stage/$$target"; mkdir "$$dir"; \
		case "$$os" in windows) exe=liltune.exe; installer=install.ps1;; *) exe=liltune; installer=install.sh;; esac; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o "$$dir/$$exe" ./cmd/liltune; \
		cp "$$installer" README.md LICENSE THIRD_PARTY_NOTICES.txt config.yaml.example "$$dir/"; \
		if [ "$$os" = windows ] && command -v zip >/dev/null; then \
			(cd "$$dir" && zip -9 -q "../$$target.zip" ./*); \
			mv "$$stage/$$target.zip" "$(DIST)/liltune-$$target.zip"; \
		else \
			tar -C "$$dir" -czf "$$stage/$$target.tar.gz" .; \
			mv "$$stage/$$target.tar.gz" "$(DIST)/liltune-$$target.tar.gz"; \
		fi; \
	done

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
