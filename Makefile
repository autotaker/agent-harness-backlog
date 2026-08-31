SHELL := /bin/sh

GO ?= go
GOFMT ?= gofmt
NODE ?= node
GOLANGCI_LINT ?= $(GO) tool github.com/golangci/golangci-lint/cmd/golangci-lint
GO_SCOPE = $(NODE) tools/go-package-scope/run.js --go "$(GO)"
GO_FILE_SCOPE = $(GO_SCOPE) --files
GO_PACKAGE_SCOPE = $(GO_SCOPE)

BINARY ?= bin/backlog
VERSION ?= dev
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || printf 'unknown')
BUILD_TIME ?= $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildTime=$(BUILD_TIME)

.PHONY: help fmt fmt-check lint lint-docs vet test test-build test-docs test-e2e test-race go-files go-packages build check clean tidy

help:
	@printf '%s\n' \
		'Available targets:' \
		'  fmt        Format Go source files' \
		'  fmt-check  Check Go source formatting' \
		'  lint       Run Go and Japanese Markdown static checks' \
		'  lint-docs  Run Japanese Markdown static checks' \
		'  vet        Run go vet' \
		'  test       Run tests' \
		'  test-build Run build-tool boundary tests' \
		'  test-docs  Run Japanese Markdown tooling tests' \
		'  test-e2e   Run local browser end-to-end tests' \
		'  test-race  Run tests with the race detector' \
		'  go-files    List repository-owned Go source files' \
		'  go-packages List repository-owned Go packages' \
		'  build      Build the backlog binary' \
		'  check      Run formatting, lint, vet, Go tests, and Japanese Markdown tests' \
		'  clean      Remove build and coverage artifacts' \
		'  tidy       Tidy Go module dependencies'

fmt:
	@$(GO_FILE_SCOPE) -- $(GOFMT) -w

fmt-check:
	@files=$$($(GO_FILE_SCOPE) -- $(GOFMT) -l) || exit $$?; \
	if [ -n "$$files" ]; then \
		echo "The following Go files are not formatted:" >&2; \
		echo "$$files" >&2; \
		exit 1; \
	fi

lint: lint-docs
	@$(GO_PACKAGE_SCOPE) -- $(GOLANGCI_LINT) run

lint-docs:
	@npm run lint:docs

vet:
	@$(GO_PACKAGE_SCOPE) -- $(GO) vet

test:
	@$(GO_PACKAGE_SCOPE) -- $(GO) test

test-build:
	@$(NODE) --test tools/build-tests/*.test.js

test-docs:
	@npm run test:docs

test-e2e:
	@npm run test:e2e

test-race:
	@$(GO_PACKAGE_SCOPE) -- $(GO) test -race

go-files:
	@$(GO_FILE_SCOPE) --list

go-packages:
	@$(GO_PACKAGE_SCOPE) --list

build:
	@mkdir -p $$(dirname "$(BINARY)")
	@CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o "$(BINARY)" ./cmd/backlog

check: fmt-check lint vet test test-race test-docs test-build

clean:
	@rm -rf bin coverage.out coverage.html

tidy:
	@$(GO) mod tidy
