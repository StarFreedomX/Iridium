package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
)

func TestInviteCmd(t *testing.T) {
	person, agent := daemonFor(t)

	// Without external access, ir invite explains that ir public is needed.
	if code, _, errs := runAs(person, "invite"); code != 1 || !strings.Contains(errs, "ir public") {
		t.Fatalf("invite without public: %d %q", code, errs)
	}

	if _, err := person.call("PUT", "/v1/internal/public", api.SetPublic{Origin: "https://ir.example.com"}, nil); err != nil {
		t.Fatal(err)
	}

	// Default unnamed invite.
	if code, out, errs := runAs(person, "invite"); code != 0 || !strings.Contains(out, "https://ir.example.com/_ir/join#") {
		t.Fatalf("invite default: %d %q %q", code, out, errs)
	}

	// Named invite with flags before and after the positional name.
	if code, out, errs := runAs(person, "invite", "alice", "--admin"); code != 0 || !strings.Contains(out, "alice") || !strings.Contains(out, "https://ir.example.com/_ir/join#") {
		t.Fatalf("invite alice --admin: %d %q %q", code, out, errs)
	}
	if code, out, errs := runAs(person, "invite", "--bash", "--all", "bob"); code != 0 || !strings.Contains(out, "bob") || !strings.Contains(out, "https://ir.example.com/_ir/join#") {
		t.Fatalf("invite --bash --all bob: %d %q %q", code, out, errs)
	}

	// Verify server created pending invites for alice and bob.
	var apps api.Apps
	if _, err := person.call("GET", "/v1/internal/apps", nil, &apps); err != nil {
		t.Fatal(err)
	}
	byName := map[string]api.PendingInvite{}
	for _, inv := range apps.Invites {
		byName[inv.Name] = inv
	}
	if _, ok := byName["alice"]; !ok {
		t.Fatalf("alice invite missing from apps.Invites: %+v", apps.Invites)
	}
	if _, ok := byName["bob"]; !ok {
		t.Fatalf("bob invite missing from apps.Invites: %+v", apps.Invites)
	}

	// --for <existing login> issues a one-time device login link.
	t.Setenv("IRIDIUM_SOCKET", person.cfg.SocketPath())
	loginHome(t)
	var out, errs bytes.Buffer
	if code := localLoginCmd("", &out, &errs); code != 0 {
		t.Fatalf("ir login: %d %s", code, errs.String())
	}
	l, ok := keptLocal(person.cfg.SocketPath())
	if !ok {
		t.Fatal("no local login kept")
	}
	loginHome(t)

	if code, out, errs := runAs(person, "invite", "--for", l.Name); code != 0 || !strings.Contains(out, l.Name) || !strings.Contains(out, "https://ir.example.com/_ir/join#") {
		t.Fatalf("invite --for %s: %d %q %q", l.Name, code, out, errs)
	}

	// Agent calling ir invite gets a pending approval need, never the secret link.
	if code, out, errs := runAs(agent, "invite", "tab"); code != 0 || strings.Contains(out+errs, "/_ir/join") {
		t.Fatalf("agent invite: %d %q %q", code, out, errs)
	}
	// Agent cannot issue --for device links.
	if code, out, errs := runAs(agent, "invite", "--for", l.Name); code != 1 || strings.Contains(out+errs, "/_ir/join") {
		t.Fatalf("agent invite --for: %d %q %q", code, out, errs)
	}

	// Invalid flag combinations.
	for _, args := range [][]string{
		{"invite", "--for", l.Name, "extra"},
		{"invite", "--for", l.Name, "--admin"},
		{"invite", "--for", ""},
		{"invite", "a", "b"},
		{"invite", "--nope"},
	} {
		if code, _, errs := runAs(person, args...); code != 2 || errs == "" {
			t.Errorf("%v: code=%d errs=%q, want code 2", args, code, errs)
		}
	}

	// Sanity check that the agent's pending invite actually landed in /v1/internal/needs.
	var needs api.Needs
	if _, err := person.call("GET", "/v1/internal/needs", nil, &needs); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(needs)
	if !strings.Contains(string(raw), `"tab"`) {
		t.Fatalf("pending invite need for tab missing: %s", raw)
	}
}

func TestInviteCmdRequestPayload(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want api.NewInvite
	}{
		{nil, api.NewInvite{}},
		{[]string{"alice"}, api.NewInvite{Name: "alice"}},
		{[]string{"alice", "--admin"}, api.NewInvite{Name: "alice", Admin: true}},
		{[]string{"--bash", "--all", "bob"}, api.NewInvite{Name: "bob", Bash: true, All: true}},
		{[]string{"--for", "kumo"}, api.NewInvite{Login: "kumo"}},
	} {
		var got api.NewInvite
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.Method != http.MethodPost || r.URL.Path != "/v1/internal/invites" {
				t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			body, _ := json.Marshal(api.Invite{ID: "i1", Name: got.Name, URL: "https://ir.example.com/_ir/join#tok"})
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body))}, nil
		})}
		e := adminEnv{client: client, tty: true, stdin: strings.NewReader("")}
		var out, errs bytes.Buffer
		if code := inviteCmd(e, tc.args, &out, &errs); code != 0 {
			t.Fatalf("%v: code=%d errs=%q", tc.args, code, errs.String())
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%v: sent %+v, want %+v", tc.args, got, tc.want)
		}
	}
}

// A command ir does not have fails, with nothing on stdout (a script's pipe gets none of it); one
// close to a command it has names that one.
func TestUnknownCommand(t *testing.T) {
	for _, c := range []struct {
		args    []string
		suggest string
	}{
		{[]string{"totallyunknown"}, ""},
		{[]string{"help", "nonexistentcmd"}, ""},
		{[]string{"invte"}, "ir invite"},
	} {
		if r := ir(c.args...); r.code != 1 || r.out != "" || r.err == "" || !strings.Contains(r.err, c.suggest) {
			t.Errorf("ir %s: %+v", strings.Join(c.args, " "), r)
		}
	}
}
