package icu

import (
	"context"
	"fmt"
	"image"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// What an action did is told, where accessibility can, by the control itself and not only by
// the picture: the clock beside a field changes the picture just as well.

const maxStateText = 80

func (c Control) String() string {
	v := strings.Join(strings.Fields(c.Value), " ")
	if utf8.RuneCountInString(v) > maxStateText {
		r := []rune(v)
		v = string(r[:maxStateText/2]) + " … " + string(r[len(r)-maxStateText/2:])
	}
	switch {
	case c.Secret && c.Value != "":
		return "field=(hidden)"
	case c.Kind == "check":
		return "check=" + c.Value
	default:
		return fmt.Sprintf("%s=%q", c.Kind, v)
	}
}

// readState puts into res what the control at pt, or the one in focus, says it is now. typed is
// the text it should hold.
func readState(in Input, res *StepResult, pt *FloatPoint, typed string) {
	rd, ok := in.(StateReader)
	if !ok || res.Interrupted {
		return
	}
	// A page takes a text over in another process, a moment later.
	var c Control
	for deadline := time.Now().Add(300 * time.Millisecond); ; time.Sleep(50 * time.Millisecond) {
		if c, ok = rd.ReadControl(pt, typed != ""); !ok {
			return
		}
		if typed == "" || c.Secret || holds(c.Value, typed) || time.Now().After(deadline) {
			break
		}
	}
	res.State = c.String()
	if typed != "" && c.Kind == "field" && !c.Secret && !holds(c.Value, typed) {
		res.Note = "the field does not hold the text typed: it may format or refuse it, or have lost the focus"
	} else if c.Other {
		res.Note = "the text went into another field than the one clicked: that one did not take the focus"
	}
}

// holds compares by what is written, not by how it is spaced: fields trim and wrap.
func holds(value, typed string) bool {
	flat := func(s string) string { return strings.Join(strings.Fields(s), "") }
	return strings.Contains(flat(value), flat(typed))
}

// Select picks an option of the dropdown at target by its name: a native one through
// accessibility, one a page has made by opening it and pressing the text.
func (e *Engine) Select(ctx context.Context, target, option string) (StepResult, error) {
	if strings.TrimSpace(option) == "" {
		return StepResult{}, fmt.Errorf("select needs the option's text, e.g. select E3 \"Deny\"")
	}
	st, res, disp, win, in, baseThumb, roi, track, intercepted, err := e.approach(ctx, target, true, true)
	if err != nil {
		return StepResult{}, err
	}
	if intercepted != nil {
		return *intercepted, nil
	}
	defer func() { in.Done() }()
	was := e.lastFullImg // before anything is pressed
	act := buildTargetAction("select", target, res, track)
	b := before{thumb: baseThumb, roi: roi, at: &res.PixelPt}
	if ch, ok := in.(Chooser); ok {
		method, handled, err := ch.Choose(ctx, res.Screen, option)
		if err != nil {
			return StepResult{}, err
		}
		if handled {
			in.Done()
			out, err := e.waitAndCommit(ctx, disp, win, win != nil, st, b, act, method)
			if err == nil {
				readState(in, &out, &res.Screen, "")
			}
			return out, err
		}
	}
	finder, ok := in.(TextFinder)
	if !ok {
		return StepResult{}, fmt.Errorf("options cannot be picked by name in this app; click %s and choose in the picture", target)
	}
	in.Done()
	open, err := e.Click(ctx, target, Press{})
	if err != nil || open.Interrupted {
		return open, err
	}
	// Only what the click brought up is the list: the same word elsewhere in the page is
	// another thing altogether, a button maybe.
	var list []image.Rectangle
	if was != nil && e.lastFullImg != nil {
		list = changedAreas(ResizeMaxWidth(was, e.opts.MaxWidth), ResizeMaxWidth(e.lastFullImg, e.opts.MaxWidth), restlessOut(e.lastState, min(e.lastFullImg.Bounds().Dx(), e.opts.MaxWidth)))
	}
	if len(list) == 0 {
		open.Note = fmt.Sprintf("nothing opened at %s: is it a dropdown?", target)
		return open, nil
	}
	at, found := finder.FindText(option, res.Screen)
	if found {
		o, _ := screenToPoints(e.lastState, at)
		found = slices.ContainsFunc(list, func(r image.Rectangle) bool { return image.Pt(o.X, o.Y).In(r.Inset(-4)) })
	}
	if !found {
		open.Note = fmt.Sprintf("it is open; %q cannot be found by name in it, choose it in the picture", option)
		return open, nil
	}
	now, err := e.loadState()
	if err != nil {
		return StepResult{}, err
	}
	_, px := screenToPoints(now, at)
	out := fromPixelPoint(now, px).OutPt
	done, err := e.Click(ctx, fmt.Sprintf("@%d,%d", out.X, out.Y), Press{})
	if err == nil {
		done.State = ""
		readState(in, &done, &res.Screen, "")
	}
	return done, err
}

// ScrollTo brings a text into view that may be far down the page.
func (e *Engine) ScrollTo(ctx context.Context, target, text string) (StepResult, error) {
	st, res, disp, win, in, baseThumb, _, _, intercepted, err := e.approach(ctx, target, false, false)
	if err != nil {
		return StepResult{}, err
	}
	if intercepted != nil {
		return *intercepted, nil
	}
	defer in.Done()
	act := buildTargetAction("scroll", target, res, nil)
	if f, ok := in.(TextFinder); ok {
		if at, found := f.FindText(text, res.Screen); found {
			in.Done()
			out, err := e.waitAndCommit(ctx, disp, win, win != nil, st, before{thumb: baseThumb}, act, "accessibility")
			if err == nil {
				o, _ := screenToPoints(e.lastState, at)
				out.Note = fmt.Sprintf("%q is at %d,%d", text, o.X, o.Y)
			}
			return out, err
		}
	}
	in.Done()
	// No accessibility there: the content is pictured whole, and the text read in it.
	out, err := e.ScrollPages(ctx, target, 0, true)
	if err == nil {
		out.Note = strings.TrimSpace(fmt.Sprintf("%q cannot be found by name here. %s", text, out.Note))
	}
	return out, err
}

// pickOption is the option meant by name: that very one, else the only one that begins with
// it, else the only one that has it.
func pickOption(names []string, name string) (int, error) {
	name = strings.TrimSpace(name)
	for _, like := range []func(string) bool{
		func(s string) bool { return s == name },
		func(s string) bool { return strings.EqualFold(s, name) },
		func(s string) bool { return strings.HasPrefix(strings.ToLower(s), strings.ToLower(name)) },
		func(s string) bool { return strings.Contains(strings.ToLower(s), strings.ToLower(name)) },
	} {
		at := -1
		for i, s := range names {
			if !like(s) {
				continue
			}
			if at >= 0 {
				return -1, fmt.Errorf("%q fits more than one option: %s", name, strings.Join(names, " | "))
			}
			at = i
		}
		if at >= 0 {
			return at, nil
		}
	}
	return -1, fmt.Errorf("no option %q; there are: %s", name, strings.Join(names, " | "))
}
