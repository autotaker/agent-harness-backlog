SHELL := /bin/sh

GO ?= go
GOFMT ?= gofmt
GOLANGCI_LINT ?= golangci-lint

BINARY ?= bin/backlog
VERSION ?= dev
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || printf 'unknown')
BUILD_TIME ?= $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildTime=$(BUILD_TIME)

.PHONY: help fmt fmt-check lint vet test test-race build check clean tidy

help:
	@printf '%s\n' \
		'Available targets:' \
		'  fmt        Format Go source files' \
		'  fmt-check  Check Go source formatting' \
		'  lint       Run golangci-lint' \
		'  vet        Run go vet' \
		'  test       Run tests' \
		'  test-race  Run tests with the race detector' \
		'  build      Build the backlog binary' \
		'  check      Run formatting, lint, vet, and tests' \
		'  clean      Remove build and coverage artifacts' \
		'  tidy       Tidy Go module dependencies'

fmt:
	@$(GOFMT) -w $$(find . -type f -name '*.go' -not -path './vendor/*')

fmt-check:
	@files=$$($(GOFMT) -l .); \
	if [ -n "$$files" ]; then \
		echo "The following Go files are not formatted:" >&2; \
		echo "$$files" >&2; \
		exit 1; \
	fi

lint:
	@command -v $(GOLANGCI_LINT) >/dev/null 2>&1 || { echo "$(GOLANGCI_LINT) is required for lint" >&2; exit 127; }
	@$(GOLANGCI_LINT) run ./...

vet:
	@$(GO) vet ./...

test:
	@$(GO) test ./...

test-race:
	@$(GO) test -race ./...

build:
	@mkdir -p $$(dirname "$(BINARY)")
	@CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o "$(BINARY)" ./cmd/backlog

check: fmt-check lint vet test test-race

clean:
	@rm -rf bin coverage.out coverage.html

tidy:
	@$(GO) mod tidy
