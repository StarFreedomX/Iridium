package codex

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/kumoSleeping/iridium/internal/agent"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
)

// The system prompt's sections Iridium sends again (a resumed thread keeps its first
// developerInstructions) go as a developer message of the thread, thread/inject_items, and the
// turn without them; a Codex that refuses inject_items gets them in the turn, marked reference.
func TestPromptAsDeveloper(t *testing.T) {
	const prompt = "<prompt-now note=\"reference\">\n<rules>\nnew rules\n</rules>\n</prompt-now>"
	text := "<iridium>\n<changed reason=\"why\"></changed>\n" + prompt + "\n</iridium>\n<channel id=\"c1\">\n<message id=\"1\"><author name=\"kumo\"/>hi</message>\n</channel>"
	for _, c := range []struct {
		name   string
		refuse bool
		turn   string
	}{
		{"inject", false, strings.Replace(text, "\n"+prompt, "", 1)},
		{"refused", true, text},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := New(Options{Logf: t.Logf})
			var mu sync.Mutex
			var frames []map[string]any
			d.Attach(func(line []byte) error {
				var m map[string]any
				if err := json.Unmarshal(line, &m); err != nil {
					t.Fatal(err)
				}
				mu.Lock()
				frames = append(frames, m)
				mu.Unlock()
				if m["method"] == "thread/inject_items" {
					answer := `{"id":"` + m["id"].(string) + `","result":{}}`
					if c.refuse {
						answer = `{"id":"` + m["id"].(string) + `","error":{"code":-32601,"message":"unknown method"}}`
					}
					go d.Feed([]byte(answer), false)
				}
				return nil
			}, 1)
			d.mu.Lock()
			d.thread = "th1"
			d.mu.Unlock()
			if err := d.Send(context.Background(), agent.Message{ID: "in1", Text: assemble.Input(text)}); err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(frames) != 2 || frames[0]["method"] != "thread/inject_items" || frames[1]["method"] != "turn/start" {
				t.Fatalf("frames: %v", frames)
			}
			p := frames[0]["params"].(map[string]any)
			item := p["items"].([]any)[0].(map[string]any)
			content := item["content"].([]any)[0].(map[string]any)
			if p["threadId"] != "th1" || item["role"] != "developer" || content["text"] != prompt {
				t.Errorf("inject: %v", p)
			}
			input := frames[1]["params"].(map[string]any)["input"].([]any)[0].(map[string]any)
			if input["text"] != c.turn {
				t.Errorf("turn:\n%s\nwant\n%s", input["text"], c.turn)
			}
		})
	}
	// Nothing to take: the turn alone.
	d := New(Options{Logf: t.Logf})
	var n int
	d.Attach(func(line []byte) error { n++; return nil }, 1)
	d.mu.Lock()
	d.thread = "th1"
	d.mu.Unlock()
	if err := d.Send(context.Background(), agent.Message{ID: "in2", Text: assemble.Input("<channel id=\"c1\">\n</channel>")}); err != nil || n != 1 {
		t.Errorf("%v, %d frames", err, n)
	}
}
