// What scrolls as a chat does (docs/动画.md): it opens at its newest. At its
// newest (following), whatever comes moves only the scroll place, eased to the end (a change over
// the last row, at once: the last row stays where it is); scrolled up,
// nothing seen moves (the browser's scroll anchoring, or the page's own where there is none), and
// what comes below shows a key to go down. Whether it follows is the reader's alone: going up by
// wheel, finger, key or scrollbar lets go, coming back to the end takes it again; nothing this
// page scrolls by itself changes it. No row is moved, no height animated, nothing waited for.
// While an agent works what is seen never goes down: what goes at the end leaves its room empty
// under the last row (rest), filled by what comes next, given up once the turn is over.
import { ArrowDown } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode, type RefObject } from "react";
import { flushSync } from "react-dom";
import { t } from "../i18n";
import { motion, reduced } from "../motion";
import { moveLog } from "../motionlog";
import { cn } from "../ui";
import { fingersLeft, fingersUp, WHEEL_PAUSE } from "../wheelway";

/** More than the pane's own height left to the end is not a line written: a page come at once (a
 *  tab back in front with all that was said while it was behind, a first screen filled late, a
 *  long message whole). Eased, it ran through all of it, top to bottom (kumo, 2026-11-26: Zen,
 *  back from another tab); it is put at the end at once. */
export const far = (left: number, pane: number) => pane > 0 && left > pane;
/** A person scrolling (a wheel, a finger, a key, the scrollbar) has the scroll to itself this
 *  long after each of its moves: the follow writes no place meanwhile, so a trackpad's glide and
 *  bounce at the end are not cut each frame (kumo, 2026-11-25). */
const HAND = 160;
/** Following, a wheel that has lately gone less than this, px, either way, is fingers resting on a trackpad or
 *  a mouse that is one: it moves nothing and lets nothing go. Taken for a scroll, all of it went up
 *  and down by 1px for as long as they lay there (kumo, 2026-12-22). */
const RESTING = 4;
/** The turn over, the room left under the last row stays this long before it is given up: its last
 *  words, its keys and its thinking gone come one after another. */
const SETTLE = 600;
/** What gets shorter this soon after a press is the reader's own doing (a picture put away, an ask
 *  answered): it goes down at once and leaves no room. */
const PRESSED = 500;
/** The key to go down, from far up: put this short of the end, the rest eased. */
const NEAR = 96;
/** How far above the end before the scroll-to-bottom button appears without new messages. */
const AWAY = 48;
/** How near the top the page before is put in: two screens, at least 600px. */
const near = (el: HTMLElement) => Math.max(600, el.clientHeight * 2);
/** Whether the browser keeps what is seen in place as what is over it changes (CSS scroll
 *  anchoring: Chromium, Firefox, Safari 27 on). ?noanchor=1 tries the page's own way. */
const anchors = () => typeof CSS !== "undefined" && CSS.supports("overflow-anchor", "auto") && !/[?&]noanchor=1/.test(location.search);

/** Only the separate transcript viewer remembers its scroll position. */
type Place = { top: number | null };

type Chat = { toEnd(): void; letGo(): void; expandDown(): void; anchor(row: HTMLElement, up: boolean, free: number): void; align(row: HTMLElement, done: boolean): void; bottomOf(row: HTMLElement): number | undefined; rests(): boolean; down(by: number): void };
const chats = new WeakMap<HTMLElement, Chat>();
/** A message sent from here: the chat follows again, to its end. */
export const toEnd = (el: HTMLElement | null) => el && chats.get(el)?.toEnd();
/** The chat is taken up by the reader's doing elsewhere (a quote pressed, gone to). */
export const letGo = (el: HTMLElement | null) => el && chats.get(el)?.letGo();
/** A work list opened from its header: stop following the end so it expands downward in place
 *  (keeping the header stationary under the pointer for click-to-toggle); collapsing it back to
 *  the foot without scrolling away resumes following. */
export const expandDown = (el: HTMLElement | null) => el && chats.get(el)?.expandDown();
/** The footer stays at this coordinate even between layout and scroll correction. */
export function workBottom(row: HTMLElement) {
  const pane = row.closest<HTMLElement>('[role="log"]');
  return pane ? chats.get(pane)?.bottomOf(row) : undefined;
}
/** Keep the lower edge of the work list at the pressed row while it grows upward.
 *  Measure usable room above the composer, including when the keyboard is up. */
export function anchorWork(row: HTMLElement, opening: boolean) {
  const el = row.closest<HTMLElement>('[role="log"]');
  if (!el) return;
  const pane = el.getBoundingClientRect();
  const box = row.getBoundingClientRect();
  const pad = getComputedStyle(el);
  const above = box.top - pane.top - parseFloat(pad.paddingTop || "0");
  const end = pane.bottom - parseFloat(pad.paddingBottom || "0");
  const below = end - box.bottom;
  // Keep the same edge when reversing a fold in progress.
  let free = 0;
  if (!row.hasAttribute("data-folding")) {
    if (opening) {
      // Later messages can move down too. Leave room for the smallest
      // multi-step list (two steps and the collapse button) above the composer.
      const line = row.previousElementSibling?.getBoundingClientRect().height ?? 0;
      const up = below < 3 * line && above > below;
      row.toggleAttribute("data-up", up);
      // Only an upward fold in a short chat needs extra scroll space.
      const column = el.firstElementChild;
      if (up && column && el.scrollHeight <= el.clientHeight) free = end - column.getBoundingClientRect().bottom;
    } else if (below < -1 && above >= -1) row.removeAttribute("data-up");
  }
  const up = row.hasAttribute("data-up");
  if (!up && opening) expandDown(el);
  chats.get(el)?.anchor(row, up, free);
}
/** Commit the reveal and its reading position in the same frame. */
export function alignWork(row: HTMLElement, done: boolean) {
  const pane = row.closest<HTMLElement>('[role="log"]');
  if (pane) chats.get(pane)?.align(row, done);
}
/** The conversation moved down by px, as far as it goes, and let go: room over a row for what opens
 *  over it (a step's card on a phone, work.tsx). */
export const moveDown = (el: HTMLElement | null, by: number) => el && chats.get(el)?.down(by);
/** At its very newest and still: the phone's sheet may be swiped on from it (sheet.tsx). */
export const restsAtEnd = (el: HTMLElement) => chats.get(el)?.rests() ?? false;

/** Only active height changes affect following. No subtree animation scans. */
const folds = new WeakMap<Element, Set<Animation>>();
export function trackFold(row: HTMLElement, animation: Animation) {
  const el = row.closest('[role="log"]');
  if (!el) return;
  let active = folds.get(el);
  if (!active) folds.set(el, (active = new Set()));
  active.add(animation);
  const done = () => active.delete(animation);
  void animation.finished.then(done, done);
}

/** Whether a box between target and the list scrolls up itself (a long output): the list does not. */
const inner = (target: EventTarget | null, list: HTMLElement) => {
  for (let n = target instanceof Element ? target : null; n && n !== list; n = n.parentElement)
    if (n.scrollTop > 0 && n.scrollHeight > n.clientHeight && /auto|scroll/.test(getComputedStyle(n).overflowY)) return true;
  return false;
};
/** The row at the top of what is seen: the first message row (the column's own rows where there
 *  are none) that begins in view, else the one across its top (not that one first: its own head
 *  goes as the page before joins its group). Found again by its number when drawn anew. */
type Mark = { el: Element; seq?: string; off: number };
const topRow = (el: HTMLElement, col: Element) => {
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
    if (b.top < top - 0.5) pick = r;
    else {
      if (b.top < bottom || !pick) pick = r;
      break;
    }
  }
  return pick && { el: pick, seq: pick.dataset.seq, off: pick.getBoundingClientRect().top - col.getBoundingClientRect().top };
};
/** Where m's row is in the column now (null: gone). */
const offNow = (m: Mark, col: Element) => {
  const el = m.el.isConnected ? m.el : m.seq ? col.querySelector(`[data-seq="${m.seq}"]`) : null;
  return el && el.getBoundingClientRect().top - col.getBoundingClientRect().top;
};

/** The conversation's last words (its last message's, copyable.tsx's box; the message, or the
 *  column's last child, where there are none) and where they begin in the column: what changes
 *  height over them is not at the end. The words, not their run or their message: a line read late
 *  over them (its first thought), or steps under the message before in the same run, pushed them
 *  down and the follow brought them back up. */
type Foot = { el: Element; at: number };
const offIn = (el: Element, col: Element) => el.getBoundingClientRect().top - col.getBoundingClientRect().top;
const footOf = (col: Element | null): Foot | null => {
  const row = col?.lastElementChild;
  if (!col || !row) return null;
  const line = [...row.querySelectorAll("[data-seq]")].at(-1) ?? row;
  const el = line.querySelector("[data-said]") ?? line;
  return { el, at: offIn(el, col) };
};
/** Following, how far what came over the last words moved them (at: where they begin now, null
 *  gone): that much the scroll goes at once, not eased, so they stay where they are; eased, they
 *  went down with each line written over them and came back up, again and again (an agent streaming
 *  over others working under it, kumo, 2026-11-26). What came after them is left to the follow,
 *  eased as before. Shorter over them, nothing: what is under
 *  the change goes up, the way the follow goes, and leaves its room at the end (Stick rest). */
export const overFoot = (was: Foot | null, at: number | null) => (was && at !== null && at - was.at > 0.5 ? at - was.at : 0);

/** ahead: what is held ends short of the newest (a channel gone far back, channel/log.ts hold): it
 *  brings the page after, read near the end, which is not followed; latest goes back to the newest,
 *  its key always shown meanwhile. busy: an agent works in it (rest). */
export function Stick({ tail, older, ahead, latest, draw, place, style, children, scroller, bottom, quiet, snapshot, busy = false, onFollow }: { tail: unknown; older: () => Promise<boolean>; ahead?: () => Promise<boolean>; latest?: () => void; draw: () => void; place?: Place; snapshot?: number; busy?: boolean; onFollow?: (on: boolean) => void; style?: CSSProperties; children: ReactNode; scroller?: RefObject<HTMLDivElement | null>; bottom: number; quiet?: boolean }) {
  const own = useRef<HTMLDivElement>(null);
  const after = useRef(ahead);
  after.current = ahead;
  const list = scroller ?? own;
  const [fresh, setFresh] = useState(false);
  const [away, setAway] = useState(false);
  const [, redraw] = useState(0);
  // following: the reader's; left: px to the end as this last put it; ours: where this put the
  // scroll (to the part of a px); mark: without the browser's anchoring, the top row and its place;
  // rest: px of room under the last row for what went there while an agent worked (busy).
  const s = useRef({ following: place?.top == null, expanded: false, frame: 0, last: 0, remaining: 0, ours: -1, left: 0, pane: 0, drawn: false, live: false, tail: undefined as unknown, paging: false, forth: false, drag: false, native: true, mark: null as Mark | null, foot: null as Foot | null, hand: -Infinity, snapshot, busy, rest: 0, fall: 0, pressed: -Infinity }).current;

  const maxOf = (el: HTMLElement) => el.scrollHeight - el.clientHeight;
  const hands = () => s.drag || performance.now() - s.hand < HAND;
  const atFoot = (el: HTMLElement) => maxOf(el) - el.scrollTop < 2;
  const put = (el: HTMLElement, top: number) => ((el.scrollTop = top), (s.ours = top));
  /** Px still to go to the end: from where this put it, unless something else moved it since. */
  const leftOf = (el: HTMLElement) => maxOf(el) - (Math.abs(el.scrollTop - s.ours) <= 1 ? s.ours : el.scrollTop);
  const setRest = (el: HTMLElement, px: number) => {
    s.rest = px < 0.5 ? 0 : px;
    if (s.rest) el.style.setProperty("--rest", s.rest + "px");
    else el.style.removeProperty("--rest");
  };
  /** The end got shorter than where this last put the scroll: the browser has brought it down to
   *  the new end, or will. */
  const cut = (el: HTMLElement) => s.following && s.ours > maxOf(el) + 0.5;
  /** Room under the last row for the scroll to stay at top: as much as is missing, no more, so what
   *  comes fills it. New room only while an agent works and not for the reader's own press. */
  const room = (el: HTMLElement, top: number) => {
    const most = s.busy && performance.now() - s.pressed > PRESSED ? Infinity : s.rest;
    if (!most) return;
    // What does not fill the pane tells no height of its own: read with a pane's room under it.
    if (maxOf(el) <= 0) setRest(el, s.rest + el.clientHeight);
    const was = s.rest;
    setRest(el, Math.min(most, Math.max(0, top - (maxOf(el) - was))));
    if (s.rest > was + 0.5) moveLog("stick.rest", "shorter", { dy: 0, note: `${Math.round(s.rest)}px under` });
    if (s.following && Math.abs(el.scrollTop - top) > 0.5) put(el, Math.min(top, maxOf(el)));
  };
  /** The turn over: the room left is given up, eased, once. */
  const fall = () => {
    if (s.fall) return;
    let last = performance.now(), remaining = motion.move();
    const go = () => {
      s.fall = 0;
      const el = list.current;
      if (!el || s.busy || !s.rest || !s.following) return;
      const now = performance.now();
      const dt = Math.min(32, Math.max(1, now - last));
      last = now;
      if (!hands()) {
        const before = remaining;
        remaining = reduced() || document.hidden ? 0 : Math.max(0, before - dt);
        setRest(el, remaining ? s.rest * (remaining / before) ** 2 : 0);
        put(el, maxOf(el));
      }
      if (s.rest) s.fall = requestAnimationFrame(go);
    };
    if (document.hidden) go();
    else s.fall = requestAnimationFrame(go);
  };
  /** Following: how far what came over the last words moved them, for the scroll to go with. */
  const under = (el: HTMLElement) => {
    const col = el.firstElementChild, was = s.foot;
    const d = s.following && col && was && col.contains(was.el) ? overFoot(was, offIn(was.el, col)) : 0;
    s.foot = footOf(col);
    if (d) moveLog("stick.under", "over the last words", { dy: -Math.round(d) });
    return d;
  };
  const mark = (el: HTMLElement) => void (s.mark = s.following || s.native || !el.firstElementChild ? null : topRow(el, el.firstElementChild));
  /** Without the browser's anchoring: what changed over the row at the top moves it nowhere. */
  const keep = (el: HTMLElement) => {
    const m = s.mark;
    const now = m && offNow(m, el.firstElementChild!);
    if (!m || now == null || Math.abs(now - m.off) < 0.5) return;
    if (!s.following) {
      moveLog("stick.keep", "over", { dy: 0, note: `${Math.round(now - m.off)}px over the top row` });
      put(el, el.scrollTop + now - m.off);
    }
    m.off = now;
  };
  const stop = () => (cancelAnimationFrame(s.frame), (s.frame = s.left = s.remaining = 0));
  const pin = (el: HTMLElement, why: string) => (Math.abs(leftOf(el)) > 0.5 && moveLog("stick.pin", why, { dy: -Math.round(leftOf(el)) }), stop(), put(el, maxOf(el)));
  // The follow, a frame at a time while there are px left to the end.
  const step = () => {
    s.frame = 0;
    const el = list.current;
    if (!el || !s.following) return;
    // By the time it is drawn at, at most two frames' worth after the page was busy: the way left
    // is gone on with, not jumped.
    const now = performance.now();
    const dt = Math.min(32, Math.max(1, now - s.last));
    s.last = now;
    const y = leftOf(el);
    if (y > s.left + 0.5) moveLog("stick.follow", "grew", { dy: -Math.round(y - s.left) });
    if (y <= 0.5 || reduced() || document.hidden) return void (y > 0.5 ? pin(el, "reduced") : stop());
    if (far(y, el.clientHeight) && !hands()) return void pin(el, "far");
    // In a person's hands: the way left kept as it is, gone on with once they let go.
    if (hands()) return void ((s.remaining = 0), (s.left = y), (s.frame = requestAnimationFrame(step)));
    // Follow a quadratic ease-out from the current position. New content
    // extends the move. A stalled frame spends at most 32ms of the budget.
    if (!s.remaining || y > s.left + 0.5) s.remaining = motion.move();
    const before = s.remaining;
    s.remaining = Math.max(0, before - dt);
    s.left = before ? y * (s.remaining / before) ** 2 : 0;
    if (s.left < 0.5) s.left = 0;
    put(el, maxOf(el) - s.left);
    s.frame = requestAnimationFrame(step);
  };
  const run = () => void (!s.frame && s.following && ((s.last = performance.now()), (s.frame = requestAnimationFrame(step))));
  const told = useRef(onFollow);
  told.current = onFollow;
  const syncAway = (el: HTMLElement) => setAway(!s.following && maxOf(el) - el.scrollTop > AWAY);
  const anchor = useRef<{ row: HTMLElement; edge: "top" | "bottom"; at: number } | null>(null);
  // When the conversation is shorter than the pane, its unused space
  // becomes scrollable while the work above the pressed line is open.
  const space = useRef<{ row: HTMLElement; px: number } | null>(null);
  const clearSpace = () => {
    if (!space.current) return;
    list.current?.style.removeProperty("--work-space");
    space.current = null;
  };
  const release = () => {
    if (anchor.current && list.current && s.native && !s.following) list.current.style.overflowAnchor = "";
    anchor.current = null;
  };
  const leave = () => {
    release();
    s.expanded = false;
    if (!s.following) return;
    moveLog("stick.leave", "reader");
    s.following = false;
    if (s.native && list.current) list.current.style.overflowAnchor = "";
    stop();
    told.current?.(false);
    if (list.current) {
      mark(list.current);
      syncAway(list.current);
    }
  };
  const expandDownSelf = () => {
    release();
    if (!s.following) return;
    s.following = false;
    if (s.native && list.current) list.current.style.overflowAnchor = "";
    s.expanded = true;
    stop();
    told.current?.(false);
    if (list.current) {
      mark(list.current);
      syncAway(list.current);
    }
  };
  const follow = () => {
    // Short of the newest: its end is no end to follow.
    if (after.current) return;
    if (list.current) list.current.style.overflowAnchor = "none";
    // Where it was put before the reader left is no place to keep.
    if (list.current && !s.following) s.ours = Math.min(s.ours, maxOf(list.current));
    s.expanded = false;
    s.following = true;
    setFresh(false);
    setAway(false);
    told.current?.(true);
    if (s.rest && !s.busy) fall();
  };
  /** To the end, eased from no farther than NEAR (the key pressed, a message sent). */
  const goDown = (why: string) => {
    const el = list.current;
    if (!el) return;
    release();
    clearSpace();
    s.hand = -Infinity;
    s.live = true;
    if (!s.following && maxOf(el) - el.scrollTop > NEAR) (moveLog("stick.jump", why, { dy: -Math.round(maxOf(el) - NEAR - el.scrollTop) }), put(el, maxOf(el) - NEAR));
    follow();
    run();
  };

  /** The pages after, while near the end of what is held short of the newest. */
  const forth = async () => {
    const el = list.current;
    if (!el || s.forth) return;
    s.forth = true;
    try {
      while (el.isConnected && after.current && maxOf(el) - el.scrollTop < near(el) && (await after.current())) flushSync(() => (draw(), redraw((n) => n + 1)));
    } finally {
      s.forth = false;
    }
  };

  const back = async () => {
    const el = list.current;
    if (!el || s.paging) return;
    s.paging = true;
    try {
      while (el.isConnected && el.scrollTop < near(el) && (await older())) {
        // What is seen stays where it is, in both ways: the row at the top read before and after
        // it is drawn, the scroll moved by as much (the browser's anchoring off meanwhile).
        const col = el.firstElementChild!;
        const m = topRow(el, col);
        const way = el.style.overflowAnchor;
        el.style.overflowAnchor = "none";
        flushSync(() => (draw(), redraw((n) => n + 1)));
        const now = m && offNow(m, col);
        const d = m && now != null ? now - m.off : 0;
        if (d) put(el, el.scrollTop + d);
        el.style.overflowAnchor = way;
        moveLog("stick.back", "page", { dy: 0, note: `${Math.round(d)}px over` });
        mark(el);
        // The page before is over the last row too, and kept for already.
        s.foot = footOf(col);
      }
    } finally {
      s.paging = false;
    }
  };

  useLayoutEffect(() => {
    const el = list.current!;
    const was = s.tail;
    s.tail = tail;
    if (space.current && !space.current.row.isConnected) clearSpace();
    const synced = s.snapshot !== snapshot;
    s.snapshot = snapshot;
    // The last row gone for one as tall ("inviting" for "joined"): no change of height is told, and
    // what came over the new one next pushed it down. Read only then, not at each draw.
    if (s.foot && !s.foot.el.isConnected) s.foot = footOf(el.firstElementChild);
    if (!s.drawn || synced) {
      s.drawn = !!el.firstElementChild?.firstElementChild;
      if (place?.top != null && !s.following && !synced) {
        put(el, place.top);
        syncAway(el);
      } else if (s.following && !anchor.current) {
        s.live = false;
        // Opened is as pressed: rows settling to their heights leave no room under them (a chat an
        // agent works in, opened by a reload, was empty to its top: 1118px of it).
        s.pressed = performance.now();
        pin(el, "open");
      } else if (!s.following && was !== tail && !atFoot(el)) setFresh(true);
      if (s.drawn) s.foot = footOf(el.firstElementChild);
    } else if (was === tail || anchor.current?.row.isConnected) return;
    else {
      s.live = true;
      if (!s.following) atFoot(el) ? follow() : setFresh(true);
    }
    // The page before is asked for near the top: opened, or read up there. Not at each draw while
    // it follows its end, where asking reads the layout the draw has just changed, once more a
    // frame (a stream drawn many times a second; scrolled up, the scroll asks).
    if (!s.following || !was) void back().catch(() => {});
    if (after.current) void forth().catch(() => {});
  });

  useLayoutEffect(() => {
    const el = list.current!;
    s.native = anchors();
    el.style.overflowAnchor = s.following || !s.native ? "none" : "";
    s.pane = el.clientHeight;
    mark(el);
    // What changed height, after the layout, before it is drawn: kept in place, or followed; the
    // pane itself another height (the keyboard, the window): at the end at once.
    const align = (row: HTMLElement, done: boolean) => {
      if (done && space.current?.row === row && !row.hasAttribute("data-open")) clearSpace();
      const lock = anchor.current;
      if (lock?.row !== row) return;
      const delta = row.getBoundingClientRect()[lock.edge] - lock.at;
      if (Math.abs(delta) >= 0.5) put(el, el.scrollTop + delta);
      if (!done) return;
      release();
      s.ours = el.scrollTop;
      s.foot = footOf(el.firstElementChild);
      mark(el);
      // A fold owns its edge until the last frame. Never schedule a
      // second movement to the foot after placing the pressed control.
      if (s.following && !atFoot(el)) expandDownSelf();
      else if (s.expanded && !row.hasAttribute("data-open") && atFoot(el)) follow();
      else if (!s.following) syncAway(el);
    };
    const ro = new ResizeObserver(() => {
      const paneChanged = el.clientHeight !== s.pane;
      if (paneChanged || (space.current && !space.current.row.isConnected)) clearSpace();
      const lock = anchor.current;
      if (lock && lock.row.isConnected && !paneChanged) return;
      release();
      if (paneChanged) setRest(el, 0);
      const own = !!folds.get(el)?.size;
      const top = cut(el) && !own && !paneChanged ? s.ours : el.scrollTop;
      keep(el);
      const by = under(el);
      if (!s.following) room(el, el.scrollTop);
      else if (!own && !paneChanged && (s.rest || cut(el))) room(el, top + by);
      else if (by) put(el, el.scrollTop + by);
      // A live count may change before its row arrives. Spend the gap
      // only on actual growth at the foot, after accounting for changes
      // above it. The normal follow handles any distance left over.
      const gap = space.current;
      if (gap && s.following && !gap.row.hasAttribute("data-folding")) {
        const growth = leftOf(el);
        if (growth >= gap.px - 0.5) clearSpace();
        else if (growth > 0.5) {
          gap.px -= growth;
          el.style.setProperty("--work-space", gap.px + "px");
        }
      }
      const pane = el.clientHeight !== s.pane;
      s.pane = el.clientHeight;
      // Something in it draws its own change of height (a list of steps opening, words folding,
      // the room under it for the composer): the end stays where it is each frame, so what is under
      // the change does not move and what is over it does, both ways alike (kumo, 2026-11-24).
      // Not held off by a person's scrolling: a trackpad's glide still sends wheels after it, and
      // the end went down and came back (kumo, 2026-11-25: 贴底时直接往上).
      // Opened onto a stable chat (no new content at the tail yet): late layout settlement (images,
      // step rows, folds) snaps cleanly at the end before paint instead of ease-scrolling.
      if (!s.following) {
        if (s.expanded && atFoot(el)) follow();
        else syncAway(el);
      } else if (pane) pin(el, "pane");
      else if (own) pin(el, "own");
      else if (!s.live && !hands()) pin(el, "open");
      else if (far(leftOf(el), el.clientHeight) && !hands()) pin(el, "far");
      else run();
      mark(el);
    });
    const transition = (event: TransitionEvent) => {
      const row = event.target;
      if (event.propertyName !== "grid-template-rows" || !(row instanceof HTMLElement)) return;
      for (const a of row.getAnimations()) if ((a as CSSTransition).transitionProperty === event.propertyName) trackFold(row, a);
    };
    el.addEventListener("transitionrun", transition);
    ro.observe(el);
    if (el.firstElementChild) ro.observe(el.firstElementChild);
    chats.set(el, {
      toEnd: () => goDown("send"),
      letGo: leave,
      expandDown: expandDownSelf,
      bottomOf: (row) => anchor.current?.row === row && anchor.current.edge === "bottom" ? anchor.current.at : undefined,
      align,
      anchor: (row, up, free) => {
        stop();
        el.style.overflowAnchor = "none";
        if (up && free > 0.5 && !space.current) {
          space.current = { row, px: free };
          el.style.setProperty("--work-space", free + "px");
        }
        const edge = up ? "bottom" : "top";
        if (anchor.current?.row !== row || anchor.current.edge !== edge) {
          anchor.current = { row, edge, at: row.getBoundingClientRect()[edge] };
        }
      },
      rests: () => s.following && !s.frame && atFoot(el),
      down: (by) => (leave(), put(el, Math.max(0, el.scrollTop - by)), syncAway(el)),
    });
    // The reader's way up, seen before the scroll comes; down at the very end, where none comes.
    // How far the fingers went lately, px: what is older than WHEEL_PAUSE counts for nothing, so
    // fingers that lie there for long never add up to a scroll. Both ways and from the first step: a
    // gesture whose first step is let through, sideways too, can no longer be held back on a Mac.
    let went = { x: 0, y: 0, at: -Infinity };
    const wheel = (e: WheelEvent) => {
      if (s.following && !e.ctrlKey) {
        const left = Math.max(0, 1 - (e.timeStamp - went.at) / WHEEL_PAUSE);
        went = { x: went.x * left + fingersLeft(e), y: went.y * left + fingersUp(e), at: e.timeStamp };
        if (Math.hypot(went.x, went.y) < RESTING) return void (e.cancelable && e.preventDefault());
      }
      if (Math.abs(e.deltaY) <= Math.abs(e.deltaX)) return;
      release();
      s.hand = performance.now();
      s.expanded = false;
      if (s.following && e.deltaY < 0 && el.scrollTop > 0 && !inner(e.target, el)) leave();
      else if (e.deltaY > 0 && !s.following && atFoot(el)) follow();
    };
    let y = 0;
    const touch = (e: TouchEvent) => {
      const p = e.touches[0];
      if (!p) return;
      if (e.type === "touchmove") release();
      s.hand = performance.now();
      if (e.type === "touchmove" && Math.abs(p.clientY - y) > 2) s.expanded = false;
      if (s.following && e.type === "touchmove" && p.clientY - y > 2 && el.scrollTop > 0 && !inner(e.target, el)) leave();
      else if (e.type === "touchmove" && y - p.clientY > 2 && !s.following && atFoot(el)) follow();
      y = p.clientY;
    };
    const key = (e: KeyboardEvent) => {
      release();
      if (!(e.target as Element).closest?.("textarea, input") && (["PageUp", "ArrowUp", "Home"].includes(e.key) || (e.key === " " && e.shiftKey))) leave();
    };
    // The scrollbar: pressed on the list itself, not on what is in it.
    const press = (e: Event) => void ((s.drag = e.target === el), e.target === el && (release(), s.expanded = false));
    const lift = () => void (s.drag = false);
    const on: [EventTarget, string, (e: never) => void][] = [[el, "wheel", wheel], [el, "touchstart", touch], [el, "touchmove", touch], [el, "keydown", key], [el, "pointerdown", press], [window, "pointerup", lift], [window, "pointercancel", lift]];
    // The wheel alone may be held back (RESTING).
    for (const [at, k, f] of on) at.addEventListener(k, f as EventListener, { passive: k !== "wheel", capture: at === window });
    // Behind another tab nothing is drawn: no frame, no change of height told, so what was said
    // meanwhile was followed by nothing, and all of it eased through as the tab came back. In front
    // again (or taken out of the browser's keep of pages left), following: at the end before the
    // first frame.
    const pressed = () => void (s.pressed = performance.now());
    window.addEventListener("click", pressed, true);
    const shown = () => void (s.following && !document.hidden && ((s.last = performance.now()), pin(el, "shown")));
    window.addEventListener("pageshow", shown);
    document.addEventListener("visibilitychange", shown);
    return () => {
      cancelAnimationFrame(s.fall);
      window.removeEventListener("click", pressed, true);
      window.removeEventListener("pageshow", shown);
      document.removeEventListener("visibilitychange", shown);
      release();
      el.removeEventListener("transitionrun", transition);
      ro.disconnect();
      stop();
      for (const [at, k, f] of on) at.removeEventListener(k, f as EventListener, { capture: at === window });
      chats.delete(el);
      if (place) place.top = s.following || atFoot(el) ? null : el.scrollTop;
    };
  }, []);

  // A turn begun keeps the room there is; over, it is given up a moment later.
  useEffect(() => {
    if (busy) return void (s.busy = true);
    if (!s.busy) return;
    const id = setTimeout(() => ((s.busy = false), fall()), SETTLE);
    return () => clearTimeout(id);
  }, [busy]);

  const scrolled = () => {
    if (anchor.current) {
      if (anchor.current.row.isConnected) return;
      release();
    }
    const el = list.current!;
    keep(el);
    // Cut short before its change of height is told: kept where it was, not taken for the reader.
    if (s.busy && cut(el) && !folds.get(el)?.size) room(el, s.ours);
    else if (!s.following && s.rest) room(el, el.scrollTop);
    // Gone down by hand while it follows: that is where it is kept.
    if (s.following && el.scrollTop > s.ours + 1) s.ours = el.scrollTop;
    // A preview's wheel stays in its document. Only when scrolling chains
    // out of it does the log move. Treat that move like a scrollbar drag,
    // before the opening correction can pull the reader back to the end.
    const movedUp = s.following && el.scrollTop < s.ours - 1;
    if (movedUp && (s.drag || (el.scrollTop < maxOf(el) - 1 && el.querySelector("iframe:hover")))) leave();
    // On a revisit, replacing a placeholder can briefly shorten the column and
    // clamp scrollTop. If its height recovers within the same frame there is no
    // resize to pin it again. Restore only the end we placed on opening.
    else if (movedUp && !s.live && !s.frame && !hands() && s.ours === maxOf(el) && document.getSelection()?.isCollapsed !== false) pin(el, "open");
    else if (!s.following && atFoot(el)) {
      // The end may have grown while we were away. Compare the next
      // chained scroll with the end reached, not the last one we wrote.
      s.ours = maxOf(el);
      follow();
    } else syncAway(el);
    mark(el);
    // Following, it is at its end (gone up, it lets go first): nothing read for the page before.
    if (!s.following) void back().catch(() => {});
    if (after.current) void forth().catch(() => {});
  };

  return (
    <>
      {/* A scrollbar that takes room has its width kept on the left too: the conversation stays
          centred, in line with the composer and the top bar (the user, 2026-11-06). */}
      {/* No bounce at its ends with a mouse or a trackpad (kumo, 2026-12-22). A touch screen keeps
          its own. */}
      <div ref={list} role="log" aria-label={t("chat.log")} onScroll={scrolled} className="gapless absolute inset-0 overflow-y-auto pointer-fine:overscroll-y-none [scrollbar-gutter:stable_both-edges]" style={style}>
        {children}
      </div>
      {(fresh || away || !!latest) && !quiet && (
        <button
          type="button"
          onClick={() => (latest ? latest() : goDown("key"))}
          aria-label={latest ? t("chat.latest") : fresh ? t("chat.newer") : t("chat.bottom")}
          className={cn(
            "g-pop g-press glass thick float absolute left-1/2 z-10 flex h-8 -translate-x-1/2 items-center justify-center rounded-full text-xs font-medium text-ink",
            fresh || latest ? "gap-1.5 px-3" : "w-8 pointer-coarse:size-9",
          )}
          style={{ bottom: bottom + 10 }}
        >
          {latest ? t("chat.latest") : fresh && t("chat.newer")}
          <ArrowDown size={fresh || latest ? 13 : 15} />
        </button>
      )}
    </>
  );
}
