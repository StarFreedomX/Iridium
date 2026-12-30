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
	fresh     bool // the app was never asked before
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
		s.fresh = true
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
	if s.fresh {
		// A web page builds its tree once first looked at, after it has answered.
		s.fresh = false
		s.elementAt(pt)
		time.Sleep(300 * time.Millisecond)
	}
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

func (s *axSession) setFocused(el uintptr) bool {
	yes := objc.ID(objc.GetClass("NSNumber")).Send(objc.RegisterName("numberWithBool:"), true)
	return s.set(el, "AXFocused", uintptr(yes))
}

func (s *axSession) focused(el uintptr) bool {
	v := s.attr(el, "AXFocused")
	return v != 0 && objc.Send[bool](objc.ID(v), objc.RegisterName("boolValue"))
}

// focus puts the focus on el. One that has it is left alone: a page given it
// again drops its selection.
func (s *axSession) focus(el uintptr) bool {
	if el == 0 {
		return false
	}
	if s.focused(el) || s.setFocused(el) {
		return true
	}
	if s.can(el, "AXPress") && s.perform(el, "AXPress") {
		return true
	}
	return false
}

func (s *axSession) editableFrom(start uintptr, maxUp int) uintptr {
	// A group can be the inside of a field: WebKit focuses that of a text area, and
	// it reads as empty. So the field around it goes first.
	var group uintptr
	for cur, depth := start, 0; cur != 0 && depth < maxUp; cur, depth = s.attr(cur, "AXParent"), depth+1 {
		role := s.role(cur)
		if axTextRoles[role] {
			if !s.settable(cur, "AXValue") && !s.settable(cur, "AXSelectedText") {
				return group
			}
			return cur
		}
		if group == 0 && role == "AXGroup" && (s.settable(cur, "AXSelectedText") || s.settable(cur, "AXValue")) {
			group = cur
		}
		if axWholeRoles[role] {
			break
		}
	}
	return group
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

// webKit reports whether el is of a WebKit page, by an attribute only WebKit has.
// WebKit answers success to AXSelectedText and does nothing.
func (s *axSession) webKit(el uintptr) bool {
	return s.attr(el, "_AXPrimaryScreenHeight") != 0
}

// writeText types text into field and names how: "ax_value", "cg_event" (keys), or
// "ax_unverified" when the field took it but still reads as before.
// A WebKit page gets keys, covered or not: a list that searches as one types and
// a field that filters its input listen for those.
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
	webKit := s.webKit(field)

	if webKit && !all && typedAsKeys(text, whole) && s.in.checkKeyboard() == nil && s.focused(field) {
		if s.in.typeKeys(text) == nil {
			return "cg_event", true
		}
	}
	if webKit && !whole {
		return "ax_unverified", true // not left to keys: a line break there is Return
	}
	if !webKit && !all && (known || cur == "") && s.settable(field, "AXSelectedText") && s.set(field, "AXSelectedText", s.str(text)) {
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

// fieldUnder is the text field pt falls in though text drawn over it, such as a
// page's own placeholder, was hit. It is looked for beside that text and beside
// what holds it.
func (s *axSession) fieldUnder(text uintptr, pt FloatPoint) uintptr {
	left := 200
	var found uintptr
	best := math.MaxFloat64
	var walk func(el uintptr, depth int)
	walk = func(el uintptr, depth int) {
		kids := s.attr(el, "AXChildren")
		if kids == 0 {
			return
		}
		for i := range s.wapi.cfArrayGetCount(kids) {
			if left--; left < 0 {
				return
			}
			kid := s.wapi.cfArrayGetValueAtIndex(kids, i)
			at, size, ok := s.bounds(kid)
			if !ok || pt.X < at.X || pt.Y < at.Y || pt.X > at.X+size.W || pt.Y > at.Y+size.H {
				continue
			}
			if axTextRoles[s.role(kid)] {
				if size.W*size.H < best && s.settable(kid, "AXFocused") {
					found, best = kid, size.W*size.H
				}
			} else if depth < 3 {
				walk(kid, depth+1)
			}
		}
	}
	for cur, up := s.attr(text, "AXParent"), 0; cur != 0 && up < 3 && found == 0; cur, up = s.attr(cur, "AXParent"), up+1 {
		walk(cur, 0)
		if axWholeRoles[s.role(cur)] {
			break
		}
	}
	return found
}

// Press performs AXPress on the control under pt in the bound window.
func (b *darwinInput) Press(pt FloatPoint) (bool, error) {
	_, ok, err := b.PressNamed(pt)
	return ok, err
}

// PressNamed performs AXPress on the control under pt in the bound window: the
// nearest control there, else the nearest element that takes AXPress, none of
// them bigger than a quarter of the window. On background windows where
// synthetic CGEvent mouse clicks may be ignored by the toolkit, clicking an
// editable text control focuses it via AXFocused ("ax_focus").
// AXPress moves no focus, as a mouse press does: in a background window what is
// no control is focused before it is pressed.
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
	background := frontPID() != b.window.PID
	focused := false
	if background && !b.flutter && textEl == 0 && (idx < 0 || !axControlRoles[nodes[idx].Role]) {
		if nodes[0].Role == "AXStaticText" {
			textEl = s.fieldUnder(el, pt)
		}
		if textEl != 0 {
			focused = idx >= 0 && s.focus(textEl)
		} else {
			for i := range pressReach(nodes, pt, limit) {
				if s.settable(elems[i], "AXFocused") {
					focused = s.focused(elems[i]) || s.setFocused(elems[i])
					break
				}
			}
		}
	}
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
			// The page may have put something else there as it was focused.
			if focused {
				return "ax_focus", true, nil
			}
			return "", false, nil
		}
		b.Point(pt, true)
		b.Point(pt, false)
		return "ax_press", true, nil
	}

	// Gecko takes the click itself (openGecko), and a page may listen for it: a date field opens
	// its calendar.
	if b.gecko && textEl != 0 {
		if err := b.MouseButton(pt, ButtonLeft, true, 1); err != nil {
			return "", false, err
		}
		time.Sleep(30 * time.Millisecond)
		return "cg_focus", true, b.MouseButton(pt, ButtonLeft, false, 1)
	}
	if textEl != 0 && background {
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
func (b *darwinInput) TypeAt(pt FloatPoint, text string, paste bool) (string, bool, error) {
	if text == "" || b.flutter || !paste && b.keysHeard(text) || (frontPID() == b.window.PID && b.checkKeyboard() == nil) {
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

// keysHeard reports whether text goes to a Gecko window as keys. It hears them in the
// background, where through accessibility it tells no caret or selection, and names a field as
// focused that Tab has left (Zen 1.28b, 2026-12-29).
func (b *darwinInput) keysHeard(text string) bool {
	return b.gecko && !b.allSelected && typedAsKeys(text, true) && b.checkKeyboard() == nil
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

// axKeyboardWindows reports the app's focused window ID (if known) and the set of standard
// or dialog windows in AXWindows that can actually receive keyboard events, distinguishing
// real popups/dialogs from non-key floating toast/notification overlays.
func (b *darwinInput) axKeyboardWindows() (focusedID uint32, standard map[uint32]bool) {
	s := b.openAXSession()
	if s == nil {
		return 0, nil
	}
	defer s.close()
	standard = map[uint32]bool{}
	if w := s.attr(s.app, "AXFocusedWindow"); w != 0 {
		var id uint32
		if s.vapi.axGetWindow(w, &id) == 0 && id != 0 {
			focusedID = id
			standard[id] = true
		}
	}
	if w := s.attr(s.app, "AXMainWindow"); w != 0 {
		var id uint32
		if s.vapi.axGetWindow(w, &id) == 0 && id != 0 {
			standard[id] = true
		}
	}
	if wins := s.attr(s.app, "AXWindows"); wins != 0 {
		for i := range s.wapi.cfArrayGetCount(wins) {
			w := s.wapi.cfArrayGetValueAtIndex(wins, i)
			var id uint32
			if w == 0 || s.vapi.axGetWindow(w, &id) != 0 || id == 0 {
				continue
			}
			switch s.subrole(w) {
			case "", "AXStandardWindow", "AXDialog", "AXSystemDialog":
				standard[id] = true
			}
		}
	}
	return focusedID, standard
}
