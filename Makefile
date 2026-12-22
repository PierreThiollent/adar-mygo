.PHONY: build test vet dev check fmt app

# Where the keys that sign updates are, outside the repository (go tool mygo keygen). Without them, make app
# builds the app but no update.
KEYS ?= $(HOME)/Library/Application Support/mygo/adar-update-keys

build:
	go build ./...

test:
	CGO_ENABLED=0 go test -timeout 5m ./...

fmt:
	gofmt -w .

vet:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "gofmt: files above need formatting" && exit 1)
	GOOS=darwin go vet ./...
	GOOS=linux go vet ./...
	GOOS=windows go vet ./...
	go tool mygo vet .

dev:
	go tool mygo dev

check: build vet test

# The app as released, in dist/: a .app and a .dmg on macOS, with its signed update.
app:
	@if [ -f "$(KEYS)/mygo-update.key" ]; then \
		MYGO_UPDATER_PRIVATE_KEY="$$(cat "$(KEYS)/mygo-update.key")" \
		MYGO_UPDATER_PRIVATE_KEY_ML_DSA_65="$$(cat "$(KEYS)/mygo-update-ml-dsa-65.key")" \
		go tool mygo build; \
	else go tool mygo build; fi
