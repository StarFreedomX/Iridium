//go:build !windows

package bash

import (
	"errors"
	"io/fs"
	"syscall"
	"time"
)

// This package runs only at a Windows computer; here, for its tests.

func utf8Console() {}

func fromCodePage(b []byte) []byte { return b }
func toCodePage(b []byte) []byte   { return b }

func links(fi fs.FileInfo) int {
	if s, ok := fi.Sys().(*syscall.Stat_t); ok {
		return int(s.Nlink)
	}
	return 1
}

func hidden(_, _ string) bool { return false }

func isCrossDevice(err error) bool { return errors.Is(err, syscall.EXDEV) }

func release() string { return "0" }

func upFor() time.Duration { return time.Since(started) }

func memory() (total, avail uint64) { return 1 << 30, 1 << 29 }

func disk(string) (total, avail uint64, err error) { return 1 << 30, 1 << 29, nil }

func drives() []string { return []string{"/"} }

func mountOf(string) string { return "/" }

func procs() []proc { return nil }
