//go:build darwin

package icu

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// A press in a background window registers the process with LaunchServices: as a UIElement one, no
// icon in the Dock.
func TestActivationStaysOffTheDock(t *testing.T) {
	cg, err := loadCG()
	if err != nil {
		t.Skip(err)
	}
	b := &darwinInput{darwinBackend: &darwinBackend{cg: cg}, window: Window{ID: 1, PID: -999}}
	b.postActivation(true)
	out, err := exec.Command("lsappinfo", "info", "-only", "ApplicationType", strconv.Itoa(os.Getpid())).CombinedOutput()
	if err != nil {
		t.Skip(err)
	}
	if strings.Contains(string(out), `type="Foreground"`) {
		t.Fatalf("in the Dock: %s", out)
	}
}
