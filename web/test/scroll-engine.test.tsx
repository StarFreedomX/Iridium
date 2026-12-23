// The conversation at its end and the tab behind another (chat/scroll): nothing is drawn there,
// so what came meanwhile was followed by nothing and eased through, top to bottom, as the tab came
// back (kumo, 2026-11-26: Zen). Back in front it is at its end at once; so is more than a pane's
// height come in one frame; what a line written pushes up is still seen on its way.
import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { expandDown, toEnd } from "../src/chat/scroll/engine";
import { Row, Scroll } from "../src/chat/scroll/scroll";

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
  // One asked for is let go by its own number, as a browser does; the others are drawn.
  let n = 0;
  const asked = new Map<number, FrameRequestCallback>();
  vi.stubGlobal("requestAnimationFrame", (f: FrameRequestCallback) => (asked.set(++n, f), frames.push(f), n));
  vi.stubGlobal("cancelAnimationFrame", (id: number) => void (frames = frames.filter((f) => f !== asked.get(id))));
  Object.defineProperty(document, "hidden", { configurable: true, get: () => hidden });
  Object.defineProperty(document, "visibilityState", { configurable: true, get: () => (hidden ? "hidden" : "visible") });
});
afterEach(() => {
  act(() => root?.unmount());
  root = null;
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

/** What was drawn is on the screen. */
const painted = () => { for (let i = 0; i < 2; i++) act(() => frames.splice(0).forEach((f) => f(performance.now()))); };

function open(rows: ReactNode, tail = 1) {
  const host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  const draw = (rows: ReactNode, tail: number, snapshot = 0) =>
    act(() => root!.render(<Scroll tail={tail} older={async () => false} draw={() => {}} snapshot={snapshot} bottom={0}><div data-column>{rows}</div></Scroll>));
  // The pane laid out before the first draw reads it: the log's own sizes, as a browser has them.
  const proto = HTMLElement.prototype;
  const sizes = { scrollHeight: () => high, clientHeight: () => PANE };
  for (const [k, f] of Object.entries(sizes)) Object.defineProperty(proto, k, { configurable: true, get(this: HTMLElement) { return this.getAttribute("role") === "log" ? f() : 0; } });
  draw(rows, tail);
  const el = host.querySelector<HTMLElement>('[role="log"]')!;
  painted();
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

  test("back in front after what was said behind another tab: at the end at once", () => {
    const c = open(<p>one</p>);
    hidden = true;
    document.dispatchEvent(new Event("visibilitychange"));
    high += 300; // no change of height is told, no frame runs, behind
    hidden = false;
    document.dispatchEvent(new Event("visibilitychange"));
    expect(c.el.scrollTop).toBe(c.max());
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

  test("what grows late in the last row, nothing new said, is followed", () => {
    const c = open(<p>one</p>, 1);
    // Late image or tool row growth in the last row while tail has NOT changed.
    grew(240);
    expect(c.el.scrollTop).toBe(c.max());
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
    grew(80);
    expect(c.el.scrollTop).toBe(c.max());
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
    const rest = (el: HTMLElement) => parseFloat(el.style.getPropertyValue("--room")) || 0;
    // shown: its first frame drawn; settled: long ago. The clock stands still between.
    const busy = (shown = true, settled = true) => {
      const host = document.createElement("div");
      document.body.append(host);
      root = createRoot(host);
      const proto = HTMLElement.prototype;
      Object.defineProperty(proto, "scrollHeight", { configurable: true, get(this: HTMLElement) { return this.getAttribute("role") === "log" ? Math.max(PANE, high + rest(this)) : 0; } });
      Object.defineProperty(proto, "clientHeight", { configurable: true, get(this: HTMLElement) { return this.getAttribute("role") === "log" ? PANE : 0; } });
      const draw = (on: boolean, tail = 1) => act(() => root!.render(<Scroll tail={tail} busy={on} older={async () => false} draw={() => {}} bottom={0}><div data-column><p>one</p></div></Scroll>));
      const opened = performance.now(), clock = vi.spyOn(performance, "now").mockReturnValue(opened);
      draw(true);
      const el = host.querySelector<HTMLElement>('[role="log"]')!;
      if (shown) painted();
      if (settled) clock.mockReturnValue(opened + 3_600_000);
      const by = (px: number, told = true) => {
        high += px;
        el.scrollTop = Math.min(el.scrollTop, el.scrollHeight - PANE);
        if (told) act(() => resized.forEach((f) => f()));
      };
      return { el, draw, by };
    };

    test("a line gone at the end moves nothing; what comes fills its room first", () => {
      const c = busy(), at = c.el.scrollTop;
      c.by(-29);
      expect(c.el.scrollTop).toBe(at);
      c.by(20);
      expect(c.el.scrollTop).toBe(at);
      c.by(-20);
      c.by(60);
      expect(c.el.scrollTop).toBe(at + 31);
    });

    test("cut short before its change of height is told: kept, and still following", () => {
      const c = busy(), at = c.el.scrollTop;
      c.by(-29, false);
      act(() => void c.el.dispatchEvent(new Event("scroll")));
      expect(c.el.scrollTop).toBe(at);
      c.by(40);
      expect(c.el.scrollTop).toBe(at + 11);
    });

    test("shorter than the pane: what was seen stays too", () => {
      high = PANE + 20;
      const c = busy();
      expect(c.el.scrollTop).toBe(20);
      c.by(-50);
      expect(c.el.scrollTop).toBe(20);
    });

    test("opened: shorter than its first layout before its first frame, at its end", () => {
      const c = busy(false), at = c.el.scrollTop;
      c.by(-338);
      expect(c.el.scrollTop).toBe(at - 338);
    });

    test("the reader's own press, and no agent at work: down at once", () => {
      const c = busy(), at = c.el.scrollTop;
      act(() => void c.el.dispatchEvent(new MouseEvent("click", { bubbles: true })));
      c.by(-200);
      expect(c.el.scrollTop).toBe(at - 200);
      act(() => root!.unmount());
      root = null;
      const d = open(<p>one</p>);
      grew(-30);
      expect(d.el.scrollTop).toBe(d.max());
    });

    test("just opened: its rows settling shorter leave no room under them", () => {
      const c = busy(true, false), at = c.el.scrollTop;
      c.by(-200);
      expect(c.el.scrollTop).toBe(at - 200);
    });

    test("the turn over, the room is given up", async () => {
      const c = busy(), at = c.el.scrollTop;
      c.by(-39);
      expect(c.el.scrollTop).toBe(at);
      c.draw(false);
      await vi.waitFor(() => expect(c.el.scrollTop).toBe(at - 39), { timeout: 10_000 });
    });
  });

  test("a row nothing is drawn in is not the last words", () => {
    const c = open(<><Row><p>said</p></Row><Row>{null}</Row></>);
    let top = 0;
    c.el.querySelector("p")!.closest<HTMLElement>("[data-box]")!.getBoundingClientRect = () => ({ top }) as DOMRect;
    c.draw(<><Row><p>said</p></Row><Row>{null}</Row></>, 2);
    grew(0);
    const from = c.el.scrollTop;
    top = 33;
    grew(33);
    expect(c.el.scrollTop).toBe(from + 33);
  });

  test("the reader's hand on it: nothing moves till it is off", async () => {
    const c = open(<p>one</p>), from = c.el.scrollTop, now = performance.now();
    const clock = vi.spyOn(performance, "now").mockReturnValue(now);
    c.draw(<p>one, and</p>, 2);
    act(() => void c.el.dispatchEvent(new WheelEvent("wheel", { deltaY: 80 })));
    grew(23);
    expect(c.el.scrollTop).toBe(from);
    clock.mockReturnValue(now + 3_600_000);
    await vi.waitFor(() => expect(c.el.scrollTop).toBe(c.max()), { timeout: 10_000 });
  });

  test("a message sent from further up goes to the end, and what comes next is followed", () => {
    const c = open(<p>one</p>);
    act(() => void c.el.dispatchEvent(new WheelEvent("wheel", { deltaY: -50 })));
    c.el.scrollTop = 300;
    high += 100;
    act(() => toEnd(c.el));
    expect(c.el.scrollTop).toBe(c.max());
    grew(60);
    expect(c.el.scrollTop).toBe(c.max());
  });

  // What is seen goes to its place by animations of the browser's (docs/动画.md "走到位"): each is
  // kept here as it was made, on a clock of its own, and read as the browser would draw it.
  describe("on the way to its place", () => {
    type Play = { el: Element; frames: { offset: number; transform: string }[]; ms: number; startTime: number | null; over: boolean; end?: () => void };
    let plays: Play[] = [];
    const px = (t: string) => (t === "none" ? 0 : parseFloat(t.slice("translateY(".length)));
    /** How far off its place el is drawn now. */
    const off = (el: Element) => {
      const a = plays.findLast((a) => a.el === el && !a.over);
      if (!a) return 0;
      const at = a.startTime === null ? 0 : Math.min(1, (performance.now() - a.startTime) / a.ms), j = Math.max(1, a.frames.findIndex((f) => f.offset >= at));
      const [f, g] = [a.frames[j - 1]!, a.frames[j]!];
      return px(f.transform) + ((px(g.transform) - px(f.transform)) * (at - f.offset)) / (g.offset - f.offset || 1);
    };
    const proto = HTMLElement.prototype, rect = proto.getBoundingClientRect;
    beforeEach(() => {
      plays = [];
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "performance"] });
      vi.stubGlobal("DOMMatrixReadOnly", class { m42 = 0; });
      proto.getBoundingClientRect = function () { return (this.matches("[data-box]") ? { top: 500, bottom: 540, width: 300, height: 40 } : this.getAttribute("role") === "log" ? { top: 0, bottom: PANE, width: 300, height: PANE } : { top: 0, bottom: 0, width: 0, height: 0 }) as DOMRect; };
      proto.animate = function (frames: Keyframe[], o: KeyframeAnimationOptions) {
        const a: Play = { el: this, frames: frames as Play["frames"], ms: o.duration as number, startTime: null, over: false };
        plays.push(a);
        return Object.assign(a, { cancel: () => void (a.over = true), addEventListener: (_: string, f: () => void) => void (a.end = f) }) as unknown as Animation;
      };
    });
    afterEach(() => {
      vi.useRealTimers();
      proto.getBoundingClientRect = rect;
      delete (proto as { animate?: unknown }).animate;
    });

    /** The chat at its end, its row followed on the screen: seen() is where it is, from where it stood. */
    const watched = () => {
      const c = open(<Row><p>one</p></Row>), from = c.el.scrollTop, row = c.el.querySelector("[data-box]")!;
      const seen = () => off(row) - (c.el.scrollTop - from);
      /** Drawn on, a frame each 16 ms, till nothing is on its way: where it was seen in each. */
      const drawn = (frames = 1_000) => {
        const at = [seen()];
        for (let i = 0; i < frames && plays.some((a) => !a.over); i++) {
          for (const a of plays) a.startTime ??= performance.now();
          vi.advanceTimersByTime(16);
          for (const a of plays) if (!a.over && performance.now() - a.startTime! >= a.ms) act(() => a.end?.());
          at.push(seen());
        }
        return at;
      };
      return { ...c, row, seen, drawn };
    };
    const onlyUp = (at: number[]) => expect(at).toEqual([...at].sort((a, b) => b - a));

    test("lines written: up from where it stood, one come midway joining with no jump", () => {
      const c = watched();
      c.draw(<Row><p>one, and</p></Row>, 2);
      grew(23);
      expect([c.el.scrollTop, c.seen()]).toEqual([c.max(), 0]);
      const at = c.drawn(5), was = c.seen();
      expect(was).toBeLessThan(0);
      grew(23);
      expect(c.el.scrollTop).toBe(c.max());
      expect(c.seen()).toBeCloseTo(was, 0);
      at.push(...c.drawn());
      onlyUp(at);
      expect(at.at(-1)).toBe(-46);
    });

    test("shorter midway: it goes less far, never back down", () => {
      const c = watched();
      c.draw(<Row><p>one, and</p></Row>, 2);
      grew(60);
      const at = c.drawn(2), was = c.seen();
      grew(-20);
      expect(c.seen()).toBeCloseTo(was, 0);
      at.push(...c.drawn().slice(1));
      onlyUp(at);
      expect(at.at(-1)).toBe(-40);
    });

    test("a message sent: up from where it stood, the composer a line again on the way joining with no jump", () => {
      const c = watched();
      high += 100;
      act(() => toEnd(c.el));
      expect([c.el.scrollTop, c.seen()]).toEqual([c.max(), 0]);
      const at = c.drawn(3), was = c.seen();
      grew(-60);
      expect(c.seen()).toBeCloseTo(was, 0);
      at.push(...c.drawn().slice(1));
      onlyUp(at);
      expect(at.at(-1)).toBe(-40);
    });
  });
});
