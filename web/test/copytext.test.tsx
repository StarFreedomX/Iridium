// A selection across code, math, a mention, a link, a work line and what is folded copies its
// words (copytext.ts).
import { afterEach, beforeEach, describe, expect, test } from "vitest";
import { onCopy, plainText } from "../src/chat/copytext";

let host: HTMLDivElement;
beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
});
afterEach(() => {
  host.remove();
  getSelection()?.removeAllRanges();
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
