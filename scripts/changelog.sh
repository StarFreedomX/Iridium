#!/bin/sh
# The releasing agent's help with changelog/<version>.md (docs/changelog.md, AGENTS.md Release):
#
#   scripts/changelog.sh draft [version]   the version, the rules, a template, the commits since the last release
#   scripts/changelog.sh check [version]   every file in its form, the release's there (preflight.sh runs it)
#
# The version defaults to the one a release from HEAD is: HEAD's tag, else the next patch (or a
# newer file's, 0.3.0). Built from source (changelog/tool), the tests' own validator.
set -eu
cd "$(dirname "$0")/.."
GO=${GO:-go}
command -v "$GO" >/dev/null 2>&1 || GO=$HOME/.local/bin/go
bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT
"$GO" build -o "$bin/changelog" ./changelog/tool
"$bin/changelog" "$@"
