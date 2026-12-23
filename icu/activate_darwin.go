//go:build darwin

package icu

import (
	"runtime"
	"time"

	"github.com/ebitengine/purego/objc"
)

// AppKit's own application-activated (subtype 1) and -deactivated (2)
// event, posted to one window's process alone through public API, as
// Bridge's background computer use does (bridge.surf, EYHN/kwwk, MIT): the
// window becomes key inside its app without a raise, so it takes pointer
// events as a key window would, while the person's front app stays front.
//
// Made of CGEvent alone: NSEvent's CGEvent registers this process with
// LaunchServices as an instance of its app. Iridium.app's service, registered,
// had an icon in the Dock, and opening the app brought the service to the front
// ("not responding") in place of a window (kumo, 2026-12-22).
func (b *darwinInput) postActivation(active bool) bool {
	ev := b.cg.eventCreate(0)
	if ev == 0 {
		return false
	}
	defer b.cg.cfRelease(ev)
	subtype := int64(2)
	if active {
		subtype = 1
	}
	b.cg.eventSetType(ev, 13) // NSEventTypeAppKitDefined
	b.cg.eventSetLocation(ev, cgPoint{Y: b.cg.displayBounds(b.cg.mainDisplayID()).H})
	b.cg.eventSetIntField(ev, 83, subtype)
	b.cg.eventSetIntField(ev, 51, int64(b.window.ID))
	b.cg.eventSetIntField(ev, 58, b.group)
	b.post(ev)
	return true
}

// keyWithoutRaise readies a background window for a press. It reports
// whether it did; Done posts the deactivation once the gesture is over.
func (b *darwinInput) keyWithoutRaise() bool {
	if frontPID() == b.window.PID || !b.postActivation(true) {
		return false
	}
	// AppKit updates its key-window routing before the first event arrives.
	time.Sleep(50 * time.Millisecond)
	return true
}

// frontPID is the active application, read without activating anything.
func frontPID() int32 {
	if _, err := loadVDispAPI(); err != nil {
		return 0
	}
	ws := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
	app := ws.Send(objc.RegisterName("frontmostApplication"))
	return objc.Send[int32](app, objc.RegisterName("processIdentifier"))
}

// restoreFrontIfStolen returns foreground status to origFront when a background
// target process (targetPID != origFront) activated itself in response to a
// synthetic accessibility or window event. Never overrides a manual switch to
// any third application (cur != targetPID).
func restoreFrontIfStolen(origFront, targetPID int32) {
	if origFront <= 0 || targetPID <= 0 || origFront == targetPID {
		return
	}
	if frontPID() != targetPID {
		return
	}
	giveFront(origFront)
}

// giveFront makes pid the active application, by accessibility: NSRunningApplication's
// activateWithOptions: registers this process, as postActivation says.
func giveFront(pid int32) {
	ax, err := loadAXAPI()
	if err != nil {
		return
	}
	vapi, err := loadVDispAPI()
	if err != nil {
		return
	}
	app := vapi.axCreateApplication(pid)
	if app == 0 {
		return
	}
	cg, err := loadCG()
	if err != nil {
		return
	}
	defer cg.cfRelease(app)
	ax.setTimeout(app, 1)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	name := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "AXFrontmost")
	yes := objc.ID(objc.GetClass("NSNumber")).Send(objc.RegisterName("numberWithBool:"), true)
	vapi.axSetAttr(app, uintptr(name), uintptr(yes))
}
