// Quoting without the menu (kumo, 2026-12-08): a mouse's double click on a message's empty place
// quotes it, one on its words never (a word is chosen there), nor one that moved or chose words;
// 快捷引用 off (quickquote.ts), it quotes nothing.
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { Copyable } from "../src/chat/copyable";
import { setQuickQuote } from "../src/quickquote";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let host: HTMLDivElement;
let root: Root;
beforeEach(() => {
  localStorage.clear();
  vi.stubGlobal("matchMedia", (q: string) => ({ matches: false, media: q, onchange: null, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {}, dispatchEvent: () => false }));
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
  getSelection()?.removeAllRanges();
  vi.unstubAllGlobals();
});

const draw = (quote: () => void) =>
  act(() =>
    root.render(
      <Copyable copy="hi there" quote={quote} who="Ann">
        <div className="prose-ir">
          <p>
            hi <code>there</code>
          </p>
        </div>
        <span className="chat-body-text">words</span>
        <button type="button">key</button>
      </Copyable>,
    ),
  );

/** A mouse's double click on el: two presses (the second at dx px from the first), then dblclick. */
function dbl(el: Element, dx = 0) {
  const at = (detail: number, x: number) => ({ bubbles: true, cancelable: true, detail, clientX: x, clientY: 5, button: 0 });
  act(() => {
    el.dispatchEvent(new PointerEvent("pointerdown", { ...at(1, 500), pointerType: "mouse" }));
    el.dispatchEvent(new MouseEvent("mousedown", at(1, 500)));
    el.dispatchEvent(new MouseEvent("mousedown", at(2, 500 + dx)));
    el.dispatchEvent(new MouseEvent("dblclick", at(2, 500 + dx)));
  });
}

describe("a double click quotes on the empty place alone", () => {
  test("drawn: on the words, on code, on a key, nothing; on the message's empty place, quoted", () => {
    const quote = vi.fn();
    draw(quote);
    dbl(host.querySelector("p")!);
    dbl(host.querySelector("code")!);
    dbl(host.querySelector(".chat-body-text")!);
    dbl(host.querySelector("button")!);
    expect(quote).not.toHaveBeenCalled();
    dbl(host.querySelector("[data-said]")!);
    expect(quote).toHaveBeenCalledTimes(1);
  });

  test("moved between its presses, or with words chosen, nothing", () => {
    const quote = vi.fn();
    draw(quote);
    const box = host.querySelector("[data-said]")!;
    dbl(box, 12);
    expect(quote).not.toHaveBeenCalled();
    getSelection()!.selectAllChildren(host.querySelector("p")!);
    dbl(box);
    expect(quote).not.toHaveBeenCalled();
    getSelection()!.removeAllRanges();
    dbl(box);
    expect(quote).toHaveBeenCalledTimes(1);
  });

  test("the second press of one that quotes chooses no word; on the words it is the browser's", () => {
    const quote = vi.fn();
    draw(quote);
    const press = (el: Element, detail: number) => {
      const e = new MouseEvent("mousedown", { bubbles: true, cancelable: true, detail, clientX: 500, clientY: 5 });
      act(() => void el.dispatchEvent(e));
      return e.defaultPrevented;
    };
    const box = host.querySelector("[data-said]")!;
    press(box, 1);
    expect(press(box, 2)).toBe(true);
    press(host.querySelector("p")!, 1);
    expect(press(host.querySelector("p")!, 2)).toBe(false);
  });
});

describe("快捷引用", () => {
  test("off: a double click on the empty place quotes nothing; on again, it does", () => {
    const quote = vi.fn();
    draw(quote);
    const box = host.querySelector("[data-said]")!;
    act(() => setQuickQuote(false));
    dbl(box);
    expect(quote).not.toHaveBeenCalled();
    act(() => setQuickQuote(true));
    dbl(box);
    expect(quote).toHaveBeenCalledTimes(1);
  });

});
