// Command ir-bash is `iridium bash` alone: the sh of a Windows computer connected by connect.ps1
// (internal/connectscript), which has no Iridium on it. A release has it gzipped
// (scripts/release.sh); the script takes it from the Iridium it connects to.
package main

import (
	"os"

	"github.com/kumoSleeping/iridium/internal/bash"
)

func main() { os.Exit(bash.Main(os.Args[1:])) }
