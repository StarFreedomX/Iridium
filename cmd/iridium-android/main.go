// Command iridium-android is the Android app (docs/app.md "安卓"): the desktop app's pages of the
// Iridiums one is logged in to, serving nothing itself. mygo build packs it (scripts/android.sh).
package main

import (
	"os"

	"github.com/kumoSleeping/iridium/internal/desktop"
)

func main() { os.Exit(desktop.Main(desktop.Options{NoServer: true})) }
