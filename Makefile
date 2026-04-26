.DEFAULT_GOAL := help

# Force bash for all recipes so the Makefile behaves the same whether
# invoked from PowerShell, cmd.exe, or a Unix shell. Requires bash in PATH
# (git-bash on Windows is fine).
SHELL       := bash
.SHELLFLAGS := -eu -o pipefail -c

REPORTS := data/generated/reports/registries.json
BIN     := bin/goblock

.PHONY: help
help:
	@echo "GoBlock — make targets:"
	@echo "  make vendor          Download Mojang 1.21 server.jar + mappings, run --reports"
	@echo "  make decompile       Decompile vendored jar with Vineflower (dev reference, gitignored)"
	@echo "  make generate        Run all code-generators (requires 'make vendor' first)"
	@echo "  make verify-codegen  Re-run code-gen and fail on diff (no-op if data not vendored)"
	@echo "  make build           Build the goblock binary into ./bin"
	@echo "  make test            Run unit tests with -race"
	@echo "  make vet             go vet ./..."
	@echo "  make lint            golangci-lint run"
	@echo "  make tidy            go mod tidy"
	@echo "  make clean           Remove ./bin and ./tmp"

.PHONY: vendor
vendor:
	go run ./tools/vendor-mojang

.PHONY: decompile
decompile:
	bash scripts/decompile.sh

.PHONY: generate
generate:
	@if [ ! -f "$(REPORTS)" ]; then \
		echo "Missing $(REPORTS) — run 'make vendor' first." >&2; \
		exit 1; \
	fi
	go generate ./...

.PHONY: verify-codegen
verify-codegen:
	@if [ ! -f "$(REPORTS)" ]; then \
		echo "Skipping verify-codegen: $(REPORTS) not present (run 'make vendor' to enable)."; \
		exit 0; \
	fi
	go generate ./...
	@if [ -n "$$(git status --porcelain internal/)" ]; then \
		echo "verify-codegen: generated files are out of date." >&2; \
		git --no-pager diff -- internal/ >&2; \
		exit 1; \
	fi

.PHONY: build
build:
	@mkdir -p bin
	go build -o $(BIN) ./cmd/goblock

.PHONY: test
test:
	go test -race ./...

.PHONY: vet
vet:
	go vet ./...

.PHONY: lint
lint:
	golangci-lint run

.PHONY: tidy
tidy:
	go mod tidy

.PHONY: clean
clean:
	rm -rf bin tmp
