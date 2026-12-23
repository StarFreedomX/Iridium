package desktop

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// A page that hangs holds up neither who replies to it nor another page's replies, which come in
// order; running again, it gets what was said last, not all that was said meanwhile.
func TestReplyQueueOfAHungPage(t *testing.T) {
	hung, well := &mygo.Page{}, &mygo.Page{}
	started, goOn := make(chan struct{}), make(chan struct{})
	var start sync.Once
	wellGot, hungGot := make(chan string, 8), make(chan string, 1000)
	var q replyQueue
	q.evalFn = func(p *mygo.Page, js string) {
		if p == well {
			wellGot <- js
			return
		}
		start.Do(func() { close(started) })
		<-goOn
		hungGot <- js
	}
	within := func(what string, c <-chan struct{}) {
		t.Helper()
		select {
		case <-c:
		case <-time.After(10 * time.Second):
			t.Fatal(what)
		}
	}
	next := func(c <-chan string) string {
		t.Helper()
		select {
		case js := <-c:
			return js
		case <-time.After(10 * time.Second):
			t.Fatal("no reply came")
			return ""
		}
	}

	q.send(hung, map[string]int{"n": 0})
	within("the hung page was never replied to", started)
	const sent = 4 * perPageReplyCap
	flooded := make(chan struct{})
	go func() {
		defer close(flooded)
		for i := range sent {
			q.send(hung, map[string]int{"n": i + 1})
		}
	}()
	within("a hung page holds up who replies to it", flooded)

	steps := []string{"one", "two", "three"}
	for _, s := range steps {
		q.send(well, map[string]string{"step": s})
	}
	for _, s := range steps {
		if js := next(wellGot); !strings.Contains(js, `"`+s+`"`) {
			t.Fatalf("the other page got %s, not %s", js, s)
		}
	}

	close(goOn)
	var got []string
	for last := fmt.Sprintf(`"n":%d}`, sent); !slices.ContainsFunc(got, func(js string) bool { return strings.Contains(js, last) }); {
		got = append(got, next(hungGot))
	}
	if len(got) >= sent {
		t.Fatalf("all %d kept for a hung page", len(got))
	}
}
