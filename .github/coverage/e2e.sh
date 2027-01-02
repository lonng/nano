#!/usr/bin/env bash
# Invoked on isolated Linux CI runners only. Keep published Compose files clean.
set -euo pipefail
suite=$1
compose=$2
test_name=$3
work=$(mktemp -d)
override="$work/coverage.yaml"
base=(docker compose -f "$compose")
services=$("${base[@]}" config --services)
echo 'services:' > "$override"
inputs=()
for service in $services; do
  dir="$work/$service"
  mkdir "$dir"
  inputs+=("$dir")
  cat >> "$override" <<EOF
  $service:
    environment:
      GOCOVERDIR: /coverage
    volumes:
      - "$dir:/coverage"
EOF
done
stack=("${base[@]}" -f "$override")
"${stack[@]}" build --build-arg 'GOFLAGS=-cover -covermode=atomic -coverpkg=./...'
"${stack[@]}" up -d --wait --no-build
mkdir -p profiles
export E2E_CHAOS_COMPOSE="$PWD/$compose"
go test -tags e2e -v -count=1 -timeout 5m -run "^$test_name$" \
  -covermode=atomic -coverpkg=./... -coverprofile="profiles/$suite-client.out" ./tests/e2e | tee "$work/run.log"
grep -q "^--- PASS: $test_name " "$work/run.log"

# SIGKILL does not flush counters. The chaos suite restarts its victim;
# require a clean exit with counters for every service before teardown.
"${stack[@]}" stop
for dir in "${inputs[@]}"; do
  compgen -G "$dir/covcounters.*" >/dev/null || { echo "Missing counters in $dir"; exit 1; }
done
csv=$(IFS=,; echo "${inputs[*]}")
go tool covdata textfmt -i="$csv" -o="profiles/$suite-server.out"
