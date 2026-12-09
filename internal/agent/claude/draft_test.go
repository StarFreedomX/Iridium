package claude

import (
	"reflect"
	"strings"
	"testing"

	"github.com/kumoSleeping/iridium/internal/agent"
)

// Lines of a message as 2.1.337 wrote them (2026-12-09, shortened): a thought, words streamed, the
// words' frame, then a call.
const (
	lnStart   = `{"type":"stream_event","event":{"type":"message_start","message":{"model":"claude-opus-5-5","id":"msg_A","type":"message","role":"assistant","content":[]}},"parent_tool_use_id":null}`
	lnThought = `{"type":"assistant","message":{"model":"claude-opus-5-5","id":"msg_A","type":"message","role":"assistant","content":[{"type":"thinking","thinking":"","signature":"x"}]},"parent_tool_use_id":null}`
	lnStop0   = `{"type":"stream_event","event":{"type":"content_block_stop","index":0},"parent_tool_use_id":null}`
	lnText    = `{"type":"stream_event","event":{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}},"parent_tool_use_id":null}`
	lnDelta1  = `{"type":"stream_event","event":{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"那"}},"parent_tool_use_id":null}`
	lnDelta2  = `{"type":"stream_event","event":{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"边已经跑了一个多小时。"}},"parent_tool_use_id":null}`
	lnWords   = `{"type":"assistant","message":{"model":"claude-opus-5-5","id":"msg_A","type":"message","role":"assistant","content":[{"type":"text","text":"那边已经跑了一个多小时。"}]},"parent_tool_use_id":null}`
	lnStop1   = `{"type":"stream_event","event":{"type":"content_block_stop","index":1},"parent_tool_use_id":null}`
	lnTool    = `{"type":"stream_event","event":{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_1","name":"Bash","input":{}}},"parent_tool_use_id":null}`
	lnCall    = `{"type":"assistant","message":{"model":"claude-opus-5-5","id":"msg_A","type":"message","role":"assistant","content":[{"type":"tool_use","id":"toolu_1","name":"Bash","input":{"command":"sleep 1"}}]},"parent_tool_use_id":null}`
	lnStop2   = `{"type":"stream_event","event":{"type":"content_block_stop","index":2},"parent_tool_use_id":null}`
	lnRestart = `{"type":"stream_event","event":{"type":"message_start","message":{"model":"claude-opus-5-5","id":"msg_B","type":"message","role":"assistant","content":[]}},"parent_tool_use_id":null}`
	lnTool0   = `{"type":"stream_event","event":{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"Bash","input":{}}},"parent_tool_use_id":null}`
	lnCallB   = `{"type":"assistant","message":{"model":"claude-opus-5-5","id":"msg_B","type":"message","role":"assistant","content":[{"type":"tool_use","id":"toolu_1","name":"Bash","input":{"command":"sleep 1"}}]},"parent_tool_use_id":null}`
	lnStopB   = `{"type":"stream_event","event":{"type":"content_block_stop","index":0},"parent_tool_use_id":null}`
)

// told is what the driver tells of lines, the words' events with their text.
func told(lines ...string) []string {
	var out []string
	d := New(Options{Emit: func(e agent.Event) {
		switch e := e.(type) {
		case agent.TextDelta:
			out = append(out, "delta:"+e.Text)
		case agent.MessageDone:
			out = append(out, "done:"+e.Text)
		case agent.TextDropped:
			out = append(out, "dropped")
		case agent.ToolStart:
			out = append(out, "tool:"+e.Name)
		case agent.ProtocolError:
			out = append(out, "error:"+e.Reason)
		}
	}})
	for _, l := range lines {
		d.Feed([]byte(l), false)
	}
	return out
}

// A message's words are told whole once, before its call, however their frame came: as it
// should; written twice on one line, the first copy cut off (2026-12-09: "那" left being written
// over a long Bash call); or not at all; or after the block's stop. Words cut off by the message
// begun again are dropped.
func TestDraftEndsWhole(t *testing.T) {
	words := "那边已经跑了一个多小时。"
	whole := []string{"delta:那", "delta:边已经跑了一个多小时。", "done:" + words, "tool:Bash"}
	cut := lnWords[:strings.Index(lnWords, "跑了")] // the copy cut off
	for name, c := range map[string]struct {
		lines []string
		want  []string
	}{
		"framed":  {[]string{lnStart, lnThought, lnStop0, lnText, lnDelta1, lnDelta2, lnWords, lnStop1, lnTool, lnCall, lnStop2}, whole},
		"glued":   {[]string{lnStart, lnThought, lnStop0, lnText, lnDelta1, lnDelta2, cut + lnWords, lnStop1, lnTool, lnCall, lnStop2}, whole},
		"lost":    {[]string{lnStart, lnThought, lnStop0, lnText, lnDelta1, lnDelta2, cut, lnStop1, lnTool, lnCall, lnStop2}, []string{"delta:那", "delta:边已经跑了一个多小时。", "error:bad_line", "done:" + words, "tool:Bash"}},
		"late":    {[]string{lnStart, lnThought, lnStop0, lnText, lnDelta1, lnDelta2, lnStop1, lnWords, lnTool, lnCall, lnStop2}, whole},
		"no stop": {[]string{lnStart, lnText, lnDelta1, lnDelta2, lnCall}, whole},
		"cut":     {[]string{lnStart, lnText, lnDelta1, lnRestart, lnTool0, lnCallB, lnStopB}, []string{"delta:那", "dropped", "tool:Bash"}},
	} {
		if got := told(c.lines...); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// The same words said again in a later message are told again.
func TestDraftSameWordsAgain(t *testing.T) {
	once := []string{lnStart, lnText, lnDelta1, lnDelta2, lnStop1, lnTool, lnCall, lnStop2}
	got := told(append(once, once...)...)
	n := 0
	for _, g := range got {
		if strings.HasPrefix(g, "done:") {
			n++
		}
	}
	if n != 2 {
		t.Errorf("told whole %d times: %q", n, got)
	}
}
