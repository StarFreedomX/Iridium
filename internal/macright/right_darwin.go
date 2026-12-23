package macright

import (
	"cmp"
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

// CheckCommand is the binary's own command that answers for one right in a new process.
const CheckCommand = "macright"

// The system's own answers, for this process; neither asks for the right or shows a prompt.
var (
	accessHere = answer("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", "AXIsProcessTrusted")
	screenHere = answer("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", "CGPreflightScreenCaptureAccess")
)

func answer(lib, name string) func() bool {
	load := sync.OnceValue(func() func() bool {
		h, err := purego.Dlopen(lib, purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err != nil {
			return nil
		}
		sym, err := purego.Dlsym(h, name)
		if err != nil || sym == 0 {
			return nil // before macOS 10.15 nothing was asked
		}
		var f func() bool
		purego.RegisterFunc(&f, sym)
		return f
	})
	return func() bool {
		f := load()
		return f == nil || f()
	}
}

var fresh struct {
	sync.Mutex
	at time.Time
	ok bool
}

// Has reports whether Iridium has right k now. Screen recording given while a process runs, that
// process goes on being told no: a new one is asked, at most once a second.
func Has(k Key) bool {
	if k == Access {
		return accessHere()
	}
	if screenHere() {
		return true
	}
	exe, err := os.Executable()
	if err != nil || !strings.Contains(exe, ".app/Contents/MacOS/") {
		return false // icu alone, or a test's binary: it has no CheckCommand
	}
	fresh.Lock()
	defer fresh.Unlock()
	if time.Since(fresh.at) >= time.Second {
		fresh.ok = exec.Command(exe, CheckCommand, string(Screen)).Run() == nil
		fresh.at = time.Now()
	}
	return fresh.ok
}

// CheckMain is CheckCommand: 0 where the right args names is had.
func CheckMain(args []string) int {
	if slices.Equal(args, []string{string(Screen)}) && screenHere() {
		return 0
	}
	return 1
}

// Forget drops what the system kept of right k of the app bundle: kept for another build, its
// code requirement no longer matched, it stays in the list, switched on or off, and a drag onto
// it changes nothing (tccd: "Failed to match existing code requirement"; kumo #379). Dropped, the
// next drag adds it anew for this build.
func Forget(k Key, bundle string) {
	service := "Accessibility"
	if k == Screen {
		service = "ScreenCapture"
	}
	_ = exec.Command("tccutil", "reset", service, bundle).Run()
}

// Page is the address of the page of System Settings right k is given on.
func Page(k Key) string {
	at := "Privacy_Accessibility"
	if k == Screen {
		at = "Privacy_ScreenCapture"
	}
	return "x-apple.systempreferences:com.apple.preference.security?" + at
}

const settingsWords = "/System/Library/ExtensionKit/Extensions/SecurityPrivacyExtension.appex/Contents/Resources/Localizable.loctable"

// names are the pages' names in System Settings by language, its own words: Apple renames them
// (macOS 27: 辅助功能 became 设备控制和数据访问).
var names = sync.OnceValue(func() map[string]map[string]any {
	out, err := exec.Command("plutil", "-convert", "json", "-o", "-", settingsWords).Output()
	var all map[string]json.RawMessage
	if err != nil || json.Unmarshal(out, &all) != nil {
		return nil
	}
	by := map[string]map[string]any{}
	for lang, raw := range all {
		var words map[string]any
		if json.Unmarshal(raw, &words) == nil {
			by[lang] = words
		}
	}
	return by
})

// Name is what the system calls the page of right k in lang ("zh_CN", "en").
func Name(k Key, lang string) string {
	if k == Screen {
		return cmp.Or(named(lang, "SCREENANDAUDIOCAPTURE"), Short(k, lang))
	}
	return Short(k, lang)
}

func named(lang, key string) string {
	s, _ := names()[lang][key].(string)
	return s
}

// Short is right k's name without the sound recorded with the screen.
func Short(k Key, lang string) string {
	key := "ACCESSIBILITY"
	if k == Screen {
		key = "SCREEN_CAPTURE"
	}
	if s := named(lang, key); s != "" {
		return s
	}
	zh := strings.HasPrefix(lang, "zh")
	switch {
	case k == Screen && zh:
		return "屏幕录制"
	case k == Screen:
		return "Screen Recording"
	case zh:
		return "辅助功能"
	}
	return "Accessibility"
}
