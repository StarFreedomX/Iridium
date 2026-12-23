import { beforeEach, describe, expect, it } from "vitest";
import type { Block } from "../src/api/types.gen";
import { byIdOf, rowIn } from "../src/store";
import { resetSpans, restoreSpans, seedSpans, spansMark } from "../src/chat/spans";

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

describe("rowIn", () => {
  it("finds a row by its id, the index made once for a list", () => {
    const list = [{ id: "a" }, { id: "b" }] as never[];
    expect(rowIn(list, "b")).toBe(list[1]);
    expect(rowIn(list, "c")).toBeUndefined();
    expect(rowIn(undefined, "a")).toBeUndefined();
    expect(byIdOf(list)).toBe(byIdOf(list));
  });
});
