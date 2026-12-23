// What is drawn on its way to where it already is (docs/动画.md 往上走). The scroll is at its end at
// once; what is seen is drawn where it stood and goes from there to its place, by animations the
// browser plays itself. Written by script each frame, it stood still whenever the page was busy (an
// answer drawn, an agent starting), and went at 30 frames a second on a Mac saving power (kumo,
// 2026-12-23: 发送消息很卡).
//
// How far off its place a thing is drawn is a sum: each move of the scroll adds what it moved by,
// going to nothing on its curve from then on. So one that comes midway joins those under way.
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
/** How a move goes: for how long (ms), and how much of it is behind at each part of that. */
export type Way = { ms: number; at(x: number): number };
const down = bezier(...DOWN);
export const sending = (ms: number): Way => ({ ms, at: down });
/** The way up of words written on: a spring that never swings over, most of it within ms. Many
 *  added up are one spring still, its speed going on into what comes next. */
export const rising = (ms: number): Way => {
  const k = 6.2 * 1.5, end = (1 + k) * Math.exp(-k);
  return { ms: ms * 1.5, at: (x) => (x >= 1 ? 1 : (1 - (1 + k * x) * Math.exp(-k * x)) / (1 - end)) };
};
/** ms between two keyframes of a sum: a straight line between them is not told from the curve. */
const FRAME = 1000 / 60;

/** px off its place, from at (ms on the slide's clock) on less and less. */
type Move = { px: number; at: number; way: Way };
const over = (m: Move) => m.at + m.way.ms;
const sum = (moves: readonly Move[], t: number) => moves.reduce((s, m) => s + m.px * (1 - m.way.at((t - m.at) / m.way.ms)), 0);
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
  private done: () => void;
  private moves: Move[] = [];
  private on = new Map<HTMLElement, Thing>();
  /** A message on its way: how it goes, and till when what moves the scroll goes with it. */
  private sent: { way: Way; until: number } | null = null;

  /** done: all of it is in its place. */
  constructor(pane: HTMLElement, col: HTMLElement, done: () => void) {
    this.pane = pane;
    this.col = col;
    this.done = done;
    // What is drawn under the last row's place makes the conversation no taller.
    col.style.contain = "layout";
  }

  /** ms since it began: 0 till its first frame is drawn. */
  private clock() {
    for (const { play } of this.on.values()) if (typeof play?.startTime === "number") return { began: play.startTime, now: Math.max(0, performance.now() - play.startTime) };
    return { began: null, now: 0 };
  }
  /** A message leaves now: what moves the scroll from here on goes as it does, till it has landed. */
  open(way: Way) {
    this.sent = { way, until: this.clock().now + way.ms };
  }
  /** A message is on its way. */
  get sending() {
    return !!this.sent && this.clock().now < this.sent.until;
  }
  get empty() {
    return !this.on.size;
  }
  /** px what is seen has still to go. */
  get left() {
    return this.empty ? 0 : sum(this.moves, this.clock().now);
  }

  /** The scroll went by px, all of it at once: what is seen is drawn where it was, and follows. */
  add(px: number, way: Way) {
    const { now } = this.clock();
    const move = { px, at: now, way: this.sending ? this.sent!.way : way };
    this.moves = [...this.moves.filter((m) => over(m) > now), move];
    for (const [el, x] of this.on) {
      x.moves = x.guest ? [...x.moves, move] : this.moves;
      this.play(el, x);
    }
    this.cover();
  }
  /** The scroll went back by px, no more than what is seen had still to go: it goes that much less
   *  far, from where it is, slower by as much. */
  less(px: number) {
    const { now } = this.clock(), k = 1 - px / sum(this.moves, now);
    this.moves = this.moves.filter((m) => over(m) > now).map((m) => ({ ...m, px: m.px * k }));
    for (const [el, x] of this.on) if (!x.guest) ((x.moves = this.moves), this.play(el, x));
    this.cover();
  }
  /** A guest, drawn at its place, px off it now. */
  put(el: HTMLElement, px: number, guest: Guest) {
    const x: Thing = { moves: [{ px, at: this.clock().now, way: this.sent!.way }], guest };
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
    const { now } = this.clock(), left = this.moves.filter((m) => over(m) > now);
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
    const { began, now } = this.clock(), end = Math.max(...x.moves.map(over)), off = (t: number) => sum(x.moves, t);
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
    this.done();
  }
}
