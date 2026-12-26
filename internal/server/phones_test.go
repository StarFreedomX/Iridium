package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/store"
)

type fakeADB struct {
	calls atomic.Int64
}

func (f *fakeADB) run(_ context.Context, _ string, args ...string) (string, error) {
	f.calls.Add(1)
	if len(args) >= 2 && args[0] == "devices" {
		return "List of devices attached\nemu-1\tdevice model:Pixel_8\n", nil
	}
	if len(args) >= 4 && args[0] == "-s" && args[2] == "shell" {
		return "34\n14\nPixel 8\n", nil
	}
	return "", nil
}

func TestPhonesPermissionsAndZeroCommand(t *testing.T) {
	w := newAccessWorld(t)
	if w.local == nil {
		w.local = map[byte]string{}
	}
	w.local['S'] = w.l.addGuest("pcadmin")
	w.local['N'] = w.l.addGuest("pcuser")
	if err := w.l.s.setHostAccess(w.local['S'], store.Access{Admin: true, Bash: true, All: true, Harness: []string{}}); err != nil {
		t.Fatal(err)
	}
	if err := w.l.s.setHostAccess(w.local['N'], store.Access{Bash: true, All: true, Harness: []string{}}); err != nil {
		t.Fatal(err)
	}
	adb := &fakeADB{}
	w.l.s.adbExecFor = func(string) adbExec { return adb }

	// Computer Master is kumo (M); computer roster admin is S; eligible user is N; guest G has no bash.
	if _, err := w.l.s.gate().SetOwner(w.pc.App.ID, w.kumo); err != nil {
		t.Fatal(err)
	}
	pcAdmin := store.Access{Admin: true, Bash: true, All: true, Harness: []string{}}
	if err := w.l.s.st.ChangeAccess(w.pc.App.ID, w.l.s.personID(w.login('S')), w.l.s.personID(w.kumo), &pcAdmin); err != nil {
		t.Fatal(err)
	}
	pcBash := store.Access{Bash: true, All: true, Harness: []string{}}
	if err := w.l.s.st.ChangeAccess(w.pc.App.ID, w.l.s.personID(w.login('N')), w.l.s.personID(w.kumo), &pcBash); err != nil {
		t.Fatal(err)
	}

	mustJSON := func(code int, raw string, out any) {
		t.Helper()
		if err := json.Unmarshal([]byte(raw), out); err != nil {
			t.Fatalf("decode %d %s: %v", code, raw, err)
		}
	}

	// Bidirectional name uniqueness and duplicate (machine, serial) UNIQUE constraint.
	code, raw := w.do('M', "POST", "/v1/internal/phones", []byte(`{"machine":"`+w.pc.App.ID+`","serial":"emu-1","name":"pc"}`), "application/json")
	if code != http.StatusConflict || !strings.Contains(raw, `"name_taken"`) {
		t.Fatalf("phone taking computer name: want 409 name_taken, got %d %s", code, raw)
	}
	var pReady api.Phone
	code, raw = w.do('S', "POST", "/v1/internal/phones", []byte(`{"machine":"`+w.pc.App.ID+`","serial":"emu-1","name":"ReadyPhone"}`), "application/json")
	if code != http.StatusOK {
		t.Fatalf("roster admin add phone: %d %s", code, raw)
	}
	mustJSON(code, raw, &pReady)
	if _, err := w.l.s.gate().CheckName("ReadyPhone", gate.TypeComputer); err == nil {
		t.Fatal("expected computer name check to reject existing phone name")
	}
	if code, raw := w.do('S', "POST", "/v1/internal/phones", []byte(`{"machine":"`+w.pc.App.ID+`","serial":"emu-1","name":"DupPhone"}`), "application/json"); code != http.StatusConflict || !strings.Contains(raw, `"phone_taken"`) {
		t.Fatalf("duplicate serial: want 409 phone_taken, got %d %s", code, raw)
	}

	// Rename-only PATCH executes zero adb commands and omits state.
	adb.calls.Store(0)
	var renamed api.Phone
	code, raw = w.do('S', "PATCH", "/v1/internal/phones/"+pReady.ID, []byte(`{"name":"Renamed"}`), "application/json")
	if code != http.StatusOK {
		t.Fatalf("rename phone: %d %s", code, raw)
	}
	mustJSON(code, raw, &renamed)
	if adb.calls.Load() != 0 || renamed.State != "" {
		t.Fatalf("rename should run 0 adb calls and omit state, got calls=%d state=%q", adb.calls.Load(), renamed.State)
	}

	// Unauthorized callers (N, G, A) trigger zero adb calls across all routes.
	adb.calls.Store(0)
	for _, caller := range []byte{'N', 'G', 'A'} {
		if code, _ := w.do(caller, "GET", "/v1/internal/phones", nil, ""); code != http.StatusOK && code != http.StatusForbidden {
			t.Fatalf("caller %c GET phones: %d", caller, code)
		}
		if code, _ := w.do(caller, "GET", "/v1/internal/phones/attached?machine="+w.pc.App.ID, nil, ""); code != http.StatusForbidden {
			t.Fatalf("caller %c GET attached: want 403, got %d", caller, code)
		}
		if code, _ := w.do(caller, "POST", "/v1/internal/phones", []byte(`{"machine":"`+w.pc.App.ID+`","serial":"x1","name":"Bad"}`), "application/json"); code != http.StatusForbidden {
			t.Fatalf("caller %c POST phones: want 403, got %d", caller, code)
		}
		if code, _ := w.do(caller, "PATCH", "/v1/internal/phones/"+pReady.ID, []byte(`{"name":"X"}`), "application/json"); code != http.StatusForbidden {
			t.Fatalf("caller %c PATCH phones: want 403, got %d", caller, code)
		}
		if code, _ := w.do(caller, "DELETE", "/v1/internal/phones/"+pReady.ID, nil, ""); code != http.StatusForbidden {
			t.Fatalf("caller %c DELETE phones: want 403, got %d", caller, code)
		}
	}
	if n := adb.calls.Load(); n != 0 {
		t.Fatalf("unauthorized requests ran %d adb commands, want 0", n)
	}

	// Computer roster admin (S) has manage=true, use=false before grant and cannot edit self.
	code, raw = w.do('S', "GET", "/v1/internal/phones", nil, "")
	var sList api.Phones
	mustJSON(code, raw, &sList)
	if len(sList.Phones) != 1 || sList.Phones[0].Use || !sList.Phones[0].Manage {
		t.Fatalf("computer roster admin should have manage=true, use=false: %+v", sList.Phones)
	}
	if code, _ := w.do('S', "PUT", grantPath(store.PhoneMachine(pReady.ID), w.l.s.personID(w.login('S'))), []byte(`{"bash":true}`), "application/json"); code != http.StatusForbidden {
		t.Fatalf("roster admin editing self on phone: want 403, got %d", code)
	}

	// Ineligible user (G) and wildcard rejected.
	if code, _ := w.do('S', "PUT", grantPath(store.PhoneMachine(pReady.ID), w.l.s.personID(w.login('G'))), []byte(`{"bash":true}`), "application/json"); code != http.StatusForbidden {
		t.Fatalf("adding ineligible guest to phone: want 403, got %d", code)
	}
	if code, _ := w.do('S', "PUT", grantPath(store.PhoneMachine(pReady.ID), w.l.s.self+"/*"), []byte(`{"bash":true}`), "application/json"); code != http.StatusForbidden && code != http.StatusUnprocessableEntity {
		t.Fatalf("adding wildcard to phone: want 403/422, got %d", code)
	}

	// Grant N -> visible; revoke N's computer bash -> hidden with 0 adb calls; restore -> visible again.
	nID := w.l.s.personID(w.login('N'))
	if code, raw := w.do('S', "PUT", grantPath(store.PhoneMachine(pReady.ID), nID), []byte(`{"bash":true}`), "application/json"); code != http.StatusOK {
		t.Fatalf("grant N on phone: %d %s", code, raw)
	}
	var list api.Phones
	code, raw = w.do('N', "GET", "/v1/internal/phones", nil, "")
	mustJSON(code, raw, &list)
	if len(list.Phones) != 1 || list.Phones[0].ID != pReady.ID {
		t.Fatalf("N should see granted phone: %+v", list.Phones)
	}
	if err := w.l.s.st.ChangeAccess(w.pc.App.ID, nID, w.l.s.personID(w.kumo), nil); err != nil {
		t.Fatal(err)
	}
	adb.calls.Store(0)
	list = api.Phones{}
	code, raw = w.do('N', "GET", "/v1/internal/phones", nil, "")
	mustJSON(code, raw, &list)
	if len(list.Phones) != 0 || adb.calls.Load() != 0 {
		t.Fatalf("revoked N should see 0 phones with 0 adb calls, got %d / %d", len(list.Phones), adb.calls.Load())
	}
	if code, _ := w.do('N', "GET", "/v1/internal/machines/"+store.PhoneMachine(pReady.ID)+"/access", nil, ""); code != http.StatusForbidden {
		t.Fatalf("revoked N reading phone access: want 403, got %d", code)
	}
	if err := w.l.s.st.ChangeAccess(w.pc.App.ID, nID, w.l.s.personID(w.kumo), &pcBash); err != nil {
		t.Fatal(err)
	}
	list = api.Phones{}
	code, raw = w.do('N', "GET", "/v1/internal/phones", nil, "")
	mustJSON(code, raw, &list)
	if len(list.Phones) != 1 || list.Phones[0].ID != pReady.ID {
		t.Fatalf("restored N should see granted phone again: %+v", list.Phones)
	}

	// Cross-node Link members on a host phone: L (bash) eligible and allowed; K (no bash) 403.
	lID := w.l.s.loginID(w.peer.App.ID, "mio")
	kID := w.l.s.loginID(w.peer.App.ID, "reader")
	lGrant := store.Access{Admin: true, Bash: true, All: true, Harness: []string{api.AllHarness}}
	kGrant := store.Access{Guilds: []int64{w.groupA}, Harness: []string{api.AllHarness}}
	if err := w.l.s.st.ChangeAccess("link:peerlink", lID, "", &lGrant); err != nil {
		t.Fatal(err)
	}
	if err := w.l.s.st.ChangeAccess("link:peerlink", kID, "", &kGrant); err != nil {
		t.Fatal(err)
	}
	var hostPhone api.Phone
	code, raw = w.do('M', "POST", "/v1/internal/phones", []byte(`{"machine":"host","serial":"host-ser-1","name":"HostPhone"}`), "application/json")
	if code != http.StatusOK {
		t.Fatalf("create host phone: %d %s", code, raw)
	}
	mustJSON(code, raw, &hostPhone)
	var hostAccess api.MachineAccess
	code, raw = w.do('M', "GET", "/v1/internal/machines/"+store.PhoneMachine(hostPhone.ID)+"/access", nil, "")
	mustJSON(code, raw, &hostAccess)
	hasL, hasK := false, false
	for _, e := range hostAccess.Eligible {
		if e == lID {
			hasL = true
		}
		if e == kID {
			hasK = true
		}
	}
	if !hasL || hasK {
		t.Fatalf("host phone eligible want L=true K=false, got %v", hostAccess.Eligible)
	}
	if code, raw := w.do('M', "PUT", grantPath(store.PhoneMachine(hostPhone.ID), lID), []byte(`{"bash":true}`), "application/json"); code != http.StatusOK {
		t.Fatalf("grant cross-node L on host phone: %d %s", code, raw)
	}
	if code, _ := w.do('M', "PUT", grantPath(store.PhoneMachine(hostPhone.ID), kID), []byte(`{"bash":true}`), "application/json"); code != http.StatusForbidden {
		t.Fatalf("grant restricted cross-node K on host phone: want 403, got %d", code)
	}
}

func TestPhoneFollowsComputerTransferAndDelete(t *testing.T) {
	w := newAccessWorld(t)
	if w.local == nil {
		w.local = map[byte]string{}
	}
	w.local['N'] = w.l.addGuest("pcuser")
	if err := w.l.s.setHostAccess(w.local['N'], store.Access{Bash: true, All: true, Harness: []string{}}); err != nil {
		t.Fatal(err)
	}
	w.l.s.adbExecFor = func(string) adbExec { return &fakeADB{} }

	if _, err := w.l.s.gate().SetOwner(w.pc.App.ID, w.kumo); err != nil {
		t.Fatal(err)
	}
	nID := w.l.s.personID(w.login('N'))
	pcBash := store.Access{Bash: true, All: true, Harness: []string{}}
	if err := w.l.s.st.ChangeAccess(w.pc.App.ID, nID, w.l.s.personID(w.kumo), &pcBash); err != nil {
		t.Fatal(err)
	}

	var p api.Phone
	code, raw := w.do('M', "POST", "/v1/internal/phones", []byte(`{"machine":"`+w.pc.App.ID+`","serial":"ser-1","name":"TransferMe"}`), "application/json")
	if code != http.StatusOK {
		t.Fatalf("create phone: %d %s", code, raw)
	}
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	if code, raw := w.do('M', "PUT", grantPath(store.PhoneMachine(p.ID), nID), []byte(`{"bash":true}`), "application/json"); code != http.StatusOK {
		t.Fatalf("grant phone: %d %s", code, raw)
	}
	if code, _ := w.do('M', "PUT", "/v1/internal/machines/"+store.PhoneMachine(p.ID)+"/master", []byte(`{"who":"`+nID+`"}`), "application/json"); code != http.StatusBadRequest {
		t.Fatalf("phone master transfer: want 400, got %d", code)
	}
	if code, raw := w.do('M', "PUT", "/v1/internal/machines/"+w.pc.App.ID+"/master", []byte(`{"who":"`+nID+`"}`), "application/json"); code != http.StatusOK {
		t.Fatalf("computer transfer: %d %s", code, raw)
	}
	pa, err := w.l.s.st.AccessList(store.PhoneMachine(p.ID))
	if err != nil {
		t.Fatal(err)
	}
	if pa.Master != nID || len(pa.Users) != 0 {
		t.Fatalf("after transfer: phone master=%q users=%v, want %q and empty", pa.Master, pa.Users, nID)
	}
	if code, raw := w.do('N', "DELETE", "/v1/internal/apps/"+w.pc.App.ID, nil, ""); code != http.StatusOK {
		t.Fatalf("delete computer: %d %s", code, raw)
	}
	if _, err := w.l.s.st.Phone(p.ID); err == nil {
		t.Fatal("expected phone to be deleted with its computer")
	}
	pa, err = w.l.s.st.AccessList(store.PhoneMachine(p.ID))
	if err != nil {
		t.Fatal(err)
	}
	if len(pa.Users) != 0 || pa.Master != "" {
		t.Fatalf("expected phone roster cleared after computer delete, got %+v", pa)
	}
}

func TestADBCommonFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX host fallback test")
	}
	dir := t.TempDir()
	binDir := filepath.Join(dir, "Android", "Sdk", "platform-tools")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	adbBin := filepath.Join(binDir, "adb")
	if err := os.WriteFile(adbBin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", dir)
	got, err := resolveHostADB("")
	if err != nil || got != adbBin {
		t.Fatalf("auto fallback: got (%q, %v), want (%q, nil)", got, err, adbBin)
	}
	if _, err := resolveHostADB(filepath.Join(dir, "missing-adb")); !errors.Is(err, errNoADB) {
		t.Fatalf("explicit missing path: got %v, want errNoADB", err)
	}
	if sh := remoteADBLine("linux", "", "shell", "echo a'b c"); !strings.Contains(sh, `"$HOME/"'Android/Sdk/platform-tools/adb'`) || !strings.Contains(sh, `'echo a'\''b c'`) {
		t.Fatalf("unexpected posix line: %s", sh)
	}
	if ps := remoteADBLine("windows", "", "shell", "echo a'b c"); !strings.Contains(ps, "Test-Path -LiteralPath $x -PathType Leaf") || !strings.Contains(ps, "'echo a''b c'") {
		t.Fatalf("unexpected ps line: %s", ps)
	}
	if shExp := remoteADBLine("linux", "/opt/my dir/it's/adb", "devices"); !strings.Contains(shExp, `'/opt/my dir/it'\''s/adb'`) || strings.Contains(shExp, "$HOME") {
		t.Fatalf("unexpected explicit posix line: %s", shExp)
	}
	if psExp := remoteADBLine("windows", `C:\my dir\it's\adb.exe`, "devices"); !strings.Contains(psExp, `'C:\my dir\it''s\adb.exe'`) || strings.Contains(psExp, "LOCALAPPDATA") {
		t.Fatalf("unexpected explicit ps line: %s", psExp)
	}
}
