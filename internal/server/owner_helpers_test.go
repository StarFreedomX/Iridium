package server

import "github.com/kumoSleeping/iridium/internal/gate"

// localIdentity is the host as the gate gives it, for tests that make a caller by hand (the
// server's own ways in make it the owner's login: owner.go).
var localIdentity = gate.HostIdentity
