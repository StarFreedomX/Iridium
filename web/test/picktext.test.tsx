// 选择文字 (chat/picktext.tsx, chat/joystick.tsx; kumo, 2026-12-03): lines made of a text's measured
// pieces, the joystick's speed and steps, a held key's steps, the keys, what is copied across
// messages, and the menu item only where a finger pressed.
import { describe, expect, test } from "vitest";
import { copyText } from "../src/chat/picktext";
import { mergeLines, } from "../src/chat/picktext-lib";
import { t } from "../src/i18n";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const piece = (top: number, left: number, right: number, at: string, h = 20) => ({ top, bottom: top + h, left, right, at });

describe("lines", () => {
  test("pieces side by side are one line, its first and last the first and last pieces", () => {
    const lines = mergeLines([piece(0, 0, 100, "a"), piece(2, 100, 140, "b", 16), piece(20, 0, 80, "c"), piece(40, 0, 0, "empty"), piece(40, 0, 50, "d")]);
    expect(lines.map((l) => [l.first, l.last])).toEqual([["a", "b"], ["c", "c"], ["d", "d"]]);
    expect(lines[0]).toMatchObject({ top: 0, bottom: 20, left: 0, right: 140 });
  });
});

describe("what is copied", () => {
  test("a range across messages in a conversation, each message's part", () => {
    const log = document.createElement("div");
    log.setAttribute("role", "log");
    log.innerHTML = `<div data-said="Ann"><span data-nopick>Ann</span><p>hello there</p></div><div data-said="Bob"><p>good morning</p></div><div data-said="Cy"><p>never</p></div>`;
    document.body.append(log);
    const [a, b] = [...log.querySelectorAll("p")].map((p) => p.firstChild as Text);
    const r = document.createRange();
    r.setStart(a!, 6);
    r.setEnd(b!, 4);
    expect(copyText(r, log, (part) => part.toString())).toBe(`${t("pick.by", { who: "Ann" })}there\n\n${t("pick.by", { who: "Bob" })}good`);
    // Within one: its words, no name.
    r.setStart(b!, 5);
    r.setEnd(b!, 12);
    expect(copyText(r, log, (part) => part.toString())).toBe("morning");
    log.remove();
  });
});
