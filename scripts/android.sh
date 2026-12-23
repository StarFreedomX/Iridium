#!/bin/sh
# Builds the Android app into <dir>/iridium-app-android-arm64.apk (docs/app.md "安卓").
#
#   scripts/android.sh [version] [dir]     default: this tree's version (version.sh), dist
#   RELEASE_BASE=v1.2.0                    the release a beta (b.1a2b3c4) is built on
#   NO_WEB=1                               keep the app's pages already in internal/desktop/assets/ui
#   IRIDIUM_ANDROID_KEYSTORE=<file>        signs with its key "iridium", the password in
#                                          MYGO_ANDROID_KEYSTORE_PASSWORD; none: this computer's debug key
#
# Needs the Android SDK (ANDROID_HOME), its NDK, a JDK 17, and mygo of the version in go.mod
# (go install github.com/egoist/mygo/cmd/mygo@<version>).
set -eu
cd "$(dirname "$0")/.."
version=${1:-$(scripts/version.sh)}
out=${2:-dist}
mkdir -p "$out"
out=$(cd "$out" && pwd)
case $version in
b.*) base=${RELEASE_BASE:-$(git describe --tags --abbrev=0 --match 'v[0-9]*' --exclude 'v*-*')} ;;
*) base=$version ;;
esac
number=${base#v}
number=${number%%-*}
# A beta is numbered as the patch after the release it is built on, as version.sh's builds are:
# Android puts in no lower number over a higher one.
case $version in b.*) number=${number%.*}.$((${number##*.} + 1)) ;; esac
[ "${NO_WEB:-}" = 1 ] || (cd web && npm run build:app)

app=cmd/iridium-android
work=$(mktemp -d)
# mygo reads the version and the key from mygo.json alone: put there for the build.
cp "$app/mygo.json" "$work/mygo.json"
trap 'cp "$work/mygo.json" "$app/mygo.json"; rm -rf "$work"' EXIT
key=
if [ -n "${IRIDIUM_ANDROID_KEYSTORE:-}" ]; then
	key="\"keystore\": \"$(realpath "$IRIDIUM_ANDROID_KEYSTORE")\", \"keyAlias\": \"iridium\","
fi
sed -e "s/\"version\": \"[^\"]*\"/\"version\": \"$number\"/" -e "s|\"android\": {|&$key|" "$work/mygo.json" >"$app/mygo.json"
pkg=github.com/kumoSleeping/iridium/internal/version
MYGO_LDFLAGS="-X $pkg.Version=$version -X $pkg.Commit=$(git rev-parse --short=7 HEAD) -X $pkg.Base=${RELEASE_BASE:-$base}" \
	mygo build -platform android/arm64 -o "$work/out" "$app"
cp "$work"/out/android/iridium-*.apk "$out/iridium-app-android-arm64.apk"
echo "android: $out/iridium-app-android-arm64.apk ($version)"
