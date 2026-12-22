//go:build !windows && !darwin

package platform

import "syscall"

// Exec replaces this process with argv[0]. It returns only on failure.
func Exec(argv, env []string) error { return syscall.Exec(argv[0], argv, env) }
