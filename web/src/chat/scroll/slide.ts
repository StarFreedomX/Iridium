// What is drawn on its way to where it already is (docs/动画.md 发送). The scroll is at its end at
// once; what is seen is drawn where it stood and goes from there to its place, by animations the
// browser plays itself. Written by script each frame, a message sent stood still whenever the page
// was busy (the answer drawn, the agent starting), and went at 30 frames a second on a Mac saving
// power (kumo, 2026-12-23: 发送消息很卡).
//
// How far off its place a thing is drawn is a sum: each move of the scroll adds what it moved by,
// going to nothing on one curve from then on. So one that comes midway joins those under way.
import { partsSeen } from "../../seen";

const bezier = (x1: number, y1: number, x2: number, y2: number) => (x: number) => {
  if (x <= 0) return 0;
  if (x >= 1) return 1;
  const at = (p: number, q: number, t: number) => 3 * p * t * (1 - t) ** 2 + 3 * q * t * t * (1 - t) + t ** 3;
  let a = 0, b = 1;
  for (let i = 0; i < 24; i++) at(x1, x2, (a + b) / 2) < x ? (a = (a + b) / 2) : (b = (a + b) / 2);
  return at(y1, y2, (a + b) / 2);
};
/** The way up of a message sent, Telegram's: as the browser has it, and here. */
export const DOWN = [0.1992, 0.0106, 0.2792, 0.9103] as const;
const down = bezier(...DOWN);
/** ms between two keyframes of a sum: a straight line between them is not told from the curve. */
const FRAME = 1000 / 60;

/** px off its place, from at (ms on the slide's clock) on less and less. */
type Move = { px: number; at: number };
/** What goes to a place in the conversation from elsewhere, drawn over it (send.ts). */
export interface Guest {
  /** The page changed or scrolled: its place looked at again. */
  aim(): void;
  /** At its place at once. */
  land(): void;
}
type Thing = { moves: Move[]; guest?: Guest; play?: Animation };

export class Slide {
  private pane: HTMLElement;
  private col: HTMLElement;
  private ms: number;
  private over: () => void;
  private moves: Move[] = [];
  private on = new Map<HTMLElement, Thing>();
  /** Till when what moves the scroll joins it. */
  private until = 0;

  /** ms: how long one move takes. over: all of it is in its place. */
  constructor(pane: HTMLElement, col: HTMLElement, ms: number, over: () => void) {
    this.pane = pane;
    this.col = col;
    this.ms = ms;
    this.over = over;
    // What is drawn under the last row's place makes the conversation no taller.
    col.style.contain = "layout";
  }

  /** ms since it began: 0 till its first frame is drawn. */
  private clock() {
    for (const { play } of this.on.values()) if (typeof play?.startTime === "number") return { began: play.startTime, now: Math.max(0, performance.now() - play.startTime) };
    return { began: null, now: 0 };
  }
  /** A message leaves now: what moves the scroll from here on joins it, till that has landed. */
  open() {
    this.until = this.clock().now + this.ms;
  }
  get joins() {
    return this.clock().now < this.until;
  }
  get empty() {
    return !this.on.size;
  }

  /** The scroll went by px, all of it at once: what is seen is drawn where it was, and follows. */
  add(px: number) {
    const { now } = this.clock();
    const move = { px, at: now };
    this.moves = [...this.moves.filter((m) => m.at + this.ms > now), move];
    for (const [el, x] of this.on) {
      x.moves = x.guest ? [...x.moves, move] : this.moves;
      this.play(el, x);
    }
    this.cover();
  }
  /** A guest, drawn at its place, px off it now. */
  put(el: HTMLElement, px: number, guest: Guest) {
    const x: Thing = { moves: [{ px, at: this.clock().now }], guest };
    this.on.set(el, x);
    this.play(el, x);
  }
  drop(el: HTMLElement) {
    this.on.get(el)?.play?.cancel();
    this.on.delete(el);
    if (!this.on.size) this.stop();
  }

  /** What of the conversation is seen on the way and does not go with it yet does from now on. */
  cover() {
    const { now } = this.clock(), left = this.moves.filter((m) => m.at + this.ms > now);
    for (const el of this.on.keys()) if (!el.isConnected) this.on.delete(el);
    if (!left.length) return;
    const far = left.reduce((s, m) => s + Math.abs(m.px), 0), b = this.pane.getBoundingClientRect(), had = [...this.on.keys()];
    for (const el of partsSeen(this.col, b.top - far, b.bottom + far, this.pane.clientHeight * 2, true)) {
      if (had.some((x) => x.contains(el) || el.contains(x))) continue;
      const x = { moves: this.moves };
      this.on.set(el, x);
      this.play(el, x);
    }
  }
  /** Guests at the places the page has for them now. */
  aim() {
    for (const { guest } of [...this.on.values()]) guest?.aim();
  }
  /** px el is drawn off its place, being in what goes. */
  off(el: Element) {
    for (const [x, { guest }] of this.on) if (!guest && x.contains(el)) return new DOMMatrixReadOnly(getComputedStyle(x).transform).m42;
    return 0;
  }

  private play(el: HTMLElement, x: Thing) {
    const { began, now } = this.clock(), end = Math.max(...x.moves.map((m) => m.at)) + this.ms;
    const off = (t: number) => x.moves.reduce((s, m) => s + m.px * (1 - down((t - m.at) / this.ms)), 0);
    const frames: Keyframe[] = [];
    // Under way, what is behind it is not told again.
    if (now) frames.push({ offset: 0, transform: `translateY(${off(now)}px)` });
    for (let t = now; t < end; t += FRAME) frames.push({ offset: t / end, transform: `translateY(${off(t)}px)` });
    frames.push({ offset: 1, transform: "none" });
    const was = x.play, play = (x.play = el.animate(frames, { duration: end, fill: "backwards" }));
    if (began !== null) play.startTime = began;
    was?.cancel();
    play.addEventListener("finish", () => {
      // A guest is gone when it has landed all the way (send.ts), not only up.
      if (x.play === play && !x.guest) this.drop(el);
    });
  }

  /** Everything in its place, now. */
  stop() {
    const all = [...this.on];
    this.on.clear();
    this.moves = [];
    this.col.style.contain = "";
    for (const [, { play, guest }] of all) (play?.cancel(), guest?.land());
    this.over();
  }
}
