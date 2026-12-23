//go:build !darwin

package desktop

// quietInput, setTyping: a Mac's input methods alone (typing_darwin.go).
func quietInput() {}

func setTyping(uintptr, bool) {}
