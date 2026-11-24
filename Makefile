BINARY  := review_requested_reminder
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
DIST    := dist

.PHONY: build test vet linux darwin install uninstall clean

build: ## Build for the current platform
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) .

test:
	go test ./...

vet:
	go vet ./...
	GOOS=linux CGO_ENABLED=0 go vet ./...

# Linux builds are pure Go and can be cross-compiled from anywhere.
linux:
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(BINARY)_linux_amd64 .
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(BINARY)_linux_arm64 .

# The macOS tray needs cgo, so these must be built on a Mac.
darwin:
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(BINARY)_darwin_arm64 .
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(BINARY)_darwin_amd64 .

PREFIX ?= $(HOME)/.local
install: build ## Copy to $(PREFIX)/bin and register to start at login
	mkdir -p $(PREFIX)/bin
	install -m 0755 bin/$(BINARY) $(PREFIX)/bin/$(BINARY)
	$(PREFIX)/bin/$(BINARY) install

uninstall:
	-$(PREFIX)/bin/$(BINARY) uninstall
	rm -f $(PREFIX)/bin/$(BINARY)

clean:
	rm -rf bin $(DIST)
