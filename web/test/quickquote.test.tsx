// Quoting without the menu (kumo, 2026-12-08): a mouse's double click on a message's empty place
// quotes it, one on its words never (a word is chosen there), nor one that moved or chose words;
// 快捷引用 off (quickquote.ts), neither a double click nor a phone's swipe quotes. And a selection
// across code, math, a mention, a link, a work line and what is folded copies its words
// (copytext.ts).
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { Copyable } from "../src/chat/copyable";
import { onCopy, plainText } from "../src/chat/copytext";
import { doubleQuotes, inWords } from "../src/chat/reply-lib";
import { quickQuoteOn, setQuickQuote } from "../src/quickquote";
import { PHONE } from "../src/ui";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let host: HTMLDivElement;
let root: Root;
let phone = false;
beforeEach(() => {
  localStorage.clear();
  phone = false;
  vi.stubGlobal("matchMedia", (q: string) => ({ matches: phone && q === PHONE, media: q, onchange: null, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {}, dispatchEvent: () => false }));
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
  test("the rule: on, a mouse's, on blank, still, nothing chosen", () => {
    const yes = { on: true, mouse: true, blank: true, moved: 0, chose: false };
    expect(doubleQuotes(yes)).toBe(true);
    expect(doubleQuotes({ ...yes, on: false })).toBe(false);
    expect(doubleQuotes({ ...yes, mouse: false })).toBe(false);
    expect(doubleQuotes({ ...yes, blank: false })).toBe(false);
    expect(doubleQuotes({ ...yes, moved: 9 })).toBe(false);
    expect(doubleQuotes({ ...yes, chose: true })).toBe(false);
  });

  test("in the words' own blocks, even off their letters, is in the words", () => {
    const box = document.createElement("div");
    box.innerHTML = `<div class="pad"><p>words <b>bold</b></p><span class="chat-body-text"><span class="x"></span></span><div class="gap"></div><code>c</code></div>`;
    const q = (s: string) => box.querySelector(s)!;
    expect(inWords(q("p"), box)).toBe(true);
    expect(inWords(q("b"), box)).toBe(true);
    expect(inWords(q(".x"), box)).toBe(true);
    expect(inWords(q("code"), box)).toBe(true);
    expect(inWords(q(".gap"), box)).toBe(false);
    expect(inWords(q(".pad"), box)).toBe(false);
  });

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
  test("on unless turned off, kept here", () => {
    expect(quickQuoteOn()).toBe(true);
    setQuickQuote(false);
    expect(quickQuoteOn()).toBe(false);
    expect(localStorage.getItem("quick-quote")).toBe("0");
    setQuickQuote(true);
    expect(quickQuoteOn()).toBe(true);
    expect(localStorage.getItem("quick-quote")).toBeNull();
  });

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

  test("off: a phone's swipe to the left quotes nothing", () => {
    phone = true;
    const quote = vi.fn();
    draw(quote);
    const box = host.querySelector<HTMLElement>("[data-said]")!;
    const swipe = () =>
      act(() => {
        const ev = (type: string, x: number) => box.dispatchEvent(new PointerEvent(type, { bubbles: true, pointerId: 1, pointerType: "touch", clientX: x, clientY: 10 }));
        ev("pointerdown", 300);
        ev("pointermove", 280);
        ev("pointermove", 200);
        ev("pointerup", 200);
      });
    swipe();
    expect(quote).toHaveBeenCalledTimes(1);
    expect(box.className).toContain("touch-pan-y");
    act(() => setQuickQuote(false));
    expect(box.className).not.toContain("touch-pan-y");
    swipe();
    expect(quote).toHaveBeenCalledTimes(1);
  });
});

describe("a selection across what is drawn its own way", () => {
  const page = () => {
    host.innerHTML = `<div role="log"><div data-said="Ann">
      <div class="prose-ir">
        <p id="a">Run <code>go test</code> with <span class="ir-math" data-tex="$x^2$"><math><msup><mi>x</mi><mn>2</mn></msup></math></span> and <button type="button">@pi</button> or <a href="#">the docs</a>.</p>
        <pre><span class="select-none">go</span><code>func main() {}
  return</code></pre>
      </div>
      <div data-copy class="select-none" style="display:flex"><button type="button"><svg></svg>读取</button><span>main.go</span></div>
      <div aria-hidden="true" inert>folded away</div>
      <span class="select-none">not chosen</span>
      <ul><li>one</li><li>two</li></ul>
      <table><tbody><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></tbody></table>
      <p id="z">Last <span style="opacity:0">#3 10:20</span>words</p>
    </div></div>`;
    const r = document.createRange();
    r.setStart(host.querySelector("#a")!.firstChild!, 0);
    r.setEnd(host.querySelector("#z")!.lastChild!, 5);
    return r;
  };

  test("each gives its plain words; what is hidden or may not be chosen, none", () => {
    expect(plainText(page())).toBe(["Run go test with $x^2$ and @pi or the docs.", "", "func main() {}\n  return", "", "读取 main.go", "one", "two", "", "a\tb", "c\td", "", "Last words"].join("\n"));
  });

  test("a part of math is all of it; one wholly in it, its source", () => {
    page();
    const r = document.createRange();
    r.setStart(host.querySelector("mn")!.firstChild!, 0);
    r.setEnd(host.querySelector("mn")!.firstChild!, 1);
    expect(plainText(r)).toBe("$x^2$");
    // From the middle of a line: what is before it, none.
    const mid = document.createRange();
    mid.setStart(host.querySelector("code")!.firstChild!, 3);
    mid.setEnd(host.querySelector("code")!.nextSibling!, 5);
    expect(plainText(mid)).toBe("test with");
  });

  test("the window's copy puts them on the clipboard; outside a conversation, the browser's", () => {
    const r = page();
    getSelection()!.removeAllRanges();
    getSelection()!.addRange(r);
    const put = new Map<string, string>();
    const copy = () => {
      const e = new Event("copy", { cancelable: true }) as ClipboardEvent;
      Object.defineProperty(e, "clipboardData", { value: { setData: (k: string, v: string) => put.set(k, v) } });
      onCopy(e);
      return e.defaultPrevented;
    };
    expect(copy()).toBe(true);
    expect(put.get("text/plain")).toContain("$x^2$ and @pi");
    expect(put.get("text/html")).toContain("<code>go test</code>");
    expect(put.get("text/html")).not.toContain("folded away");
    put.clear();
    const out = document.createElement("p");
    out.textContent = "elsewhere";
    document.body.append(out);
    getSelection()!.selectAllChildren(out);
    expect(copy()).toBe(false);
    expect(put.size).toBe(0);
    out.remove();
  });
});
