package icu

import "time"

// Pressing and holding the virtual pointer shows the window it works in, over
// the whole screen, as if every window in front of it were gone; letting go
// goes back at once. What is shown is a live picture: no window is raised, no
// focus moves, and nothing in it takes input. The pointer takes the mouse only
// where the person points right at it, only while its window is covered (else
// there is nothing to show), and, where the backend's own input is hit-tested
// on screen, never while an action is under way.
const (
	peekRefresh = 25 * time.Millisecond
	peekRecheck = 150 * time.Millisecond // how often a pointed-at pointer looks again whether its window is covered
)

// onPointer reports whether the mouse at (dx, dy) from the pointer's tip, in
// points, is on the pointer.
func onPointer(dx, dy float64) bool {
	return dx >= -pointerHotX && dy >= -pointerHotY && dx < pointerSizePt-pointerHotX && dy < pointerSizePt-pointerHotY
}
