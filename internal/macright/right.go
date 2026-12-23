// Package macright is what macOS has a person allow before Computer Use works here (docs/app.md
// "系统授权"): each right, whether Iridium has it, the page of System Settings it is given on and
// its name there. Elsewhere than on a Mac there is none to ask for.
package macright

// Key names a right.
type Key string

const (
	Access Key = "access" // Accessibility: the pointer and the keys
	Screen Key = "screen" // screen recording: the pictures
)

// Keys are the rights in the order they are asked for: screen recording last, macOS wanting the
// app opened again once it is given.
var Keys = []Key{Access, Screen}

// Missing are those of Keys Iridium does not have.
func Missing() []Key {
	var out []Key
	for _, k := range Keys {
		if !Has(k) {
			out = append(out, k)
		}
	}
	return out
}

// english is what the right is called in what an agent reads.
func (k Key) english() string {
	if k == Screen {
		return "Screen Recording"
	}
	return "Accessibility"
}

// Error is the error of a Computer Use call that needs rights not given. Told: this computer's
// person was asked for them.
type Error struct {
	Rights []Key
	Told   bool
}

func (e *Error) Error() string {
	s := "macOS has not granted Iridium "
	for i, k := range e.Rights {
		if i > 0 {
			s += " and "
		}
		s += k.english()
	}
	s += " on this computer (System Settings > Privacy & Security)"
	if e.Told {
		s += "; its screen now asks for it"
	}
	return s
}
