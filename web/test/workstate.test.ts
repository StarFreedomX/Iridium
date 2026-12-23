// The work bar's state (src/chat/channel/workstate.ts): what a turn is at while it runs, 后台 while only
// background tasks do, idle else; a task ended stays a moment marked done; who the bar shows.
import { describe, expect, test } from "vitest";
import { bgLaunch } from "../src/chat/fold";
import type { Session } from "../src/api/types.gen";
import type { Msg } from "../src/chat/channel/lib";
import { atWork, looseSubs, settle, workers, type Phase, type Shown } from "../src/chat/channel/workstate";

describe("settle", () => {
  test("a new one goes at the end; what a running one says now is taken", () => {
    const l = settle([{ id: "a", steps: 1 }], [{ id: "c" }, { id: "a", steps: 3 }], 5);
    expect(l).toEqual([{ id: "a", steps: 3 }, { id: "c" }]);
  });
});

describe("atWork: the messages the work key reads", () => {
  const msg = (n: number, x: Partial<Msg>) => ({ n, text: "", files: [], time: 1, author: { kind: "agent", session: "x" }, ...x }) as unknown as Msg;
  const work = (steps: number, running = true) => ({ steps, running, from: 0 });
  test("those being written or at work, of agents alone", () => {
    const person = msg(4, { author: { kind: "you" } as unknown as Msg["author"], writing: true });
    expect(atWork([msg(1, {}), msg(2, { writing: true }), msg(3, { work: work(1) }), person, msg(5, { work: work(2, false) })]).map((m) => m.n)).toEqual([2, 3]);
  });
  test("a piece more of the words: the same list; a step more, or its end: another", () => {
    const was = atWork([msg(2, { writing: true, text: "a", work: work(1) })]);
    expect(atWork([msg(2, { writing: true, text: "a b", work: work(1) })], was)).toBe(was);
    expect(atWork([msg(2, { writing: true, text: "a b", work: work(2) })], was)).not.toBe(was);
    expect(atWork([msg(2, { text: "a b" })], was)).toEqual([]);
  });
});

describe("workers", () => {
  const agents = [{ session: "x" }, { session: "y" }, { session: "z" }];
  const of = (p: Record<string, Phase>, t: Record<string, Shown[]>) => [(a: { session: string }) => p[a.session] ?? "idle", (a: { session: string }) => t[a.session] ?? []] as const;
  test("a channel: those in a turn or with tasks, in its order", () => {
    const [p, t] = of({ x: "back", z: "reply" }, { x: [{ id: "1" }, { id: "2", ended: 1 }] });
    const ws = workers(agents, p, t);
    expect(ws.map((w) => [w.a.session, w.phase, w.running])).toEqual([
      ["x", "back", 1],
      ["z", "reply", 0],
    ]);
  });
});

describe("looseSubs: the subagents at work no task stands for", () => {
  const sub = (id: string, parent: string, x: Partial<Session> = {}) => ({ id, parent, subagent: true, title: `t-${id}`, createdAt: 5, ...x }) as Session;
  const all = () => true;
  test("under the agent they are of; one of no agent of the channel, none", () => {
    const list = [sub("s1", "b"), sub("s2", "ch"), sub("s3", "elsewhere"), { id: "b", subagent: false } as Session];
    const m = looseSubs(list, ["a", "b"], () => [], all);
    expect([...m.entries()].map(([k, v]) => [k, v.map((x) => [x.id, x.type, x.description, x.since])])).toEqual([["b", [["s1", "subagent", "t-s1", 5]]]]);
  });
  test("one a task stands for (by its call, or its id), or not at work, is left out", () => {
    const list = [sub("s1", "a", { call: "c1" }), sub("s2", "a"), sub("s3", "a")];
    const m = looseSubs(list, ["a"], () => [{ id: "t", call: "c1" }, { id: "s2" }], (s) => s.id !== "s3");
    expect(m.size).toBe(0);
  });
});

test("bgLaunch: a call sent to the background", () => {
  expect(bgLaunch({ name: "Agent", input: JSON.stringify({ description: "d", run_in_background: true }) })).toBe("agent");
  expect(bgLaunch({ name: "Agent", input: JSON.stringify({ description: "d" }) })).toBeUndefined();
  expect(bgLaunch({ name: "Bash", input: JSON.stringify({ command: "npm run build", run_in_background: true }) })).toBe("shell");
  expect(bgLaunch({ name: "Bash", input: JSON.stringify({ command: "ls" }) })).toBeUndefined();
  expect(bgLaunch({ name: "Monitor", input: "{}" })).toBe("shell");
});
