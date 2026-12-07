# ergon — a Go-native agent framework and runtime.
#
# CGO stays off for everything we ship. The race detector needs cgo, so it is a
# separate pass; see docs/superpowers/plans for why.

GO      ?= go
PKGS    ?= ./...
BIN     ?= bin

export CGO_ENABLED = 0

.PHONY: all
all: tidy fmt vet test race ## Run the full local gate

.PHONY: build
build: ## Build every package
	$(GO) build $(PKGS)

.PHONY: test
test: ## Run tests, CGO-free, as we ship
	$(GO) test $(PKGS)

.PHONY: race
race: ## Run tests under the race detector (needs cgo)
	CGO_ENABLED=1 $(GO) test -race $(PKGS)

.PHONY: cover
cover: ## Run tests and open a coverage report
	$(GO) test -coverprofile=coverage.out $(PKGS)
	$(GO) tool cover -func=coverage.out | tail -1

.PHONY: flake
flake: ## Re-run the concurrency tests many times to catch scheduling-dependent bugs
	$(GO) test -count=200 ./agent/ ./model/

.PHONY: fmt
fmt: ## Check formatting
	@out=$$(gofmt -l . ); if [ -n "$$out" ]; then echo "not gofmt'd:"; echo "$$out"; exit 1; fi

.PHONY: vet
vet: ## Run go vet
	$(GO) vet $(PKGS)

.PHONY: lint
lint: ## Run golangci-lint (install: see CONTRIBUTING.md)
	golangci-lint run

.PHONY: tidy
tidy: ## Verify go.mod and go.sum are tidy
	@cp go.mod go.mod.tidybak && cp go.sum go.sum.tidybak
	@$(GO) mod tidy
	@if ! cmp -s go.mod go.mod.tidybak || ! cmp -s go.sum go.sum.tidybak; then \
		mv go.mod.tidybak go.mod; mv go.sum.tidybak go.sum; \
		echo "go.mod/go.sum are not tidy - run: go mod tidy"; exit 1; \
	fi
	@rm -f go.mod.tidybak go.sum.tidybak

.PHONY: example
example: ## Run the scripted example; needs no API key
	$(GO) run ./examples/basic

.PHONY: clean
clean:
	rm -rf $(BIN) dist coverage.out

.PHONY: help
help: ## List targets
	@grep -hE '^[a-z-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'
