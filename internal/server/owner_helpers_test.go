package server

import "github.com/kumoSleeping/iridium/internal/gate"

// localIdentity is the host as the gate gives it, for tests that make a caller by hand (the
// server's own ways in make it the owner's login: owner.go).
var localIdentity = gate.HostIdentity

// ownerName is the owner's login's name in tests: no system account's name, so the fallback.
const ownerName = "所有者"

func init() { systemAccount = func() []string { return nil } }
