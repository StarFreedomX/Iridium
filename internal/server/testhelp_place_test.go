package server

import "github.com/kumoSleeping/iridium/internal/place"

// atHost is path p at this test's Iridium's host, written whole (host@<node>:p): every live of a
// test goes by this machine's name (defaultNodeName) unless it is given one.
func atHost(p string) string { return place.At("", defaultNodeName()) + ":" + p }

// atComputer is path p at computer name of this test's Iridium, written whole.
func atComputer(name, p string) string { return place.At(name, defaultNodeName()) + ":" + p }

// atRef is computer name's place of this test's Iridium, written whole ("": its host).
func atRef(name string) string { return place.At(name, defaultNodeName()) }
