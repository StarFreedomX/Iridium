package packs

import (
	"os"
	"os/exec"
	"runtime"
)

// shower is this system's command that shows a folder in its file manager; "" where there is no
// desktop to show it on.
func shower() string {
	switch runtime.GOOS {
	case "darwin":
		return "open"
	case "windows":
		return "explorer"
	}
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return ""
	}
	p, _ := exec.LookPath("xdg-open")
	return p
}

// Shows is whether Show can.
func (s *Shelf) Shows() bool { return s.dir != "" && shower() != "" }

// Show opens the shelf's folder, made if it is not there yet, in this machine's file manager.
func (s *Shelf) Show() error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	cmd := exec.Command(shower(), s.dir)
	if err := cmd.Start(); err != nil {
		return err
	}
	// Its exit says nothing (explorer's is 1 when all went well).
	go func() { _ = cmd.Wait() }()
	return nil
}
