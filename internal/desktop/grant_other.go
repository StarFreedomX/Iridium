//go:build !darwin

package desktop

import "github.com/kumoSleeping/iridium/internal/macright"

func consoleRights() []ConsoleRight    { return nil }
func giveRight(macright.Key)           {}
func granting() bool                   { return false }
func rightShort(k macright.Key) string { return string(k) }
