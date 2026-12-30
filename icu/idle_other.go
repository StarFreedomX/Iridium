//go:build !windows

package icu

// ReleaseIdle releases any platform-cached capture resources when the host goes idle.
func ReleaseIdle() {}
