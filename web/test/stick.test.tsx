// The conversation at its end and the tab behind another (chat/stick.tsx): nothing is drawn there,
// so what came meanwhile was followed by nothing and eased through, top to bottom, as the tab came
// back (kumo, 2026-11-26: Zen). Back in front it is at its end at once; so is more than a pane's
// height come in one frame; a line written is still eased.
import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { expandDown, Stick } from "../src/chat/stick";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const PANE = 600;
let high = 0; // the conversation's height
let hidden = false;
let resized: (() => void)[] = [];
let frames: FrameRequestCallback[] = [];
let root: Root | null = null;

beforeEach(() => {
  high = 2000;
  hidden = false;
  resized = [];
  frames = [];
  vi.stubGlobal("ResizeObserver", class { constructor(f: () => void) { resized.push(f); } observe() {} disconnect() {} });
  vi.stubGlobal("requestAnimationFrame", (f: FrameRequestCallback) => frames.push(f));
  vi.stubGlobal("cancelAnimationFrame", () => void (frames = []));
  Object.defineProperty(document, "hidden", { configurable: true, get: () => hidden });
  Object.defineProperty(document, "visibilityState", { configurable: true, get: () => (hidden ? "hidden" : "visible") });
});
afterEach(() => {
  act(() => root?.unmount());
  root = null;
  vi.unstubAllGlobals();
});

function open(rows: ReactNode, tail = 1) {
  const host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  const draw = (rows: ReactNode, tail: number, snapshot = 0) =>
    act(() => root!.render(<Stick tail={tail} older={async () => false} draw={() => {}} snapshot={snapshot} bottom={0}><div data-column>{rows}</div></Stick>));
  // The pane laid out before the first draw reads it: the log's own sizes, as a browser has them.
  const proto = HTMLElement.prototype;
  const sizes = { scrollHeight: () => high, clientHeight: () => PANE };
  for (const [k, f] of Object.entries(sizes)) Object.defineProperty(proto, k, { configurable: true, get(this: HTMLElement) { return this.getAttribute("role") === "log" ? f() : 0; } });
  draw(rows, tail);
  const el = host.querySelector<HTMLElement>('[role="log"]')!;
  return { el, draw, max: () => high - PANE };
}
const grew = (by: number) => act(() => ((high += by), resized.forEach((f) => f())));

describe("a chat at its end", () => {
  test("opens at its end", () => {
    const c = open(<p>one</p>);
    expect(c.el.scrollTop).toBe(c.max());
  });

  test("a temporary scroll clamp while replacing cached rows preserves the end until the reader scrolls", () => {
    const c = open(<p>cached</p>);
    // The column is back to its measured height before ResizeObserver runs.
    const clamp = () => {
      c.el.scrollTop = c.max() - 40;
      act(() => { c.el.dispatchEvent(new Event("scroll")); });
    };
    clamp();
    expect(c.el.scrollTop).toBe(c.max());

    act(() => void c.el.dispatchEvent(new WheelEvent("wheel", { deltaY: -40 })));
    clamp();
    expect(c.el.scrollTop).toBe(c.max() - 40);
  });

  test("scrolling out of a preview releases the chat only when the chat itself moves", () => {
    const c = open(<p>preview</p>);
    const frame = document.createElement("iframe");
    // happy-dom has no hover state. The frame's wheel never bubbles to the log.
    const query = c.el.querySelector.bind(c.el);
    vi.spyOn(c.el, "querySelector").mockImplementation((selector) => selector === "iframe:hover" ? frame : query(selector));
    const scroll = (top: number) => {
      c.el.scrollTop = top;
      act(() => { c.el.dispatchEvent(new Event("scroll")); });
    };
    grew(60);
    expect(c.el.scrollTop).toBe(c.max());
    const read = c.max() - 1.5;
    scroll(read);
    grew(200);
    expect(c.el.scrollTop).toBe(read);
    scroll(c.max());
    const again = c.max() - 20;
    scroll(again);
    grew(80);
    expect(c.el.scrollTop).toBe(again);
    scroll(c.max());
    grew(60);
    expect(c.el.scrollTop).toBe(c.max());
  });

  test("a server snapshot opens at the bottom unless the reader has moved away", () => {
    const c = open(<p>cached</p>);
    high += 200;
    c.draw(<p>updated</p>, 2, 1);
    expect(c.el.scrollTop).toBe(c.max());
    expect(c.el.parentElement!.querySelector("button")).toBeNull();

    act(() => void c.el.dispatchEvent(new WheelEvent("wheel", { deltaY: -50 })));
    c.el.scrollTop = 300;
    high += 150;
    c.draw(<p>more</p>, 3, 2);
    expect(c.el.scrollTop).toBe(300);
    expect(c.el.parentElement!.querySelector("button")).not.toBeNull();
  });

  test("back in front after what was said behind another tab: at the end before any frame", () => {
    const c = open(<p>one</p>);
    hidden = true;
    document.dispatchEvent(new Event("visibilitychange"));
    high += 300; // no change of height is told, no frame runs, behind
    hidden = false;
    document.dispatchEvent(new Event("visibilitychange"));
    expect(c.el.scrollTop).toBe(c.max());
    expect(frames).toHaveLength(0);
  });

  test("scrolled up, coming back in front moves nothing", () => {
    const c = open(<p>one</p>);
    act(() => void c.el.dispatchEvent(new WheelEvent("wheel", { deltaY: -50 })));
    c.el.scrollTop = 300;
    high += 300;
    document.dispatchEvent(new Event("visibilitychange"));
    grew(5000);
    expect(c.el.scrollTop).toBe(300);
  });

  test("stable page layout settlement snaps without scheduling ease-scroll animation", () => {
    const c = open(<p>one</p>, 1);
    frames = [];
    // Late image or tool row growth in the last row while tail has NOT changed.
    grew(240);
    expect(c.el.scrollTop).toBe(c.max());
    expect(frames).toHaveLength(0);
    // Once a real new message arrives (tail changes), growth eases via rAF as usual.
    c.draw(<p>one and two</p>, 2);
    grew(120);
    expect(frames.length).toBeGreaterThan(0);
  });

  test("expandDown keeps header stationary on open and resumes following when collapsed back", () => {
    const c = open(<p>one</p>, 1);
    const before = c.el.scrollTop;
    act(() => expandDown(c.el));
    // Expanding a huge tool list grows downward; scrollTop does NOT jump to the new bottom.
    grew(1800);
    expect(c.el.scrollTop).toBe(before);
    // Collapsing back to the original height returns to foot and resumes following.
    grew(-1800);
    expect(c.el.scrollTop).toBe(c.max());
    // Subsequent new message follows again.
    c.draw(<p>two</p>, 2);
    frames = [];
    grew(80);
    expect(frames.length).toBeGreaterThan(0);
  });


  // Where the last words begin in the column, set by the test (no layout here).
  const run = <div data-row><div data-seq="1"><div data-said="a">before</div></div><div data-seq="2"><p>line</p><div data-said="a">last</div></div></div>;
  const last = (el: HTMLElement, whole = false) => {
    const at = { top: 0 };
    const moved = [[...el.querySelectorAll<HTMLElement>("[data-said]")].at(-1)!, ...(whole ? [el.querySelector<HTMLElement>("[data-row]")!] : [])];
    for (const x of moved) x.getBoundingClientRect = () => ({ top: at.top }) as DOMRect;
    return at;
  };

  test("a line come late over the last words leaves them where they are, at once", () => {
    const c = open(run);
    const words = last(c.el);
    c.draw(run, 2);
    const from = c.el.scrollTop;
    words.top += 20;
    grew(20);
    expect(c.el.scrollTop).toBe(from + 20);
  });

  test("shorter over the last words as more comes under them: nothing goes back down", () => {
    const c = open(run);
    const words = last(c.el, true);
    c.draw(run, 2);
    const from = c.el.scrollTop;
    // One agent's "thinking" goes (23px) in the frame another message comes (65px).
    words.top -= 23;
    grew(42);
    expect(c.el.scrollTop).toBe(from);
    expect(frames.length).toBeGreaterThan(0);
  });

  test("the last row gone for one as tall: what comes over the new one next leaves it where it is", () => {
    const c = open(<p key="inviting">inviting</p>);
    c.draw(<p key="joined">joined</p>, 2);
    let top = 0;
    c.el.querySelector("p")!.getBoundingClientRect = () => ({ top }) as DOMRect;
    const from = c.el.scrollTop;
    top = 33;
    grew(33);
    expect(c.el.scrollTop).toBe(from + 33);
  });

  test("fingers resting at the end move nothing and let nothing go; a real scroll does", () => {
    const c = open(<p>one</p>);
    let now = 1000;
    const wheel = (deltaY: number, deltaX = 0, after = 16) => {
      const e = new WheelEvent("wheel", { deltaY, deltaX, bubbles: true, cancelable: true });
      Object.defineProperty(e, "timeStamp", { value: (now += after) });
      act(() => void c.el.dispatchEvent(e));
      return e.defaultPrevented;
    };
    for (const d of [-1, 1, -1, -1, 1, 2, -1]) expect(wheel(d)).toBe(true);
    // Sideways first, slanting, and drifting one way for long: resting still.
    expect(wheel(0, 1, 400)).toBe(true);
    expect(wheel(-1, 1)).toBe(true);
    for (let i = 0; i < 12; i++) expect(wheel(-1, 0, 100)).toBe(true);
    // Followed still.
    grew(60);
    expect(c.el.scrollTop).toBe(c.max());
    // One gesture of small steps gone far enough is a scroll.
    expect([-1, -1, -1, -1, -1].map((d) => wheel(d))).toContain(false);
    c.el.scrollTop = c.max() - 40;
    const read = c.el.scrollTop;
    grew(60);
    expect(c.el.scrollTop).toBe(read);
  });

  describe("while an agent works", () => {
    // A browser's own: the room under the last row is height too, and a place past the end is brought back to it.
    const rest = (el: HTMLElement) => parseFloat(el.style.getPropertyValue("--rest")) || 0;
    // ago: opened how long since (ms), its rows settled or not.
    const busy = (ago = 1000) => {
      const host = document.createElement("div");
      document.body.append(host);
      root = createRoot(host);
      const proto = HTMLElement.prototype;
      Object.defineProperty(proto, "scrollHeight", { configurable: true, get(this: HTMLElement) { return this.getAttribute("role") === "log" ? Math.max(PANE, high + rest(this)) : 0; } });
      Object.defineProperty(proto, "clientHeight", { configurable: true, get(this: HTMLElement) { return this.getAttribute("role") === "log" ? PANE : 0; } });
      const draw = (on: boolean, tail = 1) => act(() => root!.render(<Stick tail={tail} busy={on} older={async () => false} draw={() => {}} bottom={0}><div data-column><p>one</p></div></Stick>));
      const then = vi.spyOn(performance, "now").mockReturnValue(performance.now() - ago);
      draw(true);
      then.mockRestore();
      const el = host.querySelector<HTMLElement>('[role="log"]')!;
      const by = (px: number, told = true) => {
        high += px;
        el.scrollTop = Math.min(el.scrollTop, el.scrollHeight - PANE);
        if (told) act(() => resized.forEach((f) => f()));
      };
      return { el, draw, by, rest: () => rest(el) };
    };
    const play = () => { for (let i = 0; i < 200 && frames.length; i++) act(() => frames.splice(0).forEach((f) => f(performance.now()))); };

    test("a line gone at the end leaves its room; what comes fills it before anything moves", () => {
      const c = busy(), at = c.el.scrollTop;
      c.by(-29);
      expect([c.el.scrollTop, c.rest()]).toEqual([at, 29]);
      c.by(20);
      expect([c.el.scrollTop, c.rest()]).toEqual([at, 9]);
      c.by(-20);
      c.by(60);
      expect(c.rest()).toBe(0);
      expect(c.el.scrollTop).toBe(at + 31);
    });

    test("cut short before its change of height is told: kept, and still following", () => {
      const c = busy(), at = c.el.scrollTop;
      c.by(-29, false);
      act(() => void c.el.dispatchEvent(new Event("scroll")));
      expect([c.el.scrollTop, c.rest()]).toEqual([at, 29]);
      c.by(40);
      expect(c.el.scrollTop).toBe(at + 11);
    });

    test("shorter than the pane: what was seen stays too", () => {
      high = PANE + 20;
      const c = busy();
      expect(c.el.scrollTop).toBe(20);
      c.by(-50);
      expect([c.el.scrollTop, c.rest()]).toEqual([20, 50]);
    });

    test("the turn over, the room is given up once, only down to the end", () => {
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "performance"] });
      try {
        const c = busy(), at = c.el.scrollTop;
        vi.advanceTimersByTime(1000);
        c.by(-29);
        c.draw(false);
        c.by(-10);
        expect([c.el.scrollTop, c.rest()]).toEqual([at, 39]);
        act(() => void vi.advanceTimersByTime(700));
        const seen = [c.el.scrollTop];
        for (let i = 0; i < 200 && frames.length; i++) {
          vi.advanceTimersByTime(16);
          act(() => frames.splice(0).forEach((f) => f(performance.now())));
          seen.push(c.el.scrollTop);
        }
        expect(seen.at(-1)).toBe(at - 39);
        expect(seen.length).toBeGreaterThan(4);
        expect([...seen].sort((a, b) => b - a)).toEqual(seen);
        expect(c.rest()).toBe(0);
      } finally {
        vi.useRealTimers();
      }
    });

    test("the reader's own press, and no agent at work: down at once, no room", () => {
      const c = busy(), at = c.el.scrollTop;
      act(() => void c.el.dispatchEvent(new MouseEvent("click", { bubbles: true })));
      c.by(-200);
      expect([c.el.scrollTop, c.rest()]).toEqual([at - 200, 0]);
      play();
      act(() => root!.unmount());
      const idle = busy();
      idle.draw(false);
      act(() => root!.unmount());
      root = null;
      const d = open(<p>one</p>);
      grew(-30);
      expect(d.el.style.getPropertyValue("--rest")).toBe("");
    });

    test("just opened: its rows settling shorter leave no room under them", () => {
      const c = busy(100), at = c.el.scrollTop;
      c.by(-200);
      expect([c.el.scrollTop, c.rest()]).toEqual([at - 200, 0]);
    });

    test("scrolled up, the room goes unseen", () => {
      const c = busy();
      c.by(-29);
      act(() => void c.el.dispatchEvent(new WheelEvent("wheel", { deltaY: -200 })));
      c.el.scrollTop -= 200;
      const at = c.el.scrollTop;
      act(() => void c.el.dispatchEvent(new Event("scroll")));
      expect([c.el.scrollTop, c.rest()]).toEqual([at, 0]);
    });
  });
});
