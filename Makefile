.PHONY: build test
.DEFAULT_GOAL := build

build:
	go build -v .

test:
	go test -v -race ./...
