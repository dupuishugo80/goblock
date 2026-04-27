.DEFAULT_GOAL := help

# Portable Makefile: each recipe is a single tool invocation, no
# bash-only conditionals, so it runs identically from PowerShell,
# cmd.exe, git-bash or a Unix shell.

REPORTS := data/generated/reports/registries.json
# Always emit a .exe suffix: under PowerShell/cmd, `.\goblock` resolves
# extension-less binaries via PATHEXT and silently prefers any stale
# goblock.exe sitting alongside, so we keep the canonical name.
BIN     := bin/goblock.exe

.PHONY: help
help:
	@echo "GoBlock -- make targets:"
	@echo "  make vendor              Download Mojang 1.21 jar + mappings, run --reports, vendor PrismarineJS"
	@echo "  make vendor-mojang       Mojang vendor only"
	@echo "  make vendor-prismarine   PrismarineJS minecraft-data only"
	@echo "  make decompile           Decompile vendored jar (Vineflower, dev reference, gitignored)"
	@echo "  make generate            Run all code-generators (requires vendored data)"
	@echo "  make verify-codegen      Re-run code-gen and fail on diff under internal/"
	@echo "  make build               Build the goblock binary into ./bin"
	@echo "  make test                Run unit tests"
	@echo "  make test-race           Run unit tests with -race (needs CGO)"
	@echo "  make vet                 go vet ./..."
	@echo "  make lint                golangci-lint run"
	@echo "  make tidy                go mod tidy"
	@echo "  make clean               Remove ./bin and ./tmp"

.PHONY: vendor
vendor: vendor-mojang vendor-prismarine

.PHONY: vendor-mojang
vendor-mojang:
	go run ./tools/vendor-mojang

.PHONY: vendor-prismarine
vendor-prismarine:
	go run ./tools/vendor-prismarine

.PHONY: decompile
decompile:
	bash scripts/decompile.sh

.PHONY: generate
generate:
	go generate ./...

.PHONY: verify-codegen
verify-codegen:
	go generate ./...
	git diff --exit-code -- internal/

.PHONY: build
build:
	go build -o $(BIN) ./cmd/goblock

.PHONY: test
test:
	go test ./...

.PHONY: test-race
test-race:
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
	go run ./tools/dev/clean
