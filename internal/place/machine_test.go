package place_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/remote"
)

func TestMachinePaths(t *testing.T) {
	b, err := os.ReadFile("testdata/places.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Machine []struct {
			Sep, Home, In, Page, Native string
		} `json:"machine"`
	}
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Machine) == 0 {
		t.Fatal("no machine cases in places.json")
	}
	for _, x := range c.Machine {
		if got := remote.Native(x.Sep, x.Home, x.In); got != x.Native {
			t.Errorf("remote.Native(%q, %q, %q) = %q, want %q", x.Sep, x.Home, x.In, got, x.Native)
		}
	}
}

// A folder is named by its last part, whichever computer's path it is.
func TestBase(t *testing.T) {
	for in, want := range map[string]string{
		`P:\ERAVJ\Codex`: "Codex", `E:\毕设\`: "毕设", "C:/Users/k": "k", `C:\`: "C:",
		"/home/k/git": "git", "/home/k/git/": "git", "/": "/", "": "",
	} {
		if got := place.Base(in); got != want {
			t.Errorf("Base(%q) = %q, want %q", in, got, want)
		}
	}
}
