package osnotice

import (
	"bytes"
	"errors"
	"os"
	"runtime"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// UNUserNotificationCenter's constants.
const (
	askAlertAndSound = 1<<1 | 1<<2
	showAll          = 1<<1 | 1<<3 | 1<<4 // sound, list, banner
	keyForeground    = 1 << 2
	statusDenied     = 1
	errNotAllowed    = 1
)

// Center is the Mac's notification center.
type Center struct {
	press func(id, key string)
	sets  map[string]objc.ID // the sets of buttons (UNNotificationCategory) the center knows, by name
	hand  objc.ID            // the delegate: the center does not keep it
}

func sel(name string) objc.SEL  { return objc.RegisterName(name) }
func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
func nsString(s string) objc.ID {
	return class("NSString").Send(sel("stringWithUTF8String:"), strings.ToValidUTF8(s, "?"))
}
func goString(s objc.ID) string { return objc.Send[string](s, sel("UTF8String")) }
func center() objc.ID {
	return class("UNUserNotificationCenter").Send(sel("currentNotificationCenter"))
}
func list(of ...objc.ID) (l objc.ID) {
	l = class("NSMutableArray").Send(sel("array"))
	for _, x := range of {
		l.Send(sel("addObject:"), x)
	}
	return l
}

// pooled runs f with what it makes let go of after it.
func pooled(f func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := class("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))
	f()
}

// callBlock calls a block the system made (purego's own Invoke knows only the ones made in Go):
// its function is the third word of it.
func callBlock(b objc.Block, args ...uintptr) {
	words := *(**[3]uintptr)(unsafe.Pointer(&b))
	purego.SyscallN(words[2], append([]uintptr{uintptr(b)}, args...)...)
}

// Open makes the app the one told of its notifications' buttons and, the first time, has the
// system ask the person whether it may show any: it returns once that is answered. press is told
// each one pressed: key "" the notification itself, else its button.
func Open(_ App, press func(id, key string)) (*Center, error) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/UserNotifications.framework/UserNotifications", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return nil, err
	}
	if class("NSBundle").Send(sel("mainBundle")).Send(sel("bundleIdentifier")) == 0 {
		return nil, errors.New("not run from its app: macOS shows no notifications of it")
	}
	hand, err := newHand(press)
	if err != nil {
		return nil, err
	}
	c := &Center{press: press, sets: map[string]objc.ID{}, hand: hand}
	answered := make(chan struct{})
	pooled(func() {
		center().Send(sel("setDelegate:"), c.hand)
		done := objc.NewBlock(func(_ objc.Block, _ bool, _ objc.ID) { close(answered) })
		center().Send(sel("requestAuthorizationWithOptions:completionHandler:"), uintptr(askAlertAndSound), done)
		done.Release()
	})
	<-answered
	return c, nil
}

// newHand is a delegate of the center's: it shows a notification while the app is in front too,
// and tells press of each one pressed.
func newHand(press func(id, key string)) (objc.ID, error) {
	var protocols []*objc.Protocol
	if p := objc.GetProtocol("UNUserNotificationCenterDelegate"); p != nil {
		protocols = append(protocols, p)
	}
	made, err := objc.RegisterClass("IrNoticeDelegate", objc.GetClass("NSObject"), protocols, nil, []objc.MethodDef{
		{Cmd: sel("userNotificationCenter:willPresentNotification:withCompletionHandler:"),
			Fn: func(_ objc.ID, _ objc.SEL, _, _ objc.ID, done objc.Block) { callBlock(done, showAll) }},
		{Cmd: sel("userNotificationCenter:didReceiveNotificationResponse:withCompletionHandler:"),
			Fn: func(_ objc.ID, _ objc.SEL, _, response objc.ID, done objc.Block) {
				id := goString(response.Send(sel("notification")).Send(sel("request")).Send(sel("identifier")))
				key := goString(response.Send(sel("actionIdentifier")))
				if strings.HasPrefix(key, "com.apple.") { // UNNotificationDefaultActionIdentifier
					key = ""
				}
				go press(id, key)
				callBlock(done)
			}},
	})
	if err != nil {
		return 0, err
	}
	return objc.ID(made).Send(sel("new")), nil
}

// Allowed: does the person let the app show notifications?
func (c *Center) Allowed() bool {
	got := make(chan int, 1)
	pooled(func() {
		done := objc.NewBlock(func(_ objc.Block, settings objc.ID) {
			got <- objc.Send[int](settings, sel("authorizationStatus"))
		})
		center().Send(sel("getNotificationSettingsWithCompletionHandler:"), done)
		done.Release()
	})
	return <-got != statusDenied
}

// Show shows n.
func (c *Center) Show(n Notice) error {
	set := c.buttons(n.Keys)
	picture := pictureFile(n.Face)
	got := make(chan error, 1)
	pooled(func() {
		content := class("UNMutableNotificationContent").Send(sel("new")).Send(sel("autorelease"))
		content.Send(sel("setTitle:"), nsString(n.Title))
		content.Send(sel("setSubtitle:"), nsString(n.Subtitle))
		content.Send(sel("setBody:"), nsString(n.Body))
		content.Send(sel("setSound:"), class("UNNotificationSound").Send(sel("defaultSound")))
		content.Send(sel("setThreadIdentifier:"), nsString(n.Group))
		content.Send(sel("setCategoryIdentifier:"), nsString(set))
		if picture != "" {
			url := class("NSURL").Send(sel("fileURLWithPath:"), nsString(picture))
			if a := class("UNNotificationAttachment").Send(sel("attachmentWithIdentifier:URL:options:error:"), nsString("face"), url, objc.ID(0), uintptr(0)); a != 0 {
				content.Send(sel("setAttachments:"), list(a))
			}
		}
		request := class("UNNotificationRequest").Send(sel("requestWithIdentifier:content:trigger:"), nsString(n.ID), content, objc.ID(0))
		done := objc.NewBlock(func(_ objc.Block, err objc.ID) { got <- errorOf(err) })
		center().Send(sel("addNotificationRequest:withCompletionHandler:"), request, done)
		done.Release()
	})
	err := <-got
	if picture != "" {
		os.Remove(picture) // the system has moved it to its own by now, if it took it
	}
	return err
}

// buttons is the name of the set of keys, made known to the center the first time: a set given
// with its notification at once would come too late, so the center is asked what it has.
func (c *Center) buttons(keys []Key) string {
	if len(keys) == 0 {
		return ""
	}
	var name strings.Builder
	for _, k := range keys {
		name.WriteString(k.ID + "=" + k.Label + ";")
	}
	if c.sets[name.String()] != 0 {
		return name.String()
	}
	known := make(chan struct{})
	pooled(func() {
		var actions []objc.ID
		for _, k := range keys {
			how := uintptr(keyForeground)
			if k.Quiet {
				how = 0
			}
			actions = append(actions, class("UNNotificationAction").Send(sel("actionWithIdentifier:title:options:"), nsString(k.ID), nsString(k.Label), how))
		}
		c.sets[name.String()] = class("UNNotificationCategory").Send(sel("categoryWithIdentifier:actions:intentIdentifiers:options:"),
			nsString(name.String()), list(actions...), list(), uintptr(0)).Send(sel("retain"))
		all := class("NSMutableSet").Send(sel("set"))
		for _, set := range c.sets {
			all.Send(sel("addObject:"), set)
		}
		center().Send(sel("setNotificationCategories:"), all)
		done := objc.NewBlock(func(_ objc.Block, _ objc.ID) { close(known) })
		center().Send(sel("getNotificationCategoriesWithCompletionHandler:"), done)
		done.Release()
	})
	<-known
	return name.String()
}

// Remove takes the notification id away.
func (c *Center) Remove(id string) error {
	pooled(func() {
		ids := list(nsString(id))
		center().Send(sel("removePendingNotificationRequestsWithIdentifiers:"), ids)
		center().Send(sel("removeDeliveredNotificationsWithIdentifiers:"), ids)
	})
	return nil
}

func errorOf(err objc.ID) error {
	if err == 0 {
		return nil
	}
	if goString(err.Send(sel("domain"))) == "UNErrorDomain" && objc.Send[int](err, sel("code")) == errNotAllowed {
		return ErrOff
	}
	return errors.New(goString(err.Send(sel("localizedDescription"))))
}

// pictureFile is face in a file of its own, as an attachment is given: "" none.
func pictureFile(face []byte) string {
	if len(face) == 0 {
		return ""
	}
	ext := ".jpg"
	if bytes.HasPrefix(face, []byte("\x89PNG")) {
		ext = ".png"
	}
	f, err := os.CreateTemp("", "iridium-notice-*"+ext)
	if err != nil {
		return ""
	}
	_, err = f.Write(face)
	if e := f.Close(); err != nil || e != nil {
		os.Remove(f.Name())
		return ""
	}
	return f.Name()
}
