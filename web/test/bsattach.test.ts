// Backspace in an empty box takes the attachments, two presses each (src/chat/bsattach.ts).
import { describe, expect, test } from "vitest";
import { press, type Press } from "../src/chat/bsattach";

const keys = ["a", "b"];
const bs = (o: Partial<Press> = {}): Press => ({ key: "Backspace", words: "", composing: false, keys, ...o });

describe("press", () => {
  test("two take it; two more the next", () => {
    const one = press(null, bs());
    const two = press(one.marked, bs());
    expect(two).toEqual({ marked: null, take: "b", ours: true });
    const three = press(two.marked, bs({ keys: ["a"] }));
    expect(three).toEqual({ marked: "a", ours: true });
    expect(press(three.marked, bs({ keys: ["a"] }))).toEqual({ marked: null, take: "a", ours: true });
  });
});
