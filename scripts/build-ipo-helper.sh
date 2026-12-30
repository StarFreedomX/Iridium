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

# Rebuild ipo-clip.jar (app_process clipboard setter for non-ASCII / --paste input) when Android SDK + JDK are present.
TOOLCHAIN=${ANDROID_TOOLCHAIN:-$HOME/kumo/android-toolchain}
JAVAC=${JAVAC:-$(command -v javac 2>/dev/null || ls "$TOOLCHAIN"/jdk/*/bin/javac 2>/dev/null | tail -n 1 || true)}
ANDROID_SDK=${ANDROID_HOME:-$TOOLCHAIN/sdk}
D8=$(ls "$ANDROID_SDK"/build-tools/*/d8 2>/dev/null | tail -n 1 || true)
AJAR=$(ls "$ANDROID_SDK"/platforms/*/android.jar 2>/dev/null | tail -n 1 || true)
if [ -n "$JAVAC" ] && [ -x "$JAVAC" ] && [ -n "$D8" ] && [ -x "$D8" ] && [ -n "$AJAR" ] && [ -f "$AJAR" ]; then
	JAVA_HOME_DIR=$(cd "$(dirname "$JAVAC")/.." && pwd)
	mkdir -p "$tmp/clip-cls"
	"$JAVAC" --release 8 -cp "$AJAR" -d "$tmp/clip-cls" internal/ipo/cmd/ipo-clip/IpoClip.java
	JAVA_HOME="$JAVA_HOME_DIR" PATH="$JAVA_HOME_DIR/bin:$PATH" "$D8" --release --min-api 26 --lib "$AJAR" --output "$tmp/ipo-clip.jar" "$tmp/clip-cls/"*.class
	cp "$tmp/ipo-clip.jar" "$out/ipo-clip.jar"
	printf 'ipo-clip.jar: %s, sha256=%s\n' "$(du -h "$out/ipo-clip.jar" | cut -f1)" "$(sha256sum "$out/ipo-clip.jar" | cut -d' ' -f1)"
fi
