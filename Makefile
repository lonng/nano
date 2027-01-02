# Makefile for Nano

GO ?= go
DOCKER_COMPOSE ?= docker compose

.PHONY: all build test vet fmt lint bench bench-io proto \
	cli cli-install \
	e2e-build e2e e2e-unified-tcp-tls e2e-unified-hybrid \
	e2e-cluster-minimal e2e-cluster-sharded e2e-examples-cluster \
	e2e-chaos e2e-stress chaos-smoke \
	website-dev website-build website-test

all: vet build test

build:
	$(GO) build -v ./...

test:
	$(GO) test -v -race -count=1 ./...

vet:
	$(GO) vet ./...
	$(GO) vet -tags e2e ./tests/e2e

fmt:
	gofmt -s -w .

lint:
	golangci-lint run ./...
	golangci-lint run --build-tags e2e ./tests/e2e

bench:
	$(GO) test -run=^$$ -bench=. -benchmem ./...

bench-io:
	$(GO) test -v -tags benchmark ./benchmark/io

proto:
	@cd ./cluster/clusterpb/proto && protoc --go_out=.. --go_opt=paths=source_relative --go-grpc_out=.. --go-grpc_opt=paths=source_relative *.proto

cli:
	@mkdir -p bin
	$(GO) build -o bin/nano ./cmd/nano

cli-install:
	$(GO) install ./cmd/nano

e2e-build:
	$(GO) test -tags e2e -c ./tests/e2e -o /dev/null

define run_e2e
	$(DOCKER_COMPOSE) -f $(1) up -d --build --wait; \
	status=0; \
	E2E_CHAOS_COMPOSE="$(CURDIR)/$(1)" $(GO) test -tags e2e -v -count=1 -timeout 5m -run '^$(2)$$' ./tests/e2e || status=$$?; \
	$(DOCKER_COMPOSE) -f $(1) down -v --remove-orphans; \
	exit $$status
endef

e2e-unified-tcp-tls:
	$(call run_e2e,tests/e2e/docker/compose.unified-tcp-tls.yml,TestUnifiedTCPAndTLS)

e2e-unified-hybrid:
	$(call run_e2e,tests/e2e/docker/compose.unified-hybrid.yml,TestUnifiedHybrid)

e2e-cluster-minimal:
	$(call run_e2e,tests/e2e/docker/compose.cluster-minimal.yml,TestClusterMinimal)

e2e-cluster-sharded:
	$(call run_e2e,tests/e2e/docker/compose.cluster-sharded.yml,TestClusterSharded)

e2e-examples-cluster:
	$(call run_e2e,examples/cluster/docker-compose.yml,TestExamplesClusterSmoke)

# Native, isolated single-Seed control; the Docker scenarios remain separate.
CHAOS_RUNS ?= 1
chaos-smoke:
	$(GO) vet -tags chaos ./tests/chaos
	$(GO) test -tags chaos -race -v -count=$(CHAOS_RUNS) -timeout 6m ./tests/chaos

e2e-chaos:
	$(call run_e2e,tests/e2e/docker/compose.cluster-chaos.yml,TestClusterChaos)

e2e-stress:
	$(call run_e2e,tests/e2e/docker/compose.cluster-sharded.yml,TestConcurrencyStressAndZeroLeaks)

e2e: e2e-unified-tcp-tls e2e-unified-hybrid e2e-cluster-minimal e2e-cluster-sharded e2e-examples-cluster e2e-chaos e2e-stress

website-dev:
	cd website && bun install && bun run dev

website-build:
	cd website && bun install && bun run build

website-test: website-build
	cd website && bun run test
