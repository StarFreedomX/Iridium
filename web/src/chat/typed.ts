// Words being written, typed out (kumo, 2026-11-25: 它先人出来，然后再打字): the server tells a
// message being written at most every 120ms, a piece of words each time; drawn as it came, a line
// or two would show at once. What came since is let out a little at a time instead, as fast as
// the words have been coming, faster when behind, so the newest line is the one being typed. What
// was there as it was first drawn shows at once; with reduced motion all of it does.
//
// All that is being typed steps on one clock, some 30 times a second: each step is its Markdown
// read, its lines laid out and the page's layers gone through again, and at every frame of the
// screen, each message on its own, that was most of what a page did while agents wrote.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { reduced } from "../motion";

/** How far behind it may fall: what is left is let out over at most this long. */
const BEHIND = 300;
/** Between two steps (ms): this at least and then the next frame, every other one of a 60 Hz screen's. */
const STEP = 26;
/** A step whose drawing takes long (a long table, a long list: one block, read whole each time) is
 *  let wait this many times as long as it takes, up to SLOW. */
const REST = 8;
const SLOW = 100;

/** One message being typed. step: a little more of it shown; whether more is left. cost: how long
 *  its drawing takes (ms). */
type Typing = { step: (now: number) => boolean; cost: number };
const typing = new Set<Typing>();
let next: ReturnType<typeof setTimeout> | undefined;
let frame = 0;
function wind() {
  if (next !== undefined || frame || !typing.size) return;
  let cost = 0;
  for (const t of typing) cost += t.cost;
  next = setTimeout(() => {
    next = undefined;
    // In a frame: none while the page is not seen, and what was not shown then is let out after.
    frame = requestAnimationFrame(() => {
      frame = 0;
      const now = performance.now();
      for (const t of [...typing]) if (!t.step(now)) typing.delete(t);
      wind();
    });
  }, Math.min(SLOW, Math.max(STEP, cost * REST)));
}

/** The part of text shown now; live: words still come (once whole, what is left is let out as
 *  quickly, then all of it is shown). */
export function useTyped(text: string, live: boolean): string {
  const [, draw] = useState(0);
  const s = useRef({
    n: text.length, text, rate: 0, carry: 0, came: 0, last: 0, live, cost: 0,
    step(now: number) {
      const dt = Math.min(1.5 * SLOW, now - s.last);
      s.last = now;
      const left = s.text.length - s.n;
      if (left <= 0) return false;
      // Retain fractional characters across steps, so that a few characters each arrive evenly.
      const per = Math.max(s.rate, left / BEHIND, s.live ? 1 / 55 : Math.max(1 / 16, left / 120));
      s.carry += per * dt;
      const count = Math.floor(s.carry);
      if (!count) return true;
      s.carry -= count;
      let n = Math.min(s.text.length, s.n + count);
      // Never half of a letter made of two (an emoji, a rare Chinese character).
      const c = s.text.charCodeAt(n - 1);
      if (c >= 0xd800 && c <= 0xdbff && n < s.text.length) n++;
      s.n = n;
      draw((x) => x + 1);
      return s.n < s.text.length;
    },
  }).current;
  s.live = live;
  // Not a growth of what was shown (written over, cut): from where they still agree.
  if (!text.startsWith(s.text.slice(0, s.n))) {
    s.n = Math.min(s.n, text.length);
    s.carry = s.came = s.rate = 0;
  }
  if (text !== s.text) {
    const now = performance.now();
    const more = text.length - s.text.length;
    // How fast the words come, kept as they do.
    if (more > 0) {
      const rate = more / (s.came ? Math.max(16, now - s.came) : 120);
      s.rate = s.rate ? s.rate * 0.7 + rate * 0.3 : rate;
    }
    s.came = now;
    s.text = text;
  }
  if (reduced()) s.n = text.length;
  const began = performance.now();
  useLayoutEffect(() => void (s.cost = s.cost * 0.7 + (performance.now() - began) * 0.3));
  useEffect(() => {
    if (s.n >= s.text.length || typing.has(s)) return;
    s.last = performance.now();
    typing.add(s);
    wind();
  });
  useEffect(() => () => void typing.delete(s), []);
  return s.n >= text.length ? text : text.slice(0, s.n);
}
