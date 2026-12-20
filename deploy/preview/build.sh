#!/usr/bin/env bash
# Usage: deploy/preview/build.sh [output-directory [os-arch ...]]
# Build in a fresh staging directory before switching the server's tool root.
set -euo pipefail
umask 022
cd "$(dirname "$0")/../.."
out=${1:-bin/preview}
if (($#)); then shift; fi
if (($# == 0)); then
    set -- darwin-arm64 darwin-amd64 linux-arm64 linux-amd64 windows-arm64 windows-amd64
fi

for target in "$@"; do
    case "$target" in
        darwin-arm64|darwin-amd64|linux-arm64|linux-amd64) name=orbipin-preview ;;
        windows-arm64|windows-amd64) name=orbipin-preview.exe ;;
        *) echo "Unsupported target: $target" >&2; exit 2 ;;
    esac
    file="$out/$target/$name"
    mkdir -p "$out/$target"
    GOOS="${target%-*}" GOARCH="${target#*-}" CGO_ENABLED=0 go build \
        -buildvcs=false -trimpath -tags orbipin_check -ldflags='-s -w' \
        -o "$file" ./server/cmd/orbipin-check
    chmod 755 "$file"
    if command -v sha256sum >/dev/null; then
        sha256sum "$file"
    else
        shasum -a 256 "$file"
    fi
done
