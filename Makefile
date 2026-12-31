# Makefile for Nano

GO ?= go

.PHONY: all build test vet fmt lint bench proto

all: vet build test

build:
	$(GO) build -v ./...

test:
	$(GO) test -v -race -count=1 ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -s -w .

lint:
	golangci-lint run ./...

bench:
	$(GO) test -v -tags benchmark ./benchmark/io

proto:
	@cd ./cluster/clusterpb/proto && protoc --go_out=.. --go_opt=paths=source_relative --go-grpc_out=.. --go-grpc_opt=paths=source_relative *.proto
