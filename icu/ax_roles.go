package icu

import (
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const axMaxAscentDepth = 12

// A click on a point never means pressing the page, container, or window around it.
var axWholeRoles = map[string]bool{
	"AXApplication": true, "AXWindow": true, "AXSheet": true, "AXDrawer": true,
	"AXWebArea": true, "AXScrollArea": true, "AXSplitGroup": true, "AXBrowser": true,
	"AXLayoutArea": true, "AXTable": true, "AXOutline": true, "AXList": true,
	"AXToolbar": true, "AXTabGroup": true,
}

// A click in a foreground text field puts the caret where it lands via a real
// mouse event; in a background window where synthetic clicks are dropped (e.g.
// Gecko/Zen), PressNamed focuses the field via AXFocused instead.
var axTextRoles = map[string]bool{
	"AXTextField": true, "AXTextArea": true, "AXComboBox": true,
	"AXSearchField": true, "AXSecureTextField": true,
}

// Controls a click means. Text inside one, or an image, says AXPress too,
// but the control is what the page listens on.
var axControlRoles = map[string]bool{
	"AXLink": true, "AXButton": true, "AXMenuItem": true, "AXMenuBarItem": true, "AXMenuButton": true,
	"AXCheckBox": true, "AXRadioButton": true, "AXPopUpButton": true, "AXDisclosureTriangle": true,
	"AXTab": true, "AXCell": true, "AXRow": true,
}

// A cell or row is pressed only when nothing in it at the point can be: a page
// hears a press of what is in it as the cell's too, not the other way round.
var axCellRoles = map[string]bool{"AXCell": true, "AXRow": true}

type axAncestorNode struct {
	Role      string
	HasBounds bool
	X, Y      float64
	W, H      float64
	CanPress  bool
	Nameless  bool // a Flutter control with no title or description
}

func (n axAncestorNode) sameBounds(o axAncestorNode) bool {
	return n.X == o.X && n.Y == o.Y && n.W == o.W && n.H == o.H
}

// pressReach is how many elements of chain, from the leaf up, a press at pt can
// mean: up to the first whole or text role, or one too big or beside pt.
func pressReach(chain []axAncestorNode, pt FloatPoint, areaLimit float64) int {
	for i, n := range chain {
		if i >= axMaxAscentDepth || axWholeRoles[n.Role] || axTextRoles[n.Role] {
			return i
		}
		if n.HasBounds && (n.W*n.H > areaLimit || pt.X < n.X-1 || pt.Y < n.Y-1 || pt.X > n.X+n.W+1 || pt.Y > n.Y+n.H+1) {
			return i
		}
	}
	return len(chain)
}

// typedAsKeys reports whether text can go in as keys: a line break would send a
// message or a form, a tab leave the field. A long text takes too long that way,
// where it can be written whole.
func typedAsKeys(text string, whole bool) bool {
	return text != "" && (!whole || utf8.RuneCountInString(text) <= 200) && !strings.ContainsFunc(text, unicode.IsControl)
}

// pickAXPressIndex chooses which ancestor in an AXParent chain (starting at the
// hit-tested leaf at index 0) should receive AXPress for a click at pt.
// Returns -1 when no suitable bounded control or pressable leaf exists.
func pickAXPressIndex(chain []axAncestorNode, pt FloatPoint, areaLimit float64) int {
	first := -1
	for i, n := range chain[:pressReach(chain, pt, areaLimit)] {
		if !n.CanPress || !n.HasBounds {
			continue
		}
		if axCellRoles[n.Role] && first >= 0 {
			return first
		}
		if axControlRoles[n.Role] {
			// A Flutter button around a list tile is two elements in the same place. The outer one
			// is the button: it has no name, takes AXPress as every button does and ignores it. The
			// tap is with the inner one.
			if first >= 0 && n.Nameless && chain[first].sameBounds(n) {
				return first
			}
			return i
		}
		if first < 0 {
			first = i
		}
	}
	return first
}

// spliceUTF16Range replaces the UTF-16 [loc, loc+length) subrange of cur (matching
// macOS CFRange units in AXSelectedTextRange) with insert, returning the updated
// string and the post-insertion UTF-16 caret offset.
func spliceUTF16Range(cur string, loc, length int64, insert string) (next string, newCaret int64, ok bool) {
	if loc < 0 || length < 0 {
		return "", 0, false
	}
	curUnits := utf16.Encode([]rune(cur))
	end := loc + length
	if end < loc || end > int64(len(curUnits)) {
		return "", 0, false
	}
	insUnits := utf16.Encode([]rune(insert))
	out := make([]uint16, 0, len(curUnits)-int(length)+len(insUnits))
	out = append(out, curUnits[:loc]...)
	out = append(out, insUnits...)
	out = append(out, curUnits[end:]...)
	return string(utf16.Decode(out)), loc + int64(len(insUnits)), true
}

// nextFieldText is the whole text of a field once insert is typed into it, and
// where the caret goes (-1 when left to the app). known says the selection
// [loc, loc+length) was read from the field; without it the text goes at the
// end, or replaces everything after a select-all.
func nextFieldText(cur string, loc, length int64, known, all bool, insert string) (next string, caret int64) {
	if all {
		return insert, -1
	}
	if known {
		if next, caret, ok := spliceUTF16Range(cur, loc, length, insert); ok {
			return next, caret
		}
	}
	return cur + insert, -1
}

type darwinANSIKey struct {
	vk    uint16
	shift bool
}

var darwinANSIRunes = map[rune]darwinANSIKey{
	'a': {0x00, false}, 'A': {0x00, true},
	's': {0x01, false}, 'S': {0x01, true},
	'd': {0x02, false}, 'D': {0x02, true},
	'f': {0x03, false}, 'F': {0x03, true},
	'h': {0x04, false}, 'H': {0x04, true},
	'g': {0x05, false}, 'G': {0x05, true},
	'z': {0x06, false}, 'Z': {0x06, true},
	'x': {0x07, false}, 'X': {0x07, true},
	'c': {0x08, false}, 'C': {0x08, true},
	'v': {0x09, false}, 'V': {0x09, true},
	'b': {0x0B, false}, 'B': {0x0B, true},
	'q': {0x0C, false}, 'Q': {0x0C, true},
	'w': {0x0D, false}, 'W': {0x0D, true},
	'e': {0x0E, false}, 'E': {0x0E, true},
	'r': {0x0F, false}, 'R': {0x0F, true},
	'y': {0x10, false}, 'Y': {0x10, true},
	't': {0x11, false}, 'T': {0x11, true},
	'1': {0x12, false}, '!': {0x12, true},
	'2': {0x13, false}, '@': {0x13, true},
	'3': {0x14, false}, '#': {0x14, true},
	'4': {0x15, false}, '$': {0x15, true},
	'6': {0x16, false}, '^': {0x16, true},
	'5': {0x17, false}, '%': {0x17, true},
	'=': {0x18, false}, '+': {0x18, true},
	'9': {0x19, false}, '(': {0x19, true},
	'7': {0x1A, false}, '&': {0x1A, true},
	'-': {0x1B, false}, '_': {0x1B, true},
	'8': {0x1C, false}, '*': {0x1C, true},
	'0': {0x1D, false}, ')': {0x1D, true},
	']': {0x1E, false}, '}': {0x1E, true},
	'o': {0x1F, false}, 'O': {0x1F, true},
	'u': {0x20, false}, 'U': {0x20, true},
	'[': {0x21, false}, '{': {0x21, true},
	'i': {0x22, false}, 'I': {0x22, true},
	'p': {0x23, false}, 'P': {0x23, true},
	'l': {0x25, false}, 'L': {0x25, true},
	'j': {0x26, false}, 'J': {0x26, true},
	'\'': {0x27, false}, '"': {0x27, true},
	'k': {0x28, false}, 'K': {0x28, true},
	';': {0x29, false}, ':': {0x29, true},
	'\\': {0x2A, false}, '|': {0x2A, true},
	',': {0x2B, false}, '<': {0x2B, true},
	'/': {0x2C, false}, '?': {0x2C, true},
	'n': {0x2D, false}, 'N': {0x2D, true},
	'm': {0x2E, false}, 'M': {0x2E, true},
	'.': {0x2F, false}, '>': {0x2F, true},
	' ': {0x31, false},
	'`': {0x32, false}, '~': {0x32, true},
	'\n': {0x24, false},
	'\r': {0x24, false},
	'\t': {0x30, false},
	'\b': {0x33, false},
}

// darwinRuneKey returns the US ANSI macOS CGKeyCode and Shift state for r.
// Passing virtualKey 0 (kVK_ANSI_A) for arbitrary characters causes Gecko
// (Firefox/Zen) to ignore CGEventKeyboardSetUnicodeString on PID-posted events
// and emit 'a' for every character; non-ASCII Unicode uses unmapped keycode 0xFF.
func darwinRuneKey(r rune) (vk uint16, shift bool) {
	if k, ok := darwinANSIRunes[r]; ok {
		return k.vk, k.shift
	}
	return 0xFF, false
}
