.PHONY: build test
.DEFAULT_GOAL := build

build:
	mkdir -p binaries
	go build -v -o binaries/ ./cmd/tg-photos-deleter

test:
	go test -v -race ./...
