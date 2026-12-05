//go:build !windows

package desktop

import (
	"os"
	"syscall"
)

// terminate asks p to end (SIGTERM): this computer's Iridium closes and its holders keep running.
func terminate(p *os.Process) { _ = p.Signal(syscall.SIGTERM) }

// keepsServer: the runtime starts again in place (reexecKeeping), its server still its child, to
// be taken over by the new one rather than stopped.
const keepsServer = true

// reexecKeeping runs self in place of this process, with the same arguments, env its environment;
// it returns only if it could not.
func reexecKeeping(self string, env []string) { _ = syscall.Exec(self, os.Args, env) }

// reexec runs self in place of this process, with the same arguments.
func reexec(self string) {
	_ = syscall.Exec(self, os.Args, os.Environ())
}
