SHELL := /bin/bash
GO ?= go
BIN := bin/server
DB ?= data/game.db
COVERDIR := coverage

.DEFAULT_GOAL := all

.PHONY: all build run test test-unit test-integration test-e2e cover fmt fmt-check vet tidy lint ci clean

all: build

build:
	@mkdir -p bin
	$(GO) build -o $(BIN) ./cmd/server

run:
	$(GO) run ./cmd/server --db $(DB)

# --- tests -----------------------------------------------------------------
test: test-unit test-integration test-e2e

test-unit:
	@mkdir -p $(COVERDIR)
	$(GO) test -count=1 -coverprofile=$(COVERDIR)/unit.out ./internal/engine/... ./internal/domain/...

test-integration:
	@mkdir -p $(COVERDIR)
	$(GO) test -count=1 -coverprofile=$(COVERDIR)/integration.out ./internal/store/... ./internal/api/...

test-e2e:
	@mkdir -p $(COVERDIR)
	$(GO) test -count=1 -coverprofile=$(COVERDIR)/e2e.out -coverpkg=./internal/... ./test/e2e/...

# Runs all three suites and enforces coverage thresholds (unit >=70, integration >=40, e2e >=40).
cover: test-unit test-integration test-e2e
	@./scripts/check_coverage.sh $(COVERDIR)/unit.out 70 unit
	@./scripts/check_coverage.sh $(COVERDIR)/integration.out 40 integration
	@./scripts/check_coverage.sh $(COVERDIR)/e2e.out 40 e2e

# --- static analysis -------------------------------------------------------
FMT_DIRS := cmd internal test

fmt:
	gofmt -w $(FMT_DIRS)

fmt-check:
	@out=$$(gofmt -l $(FMT_DIRS)) || { echo "gofmt failed (exit $$?)"; exit 1; }; if [ -n "$$out" ]; then echo "gofmt required for:"; echo "$$out"; exit 1; fi

vet:
	$(GO) vet ./...

lint:
	@command -v golangci-lint >/dev/null 2>&1 || { echo "golangci-lint not installed; skipping (CI installs it)"; exit 0; }
	golangci-lint run ./...

tidy:
	$(GO) mod tidy

ci: fmt-check build vet lint cover

clean:
	rm -rf $(COVERDIR) bin
