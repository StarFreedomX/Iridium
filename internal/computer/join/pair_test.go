package join

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
)

// A computer asks as one: its system, agents, home and computer's hash (decision 17: its home is
// its scope; one on the host carries no agents). By a card when an agent asked for the join; by
// a join code with no card, the code spent once answered, taken or not; with neither, nothing is
// asked at all.
func TestPairComputer(t *testing.T) {
	pairPoll = 10 * time.Millisecond
	var asked api.PairRequest
	posts, bad := 0, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts++
			asked = api.PairRequest{}
			json.NewDecoder(r.Body).Decode(&asked)
			switch {
			case bad:
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(api.Error{Code: "bad_code", Message: "used"})
			case asked.JoinCode != "":
				json.NewEncoder(w).Encode(api.Pairing{Request: "r2"})
			default:
				json.NewEncoder(w).Encode(api.Pairing{Code: "1234", Request: "r1"})
			}
			return
		}
		json.NewEncoder(w).Encode(api.PairState{Status: "allowed", Token: "ir_x"})
	}))
	defer srv.Close()
	var out bytes.Buffer
	o := Options{URL: srv.URL, Name: "pc", Out: &out, Logf: t.Logf}
	if _, err := o.pair(context.Background()); !errors.Is(err, ErrNoCode) || posts != 0 {
		t.Fatalf("no code, no card: %v, %d asked", err, posts)
	}
	o.Card = true
	if tok, err := o.pair(context.Background()); err != nil || tok != "ir_x" {
		t.Fatal(tok, err)
	}
	home, _ := os.UserHomeDir()
	if asked.Type != "computer" || asked.Home != home || asked.MachineID != "" || len(asked.Agents) != 0 || asked.JoinCode != "" {
		t.Fatalf("asked as %+v", asked)
	}
	if !strings.Contains(out.String(), "1234") {
		t.Fatalf("the card's code not said: %q", out.String())
	}
	// By a join code: sent, nothing to match said, the code spent.
	out.Reset()
	done := 0
	o = Options{URL: srv.URL, Name: "pc", Out: &out, Logf: t.Logf, Code: "THECODE", CodeDone: func() { done++ }}
	if tok, err := o.pair(context.Background()); err != nil || tok != "ir_x" {
		t.Fatal(tok, err)
	}
	if asked.JoinCode != "THECODE" || done != 1 || o.Code != "" || strings.Contains(out.String(), "配对码") {
		t.Fatalf("by a code: asked %q, done %d, left %q, said %q", asked.JoinCode, done, o.Code, out.String())
	}
	// A code that is none: told so, spent all the same, no card raised in its place.
	bad, o.Code = true, "USED"
	before := posts
	if _, err := o.pair(context.Background()); !errors.Is(err, ErrBadCode) || done != 2 || o.Code != "" || posts != before+1 {
		t.Fatalf("a bad code: %v, done %d, left %q, asked %d", err, done, o.Code, posts-before)
	}
}

// A name the Iridium has already (409 name_taken): the join stops at once, asks nothing more, and
// keeps its join code for another name.
func TestPairNameTaken(t *testing.T) {
	posts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts++
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(api.Error{Code: "name_taken", Message: "taken", NameError: "taken"})
	}))
	defer srv.Close()
	spent := false
	o := Options{URL: srv.URL, Name: "box", Code: "C0DE", CodeDone: func() { spent = true }}
	if _, err := o.pair(context.Background()); !errors.Is(err, ErrNameTaken) || posts != 1 || spent || o.Code != "C0DE" {
		t.Fatalf("pair: %v, %d asks, code spent %v", err, posts, spent)
	}
}

// Paired, a computer renames itself there by its TOKEN: the name it has there; taken, ErrNameTaken.
func TestRename(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]string
		_ = json.NewDecoder(r.Body).Decode(&m)
		auth = r.Header.Get("Authorization")
		if r.Method != http.MethodPut || r.URL.Path != "/v1/internal/exec/name" {
			http.NotFound(w, r)
			return
		}
		if m["name"] == "taken" {
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(api.Error{Code: "name_taken"})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"name": m["name"]})
	}))
	defer srv.Close()
	base := t.TempDir()
	if _, err := Rename(context.Background(), base, srv.URL, "box"); err == nil {
		t.Fatal("renamed with no TOKEN")
	}
	o := Options{URL: srv.URL, Base: base}
	if err := os.MkdirAll(o.tokenDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(o.tokenFile(), []byte("ir_tok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := Rename(context.Background(), base, srv.URL, "box"); err != nil || got != "box" || auth != "Bearer ir_tok" {
		t.Fatalf("renamed: %q %v %q", got, err, auth)
	}
	if _, err := Rename(context.Background(), base, srv.URL, "taken"); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("taken: %v", err)
	}
}
