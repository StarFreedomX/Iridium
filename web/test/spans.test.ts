import { afterEach, beforeEach, describe, expect, it, test, vi } from "vitest";
import { api } from "../src/api/client";
import type { Block, MessagePage } from "../src/api/types.gen";
import { readSteps, resetSpans, restoreSpans, seedSpans, spanBlocks, spanWhole, spansMark, stepsOf } from "../src/chat/spans";

const tool = (line: number, result = false): Block => ({ at: `${line}.0`, kind: "tool", id: `t${line}`, name: "Bash", input: '{"command":"ls"}', ...(result ? { result: { at: `${line}.1`, text: "ok" } } : {}) }) as Block;
const said = (session: string, from: number) => ({ author: { kind: "agent", session }, work: { from, steps: 1 } });

describe("spansMark: whether a channel's step records changed, without copying them", () => {
  beforeEach(() => resetSpans());
  it("stands still while they do, whatever another channel's do", () => {
    const mine = [said("a", 1), said("a", 9)];
    const before = spansMark(mine);
    seedSpans([{ session: "a", from: 1, to: 4, blocks: [tool(1)] }]);
    const one = spansMark(mine);
    expect(one).not.toBe(before);
    seedSpans([{ session: "b", from: 1, to: 4, blocks: [tool(1)] }]);
    expect(spansMark(mine)).toBe(one);
    seedSpans([{ session: "a", from: 9, to: 12, blocks: [tool(9)] }]);
    expect(spansMark(mine)).not.toBe(one);
  });
  it("tells a result that came with no step more", () => {
    const mine = [said("a", 1)];
    seedSpans([{ session: "a", from: 1, brief: true, blocks: [tool(1)] }]);
    const was = spansMark(mine);
    seedSpans([{ session: "a", from: 1, brief: true, blocks: [tool(1, true)] }]);
    expect(spansMark(mine)).not.toBe(was);
  });
  it("tells one put back from this device", () => {
    const mine = [said("a", 1)];
    const was = spansMark(mine);
    restoreSpans([{ session: "a", from: 1, to: 4, next: 4, whole: true, brief: true, blocks: [tool(1)] }]);
    expect(spansMark(mine)).not.toBe(was);
  });
});


function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

afterEach(() => {
  resetSpans();
  vi.restoreAllMocks();
});

// Concurrency cap, viewport priority, urgent bypass, and inactive cancellation in readSteps.
test("readSteps caps non-urgent concurrency at 4, prioritizes visible rows, drops inactive queued rows, and lets urgent bypass", async () => {
  const started: string[] = [];
  const inflight = new Map<string, ReturnType<typeof deferred<MessagePage>>>();
  let cur = 0;
  let maxNonUrgent = 0;
  let urgentActive = false;

  vi.spyOn(api, "messages").mockImplementation((id, q) => {
    const key = `${id}:${q?.after}`;
    started.push(key);
    cur++;
    if (!urgentActive) maxNonUrgent = Math.max(maxNonUrgent, cur);
    const d = deferred<MessagePage>();
    inflight.set(key, d);
    return d.promise.finally(() => {
      cur--;
    });
  });

  let aliveDropped = true;
  const promises: Promise<unknown>[] = [];
  // Enqueue 10 rows in mount order: 0..7 offscreen (row 2 unmounts before dispatch), 8..9 visible.
  for (let i = 0; i < 10; i++) {
    const from = i * 10;
    const to = from + 5;
    const visible = i >= 8;
    const active = i === 2 ? () => aliveDropped : () => true;
    promises.push(readSteps("s1", from, to, undefined, { visible: () => visible, active }));
  }
  // Row 2 unmounts before the microtask drain runs.
  aliveDropped = false;

  // Let the microtask drain dispatch the first batch of 4.
  await Promise.resolve();
  await Promise.resolve();
  expect(cur).toBe(4);
  expect(maxNonUrgent).toBe(4);
  // Visible rows (80, 90) run first, followed by the newest offscreen rows (70, 60).
  expect(started).toEqual(["s1:90", "s1:80", "s1:70", "s1:60"]);

  // Urgent call bypasses the 4-slot cap immediately without waiting for slots.
  urgentActive = true;
  const urgentNew = readSteps("s1", 200, 205, undefined, { urgent: true });
  expect(cur).toBe(5);
  expect(started.at(-1)).toBe("s1:200");

  // Promoting an already-queued row (10) starts it immediately with no duplicate fetch.
  const promoted = readSteps("s1", 10, 15, undefined, { urgent: true });
  expect(cur).toBe(6);
  expect(started.at(-1)).toBe("s1:10");
  urgentActive = false;

  // Resolve in waves until everything drains.
  while (inflight.size > 0) {
    const entries = [...inflight.entries()];
    inflight.clear();
    for (const [k, d] of entries) {
      const from = Number(k.split(":")[1]);
      d.resolve({ blocks: [], start: from, end: from + 5, more: false });
    }
    await new Promise((r) => setTimeout(r, 0));
  }
  await Promise.all([...promises, urgentNew, promoted]);

  // Row 2 (from=20) unmounted while queued and must never have issued a fetch.
  expect(started).not.toContain("s1:20");
  expect(started.filter((k) => k === "s1:10")).toHaveLength(1);
});

test("seedSpans updating a running in-flight span in place lets readSteps clear coming and seal later", async () => {
  const first = deferred<MessagePage>();
  const second = deferred<MessagePage>();
  const calls = [first, second];
  let idx = 0;
  vi.spyOn(api, "messages").mockImplementation(() => calls[idx++]!.promise);

  const run1 = readSteps("s-live", 10, undefined, 2, { urgent: true });
  expect(idx).toBe(1);
  // Late /work arrives while the first single-row fetch is already in flight.
  expect(seedSpans([{ session: "s-live", from: 10, brief: true, blocks: [tool(11)] }])).toBe(true);
  first.resolve({ blocks: [tool(11), tool(12)], start: 10, end: 13, more: false });
  const sp1 = await run1;
  expect(stepsOf(sp1.blocks, true).map((b) => b.id)).toEqual(["t11", "t12"]);

  // Once the turn ends, readSteps must not be stuck on a stale coming promise.
  const run2 = readSteps("s-live", 10, 20, undefined, { urgent: true });
  expect(idx).toBe(2);
  second.resolve({ blocks: [tool(15)], start: 13, end: 20, more: false });
  const sp2 = await run2;
  expect(stepsOf(sp2.blocks, false).map((b) => b.id)).toEqual(["t11", "t12", "t15"]);
  expect(sp2.blocks).toHaveLength(3);
  expect(spanWhole("s-live", 10, 20)).toBe(true);
});

test("merging batch and row step reads keeps the result in either arrival order", async () => {
  const finished = { ...tool(11), result: { at: "11.1", text: "", error: true, images: ["shot.png"] } } as Block;

  // Stale batch arrives first while the single-row read is in flight; row read finishes with result.
  const first = deferred<MessagePage>();
  vi.spyOn(api, "messages")
    .mockReturnValueOnce(first.promise)
    .mockResolvedValue({ blocks: [], start: 10, end: 13, more: false, brief: true });
  const runA = readSteps("ord-a", 10, undefined, 1, { urgent: true });
  await Promise.resolve();
  expect(seedSpans([{ session: "ord-a", from: 10, brief: true, blocks: [tool(11)] }])).toBe(true);
  first.resolve({ blocks: [finished], start: 10, end: 13, more: false, brief: true });
  await runA;
  expect(stepsOf(spanBlocks("ord-a", 10) ?? [], false).map((b) => ({ id: b.id, error: b.result?.error, images: b.result?.images }))).toEqual([
    { id: "t11", error: true, images: ["shot.png"] },
  ]);

  // Finished single-row read arrives first; stale batch with the same step count arrives afterward.
  vi.spyOn(api, "messages")
    .mockResolvedValueOnce({ blocks: [finished], start: 10, end: 13, more: false, brief: true })
    .mockResolvedValue({ blocks: [], start: 10, end: 13, more: false, brief: true });
  await readSteps("ord-b", 10, undefined, 1, { urgent: true });
  seedSpans([{ session: "ord-b", from: 10, brief: true, blocks: [tool(11)] }]);
  expect(stepsOf(spanBlocks("ord-b", 10) ?? [], false).map((b) => ({ id: b.id, error: b.result?.error, images: b.result?.images }))).toEqual([
    { id: "t11", error: true, images: ["shot.png"] },
  ]);
});
