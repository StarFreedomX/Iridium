// What scrolls as a chat does (docs/动画.md 对话的滚动). This file alone writes a conversation's
// scroll place and the heights of its rows.
//
// Heights. A row is two boxes (rows.tsx, lazyrows.tsx): the outer one, whose height is written here
// and nowhere else, and in it what is drawn, as tall as it comes out. What is drawn asks (it is
// observed), the table answers, before the frame is painted. So every change of height is known by
// its row, and nothing else in the conversation has one.
//
// Places. One thing is held at any time, and all the rest follows from it (settle):
//   end   the last words, at the newest. What comes under them raises the goal, and the scroll goes
//         there on a spring; what comes over them moves the scroll at once, so they stay.
//   row   the row at the top of what is seen, read further up. Nothing seen moves.
//   fold  the edge that was pressed, while its fold runs.
// Whether it follows is the reader's alone: up by wheel, finger, key or scrollbar lets go, the end
// reached takes it again.
//
// Room. While an agent works what is seen never goes down: the goal stays and what is missing under
// the last row is empty room (--room), always worked out from the goal, filled by what comes, given
// up once the turn is over.
import { motion, reduced } from "../../motion";
import { moveLog } from "../../motionlog";
import { fingersLeft, fingersUp, WHEEL_PAUSE } from "../../wheelway";

/** More than the pane's own height left to the end is not a line written: a page come at once (a
 *  tab back in front with all that was said while it was behind, a first screen filled late, a
 *  long message whole). Eased, it ran through all of it, top to bottom (kumo, 2026-11-26: Zen,
 *  back from another tab); it is put at the end at once. */
export const far = (left: number, pane: number) => pane > 0 && left > pane;
/** A person scrolling (a wheel, a finger, a key, the scrollbar) has the scroll to itself this
 *  long after each of its moves: nothing is written meanwhile, so a trackpad's glide and bounce at
 *  the end are not cut each frame (kumo, 2026-11-25). */
const HAND = 160;
/** Following, a wheel that has lately gone less than this, px, either way, is fingers resting on a
 *  trackpad or a mouse that is one: it moves nothing and lets nothing go. Taken for a scroll, all of
 *  it went up and down by 1px for as long as they lay there (kumo, 2026-12-22). */
const RESTING = 4;
/** What gets shorter this soon after a press is the reader's own doing (a picture put away, an ask
 *  answered): it goes down at once and leaves no room. */
const PRESSED = 500;
/** The key to go down, from far up: put this short of the end, the rest eased. */
const NEAR = 96;
/** How far above the end before the scroll-to-bottom button appears without new messages. */
const AWAY = 48;
/** How near the top the page before is put in: two screens, at least 600px. */
const nearTop = (el: HTMLElement) => Math.max(600, el.clientHeight * 2);
/** Less than this is no move. */
const PX = 0.5;

/** A message on its way from the composer to its place (send.ts): the scroll goes the same way, on
 *  the same clock. */
export interface Flight {
  ms: number;
  ease: (t: number) => number;
  /** Where the conversation stood before the composer got shorter; null: where it stands. */
  from: number | null;
  /** Its place t (0..1) of the way: each frame, and again when the page changed under it. */
  draw(t: number): void;
}

/** What the engine tells the page (scroll.tsx): whether it follows its end, how far off it is. */
export type Told = { follow(on: boolean): void; away(on: boolean): void; back(): void; ahead(): void; held(): boolean };

type Row = { box: HTMLElement; h?: number; told?: (h: number, w: number) => void };
/** What stays where it is in the column, and where that is. seq: found again by its number when drawn anew. */
type Hold = { el: Element; seq?: string; at: number };
type Fold = { row: HTMLElement; edge: "top" | "bottom"; at: number };

const engines = new WeakMap<Element, Engine>();
/** The engine of the conversation el is in. */
export const engineOf = (el: Element | null | undefined) => {
  const pane = el?.closest('[role="log"]');
  return pane ? engines.get(pane) : undefined;
};

export class Engine {
  pane!: HTMLElement;
  /** At the newest, the end is followed; else a row is held. */
  following = true;
  private told: Told;
  private rows = new Map<Element, Row>();
  private ro: ResizeObserver | undefined;
  /** Where the scroll was put, to the part of a px; where it is going; the empty room under the last row. */
  private pos = 0;
  private goal = 0;
  private room = 0;
  /** Room a fold opening upward in a short conversation may take (startFold). */
  private spare: { row: HTMLElement; px: number } | null = null;
  private hold: Hold | null = null;
  private fold: Fold | null = null;
  /** Let go by a fold opened, not by the reader: the end reached by itself takes it again. */
  private folded = false;
  /** px a ms; the frame under way. */
  private v = 0;
  private frame = 0;
  private last = 0;
  private giving = false;
  /** The scroll goes from start to to on the flight's own curve; at: what came meanwhile, beside it.
   *  own: the scroll goes with it (not in a reader's hands). t: how far on its way. */
  private flight: { show: Flight; t0: number; t: number; start: number; to: number; at: number; own: boolean } | null = null;
  /** The pane's height as last settled. */
  private tall = 0;
  private busy = false;
  /** New words have come since it was opened: what grows is eased. Before, it is a page still
   *  settling (images, folds), put at its end before it is seen. */
  private live = false;
  /** Its first frame was drawn. */
  private shown = false;
  private hand = -Infinity;
  private pressed = -Infinity;
  private drag = false;
  private running = new Set<Animation>();
  private watching = new Set<() => void>();

  constructor(told: Told) {
    this.told = told;
    if (typeof ResizeObserver !== "undefined") this.ro = new ResizeObserver((es) => this.sized(es));
  }

  // ---- rows: the heights

  /** A row: its box, whose height is the table's, and what is drawn in it. told: its height as it
   *  is, for the table that outlives the page (rowheights.ts). */
  row(box: HTMLElement, inner: HTMLElement, told?: Row["told"]): () => void {
    this.rows.set(inner, { box, told });
    this.ro?.observe(inner);
    return () => {
      this.rows.delete(inner);
      this.ro?.unobserve?.(inner);
    };
  }
  private write(r: Row, h: number, w: number) {
    // Taken out of the page (the chat left): no size, nothing learnt.
    if (!h && !w) return;
    if (r.h === undefined || Math.abs(r.h - h) > 0.01) {
      r.h = h;
      r.box.style.height = h + "px";
    }
    r.told?.(h, w);
  }
  private sized(es: readonly ResizeObserverEntry[] | undefined) {
    for (const e of es ?? []) {
      const r = this.rows.get(e.target), box = e.borderBoxSize?.[0];
      if (!r || !box) continue;
      // At high pixel densities the observer can round a height down. The rect has that part of a
      // px, but it is scaled where an ancestor is.
      const real = e.target.getBoundingClientRect().height;
      this.write(r, Math.abs(real - box.blockSize) < 0.02 ? real : box.blockSize, box.inlineSize);
    }
    this.place("");
  }
  /** Every row's box as tall as what is drawn in it, now: before a place is read in the same task
   *  as a change was drawn. */
  measure() {
    const sizes = [...this.rows].map(([inner, r]) => {
      const q = inner.getBoundingClientRect(), h = (inner as HTMLElement).offsetHeight;
      return [r, Math.abs(q.height - h) < 1 ? q.height : h, q.width] as const;
    });
    for (const s of sizes) this.write(...s);
  }
  /** f, each time the rows have their heights. */
  watch(f: () => void): () => void {
    this.watching.add(f);
    return () => void this.watching.delete(f);
  }

  // ---- the page

  private get column() {
    return this.pane.firstElementChild;
  }
  private get max() {
    return this.pane.scrollHeight - this.pane.clientHeight;
  }
  private atEnd() {
    return this.max - this.pane.scrollTop < 2;
  }
  /** Read further up, off the end. */
  get apart() {
    return !this.following && !this.atEnd();
  }
  private hands() {
    return this.drag || performance.now() - this.hand < HAND;
  }
  private put(top: number) {
    this.pos = Math.max(0, top);
    this.pane.scrollTop = this.pos;
  }
  private setRoom(px: number) {
    const was = this.room;
    this.room = px < PX ? 0 : px;
    if (this.room === was) return;
    if (this.room) this.pane.style.setProperty("--room", this.room + "px");
    else this.pane.style.removeProperty("--room");
    if (this.room > was + PX) moveLog("scroll.room", "shorter", { dy: 0, note: `${Math.round(this.room)}px under` });
  }
  /** How far down the rows alone go, no room under them. What does not fill the pane tells no
   *  height of its own: less than 0, read with a pane's room under it. */
  private end(need: number) {
    let max = this.max;
    if (max <= 0 && need > 0) {
      this.pane.style.setProperty("--room", this.room + this.pane.clientHeight + "px");
      this.room += this.pane.clientHeight;
      max = this.max;
    }
    return max - this.room;
  }
  /** How much of what is missing under the last row may stay empty. */
  private limit() {
    if (this.shown && this.busy && performance.now() - this.pressed > PRESSED) return Infinity;
    return Math.max(this.room, this.spare?.px ?? 0);
  }
  /** Where the scroll is: where it was put, unless something else has moved it. The end gone up
   *  past it is not that: the browser has brought it to the new end, or will. */
  private at() {
    const top = this.pane.scrollTop;
    return Math.abs(top - this.pos) <= 1 || (this.following && this.pos > this.max + PX) ? this.pos : top;
  }
  /** What is held, from now on. Read with the rows' heights known, never between a row's change and
   *  its height: that would be taken for something come over it. */
  private keep() {
    const col = this.column;
    this.hold = !col ? null : this.following ? lastWords(col) : topRow(this.pane, col);
  }
  /** How far what is held has moved in the column. */
  private moved() {
    const col = this.column, h = this.hold;
    if (!col || !h) return 0;
    const el = h.el.isConnected && col.contains(h.el) ? h.el : h.seq ? col.querySelector(`[data-seq="${h.seq}"]`) : null;
    return el ? offIn(el, col) - h.at : 0;
  }

  /** The page changed in this same task: everything back in its place, before the frame is painted. */
  settle(why = "") {
    this.measure();
    this.place(why);
  }
  /** As settle, the rows' heights known. */
  private place(why: string) {
    const el = this.pane;
    if (!el) return;
    const resized = el.clientHeight !== this.tall;
    this.tall = el.clientHeight;
    if (resized || (this.spare && !this.spare.row.isConnected)) this.spare = null;
    if (this.fold && (resized || !this.fold.row.isConnected)) this.fold = null;
    if (this.fold) this.toEdge(this.fold);
    else if (this.following) this.toGoal(resized, why);
    else this.toRow(resized);
    for (const f of this.watching) f();
  }

  /** Read further up: the row at the top stays. */
  private toRow(resized: boolean) {
    const d = this.moved(), top = this.pane.scrollTop + d;
    if (Math.abs(d) >= PX) moveLog("scroll.keep", "over", { dy: 0, note: `${Math.round(d)}px over the top row` });
    if (resized) this.setRoom(0);
    const most = this.limit();
    if (most) this.setRoom(Math.min(most, Math.max(0, top - this.end(top))));
    if (Math.abs(d) >= PX || Math.abs(this.pane.scrollTop - top) > PX) this.put(top);
    else this.pos = this.pane.scrollTop;
    this.keep();
    if (this.folded && this.atEnd()) this.follow();
    else this.tell();
  }

  /** At the newest: the goal is the end, no lower than it was while an agent works. */
  private toGoal(resized: boolean, why: string) {
    // Put at the end at once: opened, back in front, a long message sent. What changed unseen leaves
    // no room.
    const at = why === "open" || why === "shown" || why === "far" ? why : "";
    const f = this.flight, over = at ? 0 : this.moved();
    // Shorter over the last words, nothing: what is under the change goes up, the way the scroll
    // goes, and leaves its room at the end.
    const up = over > PX ? over : 0;
    if (up) moveLog("scroll.under", "over the last words", { dy: -Math.round(up) });
    // A height that draws its own change (words folding, a list opening): the end stays where it is
    // each frame, so what is under the change does not move and what is over it does, both ways
    // alike (kumo, 2026-11-24).
    const own = this.running.size > 0 && !f;
    const was = this.goal + up;
    let top = this.at() + up;
    if (resized) this.setRoom(0);
    const end = this.end(was);
    if (!own) this.setRoom(resized || end >= was - PX ? 0 : Math.min(at ? this.room : this.limit(), was - end));
    this.goal = Math.max(0, end + this.room);
    if (f) {
      f.at += up;
      const to = this.goal - f.at, gone = f.show.ease(f.t);
      if (to < f.to) {
        // Its end is nearer than it was: the way bends from where it is, it does not jump.
        if (gone && gone < 1) f.start = Math.min(to, (top - f.at - to * gone) / (1 - gone));
        f.to = to;
      }
    }
    top = Math.min(top, this.goal);
    const hands = this.hands();
    const pin = at || (resized ? "pane" : own ? "own" : document.hidden || reduced() ? "reduced" : !this.live && !hands ? "open" : !f && far(this.goal - top, this.tall) && !hands ? "far" : "");
    if (pin) {
      if (this.goal - top > PX) moveLog("scroll.pin", pin, { dy: -Math.round(this.goal - top) });
      this.stop();
      top = this.goal;
    }
    // Written only when it is not there: a reader's own glide goes on.
    if (Math.abs(this.pane.scrollTop - top) > PX) this.put(top);
    else this.pos = top;
    if (this.goal - this.pos > PX || this.giving) this.run();
    this.keep();
    if (this.flight) this.flight.show.draw(this.flight.t);
  }

  /** A fold under way: the edge that was pressed stays under the pointer. */
  private toEdge(f: Fold) {
    const d = f.row.getBoundingClientRect()[f.edge] - f.at;
    const top = this.pane.scrollTop + d;
    const most = Math.max(this.room, this.spare?.px ?? 0);
    if (most) this.setRoom(Math.min(most, Math.max(0, top - this.end(top))));
    if (Math.abs(d) >= PX) this.put(top);
    this.pos = this.pane.scrollTop;
  }

  // ---- frames

  private run() {
    if (this.frame) return;
    this.last = performance.now();
    this.frame = requestAnimationFrame(this.step);
  }
  private stop() {
    cancelAnimationFrame(this.frame);
    this.frame = this.v = 0;
    this.land();
  }
  private land() {
    const f = this.flight;
    this.flight = null;
    f?.show.draw(1);
  }
  private step = (now = performance.now()) => {
    this.frame = 0;
    if (!this.pane) return;
    // By the time it is drawn at, at most two frames' worth after the page was busy: the way left
    // is gone on with, not jumped.
    const dt = Math.min(32, Math.max(1, now - this.last));
    this.last = now;
    const f = this.flight;
    if (f) {
      f.t0 ||= now;
      f.t = Math.min(1, (now - f.t0) / f.show.ms);
      // In a person's hands: what flies goes on to its place, wherever that is; the scroll is theirs.
      if (f.own && (!this.following || this.hands())) (f.own = false), (this.v = 0);
      if (f.own) {
        const left = this.spring(this.goal - f.to - f.at, dt);
        f.at = this.goal - f.to - left;
        this.put(f.start + (f.to - f.start) * f.show.ease(f.t) + f.at);
      }
      f.show.draw(f.t);
      if (f.t >= 1) this.flight = null;
      return void (this.frame = requestAnimationFrame(this.step));
    }
    if (!this.following) return;
    if (this.hands()) return void ((this.v = 0), (this.frame = requestAnimationFrame(this.step)));
    if (this.giving) {
      // The room left, given up: the end comes down with it.
      const was = this.room;
      this.setRoom(reduced() || document.hidden ? 0 : this.spring(was, dt));
      this.goal -= was - this.room;
      if (this.pos > this.goal) this.put(this.goal);
      if (this.room) return void (this.frame = requestAnimationFrame(this.step));
      this.giving = false;
      this.v = 0;
    }
    const left = this.spring(this.goal - this.pos, dt);
    this.put(this.goal - left);
    if (left) this.frame = requestAnimationFrame(this.step);
    else this.v = 0;
  };
  /** px left after dt more of a spring that never swings over; its speed goes on into what comes next. */
  private spring(left: number, dt: number) {
    const w = 6.2 / motion.move(), b = this.v + w * left, e = Math.exp(-w * dt);
    const next = (left + b * dt) * e;
    this.v = (this.v - w * b * dt) * e;
    return next < PX ? ((this.v = 0), 0) : next;
  }

  // ---- following, or not

  private tell() {
    this.told.away(!this.following && this.max - this.pane.scrollTop > AWAY);
  }
  follow() {
    // Short of the newest: its end is no end to follow.
    if (this.told.held()) return;
    if (!this.following) {
      this.pos = Math.min(this.pane.scrollTop, this.max);
      this.goal = Math.max(0, this.max);
      this.v = 0;
    }
    this.folded = false;
    this.following = true;
    this.measure();
    this.keep();
    this.told.away(false);
    this.told.follow(true);
    if (!this.busy) this.give();
  }
  /** The reader goes elsewhere. */
  leave(fold = false) {
    this.fold = null;
    this.folded = fold && (this.following || this.folded);
    if (!this.following) return;
    moveLog("scroll.leave", fold ? "fold" : "reader");
    this.following = this.giving = false;
    // What flies goes on to its place, wherever that is now.
    if (!this.flight) this.stop();
    this.told.follow(false);
    this.measure();
    this.keep();
    this.tell();
  }
  private give() {
    if (!this.room || this.spare || this.giving) return;
    this.giving = true;
    if (document.hidden) this.step();
    else this.run();
  }
  /** An agent works here, or no longer: what room there is is given up, eased, once. */
  work(on: boolean) {
    this.busy = on;
    if (!on && this.following) this.give();
  }
  /** To the end, eased from no farther than NEAR (the key pressed, a message sent). */
  toEnd(why: string) {
    this.measure();
    this.fold = this.spare = null;
    this.hand = -Infinity;
    this.live = true;
    const f = this.flight, from = f?.show.from;
    // Sent: from where it stood. The composer, shorter by now, has taken the end up with it.
    if (this.following && from != null) this.put(Math.min(from, this.max));
    else if (!this.following && this.max - this.pane.scrollTop > NEAR) {
      moveLog("scroll.jump", why, { dy: -Math.round(this.max - NEAR - this.pane.scrollTop) });
      this.put(this.max - NEAR);
    }
    const start = this.pos;
    this.follow();
    this.settle(why);
    if (f && this.flight === f && far(this.goal - start, this.tall)) this.place("far");
    else if (f && this.flight === f) {
      Object.assign(f, { start: Math.min(start, this.goal), to: this.goal, at: 0, own: this.following });
      if (f.own) this.put(f.start);
      this.v = 0;
      f.show.draw(0);
      this.run();
    }
  }
  /** A message is on its way to its place: the scroll goes with it from the next toEnd on. */
  fly(show: Flight) {
    this.land();
    this.flight = { show, t0: 0, t: 0, start: this.pos, to: this.goal, at: 0, own: false };
  }
  /** Down by px, as far as it goes, and let go: room over a row for what opens over it. */
  down(by: number) {
    this.leave();
    this.put(this.pane.scrollTop - by);
    this.keep();
    this.tell();
  }

  // ---- folds

  /** Before a fold changes: which edge of the pressed line stays, by the room there is above the
   *  composer (up with the keyboard too), and the same one when it turns back midway. */
  startFold(row: HTMLElement, opening: boolean) {
    const el = this.pane, pane = el.getBoundingClientRect(), box = row.getBoundingClientRect(), pad = getComputedStyle(el);
    const above = box.top - pane.top - parseFloat(pad.paddingTop || "0");
    const end = pane.bottom - parseFloat(pad.paddingBottom || "0");
    const below = end - box.bottom;
    let free = 0;
    if (!row.hasAttribute("data-folding")) {
      if (opening) {
        // Later messages can move down too. Leave room for the smallest
        // multi-step list (two steps and the collapse button) above the composer.
        const line = row.previousElementSibling?.getBoundingClientRect().height ?? 0;
        const up = below < 3 * line && above > below;
        row.toggleAttribute("data-up", up);
        // Only an upward fold in a short chat needs extra scroll space.
        if (up && this.column && el.scrollHeight <= el.clientHeight) free = end - this.column.getBoundingClientRect().bottom;
      } else if (below < -1 && above >= -1) row.removeAttribute("data-up");
    }
    const up = row.hasAttribute("data-up");
    if (!up && opening) this.leave(true);
    this.stop();
    if (up && free > PX && !this.spare) this.spare = { row, px: free };
    const edge = up ? "bottom" : "top";
    if (this.fold?.row !== row || this.fold.edge !== edge) this.fold = { row, edge, at: row.getBoundingClientRect()[edge] };
  }
  /** The last frame of a fold: its edge placed, the place kept after it. */
  endFold(row: HTMLElement) {
    if (this.fold?.row !== row) return;
    const shut = !row.hasAttribute("data-open");
    this.measure();
    this.toEdge(this.fold);
    this.fold = null;
    if (shut && this.spare?.row === row) this.spare = null;
    this.goal = this.pos;
    if (this.following && !this.atEnd()) this.leave(true);
    else if (this.folded && shut && this.atEnd()) this.follow();
    else {
      this.keep();
      this.tell();
    }
  }
  /** Where the held lower edge of a list is, layout and scroll at odds or not. */
  edgeOf(row: HTMLElement) {
    return this.fold?.row === row && this.fold.edge === "bottom" ? this.fold.at : undefined;
  }
  /** A height that draws its own change: the end is kept each frame meanwhile (toGoal own). */
  playing(a: Animation) {
    this.running.add(a);
    const done = () => this.running.delete(a);
    void a.finished.then(done, done);
  }

  // ---- drawing

  /** As the page is drawn first, or a server's snapshot takes the kept one's place: at its newest,
   *  or, for a record left further up, where it was. */
  open(place?: number | null) {
    this.tall = this.pane.clientHeight;
    if (place != null && !this.following) {
      this.measure();
      this.put(place);
      this.keep();
      this.tell();
      return;
    }
    if (!this.following || this.fold) return;
    this.live = this.shown = false;
    this.settle("open");
    // Told in the frame after the one it is drawn in: a first layout that comes out shorter leaves
    // no room for what was never seen (kumo, 2026-12-23: 一进来底下一大片空白). From then on it is as
    // pressed: its rows go on settling to their heights a moment more, and leave none either (a chat
    // an agent works in, opened by a reload, was empty to its top: 1118px of it).
    requestAnimationFrame(() => requestAnimationFrame(() => void ((this.shown = true), (this.pressed = performance.now()))));
  }
  /** New words at the end. Says whether they come under what the reader is at. */
  came(): boolean {
    if (this.fold?.row.isConnected) return false;
    this.live = true;
    if (this.following) return false;
    if (!this.atEnd()) return true;
    this.follow();
    return false;
  }
  /** What is held may be gone for one as tall (正在邀请 for 已加入): no change of height is told, and
   *  what comes over the new one next would push it down. Read only then, not at each draw. */
  drawn() {
    if (this.hold && this.following && !this.hold.el.isConnected) (this.measure(), this.keep());
    if (this.spare && !this.spare.row.isConnected) this.spare = null;
  }
  /** Pages put in before or after what is held, while it is near: draw draws them. */
  private paging = new Set<string>();
  async pages(way: "back" | "ahead", more: () => Promise<boolean>, draw: () => void) {
    if (!this.pane || this.paging.has(way)) return;
    this.paging.add(way);
    const el = this.pane;
    const close = () => (way === "back" ? el.scrollTop : this.max - el.scrollTop) < nearTop(el);
    try {
      while (el.isConnected && close() && (await more())) {
        draw();
        this.settle("page");
      }
    } finally {
      this.paging.delete(way);
    }
  }

  // ---- the reader

  /** The page scrolled: by this, by the reader, or by the browser as the end went up. */
  scrolled = () => {
    if (this.fold) {
      if (this.fold.row.isConnected) return;
      this.fold = null;
    }
    const el = this.pane, top = el.scrollTop;
    this.measure();
    // Cut short before its change of height is told: kept where it was, not taken for the reader.
    if (this.following && this.busy && this.pos > this.max + PX && !this.running.size) this.place("");
    else if (!this.following) this.toRow(false);
    // Gone down by hand while it follows: that is where it is kept.
    if (this.following && top > this.pos + 1) this.pos = top;
    // A preview's wheel stays in its document. Only when scrolling chains
    // out of it does the log move. Treat that move like a scrollbar drag,
    // before the opening correction can pull the reader back to the end.
    const up = this.following && el.scrollTop < this.pos - 1;
    if (up && (this.drag || (el.scrollTop < this.max - 1 && el.querySelector("iframe:hover")))) this.leave();
    // On a revisit, replacing a placeholder can briefly shorten the column and
    // clamp scrollTop. If its height recovers within the same frame there is no
    // resize to pin it again. Restore only the end placed on opening.
    else if (up && !this.live && !this.frame && !this.hands() && Math.abs(this.pos - this.max) < 1 && document.getSelection()?.isCollapsed !== false) this.put(this.max);
    else if (!this.following && this.atEnd()) this.follow();
    else this.tell();
    // Following, it is at its end (gone up, it lets go first): nothing read for the page before.
    if (!this.following) this.told.back();
    this.told.ahead();
  };

  attach(pane: HTMLElement, following: boolean): () => void {
    this.pane = pane;
    this.following = following;
    engines.set(pane, this);
    this.ro?.observe(pane);
    const el = pane;
    // The reader's way up, seen before the scroll comes; down at the very end, where none comes.
    // How far the fingers went lately, px: what is older than WHEEL_PAUSE counts for nothing, so
    // fingers that lie there for long never add up to a scroll. Both ways and from the first step: a
    // gesture whose first step is let through, sideways too, can no longer be held back on a Mac.
    let went = { x: 0, y: 0, at: -Infinity };
    const wheel = (e: WheelEvent) => {
      if (this.following && !e.ctrlKey) {
        const left = Math.max(0, 1 - (e.timeStamp - went.at) / WHEEL_PAUSE);
        went = { x: went.x * left + fingersLeft(e), y: went.y * left + fingersUp(e), at: e.timeStamp };
        if (Math.hypot(went.x, went.y) < RESTING) return void (e.cancelable && e.preventDefault());
      }
      if (Math.abs(e.deltaY) <= Math.abs(e.deltaX)) return;
      this.fold = null;
      this.hand = performance.now();
      this.folded = false;
      if (this.following && e.deltaY < 0 && el.scrollTop > 0 && !inner(e.target, el)) this.leave();
      else if (e.deltaY > 0 && !this.following && this.atEnd()) this.follow();
    };
    let y = 0;
    const touch = (e: TouchEvent) => {
      const p = e.touches[0];
      if (!p) return;
      const moved = e.type === "touchmove", by = p.clientY - y;
      if (moved) this.fold = null;
      this.hand = performance.now();
      if (moved && Math.abs(by) > 2) this.folded = false;
      if (this.following && moved && by > 2 && el.scrollTop > 0 && !inner(e.target, el)) this.leave();
      else if (moved && by < -2 && !this.following && this.atEnd()) this.follow();
      y = p.clientY;
    };
    const key = (e: KeyboardEvent) => {
      this.fold = null;
      if (!(e.target as Element).closest?.("textarea, input") && (["PageUp", "ArrowUp", "Home"].includes(e.key) || (e.key === " " && e.shiftKey))) this.leave();
    };
    // The scrollbar: pressed on the list itself, not on what is in it.
    const press = (e: Event) => void ((this.drag = e.target === el), e.target === el && ((this.fold = null), (this.folded = false)));
    const lift = () => void (this.drag = false);
    const pressed = () => void (this.pressed = performance.now());
    // Behind another tab nothing is drawn: no frame, no change of height told, so what was said
    // meanwhile was followed by nothing, and all of it eased through as the tab came back. In front
    // again (or taken out of the browser's keep of pages left), following: at the end before the
    // first frame.
    const shown = () => {
      if (!document.hidden && this.following && !this.fold) this.settle("shown");
    };
    const played = (e: TransitionEvent) => {
      const row = e.target;
      if (e.propertyName !== "grid-template-rows" || !(row instanceof HTMLElement)) return;
      for (const a of row.getAnimations()) if ((a as CSSTransition).transitionProperty === e.propertyName) this.playing(a);
    };
    const on: [EventTarget, string, (e: never) => void][] = [
      [el, "wheel", wheel], [el, "touchstart", touch], [el, "touchmove", touch], [el, "keydown", key], [el, "pointerdown", press], [el, "transitionrun", played],
      [window, "pointerup", lift], [window, "pointercancel", lift], [window, "click", pressed], [window, "pageshow", shown], [document, "visibilitychange", shown],
    ];
    // The wheel alone may be held back (RESTING).
    for (const [at, k, f] of on) at.addEventListener(k, f as EventListener, { passive: k !== "wheel", capture: at === window });
    return () => {
      for (const [at, k, f] of on) at.removeEventListener(k, f as EventListener, { capture: at === window });
      this.stop();
      this.ro?.disconnect();
      engines.delete(el);
    };
  }
  /** Where a record is left: null at its newest. */
  left() {
    return this.following || this.atEnd() ? null : this.pane.scrollTop;
  }
}

/** Whether a box between target and the list scrolls up itself (a long output): the list does not. */
const inner = (target: EventTarget | null, list: HTMLElement) => {
  for (let n = target instanceof Element ? target : null; n && n !== list; n = n.parentElement)
    if (n.scrollTop > 0 && n.scrollHeight > n.clientHeight && /auto|scroll/.test(getComputedStyle(n).overflowY)) return true;
  return false;
};
const offIn = (el: Element, col: Element) => el.getBoundingClientRect().top - col.getBoundingClientRect().top;

/** The row at the top of what is seen: the first message row (the column's own rows where there
 *  are none) that begins in view, else the one across its top (not that one first: its own head
 *  goes as the page before joins its group). */
function topRow(el: HTMLElement, col: Element): Hold | null {
  const { top, bottom } = el.getBoundingClientRect();
  // Only in the column's rows that reach under the pane's top: every message over it was measured
  // for nothing, and one in a row far off (lazyrows.tsx: not laid out) was laid out to be.
  const under = function* (): Generator<HTMLElement> {
    if (!col.querySelector("[data-seq]")) return yield* col.children as HTMLCollectionOf<HTMLElement>;
    const rows = col.children;
    let lo = 0, hi = rows.length;
    while (lo < hi) {
      const mid = (lo + hi) >>> 1;
      if (rows[mid]!.getBoundingClientRect().bottom <= top) lo = mid + 1;
      else hi = mid;
    }
    for (let i = lo; i < rows.length; i++) {
      const c = rows[i]!;
      yield* c.matches("[data-seq]") ? [c as HTMLElement] : c.querySelectorAll<HTMLElement>("[data-seq]");
    }
  };
  let pick: HTMLElement | null = null;
  for (const r of under()) {
    const b = r.getBoundingClientRect();
    if (!b.height || b.bottom <= top) continue;
    if (b.top < top - PX) pick = r;
    else {
      if (b.top < bottom || !pick) pick = r;
      break;
    }
  }
  return pick && { el: pick, seq: pick.dataset.seq, at: offIn(pick, col) };
}

/** The conversation's last words (its last message's, copyable.tsx's box; the message, or the
 *  column's last row, where there are none). The words, not their run or their message: a line read
 *  late over them (its first thought), or steps under the message before in the same run, pushed
 *  them down and the follow brought them back up. */
function lastWords(col: Element): Hold | null {
  let row = col.lastElementChild;
  while (row?.matches("[data-box]") && !row.firstElementChild?.firstChild) row = row.previousElementSibling;
  if (!row) return null;
  const line = [...row.querySelectorAll("[data-seq]")].at(-1) ?? row;
  const el = line.querySelector("[data-said]") ?? line;
  return { el, at: offIn(el, col) };
}

// ---- what the rest of the page may ask of a conversation

/** A message sent from here: the chat follows again, to its end. */
export const toEnd = (el: HTMLElement | null) => engineOf(el)?.toEnd("send");
/** The chat is taken up by the reader's doing elsewhere (a quote pressed, gone to). */
export const letGo = (el: HTMLElement | null) => engineOf(el)?.leave();
/** The conversation moved down by px, as far as it goes, and let go: room over a row for what opens
 *  over it (a step's card on a phone, work.tsx). */
export const moveDown = (el: HTMLElement | null, by: number) => engineOf(el)?.down(by);
/** A list opened from its header: it goes down in place, the header under the pointer; shut again
 *  back to the foot without scrolling away, the end is followed again. */
export const expandDown = (el: HTMLElement | null) => engineOf(el)?.leave(true);
/** A height that draws its own change (longwords.tsx). */
export const trackFold = (row: HTMLElement, a: Animation) => engineOf(row)?.playing(a);
