#!/bin/sh
# Builds the release archives and their checksums into dist/.
# Usage: scripts/dist.sh VERSION
set -eu

name=peeringdb-mcp
version=${1:?usage: scripts/dist.sh VERSION}
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"
rm -rf dist
mkdir dist

for target in linux/amd64 linux/arm64 darwin/arm64; do
	os=${target%/*}
	arch=${target#*/}
	stage="dist/${name}_${version}_${os}_${arch}"
	mkdir "$stage"
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
		-ldflags "-s -w -X main.version=$version" -o "$stage/$name" .
	cp LICENSE THIRD_PARTY_NOTICES "$stage/"
	# A fixed order, owner and time keep the archive the same for the same build.
	# gzip -n leaves its own time stamp out.
	tar --sort=name --owner=0 --group=0 --numeric-owner --mtime=@0 \
		-cf - -C dist "$(basename "$stage")" | gzip -n > "$stage.tar.gz"
	rm -rf "$stage"
done

(cd dist && sha256sum -- *.tar.gz > SHA256SUMS)
