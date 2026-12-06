// What an agent was given, as kept (docs/inputs.md "记账"): by input, its text whole, its size in
// characters and by part and section; one kept before 0.2.112 (fragments' names, no sizes) still
// read, its characters counted here.
import { describe, expect, test } from "vitest";
import { charsOf, givenOf, recOf, sizeRows } from "../src/chat/given";

const TEXT =
  "<iridium>\n<todo>choose your nick</todo>\n</iridium>\n" +
  '<channel id="c1" name="room">\n<members>\n<member name="kumo" id="kumo"/>\n</members>\n<message id="3"><author name="kumo"/>看看</message>\n</channel>';

const NEW = {
  kind: "iridium",
  parts: [
    { kind: "iridium", sections: [{ name: "todo", chars: 30 }], chars: 52 },
    { kind: "channel", sections: [{ name: "members", chars: 50 }, { name: "messages", chars: 46 }], chars: 136 },
  ],
  chars: 189,
  text: TEXT,
};

const OLD = {
  kind: "turn-prefix",
  text: "[kumo] #11: look\n\n<channel-context>\nYou are codex.\n</channel-context>",
  parts: [{ source: "prompts:channel.context.line", values: { seq: "9", who: "claude", time: "01-01 01:00" } }],
};

describe("what a session was given", () => {
  test("by input, the latest for each; its system prompt, kept as a record of its own", () => {
    const list = [
      { id: 4, at: 4, input: "c", seq: 3, record: NEW },
      { id: 3, at: 3, input: "b", record: { kind: "message", text: "[网页] again", chars: 10, parts: [{ kind: "message", sections: [{ name: "tag", chars: 5 }, { name: "words", chars: 5 }], chars: 10 }] } },
      { id: 2, at: 2, input: "b", record: { kind: "message", text: "[网页] old" } },
      { id: 1, at: 1, record: { kind: "system", text: "SYS", chars: 3, parts: [{ kind: "system", sections: [{ name: "self", chars: 3 }], chars: 3 }] } },
    ];
    const g = givenOf(list);
    expect(g.system?.text).toBe("SYS");
    expect(g.byInput.get("b")?.text).toBe("[网页] again");
    expect(g.byInput.get("c")).toEqual({ kind: "iridium", text: TEXT, chars: 189, parts: NEW.parts });
  });

  test("one kept before 0.2.112: its text, its characters counted (runes), no parts", () => {
    expect(recOf(OLD)).toEqual({ kind: "turn-prefix", text: OLD.text, chars: charsOf(OLD.text), parts: [] });
    expect(charsOf("看👍a")).toBe(3);
    expect(recOf({ kind: "message", text: "" })).toBeUndefined();
  });

  test("its size opened: each part and its sections; one part alone, its sections; nothing more, none", () => {
    expect(sizeRows(recOf(NEW)!)).toEqual([
      { name: "iridium", chars: 52, under: false },
      { name: "todo", chars: 30, under: true },
      { name: "channel", chars: 136, under: false },
      { name: "members", chars: 50, under: true },
      { name: "messages", chars: 46, under: true },
    ]);
    const msg = recOf({ kind: "message", text: "[网页] hi", chars: 7, parts: [{ kind: "message", sections: [{ name: "tag", chars: 5 }, { name: "words", chars: 2 }], chars: 7 }] })!;
    expect(sizeRows(msg)).toEqual([
      { name: "tag", chars: 5, under: false },
      { name: "words", chars: 2, under: false },
    ]);
    expect(sizeRows(recOf({ kind: "tool-result", text: "x", chars: 1, parts: [{ kind: "tool-result", sections: [{ name: "words", chars: 1 }], chars: 1 }] })!)).toEqual([]);
    expect(sizeRows(recOf(OLD)!)).toEqual([]);
  });
});
