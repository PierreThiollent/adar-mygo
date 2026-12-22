.PHONY: help build test vet dev check fmt app

.DEFAULT_GOAL := help

# Where the keys that sign updates are, outside the repository (go tool mygo keygen). Without them, make app
# builds the app but no update.
KEYS ?= $(HOME)/Library/Application Support/mygo/adar-update-keys

help: ## Show this help
	@awk -F ':.*## ' '/^[a-z-]+:.*## / { printf "  make %-7s %s\n", $$1, $$2 }' $(firstword $(MAKEFILE_LIST))

build: ## Compile everything
	go build ./...

test: ## Run the tests
	CGO_ENABLED=0 go test -timeout 5m ./...

fmt: ## Format the code
	gofmt -w .

vet: ## Check the format, and the code of macOS, Linux and Windows
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "gofmt: files above need formatting" && exit 1)
	GOOS=darwin go vet ./...
	GOOS=linux go vet ./...
	GOOS=windows go vet ./...
	go tool mygo vet .

dev: ## Run the app, reloaded as the code changes
	go tool mygo dev

check: build vet test ## Build, vet and test: before a commit

# The app as released, in dist/: a .app and a .dmg on macOS, with its signed update.
app: ## Build the app as released, in dist/, with its signed update
	@if [ -f "$(KEYS)/mygo-update.key" ]; then \
		MYGO_UPDATER_PRIVATE_KEY="$$(cat "$(KEYS)/mygo-update.key")" \
		MYGO_UPDATER_PRIVATE_KEY_ML_DSA_65="$$(cat "$(KEYS)/mygo-update-ml-dsa-65.key")" \
		go tool mygo build; \
	else go tool mygo build; fi
