package osnotice

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Windows' toasts by their WinRT classes (windows.ui.notifications.h), called as the COM objects
// they are. A program with no package is known by an AppUserModelID in the registry, which names
// the COM class (activator) Windows calls as a toast is pressed: the running app's, else it starts
// the app (LocalServer32) and calls it then.

// activator is Iridium's own class id.
const activator = "{2431FA72-B72F-4EE2-8356-8813CC8D7FD6}"

// one is the group of all the app's toasts: with it one is taken away by its tag alone.
const one = "iridium"

func guid(s string) *windows.GUID {
	g, err := windows.GUIDFromString("{" + strings.Trim(s, "{}") + "}")
	if err != nil {
		panic(err)
	}
	return &g
}

var (
	iidUnknown         = guid("00000000-0000-0000-C000-000000000046")
	iidClassFactory    = guid("00000001-0000-0000-C000-000000000046")
	iidActivation      = guid("53E31837-6600-4A81-9395-75CFFE746F94") // INotificationActivationCallback
	iidManager         = guid("50AC103F-D235-4598-BBEF-98FE4D1A3AD4") // IToastNotificationManagerStatics
	iidManager2        = guid("7AB93C52-0E48-4750-BA9D-1A4113981847")
	iidToastFactory    = guid("04124B20-82C6-4229-B109-FD9ED4662B53")
	iidToast2          = guid("9DFB9FD1-143A-490E-90BF-B9FBA7132DE7")
	iidXML             = guid("F7F3A506-1E87-42D6-BCFB-B8C809FA5494") // IXmlDocument
	iidXMLIO           = guid("6CD0E74E-EE65-4489-9EBF-CA43E87BA637")
	clsidActivator     = guid(activator)
	combase            = windows.NewLazySystemDLL("combase.dll")
	roInitialize       = combase.NewProc("RoInitialize")
	roFactory          = combase.NewProc("RoGetActivationFactory")
	roMake             = combase.NewProc("RoActivateInstance")
	stringMake         = combase.NewProc("WindowsCreateString")
	stringDrop         = combase.NewProc("WindowsDeleteString")
	registerClassThere = combase.NewProc("CoRegisterClassObject")
)

// The methods' places in the classes' tables: IUnknown's three first, a WinRT class's own from
// the seventh.
const (
	queryInterface = 0
	release        = 2

	managerNotifierFor = 7 // CreateToastNotifierWithId
	manager2History    = 6
	historyRemove      = 8 // RemoveGroupedTagWithId
	factoryToast       = 6
	toast2SetTag       = 6
	toast2SetGroup     = 8
	notifierShow       = 6
	notifierSetting    = 8
	xmlLoad            = 6
)

// object is a COM object.
type object struct{ table *[16]uintptr }

// call calls the method at place of o's table.
//
//go:uintptrescapes
func (o *object) call(place int, args ...uintptr) error {
	hr, _, _ := syscall.SyscallN(o.table[place], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return result(hr)
}

func (o *object) release() { syscall.SyscallN(o.table[release], uintptr(unsafe.Pointer(o))) }

// as is o as another of its classes.
func (o *object) as(iid *windows.GUID) (*object, error) {
	var out *object
	err := o.call(queryInterface, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, err
}

func result(hr uintptr) error {
	if int32(hr) >= 0 {
		return nil
	}
	return fmt.Errorf("%#x: %w", uint32(hr), syscall.Errno(uint32(hr)))
}

// text is s as WinRT has its strings; drop lets it go.
func text(s string) (h uintptr, drop func()) {
	u, err := windows.UTF16FromString(strings.ReplaceAll(s, "\x00", ""))
	if err != nil || len(u) == 1 {
		return 0, func() {} // the empty string is none
	}
	stringMake.Call(uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&h)))
	return h, func() { stringDrop.Call(h) }
}

func factory(name string, iid *windows.GUID) (*object, error) {
	h, drop := text(name)
	defer drop()
	var out *object
	hr, _, _ := roFactory.Call(h, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, result(hr)
}

// Center is Windows' notifications of the app.
type Center struct {
	app      App
	work     chan func()
	manager  *object
	history  *object
	notifier *object
	toasts   *object
}

// Open makes the app known to Windows as one with notifications; press is told each one pressed:
// key "" the notification itself, else its button.
func Open(app App, press func(id, key string)) (*Center, error) {
	c := &Center{app: app, work: make(chan func())}
	if err := c.register(); err != nil {
		return nil, err
	}
	ready := make(chan error)
	go func() {
		// The classes are this thread's, for as long as the app runs.
		runtime.LockOSThread()
		err := c.start(press)
		ready <- err
		if err == nil {
			for f := range c.work {
				f()
			}
		}
	}()
	return c, <-ready
}

func (c *Center) start(press func(id, key string)) (err error) {
	const multithreaded = 1
	if hr, _, _ := roInitialize.Call(multithreaded); result(hr) != nil {
		return result(hr)
	}
	pressed = press
	var cookie uint32
	const localServer, manyUses = 4, 1
	if hr, _, _ := registerClassThere.Call(uintptr(unsafe.Pointer(clsidActivator)), uintptr(unsafe.Pointer(&maker)), localServer, manyUses, uintptr(unsafe.Pointer(&cookie))); result(hr) != nil {
		return result(hr)
	}
	const manager = "Windows.UI.Notifications.ToastNotificationManager"
	if c.manager, err = factory(manager, iidManager); err != nil {
		return err
	}
	m2, err := factory(manager, iidManager2)
	if err != nil {
		return err
	}
	defer m2.release()
	if err = m2.call(manager2History, uintptr(unsafe.Pointer(&c.history))); err != nil {
		return err
	}
	if c.toasts, err = factory("Windows.UI.Notifications.ToastNotification", iidToastFactory); err != nil {
		return err
	}
	id, drop := text(c.app.ID)
	defer drop()
	return c.manager.call(managerNotifierFor, id, uintptr(unsafe.Pointer(&c.notifier)))
}

const classes = `Software\Classes\`

// register writes the app's id and its activator in the person's registry, each start: the
// program may be elsewhere now.
func (c *Center) register() error {
	if err := os.MkdirAll(c.app.Dir, 0o700); err != nil {
		return err
	}
	icon := filepath.Join(c.app.Dir, "app.png")
	if err := os.WriteFile(icon, c.app.Icon, 0o600); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := setKey(classes+`AppUserModelId\`+c.app.ID, map[string]string{"DisplayName": c.app.Name, "IconUri": icon, "CustomActivator": activator}); err != nil {
		return err
	}
	return setKey(classes+`CLSID\`+activator+`\LocalServer32`, map[string]string{"": `"` + exe + `"`})
}

func setKey(path string, values map[string]string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, v := range values {
		if err := k.SetStringValue(name, v); err != nil {
			return err
		}
	}
	return nil
}

// Forget takes what register wrote for app id out of the registry (the app uninstalled).
func Forget(id string) {
	registry.DeleteKey(registry.CURRENT_USER, classes+`CLSID\`+activator+`\LocalServer32`)
	registry.DeleteKey(registry.CURRENT_USER, classes+`CLSID\`+activator)
	registry.DeleteKey(registry.CURRENT_USER, classes+`AppUserModelId\`+id)
}

// do runs f on the classes' thread.
func (c *Center) do(f func() error) error {
	done := make(chan error)
	c.work <- func() { done <- f() }
	return <-done
}

// Allowed: does the person let the app show notifications?
func (c *Center) Allowed() bool {
	return c.do(func() error { return c.allowed() }) == nil
}

// allowed: Windows knows an app's setting from its first toast on; before, it has none to tell.
func (c *Center) allowed() error {
	var setting int32
	if c.notifier.call(notifierSetting, uintptr(unsafe.Pointer(&setting))) == nil && setting != 0 {
		return ErrOff
	}
	return nil
}

// Show shows n.
func (c *Center) Show(n Notice) error {
	words := toastXML(n, c.picture(n.Face))
	return c.do(func() error {
		if err := c.allowed(); err != nil {
			return err
		}
		name, drop := text("Windows.Data.Xml.Dom.XmlDocument")
		defer drop()
		var made *object
		if hr, _, _ := roMake.Call(name, uintptr(unsafe.Pointer(&made))); result(hr) != nil {
			return result(hr)
		}
		defer made.release()
		io, err := made.as(iidXMLIO)
		if err != nil {
			return err
		}
		defer io.release()
		x, dropWords := text(words)
		defer dropWords()
		if err := io.call(xmlLoad, x); err != nil {
			return err
		}
		doc, err := made.as(iidXML)
		if err != nil {
			return err
		}
		defer doc.release()
		var toast *object
		if err := c.toasts.call(factoryToast, uintptr(unsafe.Pointer(doc)), uintptr(unsafe.Pointer(&toast))); err != nil {
			return err
		}
		defer toast.release()
		t2, err := toast.as(iidToast2)
		if err != nil {
			return err
		}
		defer t2.release()
		tag, dropTag := text(tagOf(n.ID))
		defer dropTag()
		group, dropGroup := text(one)
		defer dropGroup()
		if err := errors.Join(t2.call(toast2SetTag, tag), t2.call(toast2SetGroup, group)); err != nil {
			return err
		}
		return c.notifier.call(notifierShow, uintptr(unsafe.Pointer(toast)))
	})
}

// Remove takes the notification id away.
func (c *Center) Remove(id string) error {
	return c.do(func() error {
		tag, dropTag := text(tagOf(id))
		defer dropTag()
		group, dropGroup := text(one)
		defer dropGroup()
		app, dropApp := text(c.app.ID)
		defer dropApp()
		return c.history.call(historyRemove, tag, group, app)
	})
}

// tagOf is id as a tag, which has 64 letters at most.
func tagOf(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:16])
}

// picture is face in a file, as a toast is given one, kept while it may be in the list of
// notifications (Windows drops them after three days); "" none.
func (c *Center) picture(face []byte) string {
	if len(face) == 0 {
		return ""
	}
	olds, _ := filepath.Glob(filepath.Join(c.app.Dir, "face-*"))
	for _, f := range olds {
		if fi, err := os.Stat(f); err == nil && time.Since(fi.ModTime()) > 4*24*time.Hour {
			os.Remove(f)
		}
	}
	ext := ".jpg"
	if bytes.HasPrefix(face, []byte("\x89PNG")) {
		ext = ".png"
	}
	sum := sha256.Sum256(face)
	p := filepath.Join(c.app.Dir, "face-"+hex.EncodeToString(sum[:8])+ext)
	if os.WriteFile(p, face, 0o600) != nil {
		return ""
	}
	return p
}

// toastXML is n as Windows has a toast written. What is told as it is pressed is the button's id,
// a space, the notification's id.
func toastXML(n Notice, picture string) string {
	var b strings.Builder
	esc := func(s string) string {
		var e strings.Builder
		xml.EscapeText(&e, []byte(s))
		return e.String()
	}
	b.WriteString(`<toast launch=" ` + esc(n.ID) + `"`)
	if n.Stay && len(n.Keys) > 0 { // it needs a button to stay
		b.WriteString(` scenario="reminder"`)
	}
	b.WriteString(`><visual><binding template="ToastGeneric">`)
	for _, s := range []string{n.Title, n.Subtitle, n.Body} {
		if s != "" {
			b.WriteString(`<text>` + esc(s) + `</text>`)
		}
	}
	if picture != "" {
		b.WriteString(`<image placement="appLogoOverride" src="` + esc(picture) + `"/>`)
	}
	b.WriteString(`</binding></visual>`)
	if len(n.Keys) > 0 {
		b.WriteString(`<actions>`)
		for _, k := range n.Keys {
			how := "foreground"
			if k.Quiet {
				how = "background"
			}
			b.WriteString(`<action activationType="` + how + `" content="` + esc(k.Label) + `" arguments="` + esc(k.ID+" "+n.ID) + `"/>`)
		}
		b.WriteString(`</actions>`)
	}
	b.WriteString(`</toast>`)
	return b.String()
}

// The activator: a class object (IClassFactory) that gives the one callback there is
// (INotificationActivationCallback), both static. Windows calls them on threads of its own.
var (
	pressed func(id, key string)

	maker = struct{ table *[5]uintptr }{&[5]uintptr{
		syscall.NewCallback(func(this uintptr, iid *windows.GUID, out *uintptr) uintptr {
			return give(this, iid, iidClassFactory, out)
		}),
		stay, stay,
		syscall.NewCallback(func(_, outer uintptr, iid *windows.GUID, out *uintptr) uintptr {
			return give(uintptr(unsafe.Pointer(&callback)), iid, iidActivation, out)
		}),
		syscall.NewCallback(func(_, _ uintptr) uintptr { return 0 }), // LockServer
	}}
	callback = struct{ table *[4]uintptr }{&[4]uintptr{
		syscall.NewCallback(func(this uintptr, iid *windows.GUID, out *uintptr) uintptr {
			return give(this, iid, iidActivation, out)
		}),
		stay, stay,
		syscall.NewCallback(func(_ uintptr, _, args *uint16, _, _ uintptr) uintptr {
			if key, id, ok := strings.Cut(windows.UTF16PtrToString(args), " "); ok {
				go pressed(id, key)
			}
			return 0
		}),
	}}
	stay = syscall.NewCallback(func(uintptr) uintptr { return 1 }) // AddRef, Release: static
)

func give(this uintptr, asked, has *windows.GUID, out *uintptr) uintptr {
	if *asked != *has && *asked != *iidUnknown {
		*out = 0
		return uintptr(windows.E_NOINTERFACE)
	}
	*out = this
	return 0
}
