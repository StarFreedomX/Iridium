package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kumoSleeping/iridium/internal/agent"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
)

// The recordings in testdata are Rhodium's (test/fixtures/codex, codex-cli 0.162.1): in.log is
// what Rhodium's probe wrote, each line after out.log's length at the time; out.log is what Codex
// said. The probe is not this driver, so a replay plays Codex: it feeds out.log, does what made
// each in.log line (a message, an interrupt, an answer), and checks the frame the driver writes
// against the probe's where they must agree, with the probe's request ids mapped to the driver's.
// What the driver asks that the probe did not (model/list, account/usage/read) is answered here.
// model-list.json is model/list's answer from the handshake recording.

const prompt = "use ir\n"

type inLine struct {
	at  int64
	msg map[string]any
}

type harness struct {
	t      *testing.T
	d      *Driver
	mu     sync.Mutex
	events []agent.Event
	writes chan map[string]any
	ids    map[string]string // the probe's request ids to the driver's
	skip   map[string]bool   // the probe's requests the driver has no part in: their answers are dropped
	ops    sync.WaitGroup
	result map[string]any
	frames map[string][]map[string]any // what the driver wrote, by method
	thread string
}

type opts struct {
	mode, model string
	resume      string // a thread to resume
}

func replay(t *testing.T, name string, o opts) *harness {
	t.Helper()
	dir := filepath.Join("testdata", name)
	ins := readIn(t, filepath.Join(dir, "in.log"))
	out, err := os.ReadFile(filepath.Join(dir, "out.log"))
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, writes: make(chan map[string]any, 64), ids: map[string]string{}, skip: map[string]bool{}, result: map[string]any{}, frames: map[string][]map[string]any{}}
	h.d = New(Options{Emit: h.record, IDPrefix: "ir-test-", Logf: t.Logf})
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\n"), 0o755)
	pf := filepath.Join(bin, "prompt.md")
	os.WriteFile(pf, []byte(prompt), 0o600)
	if _, err := h.d.Spawn(agent.SpawnOptions{Session: "s1", Cwd: "/w", Env: []string{"PATH=" + bin, "CODEX_HOME=" + bin}, Program: "codex", SystemPromptFile: pf, Model: o.model, Mode: o.mode, Resume: o.resume != "", AgentSession: o.resume}); err != nil {
		t.Fatal(err)
	}
	h.d.Attach(h.write, 1)

	var off int64
	feedUntil := func(at int64) {
		// Only whole lines before at: a few recordings' offsets fall inside a line.
		for off < int64(len(out)) {
			i := bytes.IndexByte(out[off:], '\n')
			if off+int64(i)+1 > at {
				return
			}
			line := out[off : off+int64(i)]
			off += int64(i) + 1
			if l, ok := h.mapAnswer(line); ok {
				h.d.Feed(l, false)
			}
		}
	}
	for _, in := range ins {
		feedUntil(in.at)
		h.act(in.msg)
	}
	feedUntil(int64(len(out)))
	h.ops.Wait()
	// Nothing more was written: the answer to a request made now is the next write.
	h.d.Feed([]byte(`{"id":"last","method":"test/last"}`), false)
	if got := h.next(""); got["id"] != "last" {
		t.Fatalf("an extra write: %v", got)
	}
	return h
}

func readIn(t *testing.T, path string) []inLine {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var ins []inLine
	for _, l := range bytes.Split(bytes.TrimSuffix(b, []byte("\n")), []byte("\n")) {
		n, rest, _ := bytes.Cut(l, []byte(" "))
		at, err := strconv.ParseInt(string(n), 10, 64)
		var m map[string]any
		if err != nil || json.Unmarshal(rest, &m) != nil {
			t.Fatalf("in.log: %q", l)
		}
		ins = append(ins, inLine{at, m})
	}
	return ins
}

func idOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// mapAnswer rewrites an answer to a probe's request to the driver's id; false: drop it.
func (h *harness) mapAnswer(line []byte) ([]byte, bool) {
	var m map[string]any
	if json.Unmarshal(line, &m) != nil || m["method"] != nil || m["id"] == nil {
		return line, true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	pid := idOf(m["id"])
	if h.skip[pid] {
		return nil, false
	}
	did, ok := h.ids[pid]
	if !ok {
		h.t.Fatalf("an answer to %s, which the driver never asked", pid)
	}
	m["id"] = did
	b, _ := json.Marshal(m)
	return b, true
}

// write is the driver's Writer: what the probe never asked is answered at once; the rest goes to
// act, which matches it to an in.log line.
func (h *harness) write(line []byte) error {
	var m map[string]any
	if err := json.Unmarshal(line, &m); err != nil {
		h.t.Errorf("the driver wrote %q", line)
		return nil
	}
	method, _ := m["method"].(string)
	h.mu.Lock()
	h.frames[method] = append(h.frames[method], m)
	h.mu.Unlock()
	switch method {
	case "model/list":
		models, _ := os.ReadFile("testdata/model-list.json")
		go h.d.Feed([]byte(fmt.Sprintf(`{"id":%q,"result":%s}`, m["id"], models)), false)
		return nil
	case "account/usage/read":
		go h.d.Feed([]byte(fmt.Sprintf(`{"id":%q,"error":{"code":-32601,"message":"unknown method"}}`, m["id"])), false)
		return nil
	}
	h.writes <- m
	return nil
}

func (h *harness) record(e agent.Event) {
	h.mu.Lock()
	h.events = append(h.events, e)
	h.mu.Unlock()
}

func (h *harness) next(want string) map[string]any {
	h.t.Helper()
	select {
	case got := <-h.writes:
		if want != "" && got["method"] != want {
			h.t.Fatalf("wrote %v, want a %s", got, want)
		}
		return got
	case <-time.After(15 * time.Second):
		h.t.Fatalf("the driver wrote nothing; want %s", want)
	}
	return nil
}

func (h *harness) mapID(probe, got map[string]any) {
	h.mu.Lock()
	h.ids[idOf(probe["id"])] = idOf(got["id"])[1 : len(idOf(got["id"]))-1]
	h.mu.Unlock()
}

func params(m map[string]any) map[string]any { p, _ := m["params"].(map[string]any); return p }

// act does what wrote the probe's line and checks the driver's frame.
func (h *harness) act(probe map[string]any) {
	h.t.Helper()
	ctx := context.Background()
	method, _ := probe["method"].(string)
	pp := params(probe)
	switch method {
	case "initialize":
		got := h.next("initialize")
		h.mapID(probe, got)
		p := params(got)
		ci := p["clientInfo"].(map[string]any)
		caps := p["capabilities"].(map[string]any)
		if ci["name"] != "iridium" || caps["experimentalApi"] != false || !slices.Contains(caps["optOutNotificationMethods"].([]any), any("item/commandExecution/outputDelta")) {
			h.t.Errorf("initialize: %v", p)
		}
	case "initialized":
		h.next("initialized")
	case "thread/start", "thread/resume":
		got := h.next(method)
		h.mapID(probe, got)
		p := params(got)
		if p["cwd"] != "/w" || p["sandbox"] != "danger-full-access" || p["developerInstructions"] != prompt || !reflect.DeepEqual(p["approvalPolicy"], policyJSON(h.d.mode)) {
			h.t.Errorf("%s: %v", method, p)
		}
		cfg, _ := p["config"].(map[string]any)
		servers, _ := cfg["mcp_servers"].(map[string]any)
		irSrv, _ := servers["ir"].(map[string]any)
		if irSrv == nil || irSrv["command"] != "ir" {
			h.t.Errorf("%s: missing ir MCP config: %v", method, p["config"])
		}
		if method == "thread/resume" && (p["threadId"] != pp["threadId"] || p["excludeTurns"] != true) {
			h.t.Errorf("resume: %v", p)
		}
	case "turn/start", "turn/steer":
		input := pp["input"].([]any)[0].(map[string]any)
		id, _ := pp["clientUserMessageId"].(string)
		if id == "" {
			id = fmt.Sprintf("input-%v", probe["id"])
		}
		h.op("send", func() (any, error) {
			return nil, h.d.Send(ctx, agent.Message{ID: id, Text: assemble.Input(input["text"].(string)), Human: true})
		})
		got := h.next("turn/start")
		h.mapID(probe, got)
		p := params(got)
		h.thread = pp["threadId"].(string)
		if got["id"] != id || p["threadId"] != pp["threadId"] || p["clientUserMessageId"] != id || !reflect.DeepEqual(p["input"], pp["input"]) ||
			!reflect.DeepEqual(p["sandboxPolicy"], map[string]any{"type": "dangerFullAccess"}) || !reflect.DeepEqual(p["approvalPolicy"], policyJSON(h.d.mode)) {
			h.t.Errorf("turn/start\n  %v\nprobe\n  %v", got, probe)
		}
	case "turn/interrupt":
		h.op("interrupt", func() (any, error) { return nil, h.d.Interrupt(ctx) })
		got := h.next("turn/interrupt")
		h.mapID(probe, got)
		if !reflect.DeepEqual(params(got), pp) {
			h.t.Errorf("interrupt %v, probe %v", got, probe)
		}
	case "thread/compact/start":
		h.op("compact", func() (any, error) {
			return nil, h.d.Send(ctx, agent.Message{ID: "compact-1", Text: assemble.Input("/compact")})
		})
		got := h.next("thread/compact/start")
		h.mapID(probe, got)
		if !reflect.DeepEqual(params(got), pp) {
			h.t.Errorf("compact %v, probe %v", got, probe)
		}
	case "account/rateLimits/read":
		h.op("quota", func() (any, error) { return h.d.Quota(ctx) })
		got := h.next("account/rateLimits/read")
		h.mapID(probe, got)
	case "":
		// An answer to Codex's request: yours, if the driver put it to you; else its own.
		rid := idOf(probe["id"])
		res := probe["result"].(map[string]any)
		allow := res["decision"] == "accept" || res["action"] == "accept"
		h.mu.Lock()
		open := false
		for _, e := range h.events {
			if a, ok := e.(agent.AskOpen); ok && a.Ask.RequestID == rid {
				open = true
			}
		}
		h.mu.Unlock()
		if open {
			if err := h.d.Answer(ctx, api.Answer{RequestID: rid, Allow: allow}); err != nil {
				return // withdrawn before the probe's answer: nothing to write
			}
		}
		got := h.next("")
		if idOf(got["id"]) != rid || !reflect.DeepEqual(got["result"], probe["result"]) {
			h.t.Errorf("answered %v, probe %v", got, probe)
		}
	default:
		h.mu.Lock()
		h.skip[idOf(probe["id"])] = true
		h.mu.Unlock()
	}
}

func policyJSON(mode string) any {
	b, _ := json.Marshal(policy(mode))
	var v any
	_ = json.Unmarshal(b, &v)
	return v
}

func (h *harness) op(name string, f func() (any, error)) {
	h.ops.Add(1)
	go func() {
		defer h.ops.Done()
		v, err := f()
		if err != nil {
			h.t.Errorf("%s: %v", name, err)
		}
		h.mu.Lock()
		h.result[name] = v
		h.mu.Unlock()
	}()
}

func (h *harness) kinds() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for _, e := range h.events {
		s := fmt.Sprintf("%T", e)[len("agent."):]
		switch e := e.(type) {
		case agent.StateChange:
			s += ":" + string(e.State)
		case agent.TextDelta:
			if len(out) > 0 && out[len(out)-1] == "TextDelta" {
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

func find[T agent.Event](h *harness) []T {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []T
	for _, e := range h.events {
		if v, ok := e.(T); ok {
			out = append(out, v)
		}
	}
	return out
}

// total is what the parts of a turn's use come to, as of the last.
func total(us []agent.TurnUsage) agent.TurnUsage {
	var t agent.TurnUsage
	for _, u := range us {
		u.Tokens = agent.Tokens{Input: t.Tokens.Input + u.Tokens.Input, Output: t.Tokens.Output + u.Tokens.Output, CacheRead: t.Tokens.CacheRead + u.Tokens.CacheRead, CacheWrite: t.Tokens.CacheWrite + u.Tokens.CacheWrite}
		t = u
	}
	return t
}

func TestTurn(t *testing.T) {
	h := replay(t, "turn", opts{mode: "auto", model: "gpt-6-luna:low"})
	want := []string{"Started", "Hello", "TurnStart", "StateChange:running", "ToolStart", "ToolDone", "TurnUsage", "ToolStart", "ToolDone", "TurnUsage", "TextDelta", "MessageDone", "TurnUsage", "StateChange:idle", "TurnEnd"}
	if got := h.kinds(); !reflect.DeepEqual(got, want) {
		t.Fatalf("events\n  %v\nwant\n  %v", got, want)
	}
	// The effort it runs at: the one picked, over thread/start's reasoningEffort (high).
	if s := find[agent.Started](h)[0]; s.Session != "00000000-0000-7000-8000-8d5c554c3185" || s.Model != "gpt-6-luna" || s.Effort != "low" {
		t.Errorf("started %+v", s)
	}
	if hello := find[agent.Hello](h)[0]; hello.Version != "0.162.1" || hello.Mode != "auto" || len(hello.Models) != 8 || hello.Models[0].Resolved != hello.Models[0].Value || len(hello.Models[0].Efforts) == 0 {
		t.Errorf("hello %+v", hello)
	}
	ts := find[agent.ToolStart](h)
	if ts[0].Name != "exec_command" || ts[0].Input.(map[string]any)["command"] != "env | grep ^RHODIUM_ | sort" || ts[1].Name != "apply_patch" {
		t.Errorf("tools %+v", ts)
	}
	start := find[agent.TurnStart](h)[0]
	if start.Input != "input-2" {
		t.Errorf("turn began by %q", start.Input)
	}
	// The probe sent the effort and the model it opened the thread with; the driver carries both.
	ts0 := h.frames["turn/start"][0]["params"].(map[string]any)
	if ts0["model"] != "gpt-6-luna" || ts0["effort"] != "low" || h.frames["thread/start"][0]["params"].(map[string]any)["model"] != "gpt-6-luna" {
		t.Errorf("turn/start %v", ts0)
	}
	u := total(find[agent.TurnUsage](h))
	if u.Tokens != (agent.Tokens{Input: (14851 - 11520) + (14958 - 11520) + (15031 - 14720), Output: 48 + 49 + 5, CacheRead: 11520 + 11520 + 14720}) || u.Context != 15036 || u.Total != nil {
		t.Errorf("usage %+v", u)
	}
	if e := find[agent.TurnEnd](h)[0]; e.Reply != "ok" || e.CompactOnly || e.Background {
		t.Errorf("end %+v", e)
	}
	q := h.result["quota"].(*agent.Usage)
	if !reflect.DeepEqual(q.Windows, []api.QuotaWindow{{Group: "weekly", Percent: 35, ResetsAt: 1767737495000}}) || q.Models["gpt-6-luna"].Input != 44840-37760 {
		t.Errorf("quota %+v", q)
	}
	c, err := h.d.Context(context.Background())
	if err != nil || c.Used != 15036 || c.Max == 0 || len(c.Categories) != 0 {
		t.Errorf("context %+v %v", c, err)
	}
}

// A resumed thread may omit its model. The recorded default takes ultra, Luna does not.
func TestSetEffortByModel(t *testing.T) {
	h := &harness{t: t, frames: map[string][]map[string]any{}}
	h.d = New(Options{Logf: t.Logf, Emit: h.record})
	h.d.Attach(h.write, 1)
	h.d.Feed([]byte(`{"id":"ir-x","result":{"thread":{"id":"T"}}}`), true)

	ctx := t.Context()
	if err := h.d.SetEffort(ctx, "persistent"); err == nil || !strings.Contains(err.Error(), "persistent") {
		t.Errorf("default model: expected rejection of persistent, got %v", err)
	}
	if err := h.d.SetEffort(ctx, "ultra"); err != nil {
		t.Fatalf("default model: %v", err)
	}
	if err := h.d.SetModel(ctx, "gpt-6-luna"); err != nil {
		t.Fatal(err)
	}
	if err := h.d.SetEffort(ctx, "ultra"); err == nil || !strings.Contains(err.Error(), "ultra") {
		t.Errorf("Luna: expected rejection of ultra, got %v", err)
	}
}

// Every message is a turn/start; one written mid-turn joins it. The user messages carry the
// inputs' ids, which say they are taken.
func TestStartMidTurn(t *testing.T) {
	h := replay(t, "start-mid-turn", opts{mode: "never", model: "gpt-6-luna:low"})
	var taken []string
	for _, e := range find[agent.Taken](h) {
		taken = append(taken, e.InputID)
	}
	if !reflect.DeepEqual(taken, []string{"c-1", "c-2", "c-3", "c-4"}) {
		t.Errorf("taken %v", taken)
	}
	starts := find[agent.TurnStart](h)
	if len(starts) != 2 || starts[0].Input != "c-1" || starts[1].Input != "c-3" || len(find[agent.TurnEnd](h)) != 2 {
		t.Errorf("starts %+v, ends %d", starts, len(find[agent.TurnEnd](h)))
	}
}

// Interrupted with an approval open: withdrawn; the probe's late answer finds nothing to answer.
func TestInterruptWithAskOpen(t *testing.T) {
	h := replay(t, "interrupt-pending-approval", opts{mode: "on-request", model: "gpt-6-luna:low"})
	opened, withdrawn := find[agent.AskOpen](h), find[agent.AskCancel](h)
	if len(opened) != 1 || len(withdrawn) != 1 || opened[0].Ask.Tool != "exec_command" || opened[0].Ask.Input.(map[string]any)["command"] != "touch pending.txt" {
		t.Fatalf("opened %+v, withdrawn %+v", opened, withdrawn)
	}
	var states []string
	for _, k := range h.kinds() {
		if s, ok := strings.CutPrefix(k, "StateChange:"); ok {
			states = append(states, s)
		}
	}
	if !reflect.DeepEqual(states, []string{"running", "waiting", "idle"}) {
		t.Errorf("states %v", states)
	}
}

// An MCP tool's approval is an elicitation marked so, asked as the tool it is about; any other
// elicitation the driver declines itself.
func TestMCPElicitation(t *testing.T) {
	h := replay(t, "mcp-elicitation", opts{mode: "untrusted", model: "gpt-6-luna:low"})
	a := find[agent.AskOpen](h)
	if len(a) != 2 || a[0].Ask.Tool != "mcp__rhprobe__note" || a[1].Ask.Tool != "mcp__rhprobe__ask" {
		t.Fatalf("asks %+v", a)
	}
}

// A subagent is a background task until it completes; its own thread's turns are not the
// session's.
func TestSubagent(t *testing.T) {
	h := replay(t, "ultra-agents", opts{mode: "never", model: "gpt-5.6-terra:ultra"})
	tasks := find[agent.Tasks](h)
	if len(tasks) != 2 || len(tasks[0].Tasks) != 1 || tasks[0].Tasks[0].Description != "/root/touch_file" || len(tasks[1].Tasks) != 0 {
		t.Fatalf("tasks %+v", tasks)
	}
	if n := len(find[agent.TurnStart](h)); n != 1 {
		t.Errorf("%d turns", n)
	}
	if e := find[agent.TurnEnd](h)[0]; !e.Background {
		t.Errorf("end %+v", e)
	}
}

// A subagent's tokens count as the turn's, never as the context: here it works on after the turn
// ended, so its own turn's end counts them.
func TestUltraAgentsUsage(t *testing.T) {
	h := replay(t, "ultra-agents", opts{mode: "never", model: "gpt-5.6-terra:ultra"})
	want := []agent.TurnUsage{
		{Tokens: agent.Tokens{Input: 3724, Output: 202, CacheRead: 11008}, Context: 14934, Part: true},
		{Tokens: agent.Tokens{Input: 876, Output: 5, CacheRead: 14080}, Context: 14961, Part: true},
		{Tokens: agent.Tokens{Input: 11334 + 324, Output: 117, CacheRead: 26752}, Context: 14961},
	}
	if got := find[agent.TurnUsage](h); !reflect.DeepEqual(got, want) {
		t.Fatalf("usage\n  %+v\nwant\n  %+v", got, want)
	}
}

// A subagent's thread/tokenUsage/updated inside its turn adds to the running turn's tokens, not the
// context; its last ones sent again outside its turn (resumed), or another thread's, do not count.
// The process gone, what it had used and not told yet is told.
func TestSubagentTokens(t *testing.T) {
	var usage []agent.TurnUsage
	d := New(Options{Logf: t.Logf, Emit: func(e agent.Event) {
		if u, ok := e.(agent.TurnUsage); ok {
			usage = append(usage, u)
		}
	}})
	d.Attach(func([]byte) error { return nil }, 1)
	tokens := func(thread string, input, cached, output int) string {
		return fmt.Sprintf(`{"method":"thread/tokenUsage/updated","params":{"threadId":%q,"tokenUsage":{"total":{},"last":{"totalTokens":%d,"inputTokens":%d,"cachedInputTokens":%d,"outputTokens":%d},"modelContextWindow":1000}}}`, thread, input+output, input, cached, output)
	}
	turn := func(method, thread, id string) string {
		return fmt.Sprintf(`{"method":%q,"params":{"threadId":%q,"turn":{"id":%q}}}`, method, thread, id)
	}
	for _, l := range []string{
		`{"id":"ir-x","result":{"thread":{"id":"T"}}}`,
		turn("turn/started", "T", "t1"),
		`{"method":"item/started","params":{"threadId":"T","item":{"type":"subAgentActivity","id":"c1","kind":"started","agentThreadId":"S","agentPath":"/root/a"}}}`,
		turn("turn/started", "S", "s1"),
		tokens("S", 100, 40, 10),
		tokens("X", 1000, 0, 1000), // not this conversation's
		tokens("T", 50, 0, 5),
		turn("turn/completed", "T", "t1"),
		turn("turn/completed", "S", "s1"),
		tokens("S", 100, 40, 10), // resumed: its last again
		tokens("T", 50, 0, 5),
		turn("turn/started", "S", "s2"),
		tokens("S", 20, 0, 2),
		turn("turn/completed", "S", "s2"),
	} {
		d.Feed([]byte(l), false)
	}
	want := []agent.TurnUsage{
		{Tokens: agent.Tokens{Input: 60, Output: 10, CacheRead: 40}, Part: true},
		{Tokens: agent.Tokens{Input: 50, Output: 5}, Context: 55, Part: true},
		{Tokens: agent.Tokens{Input: 20, Output: 2}, Context: 55},
	}
	if !reflect.DeepEqual(usage, want) {
		t.Fatalf("usage\n  %+v\nwant\n  %+v", usage, want)
	}
	if c, _ := d.Context(context.Background()); c == nil || c.Used != 55 {
		t.Errorf("context %+v", c)
	}
	d.Feed([]byte(`{"method":"turn/started","params":{"threadId":"S","turn":{"id":"s3","model":"gpt-5.3-codex-spark"}}}`), false)
	d.Feed([]byte(tokens("S", 1200, 300, 150)), false)
	d.Detach()
	left := agent.Tokens{Input: 900, Output: 150, CacheRead: 300}
	if len(usage) != 4 || usage[3].Tokens != left || usage[3].Models["gpt-5.3-codex-spark"].Tokens != left {
		t.Errorf("told as the process went: %+v", usage[3:])
	}
}

func TestUsageLimit(t *testing.T) {
	h := replay(t, "usage-limit", opts{mode: "never", model: "gpt-6-luna:low"})
	q := find[agent.QuotaHit](h)
	if len(q) != 1 || !q[0].Exhausted || q[0].ResetsAt != 1767737495000 {
		t.Fatalf("quota %+v", q)
	}
	if e := find[agent.TurnEnd](h)[0]; !strings.HasPrefix(e.Reply, "You’ve hit your usage limit") {
		t.Errorf("end %+v", e)
	}
}

func TestDeveloperResume(t *testing.T) {
	replay(t, "developer-resume", opts{mode: "never", resume: "00000000-0000-7000-8000-e4437708a374"})
}

// Replaying an earlier daemon's lines never writes, and brings the thread and its mode back: the
// next message goes in both.
func TestReplayWritesNothing(t *testing.T) {
	out, err := os.ReadFile("testdata/mcp-elicitation/out.log")
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		h := &harness{t: t, writes: make(chan map[string]any, 64), frames: map[string][]map[string]any{}}
		h.d = New(Options{Logf: func(string, ...any) {}})
		h.d.Attach(h.write, 1)
		for _, l := range bytes.Split(bytes.TrimSuffix(out, []byte("\n")), []byte("\n")) {
			h.d.Feed(l, true)
		}
		synctest.Wait()
		if len(h.writes) != 0 {
			t.Errorf("wrote %v", <-h.writes)
		}
		if err := h.d.Send(t.Context(), agent.Message{ID: "m1", Text: assemble.Input("go on")}); err != nil {
			t.Fatal(err)
		}
		if p := params(h.next("turn/start")); p["threadId"] != "00000000-0000-7000-8000-250955a153ca" || p["approvalPolicy"] != "untrusted" {
			t.Errorf("turn/start %v", p)
		}
		h.d.Detach()
	})
}

func TestSpawn(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\n"), 0o755)
	env := []string{"PATH=" + bin, "CODEX_THREAD_ID=parent", "CODEX_HOME=/c", "CLAUDE_CODE_OAUTH_TOKEN=x", "ANTHROPIC_API_KEY=y", "CLAUDE_CONFIG_DIR=/cc", "OPENAI_API_KEY=z", "IRIDIUM_SESSION=parent"}
	d := New(Options{})
	spec, err := d.Spawn(agent.SpawnOptions{Session: "s1", Cwd: "/w", Env: env, Program: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	// No login shell for its commands: a profile's PATH would lose Iridium's ir and gh.
	if argv := strings.Join(spec.Argv, " "); !strings.Contains(argv, " -c allow_login_shell=false ") || !strings.Contains(argv, " app-server ") {
		t.Errorf("argv %v", spec.Argv)
	}
	// Another agent's keys and what a parent session hands down are dropped, the user's own kept.
	for k, want := range map[string]string{"CODEX_THREAD_ID": "", "CLAUDE_CODE_OAUTH_TOKEN": "", "ANTHROPIC_API_KEY": "", "CLAUDE_CONFIG_DIR": "", "IRIDIUM_SESSION": "s1", "CODEX_HOME": "/c", "OPENAI_API_KEY": "z"} {
		if got := agent.GetEnv(spec.Env, k); got != want {
			t.Errorf("env %s=%q, want %q", k, got, want)
		}
	}
	if _, err := d.Spawn(agent.SpawnOptions{Session: "s1", Env: env, Program: "codex", Mode: "bogus"}); err == nil {
		t.Error("took a bogus mode")
	}
}

func TestSpawnProgram(t *testing.T) {
	bin, home := t.TempDir(), t.TempDir()
	exe := "codex"
	if runtime.GOOS == "windows" {
		exe = "codex.exe"
	}
	onPath := filepath.Join(bin, exe)
	nightly := filepath.Join(bin, "codex-nightly")
	explicit := filepath.Join(t.TempDir(), exe)
	managed := ManagedPath(home)
	if err := os.MkdirAll(filepath.Dir(managed), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{onPath, managed, explicit, nightly} {
		if err := os.WriteFile(p, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	none := t.TempDir() // a PATH with no codex
	for _, tc := range []struct{ name, home, path, program, want string }{
		{"managed package", home, bin, "codex", managed},
		{"managed package, none on PATH", home, none, "codex", managed},
		{"PATH fallback", t.TempDir(), bin, "", onPath},
		{"explicit path", home, bin, explicit, explicit},
		{"another name", home, bin, "codex-nightly", nightly},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := []string{"CODEX_HOME=" + tc.home, "PATH=" + tc.path}
			spec, err := New(Options{}).Spawn(agent.SpawnOptions{Env: env, Program: tc.program})
			if err != nil {
				t.Fatal(err)
			}
			if got := spec.Argv[0]; got != tc.want {
				t.Errorf("program = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTypedCommand(t *testing.T) {
	for in, want := range map[string]string{
		`/usr/bin/zsh -lc 'env | grep ''^RHODIUM_ | sort'`: "env | grep ^RHODIUM_ | sort",
		`/usr/bin/bash -lc "echo \"hi\""`:                  `echo "hi"`,
		`ls -la`:                                           "ls -la",
		`/bin/bash -lc 'open`:                              `/bin/bash -lc 'open`,
	} {
		if got := typedCommand(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
}

// openThread gives d a process taken up with thread open.
func openThread(d *Driver, thread string) {
	d.Feed([]byte(`{"id":"ir-x","result":{"thread":{"id":"`+thread+`"}}}`), true)
}

// account/usage/read's estimate for the thread, by model.
func TestThreadUsage(t *testing.T) {
	d := New(Options{Logf: t.Logf})
	d.Attach(func(line []byte) error {
		var m map[string]any
		json.Unmarshal(line, &m)
		var res string
		switch m["method"] {
		case "account/rateLimits/read":
			res = `{"error":{"code":-32600,"message":"codex account authentication required to read rate limits"}}`
		case "account/usage/read":
			if params(m)["threadId"] != "t1" {
				t.Errorf("usage/read %v", m)
			}
			res = `{"result":{"summary":{},"dailyUsageBuckets":null,"threadUsage":{"threadId":"t1","estimatedUsageCreditsMicros":5,"estimatedUsageUsdMicros":1500,"groups":[{"model":"gpt-6-luna","reasoningEffort":"low","speed":null,"estimatedUsageCreditsMicros":5,"netNewInputTokens":10,"cachedInputTokens":90,"inputTokens":100,"outputTokens":7,"totalTokens":107}]}}}`
		}
		go d.Feed([]byte(fmt.Sprintf(`{"id":%q,%s`, m["id"], res[1:])), false)
		return nil
	}, 1)
	openThread(d, "t1")
	u, err := d.Quota(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if u.CostUSD != 0.0015 || u.Models["gpt-6-luna"] != (agent.ModelUsage{Tokens: agent.Tokens{Input: 10, CacheRead: 90, Output: 7}}) || len(u.Windows) != 0 {
		t.Errorf("usage %+v", u)
	}
}

// The summary of what it reasons is told as it comes: a new part of it a paragraph of its own; a
// subagent's is its own.
func TestReasoningSummary(t *testing.T) {
	var thought strings.Builder
	d := New(Options{Logf: t.Logf, Emit: func(e agent.Event) {
		if th, ok := e.(agent.ThinkingDelta); ok {
			thought.WriteString(th.Text)
		}
	}})
	d.Attach(func([]byte) error { return nil }, 1)
	delta := func(thread, method, text string) string {
		return fmt.Sprintf(`{"method":%q,"params":{"threadId":%q,"itemId":"r1","delta":%q,"summaryIndex":0}}`, method, thread, text)
	}
	for _, l := range []string{
		`{"id":"ir-x","result":{"thread":{"id":"T"}}}`,
		`{"method":"turn/started","params":{"threadId":"T","turn":{"id":"t1"}}}`,
		`{"method":"item/reasoning/summaryPartAdded","params":{"threadId":"T","itemId":"r1","summaryIndex":0}}`,
		delta("T", "item/reasoning/summaryTextDelta", "**Reading** the "),
		delta("T", "item/reasoning/summaryTextDelta", "file"),
		delta("S", "item/reasoning/summaryTextDelta", "not mine"),
		`{"method":"item/reasoning/summaryPartAdded","params":{"threadId":"T","itemId":"r1","summaryIndex":1}}`,
		delta("T", "item/reasoning/summaryTextDelta", "Then"),
	} {
		d.Feed([]byte(l), false)
	}
	if want := "\n\n**Reading** the file\n\nThen"; thought.String() != want {
		t.Errorf("thought %q, want %q", thought.String(), want)
	}
}

func TestWindowsDeduplicatesMainAndNamesExtraBucket(t *testing.T) {
	d := New(Options{Logf: t.Logf})
	raw := json.RawMessage(`{
		"rateLimits": {"limitId": null, "primary": {"usedPercent": 35, "windowDurationMins": 10080, "resetsAt": 1767737495}},
		"rateLimitsByLimitId": {
			"codex": {"limitId": "codex", "primary": {"usedPercent": 35, "windowDurationMins": 10080, "resetsAt": 1767737495}},
			"codex_spark": {"limitId": "codex_spark", "limitName": "GPT-5.3-Codex-Spark", "primary": {"usedPercent": 12, "windowDurationMins": 300, "resetsAt": 1767243600}}
		}
	}`)
	got := d.windows(context.Background(), raw)
	want := []api.QuotaWindow{
		{Group: "weekly", Percent: 35, ResetsAt: 1767737495000},
		{Group: "session", Model: "GPT-5.3-Codex-Spark", Percent: 12, ResetsAt: 1767243600000},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("windows = %+v, want %+v", got, want)
	}
}

func TestRateLimitsParsesCredits(t *testing.T) {
	d := New(Options{Logf: t.Logf})
	withCredits := json.RawMessage(`{
		"rateLimits": {
			"primary": {"usedPercent": 35, "windowDurationMins": 10080, "resetsAt": 1767737495},
			"credits": {"hasCredits": true, "unlimited": false, "balance": "1000.0000000000"}
		}
	}`)
	_, c := d.rateLimits(context.Background(), withCredits)
	if c == nil || c.Remaining != 1000 || c.Currency != "" {
		t.Fatalf("credits = %+v, want remaining 1000", c)
	}
	noCredits := json.RawMessage(`{
		"rateLimits": {
			"primary": {"usedPercent": 100, "windowDurationMins": 10080, "resetsAt": 1767737495},
			"credits": {"hasCredits": false, "unlimited": false, "balance": "1000.0000000000"}
		}
	}`)
	if _, c := d.rateLimits(context.Background(), noCredits); c != nil {
		t.Fatalf("hasCredits=false gave %+v, want nil", c)
	}
}

// A path in the message may belong to a different computer from the app server.
// Both the first message and a mid-turn addition carry the pictures in order.
func TestSendImages(t *testing.T) {
	d := New(Options{Logf: t.Logf})
	var line []byte
	d.Attach(func(b []byte) error { line = b; return nil }, 1)
	defer d.Detach()
	openThread(d, "thread")
	for _, id := range []string{"first", "next"} {
		msg := agent.Message{ID: id, Text: assemble.Input("compare"), Images: []agent.Image{
			{MediaType: "image/png", Data: []byte{0x89, 'P', 'N', 'G'}},
			{MediaType: "image/webp", Data: []byte("RIFF")},
		}}
		if err := d.Send(t.Context(), msg); err != nil {
			t.Fatal(err)
		}
		var got struct {
			Method string
			Params struct {
				Input []struct{ Type, Text, URL string }
			}
		}
		if err := json.Unmarshal(line, &got); err != nil {
			t.Fatal(err)
		}
		in := got.Params.Input
		if got.Method != "turn/start" || len(in) != 3 || in[0].Text != "compare" ||
			in[1].Type != "image" || in[1].URL != "data:image/png;base64,iVBORw==" ||
			in[2].Type != "image" || in[2].URL != "data:image/webp;base64,UklGRg==" {
			t.Fatalf("%s: %s", id, line)
		}
	}
}

// A probe (its models, its quota) opens no thread: one would leave an empty rollout among the
// user's own.
func TestProbeOpensNoThread(t *testing.T) {
	var mu sync.Mutex
	var methods []string
	d := New(Options{IDPrefix: "probe-", Logf: t.Logf})
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\n"), 0o755)
	if _, err := d.Spawn(agent.SpawnOptions{Session: "p1", Cwd: "/w", Env: []string{"PATH=" + bin, "CODEX_HOME=" + bin}, Program: "codex", Probe: true}); err != nil {
		t.Fatal(err)
	}
	d.Attach(func(b []byte) error {
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		method, _ := m["method"].(string)
		mu.Lock()
		methods = append(methods, method)
		mu.Unlock()
		answer := map[string]string{
			"initialize":              `{}`,
			"model/list":              `{"data":[{"id":"gpt-5.3-codex","displayName":"GPT-5.3-Codex","isDefault":true}]}`,
			"account/rateLimits/read": `{"rateLimits":{"planType":"pro","primary":{"usedPercent":42,"windowDurationMins":10080,"resetsAt":1890000000}}}`,
		}[method]
		if answer != "" {
			go d.Feed([]byte(fmt.Sprintf(`{"id":%q,"result":%s}`, m["id"], answer)), false)
		}
		return nil
	}, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	u, err := d.Quota(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if u.Plan != "pro" || len(u.Windows) != 1 || u.Windows[0].Percent != 42 {
		t.Fatalf("probe quota = %+v", u)
	}
	mu.Lock()
	defer mu.Unlock()
	if slices.Contains(methods, "thread/start") || slices.Contains(methods, "thread/resume") {
		t.Fatalf("the probe opened a thread: %v", methods)
	}
}
