// The conversation at its end and the tab behind another (chat/scroll): nothing is drawn there,
// so what came meanwhile was followed by nothing and eased through, top to bottom, as the tab came
// back (kumo, 2026-11-26: Zen). Back in front it is at its end at once; so is more than a pane's
// height come in one frame; what a line written pushes up is still seen on its way.
import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { engineOf, expandDown } from "../src/chat/scroll/engine";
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

  test("stable page layout settlement snaps, nothing of it seen on its way", () => {
    const c = open(<p>one</p>, 1);
    frames = [];
    // Late image or tool row growth in the last row while tail has NOT changed.
    grew(240);
    expect(c.el.scrollTop).toBe(c.max());
    expect(frames).toHaveLength(0);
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
    // shown: its first frame drawn; ago: how long since (ms), its rows settled or not.
    const busy = (shown = true, ago = 1000) => {
      const host = document.createElement("div");
      document.body.append(host);
      root = createRoot(host);
      const proto = HTMLElement.prototype;
      Object.defineProperty(proto, "scrollHeight", { configurable: true, get(this: HTMLElement) { return this.getAttribute("role") === "log" ? Math.max(PANE, high + rest(this)) : 0; } });
      Object.defineProperty(proto, "clientHeight", { configurable: true, get(this: HTMLElement) { return this.getAttribute("role") === "log" ? PANE : 0; } });
      const draw = (on: boolean, tail = 1) => act(() => root!.render(<Scroll tail={tail} busy={on} older={async () => false} draw={() => {}} bottom={0}><div data-column><p>one</p></div></Scroll>));
      const then = vi.spyOn(performance, "now").mockReturnValue(performance.now() - ago);
      draw(true);
      const el = host.querySelector<HTMLElement>('[role="log"]')!;
      if (shown) painted();
      then.mockRestore();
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

    test("opened: shorter than its first layout before its first frame, at its end with no room", () => {
      const c = busy(false), at = c.el.scrollTop;
      c.by(-338);
      expect([c.el.scrollTop, c.rest()]).toEqual([at - 338, 0]);
      play();
      const later = vi.spyOn(performance, "now").mockReturnValue(performance.now() + 1000);
      c.by(-29);
      later.mockRestore();
      expect([c.el.scrollTop, c.rest()]).toEqual([at - 338, 29]);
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
      expect(d.el.style.getPropertyValue("--room")).toBe("");
    });

    test("just opened: its rows settling shorter leave no room under them", () => {
      const c = busy(true, 100), at = c.el.scrollTop;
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

  test("a row's box is as tall as what is drawn in it, and nothing else gives it a height", () => {
    const c = open(<Row><p>one</p></Row>);
    const box = c.el.querySelector<HTMLElement>("[data-box]")!, inner = box.firstElementChild as HTMLElement;
    inner.getBoundingClientRect = () => ({ height: 40.5, width: 300, top: 0 }) as DOMRect;
    Object.defineProperty(inner, "offsetHeight", { configurable: true, value: 41 });
    act(() => engineOf(c.el)!.measure());
    expect(box.style.height).toBe("40.5px");
    // No size at all: taken out of the page, not nothing tall.
    inner.getBoundingClientRect = () => ({ height: 0, width: 0, top: 0 }) as DOMRect;
    Object.defineProperty(inner, "offsetHeight", { configurable: true, value: 0 });
    act(() => engineOf(c.el)!.measure());
    expect(box.style.height).toBe("40.5px");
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

  // What is seen goes to its place by animations of the browser's (slide.ts): here each is kept as it
  // was made, on a clock of its own, and read as the browser would draw it.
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
    /** ms on, the first frame drawn. */
    const on = (ms: number) => {
      for (const a of plays) a.startTime ??= performance.now();
      vi.advanceTimersByTime(ms);
      for (const a of plays) if (!a.over && performance.now() - a.startTime! >= a.ms) act(() => a.end?.());
    };
    const proto = HTMLElement.prototype, rect = proto.getBoundingClientRect;
    beforeEach(() => {
      plays = [];
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "performance"] });
      vi.advanceTimersByTime(5000);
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

    describe("words written on", () => {
      /** The chat at its end, words being written; seen: where its row is on the screen, from where it stood. */
      const written = () => {
        const c = open(<Row><p>one</p></Row>), from = c.el.scrollTop, row = c.el.querySelector("[data-box]")!;
        c.draw(<Row><p>one, and</p></Row>, 2);
        return { ...c, from, row, seen: () => off(row) - (c.el.scrollTop - from) };
      };

      test("a line more: the scroll is at its end at once, what is seen goes up to it from where it stood", () => {
        const c = written();
        grew(23);
        expect([c.el.scrollTop, c.seen()]).toEqual([c.max(), 0]);
        const ways = Array.from({ length: 24 }, () => (on(16), c.seen()));
        expect([...ways].sort((a, b) => b - a)).toEqual(ways);
        expect(ways.at(-1)).toBe(-23);
        expect(plays.every((a) => a.over)).toBe(true);
        expect(c.el.querySelector<HTMLElement>("[data-column]")!.style.contain).toBe("");
      });

      test("the next comes midway: no jump, its speed kept", () => {
        const c = written(), ways = [0];
        for (let i = 0; i < 40; i++) {
          if (i % 5 === 0 && i < 20) grew(23);
          on(16);
          ways.push(c.seen());
        }
        const steps = ways.slice(1).map((x, i) => ways[i]! - x);
        expect(Math.min(...steps)).toBeGreaterThanOrEqual(0);
        expect(Math.max(...steps)).toBeLessThan(8);
        // One line after another is one way up, not a stop at each.
        expect(Math.min(...steps.slice(3, 20))).toBeGreaterThan(1.5);
        expect(ways.at(-1)).toBe(-92);
      });

      test("shorter midway: what was still to come up goes less far, and nothing is seen going down", () => {
        const c = written(), seen = [0];
        grew(60);
        on(32);
        seen.push(c.seen());
        grew(-20);
        seen.push(c.seen());
        expect(seen[2]).toBeCloseTo(seen[1]!, 0);
        for (let i = 0; i < 24; i++) (on(16), seen.push(c.seen()));
        expect([...seen.slice(2)].sort((a, b) => b - a)).toEqual(seen.slice(2));
        expect(seen.at(-1)).toBe(-40);
      });

      test("shorter over the last words as more comes under them: nothing goes back down", () => {
        const c = open(<Row>{run}</Row>), row = c.el.querySelector("[data-box]")!;
        const words = last(c.el);
        c.draw(<Row>{run}</Row>, 2);
        const from = c.el.scrollTop;
        // One agent's "thinking" goes (23px) in the frame another message comes (65px).
        words.top -= 23;
        grew(42);
        expect([c.el.scrollTop, off(row)]).toEqual([from + 42, 42]);
      });

      test("the reader's hand on it: nothing moves till it is off", () => {
        const c = written();
        act(() => void c.el.dispatchEvent(new WheelEvent("wheel", { deltaY: 80 })));
        grew(23);
        expect([c.el.scrollTop, plays.length]).toEqual([c.from, 0]);
        act(() => void vi.advanceTimersByTime(200));
        expect([c.el.scrollTop, c.seen()]).toEqual([c.max(), 0]);
      });

      test("more still to go than is seen at once: at its end", () => {
        const c = written();
        grew(PANE - 100);
        on(16);
        grew(200);
        expect([c.el.scrollTop, off(c.row)]).toEqual([c.max(), 0]);
      });

      test("the turn over, the room is given up once, only down to the end", () => {
        const draw = (on: boolean) => act(() => root!.render(<Scroll tail={1} busy={on} snapshot={0} older={async () => false} draw={() => {}} bottom={0}><div data-column><Row><p>one</p></Row></div></Scroll>));
        const c = open(<Row><p>one</p></Row>), room = () => parseFloat(c.el.style.getPropertyValue("--room")) || 0;
        Object.defineProperty(HTMLElement.prototype, "scrollHeight", { configurable: true, get(this: HTMLElement) { return this.getAttribute("role") === "log" ? high + room() : 0; } });
        draw(true);
        vi.advanceTimersByTime(1000);
        const from = c.el.scrollTop, row = c.el.querySelector("[data-box]")!, seen = () => off(row) - (c.el.scrollTop - from);
        grew(-39);
        expect([c.el.scrollTop, room()]).toEqual([from, 39]);
        draw(false);
        act(() => void vi.advanceTimersByTime(700));
        expect([c.el.scrollTop, room(), seen()]).toEqual([from - 39, 0, 0]);
        const ways = Array.from({ length: 24 }, () => (on(16), seen()));
        expect([...ways].sort((a, b) => a - b)).toEqual(ways);
        expect(ways.at(-1)).toBe(39);
      });
    });

    describe("a message sent", () => {
      const send = (more: number) => {
        const c = open(<Row><p>one</p></Row>), e = engineOf(c.el)!, from = c.el.scrollTop, row = c.el.querySelector("[data-box]")!, told: string[] = [];
        e.sent = { from, go: () => void told.push("go"), lost: () => void told.push("lost") };
        high += more;
        act(() => e.toEnd("send"));
        /** Where the row is on the screen, from where it stood. */
        return { ...c, from, told, row, seen: () => off(row) - (c.el.scrollTop - from) };
      };

      test("the scroll is at its end at once; what is seen starts from where it stood", () => {
        const c = send(100);
        expect([c.el.scrollTop, c.seen(), c.told]).toEqual([c.max(), 0, ["go"]]);
        expect(c.el.querySelector<HTMLElement>("[data-column]")!.style.contain).toBe("layout");
        const ways = Array.from({ length: 20 }, () => (on(16), c.seen()));
        expect([...ways].sort((a, b) => b - a)).toEqual(ways);
        expect(ways.at(-1)).toBe(-100);
        // Over: nothing of it is left.
        expect(plays.every((a) => a.over)).toBe(true);
        expect(c.el.querySelector<HTMLElement>("[data-column]")!.style.contain).toBe("");
      });

      test("what comes meanwhile, or the composer one line again, joins it with no jump", () => {
        const c = send(100);
        on(16);
        const ways = [c.seen()];
        grew(-60);
        expect(c.el.scrollTop).toBe(c.from + 40);
        for (let i = 0; i < 40; i++) {
          const was = c.seen();
          if (i === 6) (grew(30), expect(c.seen()).toBeCloseTo(was, 0));
          on(16);
          ways.push(c.seen());
        }
        expect(ways[0]).toBeGreaterThan(-5);
        expect(ways.at(-1)).toBe(-70);
        expect(Math.max(...ways.slice(1).map((x, i) => Math.abs(x - ways[i]!)))).toBeLessThan(15);
      });

      test("the reader scrolls meanwhile: the scroll is theirs, what is on its way gets there", () => {
        const c = send(100);
        on(80);
        const was = c.seen(), n = plays.length;
        act(() => void c.el.dispatchEvent(new WheelEvent("wheel", { deltaY: -80 })));
        expect(c.seen()).toBeCloseTo(was, 5);
        c.el.scrollTop -= 80;
        act(() => void c.el.dispatchEvent(new Event("scroll")));
        grew(30);
        expect([c.el.scrollTop, plays.length]).toEqual([c.from + 20, n]);
        on(300);
        expect(off(c.row)).toBe(0);
      });

      test("more than is seen at once: at its end, nothing on its way", () => {
        const c = send(PANE + 1);
        expect([c.el.scrollTop, c.told, plays.length]).toEqual([c.max(), ["lost"], 0]);
        expect(c.el.querySelector<HTMLElement>("[data-column]")!.style.contain).toBe("");
      });
    });
  });
});
