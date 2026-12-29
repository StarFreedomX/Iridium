//go:build darwin

package icu

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ebitengine/purego/objc"
)

// says reads an attribute that is a text or a number, as text.
func (s *axSession) says(el uintptr, name string) string {
	v := s.attr(el, name)
	if v == 0 {
		return ""
	}
	is := func(class string) bool {
		return objc.Send[bool](objc.ID(v), objc.RegisterName("isKindOfClass:"), objc.ID(objc.GetClass(class)))
	}
	switch {
	case is("NSString"):
		return s.in.goStr(s.wapi, v)
	case is("NSNumber"):
		n, _ := s.in.cfInt64(s.wapi, v)
		return fmt.Sprint(n)
	}
	return ""
}

// chosen is what a dropdown shows.
func (s *axSession) chosen(el uintptr) string {
	if v := s.says(el, "AXValue"); v != "" {
		return v
	}
	return s.says(el, "AXTitle")
}

// up is el, or the nearest of the few above it, of a role that is asked for.
func (s *axSession) up(el uintptr, most int, ok func(role string) bool) (uintptr, string) {
	for range most {
		role := s.role(el)
		if el == 0 || ok(role) {
			return el, role
		}
		if axWholeRoles[role] {
			break
		}
		el = s.attr(el, "AXParent")
	}
	return 0, ""
}

// ReadControl reads the field in focus, or the control at pt.
func (b *darwinInput) ReadControl(pt *FloatPoint, focus bool) (Control, bool) {
	s := b.openAXSession()
	if s == nil {
		return Control{}, false
	}
	defer s.close()
	field := func(el uintptr) (Control, bool) {
		return Control{Kind: "field", Value: s.says(el, "AXValue"),
			Secret: s.role(el) == "AXSecureTextField" || s.subrole(el) == "AXSecureTextField"}, true
	}
	if pt == nil && b.gecko {
		return Control{}, false // see keysHeard
	}
	if focus {
		if el := s.focusedEditable(); el != 0 {
			c, ok := field(el)
			// A click may well open a field elsewhere; a field clicked that is still there and
			// has no focus is one the click missed.
			if at, size, has := s.bounds(el); pt != nil && has && (pt.X < at.X || pt.Y < at.Y || pt.X > at.X+size.W || pt.Y > at.Y+size.H) {
				there, _ := s.up(s.elementAt(*pt), 4, func(r string) bool { return axTextRoles[r] })
				c.Other = there != 0 && !s.focused(there)
			}
			return c, ok
		}
	}
	if pt == nil {
		return Control{}, false
	}
	el, role := s.up(s.elementAt(*pt), 4, func(r string) bool {
		return axTextRoles[r] || r == "AXCheckBox" || r == "AXRadioButton" || r == "AXPopUpButton"
	})
	switch {
	case el == 0:
		return Control{}, false
	case role == "AXPopUpButton":
		v := s.chosen(el)
		return Control{Kind: "choice", Value: v}, v != ""
	case role == "AXCheckBox", role == "AXRadioButton":
		v := map[string]string{"0": "off", "1": "on", "2": "mixed"}[s.says(el, "AXValue")]
		return Control{Kind: "check", Value: v}, v != ""
	}
	return field(el)
}

// Choose types the option's name at a dropdown, as a person would with it closed, and reads
// back which it went to. Its menu is not opened: a native one takes the person's front window
// away and their pointer with it.
func (b *darwinInput) Choose(ctx context.Context, pt FloatPoint, option string) (string, bool, error) {
	s := b.openAXSession()
	if s == nil {
		return "", false, nil
	}
	defer s.close()
	el, _ := s.up(s.elementAt(pt), 4, func(r string) bool { return r == "AXPopUpButton" })
	if el == 0 {
		return "", false, nil
	}
	option = strings.TrimSpace(option)
	fits := func(v string) bool {
		_, err := pickOption([]string{v}, option)
		return err == nil
	}
	was := s.chosen(el)
	if strings.EqualFold(was, option) {
		return "ax_value", true, nil
	}
	if err := b.checkKeyboard(); err != nil {
		return "", true, err
	}
	if !s.focused(el) && !s.setFocused(el) {
		return "", true, fmt.Errorf("the dropdown takes no focus in the background; click it and choose in the picture")
	}
	if err := sleepCtx(ctx, 60*time.Millisecond); err != nil {
		return "", true, err
	}
	if err := b.typeKeys(option); err != nil {
		return "", true, err
	}
	for range 15 {
		if err := sleepCtx(ctx, 40*time.Millisecond); err != nil {
			return "", true, err
		}
		if now := s.chosen(el); fits(now) {
			b.lastMethod = "cg_event"
			return "cg_event", true, nil
		}
	}
	return "", true, fmt.Errorf("the dropdown did not go to %q (it is at %q): the option may be named otherwise; click it and choose in the picture", option, s.chosen(el))
}

// FindText looks through the window's content for the element that says text and little else,
// the nearest to near, brings it into view and tells its middle on the screen.
func (b *darwinInput) FindText(text string, near FloatPoint) (FloatPoint, bool) {
	s := b.openAXSession()
	if s == nil || s.targetWin == 0 {
		return FloatPoint{}, false
	}
	defer s.close()
	s.elementAt(near) // a page builds its tree once looked at
	want := strings.ToLower(strings.TrimSpace(text))
	var best uintptr
	least := math.MaxFloat64
	deadline := time.Now().Add(4 * time.Second)
	queue := []uintptr{s.targetWin}
	for left := 8000; len(queue) > 0 && left > 0 && time.Now().Before(deadline); {
		el := queue[0]
		queue = queue[1:]
		kids := s.attr(el, "AXChildren")
		if kids == 0 {
			continue
		}
		for i := range s.wapi.cfArrayGetCount(kids) {
			k := s.wapi.cfArrayGetValueAtIndex(kids, i)
			left--
			queue = append(queue, k)
			for _, name := range []string{"AXValue", "AXTitle", "AXDescription"} {
				low := strings.ToLower(strings.TrimSpace(s.says(k, name)))
				if !strings.Contains(low, want) {
					continue
				}
				if at, size, ok := s.bounds(k); ok {
					d := float64(len(low)-len(want))*1000 + math.Abs(at.Y+size.H/2-near.Y) + math.Abs(at.X+size.W/2-near.X)
					if d < least {
						least, best = d, k
					}
				}
				break
			}
		}
	}
	if best == 0 {
		return FloatPoint{}, false
	}
	w := b.window
	in := func() (FloatPoint, bool) {
		at, size, ok := s.bounds(best)
		pt := FloatPoint{X: at.X + size.W/2, Y: at.Y + size.H/2}
		return pt, ok && pt.X > w.OriginX && pt.Y > w.OriginY && pt.X < w.OriginX+w.LogicalW && pt.Y < w.OriginY+w.LogicalH
	}
	// A text itself may take no such action; what holds it does.
	for el, up := best, 0; el != 0 && up < 4; el, up = s.attr(el, "AXParent"), up+1 {
		if s.can(el, "AXScrollToVisible") && s.perform(el, "AXScrollToVisible") {
			break
		}
	}
	time.Sleep(200 * time.Millisecond)
	return in()
}
