#!/bin/sh
# Cross-compile Disky for every supported platform and write checksums.
# Usage: VERSION=v1.0.0 [COMMIT=... DATE=...] scripts/release.sh
set -eu

version=${VERSION:-dev}
commit=${COMMIT:-none}
date=${DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}
out=dist
module=github.com/AgentNex/Disky

ldflags="-s -w \
 -X ${module}/internal/cli.Version=${version} \
 -X ${module}/internal/cli.Commit=${commit} \
 -X ${module}/internal/cli.Date=${date}"

mkdir -p "$out"
rm -f "$out"/*

build() {
	goos=$1
	goarch=$2
	ext=$3
	name="dsc-${goos}-${goarch}${ext}"
	echo "building $name"
	CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
		go build -trimpath -ldflags "$ldflags" -o "$out/$name" ./cmd/dsc
}

build android arm64 ""
build linux   amd64 ""
build linux   arm64 ""
build darwin  amd64 ""
build darwin  arm64 ""
build windows amd64 ".exe"

cd "$out"
sha256sum dsc-* > SHA256SUMS
echo "wrote $out/SHA256SUMS"
