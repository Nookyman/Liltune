GO     ?= go
BINARY := bin/netease

.PHONY: build build-all run clean tidy vet test install

# Build a single native binary.
build:
	@mkdir -p bin
	$(GO) build -trimpath -o $(BINARY) ./cmd/netease

# Cross-compile static binaries for common platforms (all deps are pure Go).
build-all:
	@mkdir -p bin
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 $(GO) build -trimpath -o bin/netease-linux-amd64       ./cmd/netease
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 $(GO) build -trimpath -o bin/netease-linux-arm64       ./cmd/netease
	CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 $(GO) build -trimpath -o bin/netease-darwin-amd64      ./cmd/netease
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 $(GO) build -trimpath -o bin/netease-darwin-arm64      ./cmd/netease
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath -o bin/netease-windows-amd64.exe ./cmd/netease

tidy:
	$(GO) mod tidy

vet:
	$(GO) vet ./...

run:
	$(GO) run ./cmd/netease

clean:
	rm -rf bin

# Install the native binary into the user's ~/.local/bin.
install: build
	install -m 0755 $(BINARY) "$(HOME)/.local/bin/netease"
