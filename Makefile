.PHONY: build run test fmt

build:
	go build -o bin/enginetop ./cmd/enginetop

run:
	go run ./cmd/enginetop

test:
	go test ./...

fmt:
	gofmt -w ./cmd ./internal
