package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type row struct {
	ID   string `json:"id"`
	Last string `json:"last,omitempty"`
}

// apply does to was what the page does with a "state" event (web/src/stream.ts); whole: it was one.
func apply(t *testing.T, was []row, event []byte) (now []row, whole bool) {
	t.Helper()
	var e struct {
		Key   string
		Value []row
		Rows  *struct {
			Set []struct {
				At  int
				Row row
			}
			Gone []string
		}
	}
	if err := json.Unmarshal(event, &e); err != nil || e.Key != "live" {
		t.Fatalf("%s: %v", event, err)
	}
	if e.Rows == nil {
		return e.Value, true
	}
	out := map[string]bool{}
	for _, id := range e.Rows.Gone {
		out[id] = true
	}
	for _, s := range e.Rows.Set {
		out[s.Row.ID] = true
	}
	now = slices.DeleteFunc(slices.Clone(was), func(r row) bool { return out[r.ID] })
	for _, s := range e.Rows.Set {
		now = slices.Insert(now, s.At, s.Row)
	}
	return now, false
}

func rowsSub() *Sub {
	s := New().Subscribe([]string{"live"})
	s.Rows = func(key string) bool { return key == "live" }
	return s
}

func TestRowsAfterTheFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := New()
		s := h.Subscribe([]string{"live"})
		defer s.Close()
		s.Rows = func(key string) bool { return key == "live" }
		// What the stream is sent as key becomes v, "" for nothing.
		send := func(key string, v any) (sent string) {
			h.Set(key, v)
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			nothing := func() {}
			_ = s.Run(ctx, func(_ string, data []byte) error { sent += string(data); return nil }, func() error { return nil }, nothing)
			return sent
		}
		list := []row{{"a", ""}, {"b", ""}, {"c", ""}, {"d", ""}}
		if got := send("live", list); !strings.HasPrefix(got, `{"key":"live","value":[`) {
			t.Fatalf("first: %s", got)
		}
		if got := send("live", list); got != "" {
			t.Fatalf("nothing changed: %s", got)
		}
		for _, c := range []struct {
			now  []row
			want string
		}{
			{[]row{{"d", "hi"}, {"a", ""}, {"b", ""}, {"c", ""}}, `{"key":"live","rows":{"set":[{"at":0,"row":{"id":"d","last":"hi"}}]}}`},
			{[]row{{"d", "hi"}, {"a", ""}, {"c", ""}}, `{"key":"live","rows":{"gone":["b"]}}`},
			// Those that did not change in another order, or more changed than not: whole.
			{[]row{{"a", ""}, {"d", "hi"}, {"c", ""}}, `{"key":"live","value":[{"id":"a"},{"id":"d","last":"hi"},{"id":"c"}]}`},
			{[]row{{"a", "1"}, {"d", "2"}, {"c", ""}}, `{"key":"live","value":[{"id":"a","last":"1"},{"id":"d","last":"2"},{"id":"c"}]}`},
			// None left.
			{[]row{}, `{"key":"live","rows":{"gone":["a","d","c"]}}`},
		} {
			if got := send("live", c.now); got != c.want {
				t.Fatalf("got %s\nwant %s", got, c.want)
			}
		}
		// No list: as it is; the next list whole.
		if got := send("live", nil); got != `{"key":"live","value":null}` {
			t.Fatal(got)
		}
		if got := send("live", list[:1]); got != `{"key":"live","value":[{"id":"a"}]}` {
			t.Fatal(got)
		}
		// Left and asked for again: the page dropped it, whole.
		s.SetKeys(nil)
		s.SetKeys([]string{"live"})
		if got := send("live", list[:1]); got != `{"key":"live","value":[{"id":"a"}]}` {
			t.Fatal(got)
		}
		// Another state goes whole each time.
		s.SetKeys([]string{"guilds"})
		for _, v := range [][]row{{}, {{"g", ""}}, {{"g", ""}, {"h", ""}}} {
			b, _ := json.Marshal(v)
			if got := send("guilds", v); got != `{"key":"guilds","value":`+string(b)+`}` {
				t.Fatal(got)
			}
		}
	})
}

// Whatever happens to a list, what the page makes of the changes is the list.
func TestRowsMakeTheList(t *testing.T) {
	s := rowsSub()
	var list, page []row
	wholes := 0
	for i := range 2000 {
		for range rand.IntN(3) {
			at := rand.IntN(len(list) + 1)
			switch op := rand.IntN(5); {
			case op == 0 || at == len(list):
				list = slices.Insert(list, at, row{ID: fmt.Sprint("n", i, "-", rand.Uint32())})
			case op == 1:
				list = slices.Delete(list, at, at+1)
			case op == 2: // moved, as it was
				r := list[at]
				list = slices.Insert(slices.Delete(list, at, at+1), rand.IntN(len(list)), r)
			default: // said something: first, or where it is
				r := row{list[at].ID, fmt.Sprint(i)}
				list = slices.Delete(list, at, at+1)
				list = slices.Insert(list, rand.IntN(2)*at, r)
			}
		}
		if list == nil {
			list = []row{}
		}
		b, _ := json.Marshal(list)
		if e := s.stateFor("live", b); e != nil {
			var whole bool
			if page, whole = apply(t, page, e); whole {
				wholes++
			}
		}
		if !slices.Equal(page, list) {
			t.Fatalf("step %d: page %v\nlist %v", i, page, list)
		}
	}
	if wholes == 0 || wholes > 1000 {
		t.Fatalf("%d of 2000 sent whole", wholes)
	}
}
