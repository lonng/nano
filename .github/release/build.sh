#!/usr/bin/env bash
# Build release artifacts without access to publication credentials.
set -euo pipefail
tag=${1:?expected a release tag}
out=${2:?expected a new output directory}
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9]+([.-][a-zA-Z0-9]+)*)?$ ]] ||
  { echo "Invalid release tag" >&2; exit 1; }
mkdir "$out"
commit=$(git rev-parse --short HEAD)
date=$(date -u +%Y-%m-%dT%H:%M:%SZ)
pkg=github.com/nano-ecosystem/nano/internal/cli
ldflags="-s -w -X $pkg.Commit=$commit -X $pkg.Date=$date"

for target in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  os=${target%/*}
  arch=${target#*/}
  binary=nano
  if [[ "$os" == windows ]]; then binary=nano.exe; fi
  stage="$out/stage-$os-$arch"
  mkdir "$stage"
  echo "Building $target..."
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "$ldflags" -o "$stage/$binary" ./cmd/nano
  cp LICENSE README.md "$stage/"
  archive="nano_${tag}_${os}_${arch}"
  if [[ "$os" == windows ]]; then
    (cd "$stage" && zip -q "../$archive.zip" "$binary" LICENSE README.md)
  else
    COPYFILE_DISABLE=1 tar -C "$stage" -czf "$out/$archive.tar.gz" "$binary" LICENSE README.md
  fi
  rm -r "$stage"
done
(cd "$out" && LC_ALL=C sha256sum nano_* > checksums.txt && sha256sum -c checksums.txt)
