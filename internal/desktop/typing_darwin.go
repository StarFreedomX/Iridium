package desktop

import "github.com/ebitengine/purego/objc"

// The windows' own UI (the rail) takes the keyboard at each press on it, and as a page that had it
// is hidden. AppKit then starts the input method for it, since a mygo surface is a text client,
// and waits for the input method to answer. One that had just been started for a page seen for the
// first time does not (豆包输入法, macOS 26 and 27): the main thread stood still for 3 s, the wait's
// limit, as each Iridium was first opened and left (kumo, 2026-12-23). The rail takes no text but
// while a name is given in it: no input method for it till then.

// typing: a field of the windows' own UI has the keyboard (main thread).
var typing bool

// quietInput has a surface with no field in it start no input method (main thread, before a window
// is made).
func quietInput() {
	objc.GetClass("MyGoSurfaceView").AddMethod(objc.RegisterName("inputContext"),
		objc.NewIMP(func(self objc.ID, cmd objc.SEL) objc.ID {
			if !typing {
				return 0
			}
			return self.SendSuper(cmd)
		}), "@@:")
}

// setTyping says whether a field of win's (an NSWindow) own UI has the keyboard. Its surface, having
// it already, is asked for its input method no more (AppKit asks as it is given the keyboard):
// started, or stopped, here.
func setTyping(win uintptr, on bool) {
	if typing == on {
		return
	}
	first := objc.ID(win).Send(objc.RegisterName("firstResponder"))
	has := first != 0 && objc.Send[bool](first, objc.RegisterName("isKindOfClass:"), objc.ID(objc.GetClass("MyGoSurfaceView")))
	input := objc.RegisterName("inputContext")
	if on {
		typing = true
		if has {
			first.Send(input).Send(objc.RegisterName("activate"))
		}
		return
	}
	if has {
		first.Send(input).Send(objc.RegisterName("deactivate"))
	}
	typing = false
}
