// A channel held while another is on screen is kept as it would be drawn (src/chat/channel/overhear.ts):
// what is said there put in, the steps of its agents' lines read.
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, ApiError, queryClient, type ChannelMessage } from "../src/api/client";
import { msgOf } from "../src/chat/channel/lib";
import { channelLog } from "../src/chat/channel/log";
import { lineSpans, overheard } from "../src/chat/channel/overhear";
import { resetSpans, spanWhole } from "../src/chat/spans";
import { events } from "../src/stream";

type Work = { from: number; to?: number; steps?: number; running?: boolean };
const work = (w: Work) => `<iridium:work from="${w.from}"${w.to ? ` to="${w.to}"` : ""} steps="${w.steps ?? 1}"${w.running ? ' running="true"' : ""}/>`;
const agent = (n: number, text = "hi", w?: Work, data?: object): ChannelMessage => ({ id: String(n), content: text + (w ? work(w) : ""), user: { id: "home/agent:a", name: "a", is_bot: true }, created_at: n, ...(data ? { _data: data } : {}) }) as ChannelMessage;
const tell = (id: string, m: ChannelMessage, type = "message-created") => events.forEach((f) => f({ id: 1, type, channel: { id }, message: m } as never));

let n = 0;
/** A channel held, its newest page read, on no screen. */
const held = (...ms: ChannelMessage[]) => {
  const id = `c${++n}`;
  const { log } = channelLog(id);
  log.take({ data: ms, start: Number(ms[0]?.id ?? 0), end: Number(ms.at(-1)?.id ?? 0), more: false });
  return { id, log };
};

let asked: [string, number | undefined][];
const reads = (f: (session: string, after: number) => Promise<unknown>) =>
  vi.spyOn(api, "messages").mockImplementation(((s: string, q: { after: number }) => (asked.push([s, q.after]), f(s, q.after))) as never);
const settle = () => vi.advanceTimersByTimeAsync(0);

beforeEach(() => {
  vi.useFakeTimers();
  vi.restoreAllMocks();
  resetSpans();
  asked = [];
  reads(async (_, after) => ({ blocks: [], end: after + 5 }));
  vi.spyOn(api, "channelMessages").mockResolvedValue({ data: [], start: 0, end: 0, more: false } as never);
  queryClient.setQueryData(["me"], { admin: true });
});
afterEach(() => vi.advanceTimersByTimeAsync(5_000));

describe("what is said in a channel not on screen", () => {
  test("put in within a second, the latest of each message, none drawn as coming in or being written", async () => {
    const { id, log } = held(agent(1));
    tell(id, agent(2, "a", undefined, { writing: true }));
    tell(id, agent(2, "a b", undefined, { writing: true }), "message-updated");
    tell(id, agent(3, "c"));
    expect(log.msgs.map((m) => m.n)).toEqual([1]);
    await vi.advanceTimersByTimeAsync(1_000);
    expect(log.msgs.map((m) => m.text)).toEqual(["hi", "a b", "c"]);
    expect([log.born.size, log.wrote.size]).toEqual([0, 0]);
    expect(api.channelMessages).not.toHaveBeenCalled();
    tell(id, agent(2, "a b c"), "message-updated");
    tell(id, agent(3), "message-deleted");
    await vi.advanceTimersByTimeAsync(1_000);
    expect(log.msgs.map((m) => m.text)).toEqual(["hi", "a b c"]);
  });
  test("put in at once as its row is pressed", () => {
    const { id, log } = held(agent(1));
    tell(id, agent(2, "now"));
    overheard(id);
    expect(log.msgs.map((m) => m.text)).toEqual(["hi", "now"]);
  });
  test("an ask has its line read from the log; what was missed is read", async () => {
    const { id } = held(agent(1));
    tell(id, { ...agent(2), id: "ask:a:r" });
    tell(id, { ...agent(2), id: "ask:a:r" }, "message-updated");
    await vi.advanceTimersByTimeAsync(1_000);
    expect(api.channelMessages).toHaveBeenLastCalledWith(id, { after: 1 });
    const other = held(agent(1));
    tell(other.id, agent(5));
    await vi.advanceTimersByTimeAsync(1_000);
    expect(api.channelMessages).toHaveBeenLastCalledWith(other.id, { after: 1 });
  });
  test("one on screen hears its own", async () => {
    const { id, log } = held(agent(1));
    log.shown = 1;
    tell(id, agent(2));
    await vi.advanceTimersByTimeAsync(1_000);
    expect(log.msgs.map((m) => m.n)).toEqual([1]);
  });
});

describe("the steps of its lines", () => {
  test("where each line reads them: work ended and going on, before the words, by the message's own span", () => {
    const ms = [
      agent(1, "old", undefined, { session: "a", from: 1, to: 4 }),
      agent(2, "said", { from: 8, to: 12, steps: 2 }, { session: "a", from: 5 }),
      agent(3, "on", { from: 12, steps: 3, running: true }),
      agent(4, "nothing done", { from: 20, steps: 0, running: true }),
    ].map((m) => msgOf(m)!);
    expect(lineSpans(ms)).toEqual([
      { session: "a", from: 1, to: 4 },
      { session: "a", from: 5, to: 8 },
      { session: "a", from: 8, to: 12 },
      { session: "a", from: 12, steps: 3 },
    ]);
  });
  test("read as it is said, once; never while on screen, nor by one with no access to records", async () => {
    const { id } = held(agent(1, "x", { from: 1, to: 6 }));
    await settle();
    expect(asked).toEqual([["a", 1]]);
    expect(spanWhole("a", 1, 6)).toBe(true);
    tell(id, agent(2, "y", { from: 6, to: 9 }));
    await vi.advanceTimersByTimeAsync(1_000);
    expect(asked).toEqual([["a", 1], ["a", 6]]);
    const seen = held(agent(1));
    seen.log.shown = 1;
    seen.log.heard(agent(2, "z", { from: 30, to: 33 }));
    queryClient.setQueryData(["me"], { admin: false });
    held(agent(1, "w", { from: 40, to: 43 }));
    await settle();
    expect(asked.length).toBe(2);
  });
  test("work going on: read now and then, and at once as its row is pressed", async () => {
    const on = (steps: number) => agent(1, "", { from: 1, steps, running: true });
    const { id } = held(on(1));
    reads(async (_, after) => ({ blocks: [{ at: `${after}.0`, kind: "tool", id: `t${after}`, name: "Bash", input: "{}" }], end: after + 1 }));
    asked = [];
    await vi.advanceTimersByTimeAsync(4_000);
    tell(id, on(2), "message-updated");
    await vi.advanceTimersByTimeAsync(1_000);
    const once = asked.length;
    expect(once).toBeGreaterThan(0);
    tell(id, on(once + 5), "message-updated");
    await vi.advanceTimersByTimeAsync(1_000);
    expect(asked.length).toBe(once);
    overheard(id);
    await settle();
    expect(asked.length).toBeGreaterThan(once);
  });
  test("refused: not asked again; the network gone: again later", async () => {
    reads(async () => { throw new ApiError(403, "no"); });
    const { id } = held(agent(1, "x", { from: 1, to: 6 }));
    await settle();
    tell(id, agent(2));
    await vi.advanceTimersByTimeAsync(10_000);
    expect(asked.length).toBe(1);
    reads(async () => { throw new TypeError("Failed to fetch"); });
    const other = held(agent(1, "x", { from: 50, to: 56 }));
    await settle();
    await vi.advanceTimersByTimeAsync(4_000);
    tell(other.id, agent(2));
    await vi.advanceTimersByTimeAsync(1_000);
    expect(asked.filter(([, at]) => at === 50).length).toBe(2);
  });
});
