# Nano E2E Topologies, Client API & CI Matrix

## Reusable E2E Harness

| Package | Role |
| --- | --- |
| `tests/e2e/client` | Go wire-protocol client supporting `DialTCP`, `DialTCPTLS`, `DialWS`, `Request`, `Notify`, `WaitPush`, `WaitKick`, `SendRaw`, `WithDict`, `WithSkipHandshake`, and `WithHeartbeat` |
| `tests/e2e/app` | Configurable `e2e-server` binary supporting `unified`, `seed`, `edge`, `room`, and `chat` roles plus `/healthz`, `/readyz`, and `/stats` |
| `tests/e2e/helpers_test.go` | Shared polling helpers for `/readyz` and `/stats` zero-leak assertions |

## Topology & Workflow Matrix

| Make Target | Compose Spec | Test Function | CI Workflow |
| --- | --- | --- | --- |
| `make e2e-unified-tcp-tls` | `tests/e2e/docker/compose.unified-tcp-tls.yml` | `TestUnifiedTCPAndTLS` | `.github/workflows/e2e-unified.yml` (`E2E Unified`) |
| `make e2e-unified-hybrid` | `tests/e2e/docker/compose.unified-hybrid.yml` | `TestUnifiedHybrid` | `.github/workflows/e2e-unified.yml` (`E2E Unified`) |
| `make e2e-cluster-minimal` | `tests/e2e/docker/compose.cluster-minimal.yml` | `TestClusterMinimal` | `.github/workflows/e2e-cluster.yml` |
| `make e2e-cluster-sharded` | `tests/e2e/docker/compose.cluster-sharded.yml` | `TestClusterSharded` | `.github/workflows/e2e-cluster.yml` |
| `make e2e-examples-cluster` | `examples/cluster/docker-compose.yml` | `TestExamplesClusterSmoke` | `.github/workflows/e2e-cluster.yml` |
| `make e2e-chaos` | `tests/e2e/docker/compose.cluster-chaos.yml` | `TestClusterChaos` | `.github/workflows/e2e-resilience.yml` |
| `make e2e-stress` | `tests/e2e/docker/compose.cluster-sharded.yml` | `TestConcurrencyStressAndZeroLeaks` | `.github/workflows/e2e-resilience.yml` |

## Go Fuzz Targets & Benchmark Suites

| Suite | Package | Command |
| --- | --- | --- |
| Wire framing fuzzer | `internal/framing` | `go test -fuzz=FuzzDecoderDecode -fuzztime=10s ./internal/framing` |
| Message decoder fuzzer | `internal/message` | `go test -fuzz=FuzzMessageDecode -fuzztime=10s ./internal/message` |
| CLI manifest fuzzer | `internal/cli` | `go test -fuzz=FuzzParseManifest -fuzztime=10s ./internal/cli` |
| All micro-benchmarks | `./...` | `make bench` (`go test -run=^$ -bench=. -benchmem ./...`) |
| Network I/O benchmark | `benchmark/io` | `make bench-io` (`go test -v -tags benchmark ./benchmark/io`) |

## Debugging Checklist When an E2E Check Fails

1. Inspect container logs uploaded or printed on failure (every E2E workflow prints `docker compose logs` on failure).
2. Check `/readyz` vs `/stats` convergence: if an Edge or Domain node shows `activeSessions > 0` after disconnect, trace `SessionClosed` propagation in `cluster/node.go` and `cluster/agent.go`.
3. Check for host port conflicts (`bind: address already in use`): verify every published host port in `tests/e2e/docker/*.yml` and `examples/cluster/docker-compose.yml` is `< 32768`.
4. Check for Snowflake ID collisions in multi-edge tests: confirm each Edge container passes a distinct `WithNodeID` flag.
