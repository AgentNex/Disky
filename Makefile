BINARY  := dsc
MODULE  := github.com/AgentNex/Disky
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS := -s -w \
	-X $(MODULE)/internal/cli.Version=$(VERSION) \
	-X $(MODULE)/internal/cli.Commit=$(COMMIT) \
	-X $(MODULE)/internal/cli.Date=$(DATE)

PREFIX ?= /usr/local
BINDIR ?= $(PREFIX)/bin

GOFILES := $(shell find . -name '*.go' -not -path './vendor/*')

.PHONY: all build install test vet fmt fmtcheck check race release clean help

all: check

build:
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o bin/$(BINARY) ./cmd/dsc

install: build
	install -d $(DESTDIR)$(BINDIR)
	install -m 0755 bin/$(BINARY) $(DESTDIR)$(BINDIR)/$(BINARY)

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w $(GOFILES)

fmtcheck:
	@out=$$(gofmt -l $(GOFILES)); \
	if [ -n "$$out" ]; then echo "gofmt needed on:"; echo "$$out"; exit 1; fi

check: fmtcheck vet test build

# Cross-compiled artifacts, named by OS and architecture.
release:
	@mkdir -p dist
	VERSION=$(VERSION) COMMIT=$(COMMIT) DATE=$(DATE) scripts/release.sh

clean:
	rm -rf bin dist

help:
	@echo "make build    build bin/$(BINARY) for this machine"
	@echo "make install  install to $(BINDIR)"
	@echo "make test     run unit tests"
	@echo "make check    fmt + vet + test + build"
	@echo "make release  cross-compile dist/ artifacts and checksums"
