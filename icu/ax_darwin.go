//go:build darwin

package icu

import (
	"math"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type cfRange struct {
	Location int64
	Length   int64
}

type darwinAXAPI struct {
	elementAtPosition func(app uintptr, x, y float32, out *uintptr) int32
	actionNames       func(el uintptr, out *uintptr) int32
	performAction     func(el uintptr, action uintptr) int32
	setTimeout        func(el uintptr, seconds float32) int32
	valueGet          func(v uintptr, typ uint32, out unsafe.Pointer) bool
	isAttrSettable    func(el uintptr, attr uintptr, settable *bool) int32
}

var (
	axOnce sync.Once
	axAPI  *darwinAXAPI
	axErr  error
	// Apps already asked to build their accessibility tree.
	axAsked sync.Map
)

func loadAXAPI() (*darwinAXAPI, error) {
	axOnce.Do(func() {
		as, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err != nil {
			axErr = err
			return
		}
		api := &darwinAXAPI{}
		purego.RegisterLibFunc(&api.elementAtPosition, as, "AXUIElementCopyElementAtPosition")
		purego.RegisterLibFunc(&api.actionNames, as, "AXUIElementCopyActionNames")
		purego.RegisterLibFunc(&api.performAction, as, "AXUIElementPerformAction")
		purego.RegisterLibFunc(&api.setTimeout, as, "AXUIElementSetMessagingTimeout")
		purego.RegisterLibFunc(&api.valueGet, as, "AXValueGetValue")
		if sym, err := purego.Dlsym(as, "AXUIElementIsAttributeSettable"); err == nil {
			purego.RegisterFunc(&api.isAttrSettable, sym)
		}
		axAPI = api
	})
	return axAPI, axErr
}

type axSession struct {
	in        *darwinInput
	ax        *darwinAXAPI
	vapi      *darwinVDispAPI
	wapi      *darwinWinAPI
	app       uintptr
	targetWin uintptr
	held      []uintptr
}

func (b *darwinInput) openAXSession() *axSession {
	ax, err := loadAXAPI()
	if err != nil {
		return nil
	}
	vapi, err := loadVDispAPI()
	if err != nil || vapi.axGetWindow == nil {
		return nil
	}
	wapi, err := loadWinAPI()
	if err != nil {
		return nil
	}
	app := vapi.axCreateApplication(b.window.PID)
	if app == 0 {
		return nil
	}
	s := &axSession{
		in:   b,
		ax:   ax,
		vapi: vapi,
		wapi: wapi,
		app:  app,
		held: []uintptr{app},
	}
	ax.setTimeout(app, 1)
	if _, asked := axAsked.LoadOrStore(b.window.PID, true); !asked {
		// Chromium, Electron, and Gecko build their full tree only once an assistant asks.
		yes := objc.ID(objc.GetClass("NSNumber")).Send(objc.RegisterName("numberWithBool:"), true)
		for _, name := range []string{"AXManualAccessibility", "AXEnhancedUserInterface"} {
			s.vapi.axSetAttr(app, s.str(name), uintptr(yes))
		}
	}
	if wins := s.attr(app, "AXWindows"); wins != 0 {
		for i := range wapi.cfArrayGetCount(wins) {
			w := wapi.cfArrayGetValueAtIndex(wins, i)
			var id uint32
			if w != 0 && vapi.axGetWindow(w, &id) == 0 && id == b.window.ID {
				s.targetWin = w
				break
			}
		}
	}
	// AXWindows leaves out a window on another Space; the app still tells its main and focused ones.
	for _, name := range []string{"AXMainWindow", "AXFocusedWindow"} {
		if s.targetWin != 0 {
			break
		}
		var id uint32
		if w := s.attr(app, name); w != 0 && vapi.axGetWindow(w, &id) == 0 && id == b.window.ID {
			s.targetWin = w
		}
	}
	return s
}

func (s *axSession) close() {
	for _, r := range s.held {
		if r != 0 {
			s.in.cg.cfRelease(r)
		}
	}
	s.held = nil
}

func (s *axSession) hold(ref uintptr) uintptr {
	if ref != 0 {
		s.held = append(s.held, ref)
	}
	return ref
}

func (s *axSession) str(text string) uintptr {
	return s.hold(s.in.cfStr(s.wapi, text))
}

func (s *axSession) attr(target uintptr, name string) uintptr {
	if target == 0 {
		return 0
	}
	k := s.in.cfStr(s.wapi, name)
	defer s.in.cg.cfRelease(k)
	var v uintptr
	if s.vapi.axCopyAttr(target, k, &v) != 0 || v == 0 {
		return 0
	}
	return s.hold(v)
}

func (s *axSession) role(target uintptr) string {
	return s.in.goStr(s.wapi, s.attr(target, "AXRole"))
}

func (s *axSession) named(target uintptr) bool {
	return s.in.goStr(s.wapi, s.attr(target, "AXTitle")) != "" || s.in.goStr(s.wapi, s.attr(target, "AXDescription")) != ""
}

func (s *axSession) subrole(target uintptr) string {
	return s.in.goStr(s.wapi, s.attr(target, "AXSubrole"))
}

func (s *axSession) settable(target uintptr, name string) bool {
	if target == 0 {
		return false
	}
	if s.ax.isAttrSettable == nil {
		return true
	}
	k := s.in.cfStr(s.wapi, name)
	defer s.in.cg.cfRelease(k)
	var ok bool
	return s.ax.isAttrSettable(target, k, &ok) == 0 && ok
}

func (s *axSession) can(el uintptr, action string) bool {
	return s.in.axCan(s.ax, s.wapi, el, action)
}

func (s *axSession) perform(el uintptr, action string) bool {
	k := s.in.cfStr(s.wapi, action)
	defer s.in.cg.cfRelease(k)
	return s.ax.performAction(el, k) == 0
}

func (s *axSession) belongs(cand uintptr) bool {
	if cand == 0 {
		return false
	}
	var wid uint32
	if w := s.attr(cand, "AXWindow"); w != 0 && s.vapi.axGetWindow(w, &wid) == 0 && wid != 0 {
		if wid == s.in.window.ID {
			return true
		}
		if s.role(w) != "AXSheet" {
			return false
		}
	}
	for cur, depth := cand, 0; cur != 0 && depth < 32; cur, depth = s.attr(cur, "AXParent"), depth+1 {
		if s.vapi.axGetWindow(cur, &wid) == 0 && wid != 0 {
			if wid == s.in.window.ID {
				return true
			}
			if s.role(cur) == "AXWindow" {
				return false
			}
		}
		role := s.role(cur)
		if role == "AXApplication" || role == "" {
			break
		}
		if w := s.attr(cur, "AXWindow"); w != 0 && s.vapi.axGetWindow(w, &wid) == 0 && wid == s.in.window.ID {
			return true
		}
	}
	return false
}

// elementAt locates the accessibility element at pt inside the bound window.
//
// Some toolkits accept AXUIElementCopyElementAtPosition on a specific AXWindow,
// while Gecko (Firefox/Zen) rejects AXWindow roots with kAXErrorIllegalArgument
// (-25201) and only answers on the AXApplication element. Try the target AXWindow
// first, fall back to AXApplication, and finally fall back to a bounded geometry
// walk on the target AXWindow when another window covers pt.
func (s *axSession) elementAt(pt FloatPoint) uintptr {
	if s.targetWin != 0 {
		var cand uintptr
		if s.ax.elementAtPosition(s.targetWin, float32(pt.X), float32(pt.Y), &cand) == 0 && cand != 0 {
			s.hold(cand)
			if s.belongs(cand) {
				return cand
			}
		}
	}
	var cand uintptr
	if s.ax.elementAtPosition(s.app, float32(pt.X), float32(pt.Y), &cand) == 0 && cand != 0 {
		s.hold(cand)
		if s.belongs(cand) {
			return cand
		}
	}
	if s.targetWin != 0 {
		s.ax.setTimeout(s.app, 0.25)
		el := s.in.axHitTestSubtree(s.ax, s.wapi, s.attr, s.targetWin, pt)
		s.ax.setTimeout(s.app, 1)
		return el
	}
	return 0
}

func (s *axSession) bounds(el uintptr) (at cgPoint, size cgSize, ok bool) {
	pos, sz := s.attr(el, "AXPosition"), s.attr(el, "AXSize")
	if pos != 0 && sz != 0 &&
		s.ax.valueGet(pos, axValueCGPointType, unsafe.Pointer(&at)) &&
		s.ax.valueGet(sz, axValueCGSizeType, unsafe.Pointer(&size)) &&
		size.W > 0 && size.H > 0 {
		return at, size, true
	}
	return cgPoint{}, cgSize{}, false
}

func (s *axSession) focus(el uintptr) bool {
	if el == 0 {
		return false
	}
	yes := objc.ID(objc.GetClass("NSNumber")).Send(objc.RegisterName("numberWithBool:"), true)
	k := s.in.cfStr(s.wapi, "AXFocused")
	rc := s.vapi.axSetAttr(el, k, uintptr(yes))
	s.in.cg.cfRelease(k)
	if rc == 0 {
		return true
	}
	if s.can(el, "AXPress") && s.perform(el, "AXPress") {
		return true
	}
	return false
}

func (s *axSession) editableFrom(start uintptr, maxUp int) uintptr {
	for cur, depth := start, 0; cur != 0 && depth < maxUp; cur, depth = s.attr(cur, "AXParent"), depth+1 {
		role := s.role(cur)
		if axTextRoles[role] {
			if !s.settable(cur, "AXValue") && !s.settable(cur, "AXSelectedText") {
				return 0
			}
			return cur
		}
		if role == "AXGroup" && (s.settable(cur, "AXSelectedText") || s.settable(cur, "AXValue")) {
			return cur
		}
		if axWholeRoles[role] {
			break
		}
	}
	return 0
}

func (s *axSession) focusedEditable() uintptr {
	for _, root := range []uintptr{s.targetWin, s.app} {
		if root == 0 {
			continue
		}
		focus := s.attr(root, "AXFocusedUIElement")
		if focus == 0 || !s.belongs(focus) {
			continue
		}
		if ed := s.editableFrom(focus, 4); ed != 0 {
			return ed
		}
	}
	return 0
}

func (s *axSession) targetEditable(pt *FloatPoint) uintptr {
	if ed := s.focusedEditable(); ed != 0 {
		return ed
	}
	if pt != nil && !math.IsNaN(pt.X) && !math.IsNaN(pt.Y) {
		if el := s.elementAt(*pt); el != 0 {
			return s.editableFrom(el, axMaxAscentDepth)
		}
	}
	return 0
}

func (s *axSession) text(field uintptr) string {
	return s.in.goStr(s.wapi, s.attr(field, "AXValue"))
}

// selection reads the field's selected range, in UTF-16 units. Gecko tells none
// while its window is in the background.
func (s *axSession) selection(field uintptr) (rng cfRange, ok bool) {
	rv := s.attr(field, "AXSelectedTextRange")
	return rng, rv != 0 && s.ax.valueGet(rv, axValueCFRangeType, unsafe.Pointer(&rng))
}

func (s *axSession) set(el uintptr, name string, value uintptr) bool {
	k := s.in.cfStr(s.wapi, name)
	defer s.in.cg.cfRelease(k)
	return s.vapi.axSetAttr(el, k, value) == 0
}

func (s *axSession) setRange(field uintptr, rng cfRange) bool {
	if s.vapi.axValueCreate == nil || !s.settable(field, "AXSelectedTextRange") {
		return false
	}
	rv := s.hold(s.vapi.axValueCreate(axValueCFRangeType, unsafe.Pointer(&rng)))
	return rv != 0 && s.set(field, "AXSelectedTextRange", rv)
}

// took waits for the field to hold something other than before: setting an
// attribute answers success also when the app dropped it (a read-only field),
// and Gecko applies it in another process a moment later.
func (s *axSession) took(field uintptr, before, want string) bool {
	if want == before {
		return true
	}
	for deadline := time.Now().Add(400 * time.Millisecond); ; time.Sleep(20 * time.Millisecond) {
		if s.text(field) != before {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
	}
}

// writeText types text into field and names how: "ax_value", or
// "ax_unverified" when the field took it but still reads as before.
// AXSelectedText inserts at the selection; where the app does not tell one it
// inserts at the very front, so there the whole text is written instead.
func (s *axSession) writeText(field uintptr, text string) (string, bool) {
	if field == 0 {
		return "", false
	}
	_ = s.focus(field)
	secure := s.role(field) == "AXSecureTextField" || s.subrole(field) == "AXSecureTextField"
	all := s.in.allSelected
	cur := s.text(field)
	rng, known := s.selection(field)
	next, caret := nextFieldText(cur, rng.Location, rng.Length, known, all, text)
	whole := s.settable(field, "AXValue")

	if !all && (known || cur == "") && s.settable(field, "AXSelectedText") && s.set(field, "AXSelectedText", s.str(text)) {
		if s.took(field, cur, next) {
			return "ax_value", true
		}
		if whole {
			return "ax_unverified", true
		}
		return "", false
	}
	// A secure field reads back as bullets, which must not be written into it.
	if !whole || secure && cur != "" && !all {
		return "", false
	}
	if !s.set(field, "AXValue", s.str(next)) {
		return "", false
	}
	if known && caret >= 0 {
		s.setRange(field, cfRange{Location: caret})
	}
	if !s.took(field, cur, next) {
		return "ax_unverified", true
	}
	return "ax_value", true
}

// selectAll selects the field's whole text. unread says the app took it but
// tells no selection back.
func (s *axSession) selectAll(field uintptr) (ok, unread bool) {
	if field == 0 {
		return false, false
	}
	_ = s.focus(field)
	n := int64(len(utf16.Encode([]rune(s.text(field)))))
	if !s.setRange(field, cfRange{Length: n}) {
		return false, false
	}
	for deadline := time.Now().Add(150 * time.Millisecond); ; time.Sleep(20 * time.Millisecond) {
		if rng, known := s.selection(field); known && rng.Location == 0 && rng.Length == n {
			return true, false
		}
		if time.Now().After(deadline) {
			return true, true
		}
	}
}

// axHitTestSubtree performs a bounded geometry walk inside root when system hit-testing
// cannot target an occluded same-process window directly.
func (b *darwinInput) axHitTestSubtree(ax *darwinAXAPI, wapi *darwinWinAPI, attr func(uintptr, string) uintptr, root uintptr, pt FloatPoint) uintptr {
	const (
		// A web page's controls lie 20 and more levels down; what does not hold pt is left out.
		maxVisited = 3000
		maxDepth   = 60
	)
	visited := 0
	var (
		best      uintptr
		bestArea  = math.MaxFloat64
		bestDepth = -1
	)
	var walk func(node uintptr, depth int)
	walk = func(node uintptr, depth int) {
		if node == 0 || depth > maxDepth || visited >= maxVisited {
			return
		}
		visited++
		var at cgPoint
		var size cgSize
		hasBounds := false
		if pos, sz := attr(node, "AXPosition"), attr(node, "AXSize"); pos != 0 && sz != 0 &&
			ax.valueGet(pos, axValueCGPointType, unsafe.Pointer(&at)) &&
			ax.valueGet(sz, axValueCGSizeType, unsafe.Pointer(&size)) &&
			size.W > 0 && size.H > 0 {
			hasBounds = true
		}
		contains := hasBounds && pt.X >= at.X-1 && pt.Y >= at.Y-1 && pt.X <= at.X+size.W+1 && pt.Y <= at.Y+size.H+1
		if hasBounds && !contains {
			role := b.goStr(wapi, attr(node, "AXRole"))
			// Scrollable web containers can wrap off-origin children; prune unrelated branches.
			if role != "AXWebArea" && role != "AXScrollArea" && role != "AXGroup" && role != "AXWindow" {
				return
			}
			if pt.X < at.X-4 || pt.Y < at.Y-4 || pt.X > at.X+size.W+4 || pt.Y > at.Y+size.H+4 {
				return
			}
		}
		if contains && node != root {
			area := size.W * size.H
			if area < bestArea || (area == bestArea && depth >= bestDepth) {
				best = node
				bestArea = area
				bestDepth = depth
			}
		}
		children := attr(node, "AXChildren")
		if children == 0 {
			return
		}
		n := wapi.cfArrayGetCount(children)
		for i := range n {
			if visited >= maxVisited {
				return
			}
			walk(wapi.cfArrayGetValueAtIndex(children, i), depth+1)
		}
	}
	walk(root, 0)
	return best
}

// toggleAt is the checkbox or radio button drawn at pt by one of chain, the
// elements from the one under pt up. A page often hides the control itself, of
// no size or beside its picture, so that the point falls on the picture.
func (s *axSession) toggleAt(chain []uintptr, pt FloatPoint) uintptr {
	const side = 48
	for i, el := range chain {
		_, size, ok := s.bounds(el)
		if i > 3 || !ok || size.W > side || size.H > side {
			return 0
		}
		var found uintptr
		var walk func(el uintptr, depth int)
		walk = func(el uintptr, depth int) {
			if found != 0 || depth > 3 {
				return
			}
			if role := s.role(el); (role == "AXCheckBox" || role == "AXRadioButton") && s.can(el, "AXPress") {
				found = el
				return
			}
			kids := s.attr(el, "AXChildren")
			if kids == 0 {
				return
			}
			for i := range min(s.wapi.cfArrayGetCount(kids), 8) {
				walk(s.wapi.cfArrayGetValueAtIndex(kids, i), depth+1)
			}
		}
		if walk(el, 0); found != 0 {
			return found
		}
	}
	return 0
}

// Press performs AXPress on the control under pt in the bound window.
func (b *darwinInput) Press(pt FloatPoint) (bool, error) {
	_, ok, err := b.PressNamed(pt)
	return ok, err
}

// PressNamed performs AXPress on the control under pt in the bound window: the
// nearest control there, else the nearest element that takes AXPress, none of
// them bigger than a quarter of the window. On background windows where
// synthetic CGEvent mouse clicks are ignored by toolkits such as Gecko (Zen),
// clicking an editable text control focuses it via AXFocused ("ax_focus").
func (b *darwinInput) PressNamed(pt FloatPoint) (string, bool, error) {
	s := b.openAXSession()
	if s == nil {
		return "", false, nil
	}
	defer s.close()

	el := s.elementAt(pt)
	if el == 0 {
		return "", false, nil
	}

	var elems []uintptr
	var nodes []axAncestorNode
	var textEl uintptr
	for cur, depth := el, 0; cur != 0 && depth < axMaxAscentDepth; cur, depth = s.attr(cur, "AXParent"), depth+1 {
		role := s.role(cur)
		node := axAncestorNode{Role: role}
		if axTextRoles[role] {
			textEl = cur
			elems = append(elems, cur)
			nodes = append(nodes, node)
			break
		}
		if axWholeRoles[role] {
			elems = append(elems, cur)
			nodes = append(nodes, node)
			break
		}
		if at, size, ok := s.bounds(cur); ok {
			node.HasBounds = true
			node.X, node.Y, node.W, node.H = at.X, at.Y, size.W, size.H
		}
		node.CanPress = s.can(cur, "AXPress")
		node.Nameless = b.flutter && axControlRoles[role] && !s.named(cur)
		elems = append(elems, cur)
		nodes = append(nodes, node)
		if node.HasBounds && node.CanPress && axControlRoles[role] {
			break
		}
	}

	limit := b.window.LogicalW * b.window.LogicalH / 4
	idx := pickAXPressIndex(nodes, pt, limit)
	if idx >= 0 && idx < len(elems) {
		first := elems[idx]
		if !axControlRoles[nodes[idx].Role] || axCellRoles[nodes[idx].Role] {
			if el := s.toggleAt(elems, pt); el != 0 {
				first = el
			}
		}
		if s.can(first, "AXScrollToVisible") {
			s.perform(first, "AXScrollToVisible")
		}
		if !s.perform(first, "AXPress") {
			return "", false, nil
		}
		b.Point(pt, true)
		b.Point(pt, false)
		return "ax_press", true, nil
	}

	if textEl != 0 && frontPID() != b.window.PID {
		if at, size, ok := s.bounds(textEl); ok {
			if pt.X < at.X-2 || pt.Y < at.Y-2 || pt.X > at.X+size.W+2 || pt.Y > at.Y+size.H+2 {
				return "", false, nil
			}
		}
		if s.can(textEl, "AXScrollToVisible") {
			s.perform(textEl, "AXScrollToVisible")
		}
		if s.focus(textEl) {
			b.Point(pt, true)
			b.Point(pt, false)
			return "ax_focus", true, nil
		}
	}
	return "", false, nil
}

// ContextMenu performs AXShowMenu on the control under pt only when the target
// application is already frontmost. On background windows (such as Gecko/Zen),
// AXShowMenu opens a native modal NSMenu tracking loop that grabs keyThief
// focus and triggers WindowServer DoDeferredOrdering (SETFRONT), pulling the
// background window in front of the person's active app.
func (b *darwinInput) ContextMenu(pt FloatPoint) (string, bool, error) {
	if frontPID() != b.window.PID {
		return "", false, nil
	}
	s := b.openAXSession()
	if s == nil {
		return "", false, nil
	}
	defer s.close()

	el := s.elementAt(pt)
	if el == 0 {
		return "", false, nil
	}
	for cur, depth := el, 0; cur != 0 && depth < axMaxAscentDepth; cur, depth = s.attr(cur, "AXParent"), depth+1 {
		role := s.role(cur)
		if axWholeRoles[role] {
			break
		}
		if s.can(cur, "AXShowMenu") {
			if s.perform(cur, "AXShowMenu") {
				b.Point(pt, true)
				b.Point(pt, false)
				return "ax_menu", true, nil
			}
			break
		}
	}
	return "", false, nil
}

// TypeAt writes text directly into the focused or pointed-at editable AX
// control whenever the bound window is in the background or is a non-primary
// window of a multi-window process. Prefers AXSelectedText to replace the
// current selection / insert at the caret, falling back to AXValue with
// AXSelectedTextRange splicing.
func (b *darwinInput) TypeAt(pt FloatPoint, text string, _ bool) (string, bool, error) {
	if text == "" || b.flutter || (frontPID() == b.window.PID && b.checkKeyboard() == nil) {
		return "", false, nil
	}
	s := b.openAXSession()
	if s == nil {
		return "", false, nil
	}
	defer s.close()

	method, ok := s.writeText(s.targetEditable(&pt), text)
	return method, ok, nil
}

// axWriteFocused writes text into an already-focused editable AX element inside
// the bound background window when no pointer location is available.
func (b *darwinInput) axWriteFocused(text string) (string, bool) {
	if text == "" || b.flutter || (frontPID() == b.window.PID && b.checkKeyboard() == nil) {
		return "", false
	}
	s := b.openAXSession()
	if s == nil {
		return "", false
	}
	defer s.close()
	return s.writeText(s.focusedEditable(), text)
}

func (b *darwinInput) SetAllSelected(all bool) { b.allSelected = all }
func (b *darwinInput) AllSelected() bool       { return b.leftSelected }

// KeyAt executes Cmd+V and Cmd+A directly through Accessibility on background
// or non-primary windows, where inactive AppKit/Gecko menu bars ignore
// CGEventPostToPid key equivalents, and deletes what a select-all left selected
// without the app telling so.
func (b *darwinInput) KeyAt(pt *FloatPoint, mods []Modifier, key KeyCode) (string, bool, error) {
	cmd := len(mods) == 1 && mods[0] == ModMeta
	erase := len(mods) == 0 && b.allSelected && (key == "backspace" || key == "delete")
	if b.flutter || !erase && !(cmd && (key == "v" || key == "a")) {
		return "", false, nil
	}
	if frontPID() == b.window.PID && b.checkKeyboard() == nil {
		return "", false, nil
	}
	text := ""
	if key == "v" {
		clip, err := ReadClipboard()
		if err != nil || clip == "" {
			return "", false, nil
		}
		text = clip
	}
	s := b.openAXSession()
	if s == nil {
		return "", false, nil
	}
	defer s.close()
	field := s.targetEditable(pt)
	if key == "a" {
		ok, unread := s.selectAll(field)
		if !ok {
			return "", false, nil
		}
		b.leftSelected = unread
		return "ax_value", true, nil
	}
	method, ok := s.writeText(field, text)
	return method, ok, nil
}

func (b *darwinInput) axCan(ax *darwinAXAPI, wapi *darwinWinAPI, el uintptr, action string) bool {
	var names uintptr
	if ax.actionNames(el, &names) != 0 || names == 0 {
		return false
	}
	defer b.cg.cfRelease(names)
	for i := range wapi.cfArrayGetCount(names) {
		if b.goStr(wapi, wapi.cfArrayGetValueAtIndex(names, i)) == action {
			return true
		}
	}
	return false
}
