// Command schemaver prints the database schema version this tree's binary migrates to
// (store.Schema): scripts/release.sh writes it into a release's notes, where an Iridium installing
// a beta by itself reads it before downloading (internal/update: never one that migrates).
package main

import (
	"fmt"

	"github.com/kumoSleeping/iridium/internal/store"
)

func main() { fmt.Println(store.Schema()) }
