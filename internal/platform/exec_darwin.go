package platform

import (
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// spawnSetExec is POSIX_SPAWN_SETEXEC (<spawn.h>): posix_spawn replaces the calling process.
const spawnSetExec = 0x40

type spawnAPI struct {
	initAttr   func(*uintptr) int32
	setFlags   func(*uintptr, int16) int32
	disclaim   func(*uintptr, int32) int32
	posixSpawn func(*int32, *byte, uintptr, *uintptr, **byte, **byte) int32
}

var loadSpawn = sync.OnceValue(func() *spawnAPI {
	api := &spawnAPI{}
	for name, f := range map[string]any{
		"posix_spawnattr_init":                  &api.initAttr,
		"posix_spawnattr_setflags":              &api.setFlags,
		"responsibility_spawnattrs_setdisclaim": &api.disclaim,
		"posix_spawn":                           &api.posixSpawn,
	} {
		sym, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
		if err != nil || sym == 0 {
			return nil
		}
		purego.RegisterFunc(f, sym)
	}
	return api
})

// Exec replaces this process with argv[0], as syscall.Exec does (the same pid, the descriptors not
// close-on-exec kept), and makes it answer for itself to macOS's privacy checks. After a plain
// exec, macOS goes on checking the path of the program first started: an update has moved that one
// away (iridium.prev), so screen recording was asked for again under that name (kumo, 2026-12-22).
// It returns only on failure.
func Exec(argv, env []string) error {
	if api := loadSpawn(); api != nil {
		// Refused while another thread is being made (EAGAIN): a few times.
		for range 5 {
			if api.exec(argv, env) != syscall.EAGAIN {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	return syscall.Exec(argv[0], argv, env)
}

func (api *spawnAPI) exec(argv, env []string) error {
	path, err := syscall.BytePtrFromString(argv[0])
	if err != nil {
		return err
	}
	args, err := syscall.SlicePtrFromStrings(argv)
	if err != nil {
		return err
	}
	vars, err := syscall.SlicePtrFromStrings(env)
	if err != nil {
		return err
	}
	var attr uintptr
	if e := api.initAttr(&attr); e != 0 {
		return syscall.Errno(e)
	}
	if e := api.setFlags(&attr, spawnSetExec); e != 0 {
		return syscall.Errno(e)
	}
	if e := api.disclaim(&attr, 1); e != 0 {
		return syscall.Errno(e)
	}
	// No descriptor another goroutine is opening goes along before it is close-on-exec.
	syscall.ForkLock.Lock()
	defer syscall.ForkLock.Unlock()
	pid := int32(os.Getpid())
	e := api.posixSpawn(&pid, path, 0, &attr, (**byte)(unsafe.Pointer(&args[0])), (**byte)(unsafe.Pointer(&vars[0])))
	runtime.KeepAlive(args)
	runtime.KeepAlive(vars)
	return syscall.Errno(e)
}
