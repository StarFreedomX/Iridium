package platform

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/ebitengine/purego"
)

// A process started again with Exec keeps its pid, its arguments and its environment, and answers
// for itself to macOS, whoever started it.
func TestExecAnswersForItself(t *testing.T) {
	const step = "IRIDIUM_TEST_EXEC"
	switch os.Getenv(step) {
	case "1":
		os.Setenv(step, "2")
		os.Setenv("WAS", strconv.Itoa(os.Getpid()))
		t.Fatal(Exec(os.Args, os.Environ()))
	case "2":
		var responsible func(int32) int32
		purego.RegisterLibFunc(&responsible, purego.RTLD_DEFAULT, "responsibility_get_pid_responsible_for_pid")
		os.Stdout.WriteString("pid=" + strconv.Itoa(os.Getpid()) + " was=" + os.Getenv("WAS") + " responsible=" + strconv.Itoa(int(responsible(int32(os.Getpid())))) + "\n")
		os.Exit(0)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestExecAnswersForItself$")
	cmd.Env = append(os.Environ(), step+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	pid := strconv.Itoa(cmd.Process.Pid)
	if want := "pid=" + pid + " was=" + pid + " responsible=" + pid; !strings.Contains(string(out), want) {
		t.Fatalf("got %s, want %s", out, want)
	}
}
