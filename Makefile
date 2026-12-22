.PHONY: build test vet dev check fmt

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
