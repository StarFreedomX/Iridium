import { useCallback, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { ExternalSession, RecallHit, Session } from "./api/types.gen";
import { useMoves } from "./motion";
import { useLeaving } from "./moves";

/** at counts selectable results only. Headings take up space, but the arrow keys skip them. */
export type Item = { key: string } & (
  | { is: "session"; at: number; s: Session }
  | { is: "ext"; at: number; s: ExternalSession }
  | { is: "hit"; at: number; h: RecallHit }
  | { is: "label"; text: string }
  | { is: "none" }
);
type Slot = Item & { top: number; height: number };
const OVERSCAN = 8;
const keyOf = (slot: Slot) => slot.key;

/** Read a representative row in CSS pixels, including fractional sizes at different scales. */
function useHeight(initial: number | (() => number)) {
  const [height, setHeight] = useState(initial);
  const measure = useCallback((el: HTMLDivElement | null) => {
    if (!el) return;
    const resize = new ResizeObserver(([entry]) => {
      if (entry && entry.contentRect.height > 0) setHeight(entry.contentRect.height);
    });
    resize.observe(el);
    return () => resize.disconnect();
  }, []);
  return [height, measure] as const;
}

/** Index of the first slot extending past y, or slots.length below the list. */
function slotAt(slots: Slot[], y: number) {
  let lo = 0;
  let hi = slots.length;
  while (lo < hi) {
    const mid = Math.floor((lo + hi) / 2);
    const slot = slots[mid]!;
    if (slot.top + slot.height <= y) lo = mid + 1;
    else hi = mid;
  }
  return lo;
}

export function useJumpWindow(items: Item[], pick: number) {
  const box = useRef<HTMLDivElement>(null);
  const [rowHeight, measureRow] = useHeight(() => window.matchMedia("(pointer: coarse)").matches ? 57 : 50);
  const [labelHeight, measureLabel] = useHeight(22);
  const [view, setView] = useState({ top: 0, height: 640 });
  const readView = useCallback(() => {
    const el = box.current!;
    const top = Math.max(0, el.scrollTop);
    const height = el.clientHeight;
    if (height) setView((v) => v.top === top && v.height === height ? v : { top, height });
  }, []);
  useLayoutEffect(() => {
    const el = box.current!;
    let frame = 0;
    const scroll = () => {
      if (!frame) frame = requestAnimationFrame(() => {
        frame = 0;
        readView();
      });
    };
    const resize = new ResizeObserver(readView);
    resize.observe(el);
    el.addEventListener("scroll", scroll);
    readView();
    return () => {
      resize.disconnect();
      el.removeEventListener("scroll", scroll);
      cancelAnimationFrame(frame);
    };
  }, [readView]);

  const { slots, choices, height, keys, order } = useMemo(() => {
    let height = 0;
    const choices: Slot[] = [];
    const slots = items.map((item) => {
      // The empty notice is the sole item and sizes itself in normal flow.
      const size = item.is === "none" ? 0 : item.is === "label" ? labelHeight : rowHeight;
      const slot = { ...item, top: height, height: size };
      if ("at" in item) choices.push(slot);
      height += size;
      return slot;
    });
    const keys = new Set(items.map((x) => x.key));
    return { slots, choices, height, keys, order: [...keys].join(",") };
  }, [items, rowHeight, labelHeight]);
  const sel = Math.min(pick, choices.length - 1);
  const active = choices[sel];
  const bottom = view.top + view.height;
  const first = Math.max(0, slotAt(slots, view.top) - OVERSCAN);
  const shown = slots.slice(first, slotAt(slots, bottom) + 1 + OVERSCAN);
  const sample = shown.find((s) => "at" in s);
  // aria-activedescendant must still resolve after scrolling away from the selected result.
  const pinned = active && !shown.includes(active) ? active : undefined;
  if (pinned) shown.push(pinned);

  // Only result changes animate. A pinned option or a previous window can be thousands of
  // pixels away. Its offscreen coordinates are not a visible starting point for a move.
  useMoves(box, true)(order, `${first}:${pinned?.key ?? ""}`);
  const rows = useLeaving(shown, keyOf, (s) => !keys.has(s.key) && s.top < bottom && s.top + s.height >= view.top)
    .toSorted((a, b) => a.item.top - b.item.top);
  const measure = (s: Slot) => s === sample ? measureRow : s.is === "label" ? measureLabel : undefined;
  const reveal = (i: number) => {
    const el = box.current!;
    const { top, height } = choices[i]!;
    if (top < el.scrollTop) el.scrollTop = top;
    else if (top + height > el.scrollTop + el.clientHeight) el.scrollTop = top + height - el.clientHeight;
    readView();
  };
  const reset = () => {
    box.current!.scrollTop = 0;
    readView();
  };
  return { box, height, rows, measure, count: choices.length, sel, picked: active, reveal, reset };
}
