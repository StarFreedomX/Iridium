//go:build !windows

package handoff

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// The helper is this test binary run again: generation 0 listens, serves "gen 0", and on
// "restart" execs itself with its sockets; generation 1 takes them, waits a while (a store being
// opened), then serves "gen 1".
func TestMain(m *testing.M) {
	if os.Getenv("HANDOFF_HELPER") != "" {
		helper()
		return
	}
	os.Exit(m.Run())
}

func helper() {
	tcp := Take("tcp")
	sock := Take("unix")
	gen := "1"
	if tcp == nil {
		gen = "0"
		var err error
		if tcp, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			os.Exit(3)
		}
		if sock, err = net.Listen("unix", os.Getenv("HANDOFF_SOCK")); err != nil {
			os.Exit(3)
		}
		fmt.Println(tcp.Addr())
	} else {
		time.Sleep(500 * time.Millisecond)
	}
	kt, ku := Keep(tcp), Keep(sock)
	restart := make(chan struct{}, 1)
	var loops, served sync.WaitGroup
	serve := func(l net.Listener) {
		defer loops.Done()
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			served.Add(1)
			go func() {
				defer served.Done()
				defer c.Close()
				line, _ := bufio.NewReader(c).ReadString('\n')
				if line == "restart\n" {
					select {
					case restart <- struct{}{}:
					default:
					}
					return
				}
				if line == "next\n" {
					// NextEnv: not in the environment (what the daemon starts), kept for
					// the process handed over to.
					fmt.Fprintf(c, "%s %q %q\n", gen, os.Getenv(NextEnv), nextPath)
					return
				}
				fmt.Fprintf(c, "gen %s\n", gen)
			}()
		}
	}
	loops.Add(2)
	go serve(kt)
	go serve(ku)
	<-restart
	// As the daemon hands over once its server is shut down: nothing more taken, and what was
	// taken answered; what comes meanwhile waits on the sockets for the new image. Exec'd with a
	// connection still being served, that connection was reset (a CI flake).
	kt.Close()
	ku.Close()
	loops.Wait()
	served.Wait()
	exe, _ := os.Executable()
	err := Exec([]Socket{{"tcp", kt}, {"unix", ku}}, []string{exe, "-test.run=^$"}, os.Environ())
	fmt.Fprintln(os.Stderr, "exec:", err)
	os.Exit(4)
}

func ask(network, addr, msg string) (string, error) {
	c, err := net.DialTimeout(network, addr, 15*time.Second)
	if err != nil {
		return "", err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(15 * time.Second))
	io.WriteString(c, msg+"\n")
	b, err := bufio.NewReader(c).ReadString('\n')
	return strings.TrimSpace(b), err
}

func TestExecKeepsTheSockets(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "s")
	exe, _ := os.Executable()
	cmd := exec.Command(exe, "-test.run=^$")
	cmd.Env = append(os.Environ(), "HANDOFF_HELPER=1", "HANDOFF_SOCK="+sock, NextEnv+"=/next")
	cmd.Stderr = os.Stderr
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	addr = strings.TrimSpace(addr)
	if got, err := ask("tcp", addr, "hi"); got != "gen 0" {
		t.Fatalf("before: %q %v", got, err)
	}
	if got, err := ask("tcp", addr, "next"); got != `0 "" "/next"` {
		t.Fatalf("%s before: %s %v", NextEnv, got, err)
	}
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(c, "restart\n")
	c.Close()
	// Asked all the while, also while the new image is not accepting yet: none is refused or
	// dropped, and in the end the new one answers.
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		got, err := ask("tcp", addr, "hi")
		if err != nil {
			t.Fatalf("during the restart: %v", err)
		}
		if got == "gen 1" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no new image: still %q", got)
		}
	}
	if got, err := ask("unix", sock, "hi"); got != "gen 1" || err != nil {
		t.Fatalf("unix after: %q %v", got, err)
	}
	if got, err := ask("tcp", addr, "hi"); got != "gen 1" {
		t.Fatalf("tcp after: %q %v", got, err)
	}
	if got, err := ask("tcp", addr, "next"); got != `1 "" "/next"` {
		t.Fatalf("%s after: %s %v", NextEnv, got, err)
	}
}
