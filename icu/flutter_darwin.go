//go:build darwin

package icu

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"

	"github.com/ebitengine/purego"
)

var procPidPath = sync.OnceValue(func() func(pid int32, buf *byte, size uint32) int32 {
	lib, err := purego.Dlopen("/usr/lib/libproc.dylib", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	var f func(pid int32, buf *byte, size uint32) int32
	purego.RegisterLibFunc(&f, lib, "proc_pidpath")
	return f
})

// flutterApp reports whether pid is a Flutter app. Flutter differs from other
// toolkits in two ways:
//   - It draws nothing from when its windows are all covered until the app is
//     activated, though it goes on taking input (FlutterEngine.mm,
//     handleDidChangeOcclusionState and handleWillBecomeActive). So every action
//     activates it in the background first, not a press alone.
//   - Its text fields are drawn by itself. The one accessibility shows is a
//     stand-in that takes a written value, reads it back and tells the app
//     nothing (FlutterTextInputSemanticsObject.mm). So text goes in as keys.
func flutterApp(pid int32) bool {
	exe := exeOf(pid)
	return exe != "" && hasFlutter(exe)
}

// geckoApp reports whether pid is Firefox or built on it (Zen, Tor Browser).
func geckoApp(pid int32) bool {
	exe := exeOf(pid)
	if exe == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(filepath.Dir(exe), "XUL"))
	return err == nil
}

func exeOf(pid int32) string {
	path := procPidPath()
	if path == nil {
		return ""
	}
	buf := make([]byte, 4096) // PROC_PIDPATHINFO_MAXSIZE
	if path(pid, &buf[0], uint32(len(buf))) <= 0 {
		return ""
	}
	exe, _, _ := bytes.Cut(buf, []byte{0})
	return string(exe)
}

func hasFlutter(exe string) bool {
	_, err := os.Stat(filepath.Join(filepath.Dir(exe), "..", "Frameworks", "FlutterMacOS.framework"))
	return err == nil
}
