//go:build !darwin

package axnotice

func signal() {}

// Listen hears nothing where macOS is not the system.
func Listen(func()) func() { return func() {} }
