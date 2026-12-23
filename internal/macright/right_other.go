//go:build !darwin

package macright

// Has: every right is had where the system asks for none.
func Has(Key) bool { return true }

// CheckCommand and CheckMain are the child Has asks on a Mac.
const CheckCommand = "macright"

func CheckMain([]string) int { return 0 }
