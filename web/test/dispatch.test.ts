// A harness's own subagent in its parent's record: which call dispatched it, which notice is
// its hand-back, the line its parent's words fold to.
import { describe, expect, test } from "vitest";
import type { Block } from "../src/api/types.gen";
import { backAt, dispatched, launchOf, reportsOf, toldOf } from "../src/chat/dispatch";
import { folded } from "../src/chat/fold";

let n = 0;
const tool = (name: string, input: unknown, result?: string, id?: string): Block => ({ at: `${++n}.0`, kind: "tool", name, input: JSON.stringify(input), ...(id ? { id } : {}), ...(result !== undefined ? { result: { at: `${n}.r`, text: result } } : {}) });
const said = (text: string): Block => ({ at: `${++n}.0`, kind: "assistant", text });
const note = (text: string): Block => ({ at: `${++n}.0`, kind: "system", event: "task", text });
const ASYNC = (id: string) => `Async agent launched successfully.\nagentId: ${id} (internal ID - do not mention to user.)\nThe agent is working in the background.`;

describe("what a call says to a subagent", () => {
  test("Claude's Agent and Task by their description, Codex's spawn_agent by its path", () => {
    expect(toldOf({ name: "Agent", input: JSON.stringify({ description: "Web profile card", prompt: "Build it.\nThen test.", model: "haiku" }) })).toEqual({ kind: "start", name: "Web profile card", words: "Build it.\nThen test.", model: "haiku" });
    expect(toldOf({ name: "Task", input: JSON.stringify({ description: "lint", prompt: "p" }) })).toEqual({ kind: "start", name: "lint", words: "p" });
    expect(toldOf({ name: "spawn_agent", input: JSON.stringify({ agent_path: "/root/explorer" }) })).toEqual({ kind: "start", name: "/root/explorer", words: "" });
  });
});

describe("what an Agent call came back with", () => {
  test("with the call: its report, the id and usage lines taken off, what it used", () => {
    expect(launchOf("All done.\n\n- a\n- b\nagentId: ac53 (use SendMessage with to: 'ac53' to continue this agent)\n<usage>subagent_tokens: 14611\ntool_uses: 7\nduration_ms: 18670</usage>")).toEqual({ agentId: "ac53", background: false, report: "All done.\n\n- a\n- b", tokens: 14611, ms: 18670 });
    expect(launchOf("plain words")).toEqual({ background: false, report: "plain words" });
  });
});

describe("which dispatch a block is about", () => {
  test("SendMessage by the id the call's result named; one woken again hands back again", () => {
    const a = tool("Agent", { description: "build", prompt: "go" }, ASYNC("a1"), "t1");
    const n1 = note('Agent "build" finished · 1m');
    const more = tool("SendMessage", { to: "a1", message: "also the tests" }, "ok");
    const n2 = note('Agent "build" finished · 2m');
    const d = dispatched(folded([a, said("x"), n1, more, said("y"), n2, said("z")]));
    expect(d.of.get(more.at)?.id).toBe("t1");
    expect(d.of.get(n2.at)?.id).toBe("t1");
    const s = d.starts[0]!;
    expect([backAt(s, n1.at), backAt(s, n2.at)]).toEqual([{ total: 2, fromLast: 1 }, { total: 2, fromLast: 0 }]);
  });
});

describe("what a subagent handed back, in its own record", () => {
  test("each SubagentHandback's message; with none, its last words", () => {
    const first = tool("SubagentHandback", { message: "first report" }, "ok");
    const second: Block = { ...tool("SubagentHandback", { message: "second report, long" }), length: 9000 };
    expect(reportsOf([said("working"), first, said("more"), second])).toEqual([
      { at: first.at, text: "first report", tool: true },
      { at: second.at, text: "second report, long", tool: true, length: 9000 },
    ]);
    const last = said("the answer");
    expect(reportsOf([said("thinking aloud"), tool("Bash", { command: "ls" }, "ok"), last])).toEqual([{ at: last.at, text: "the answer", tool: false }]);
    expect(reportsOf([])).toEqual([]);
  });
});
