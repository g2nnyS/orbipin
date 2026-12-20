#!/bin/bash
# Run from a clean checkout. Only these four files enter a Linux release.
set -euo pipefail
cd "$(dirname "$0")/.."
out=${1:-bin/release}
export GOARCH=amd64 GOOS=linux CGO_ENABLED=0
mkdir -p "$out/rootfs"
build() { go build -trimpath -ldflags='-s -w' -o "$out/$1" "./server/cmd/$2"; }
build orbipin orbipin
build orbipin-sandboxd orbipin-sandboxd
build rootfs/runner orbipin-runner
cp deploy/sandbox/config.json "$out/config.json"
