# Seed fault tests

This suite establishes a **single-Seed control** for [#278](https://github.com/nano-ecosystem/nano/issues/278).
It does not yet demonstrate election, quorum safety or HA.

## Run

Use Go 1.26+, a race-enabled toolchain and Make on Linux or macOS:

```sh
go test -race ./tests/chaos      # synthetic negative controls; no subprocesses
make chaos-smoke                # also run the native process test
make chaos-smoke CHAOS_RUNS=3   # repeat from a clean topology
```

Run from the repository root. Docker is not needed. The existing
[`make e2e-chaos`](../e2e/README.md) still covers the Compose topology,
Domain loss and Edge drain. The resilience CI job runs the native check
once per PR and three times on the existing nightly schedule.

The live test builds [the E2E fixture](../e2e/app/main.go) with the race
detector into a temporary directory. It allocates loopback ports in
20000–31999, passes a clean child environment, does not follow health
redirects and signals only processes it starts. It takes no external
cluster addresses or process IDs. Run on an isolated development host or
CI worker; do not share its port range with production processes.

## What a pass means

1. One Seed admits two Domains and two Edges. Two UIDs select different
   shards. Both clients verify SID, UID, routed calls and group pushes.
2. The test sends SIGKILL to that Seed and continues sending distinct
   payloads while the process is down for at least two heartbeat intervals.
   It checks the original connections, session identities and shard names.
3. The same Seed address comes back. The observer measures time to recover
   four peers using heartbeat registration. This is **not** election time.
4. The clients disconnect and each Edge and Domain drains its connection,
   session and scheduler counters. A new chat Domain joins, both Edges
   discover it and a fresh client completes a call through that Domain.
   Counters must drain again. The test reports child failures and races.

The test logs outage duration, re-registration latency, the last observed
stats on timeout and local fixture logs on failure. Per-request deadlines
and bounded condition checks fail the test instead of waiting indefinitely.

## What is still missing

The authority and membership checkers currently consume **synthetic** store
histories and snapshots. Negative controls include a stale leader, writes
after revocation, duplicate members and reuse of the same address by a
different incarnation. A passing control is evidence about the checker,
not the production authority. Current `/stats` contains counts and service
names, not a linearized commit history.

After [#277](https://github.com/nano-ecosystem/nano/issues/277), feed the
checkers authoritative revisions and per-peer snapshots at a common barrier.
Exercise partitions, quorum loss, leader/standby failure, full restarts,
mTLS and replacement races with bounded convergence and resource budgets.
Preserve the single-Seed run for comparison.
