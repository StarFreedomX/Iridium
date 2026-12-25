#!/bin/sh
# Builds the static Android helper binaries (arm64 and amd64) embedded in internal/ipo/assets.
set -eu
cd "$(dirname "$0")/.."

GO=${GO:-go}
command -v "$GO" >/dev/null 2>&1 || GO=$HOME/.local/bin/go

out=internal/ipo/assets
mkdir -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

for arch in arm64 amd64; do
	bin="$tmp/ipo-helper-linux-$arch"
	gz="$out/ipo-helper-linux-$arch.gz"
	CGO_ENABLED=0 GOOS=linux GOARCH="$arch" "$GO" build -trimpath -ldflags="-s -w" -o "$bin" ./internal/ipo/cmd/ipo-helper
	hash=$(sha256sum "$bin" | cut -d' ' -f1)
	gzip -n -9 -c "$bin" > "$gz"
	printf 'ipo-helper linux/%s: %s (%s gz), sha256=%s\n' "$arch" "$(du -h "$bin" | cut -f1)" "$(du -h "$gz" | cut -f1)" "$hash"
done
