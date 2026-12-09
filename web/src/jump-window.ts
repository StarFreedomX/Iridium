import { useMemo } from "react";
import type { ExternalSession, RecallHit, Session } from "./api/types.gen";
import { useMoves } from "./motion";
import { useLeaving } from "./moves";
import { useRowHeight, useViewport, virtualRows } from "./virtual";

/** at counts selectable results only. Headings take up space, but the arrow keys skip them. */
export type Item = { key: string } & (
  | { is: "session"; at: number; s: Session }
  | { is: "ext"; at: number; s: ExternalSession }
  | { is: "hit"; at: number; h: RecallHit }
  | { is: "label"; text: string }
  | { is: "none" }
);
type Slot = Item & { index: number; top: number; height: number };
const keyOf = (slot: Slot) => slot.key;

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
  const { box, view, read, reset } = useViewport();
  const [rowHeight, measureRow] = useRowHeight(() => window.matchMedia("(pointer: coarse)").matches ? 57 : 50);
  const [labelHeight, measureLabel] = useRowHeight(22);

  const { slots, choices, height, keys, order } = useMemo(() => {
    let height = 0;
    const choices: Slot[] = [];
    const slots = items.map((item, index) => {
      // The empty notice is the sole item and sizes itself in normal flow.
      const size = item.is === "none" ? 0 : item.is === "label" ? labelHeight : rowHeight;
      const slot = { ...item, index, top: height, height: size };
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
  // Keep aria-activedescendant mounted after its option scrolls out of view.
  const { start, end, indices } = virtualRows(slots.length, slotAt(slots, view.top), slotAt(slots, bottom) + 1, active ? [active.index] : []);
  const shown = indices.map((i) => slots[i]!);
  const sample = shown.find((s) => "at" in s);
  const pinned = active && (active.index < start || active.index >= end) ? active.key : "";

  // Only result changes animate. A pinned option or a previous window can be thousands of
  // pixels away. Its offscreen coordinates are not a visible starting point for a move.
  useMoves(box, true)(order, `${start}:${pinned}`);
  const rows = useLeaving(shown, keyOf, (s) => !keys.has(s.key) && s.top < bottom && s.top + s.height >= view.top)
    .toSorted((a, b) => a.item.top - b.item.top);
  const measure = (s: Slot) => s === sample ? measureRow : s.is === "label" ? measureLabel : undefined;
  const reveal = (i: number) => {
    const el = box.current!;
    const { top, height } = choices[i]!;
    if (top < el.scrollTop) el.scrollTop = top;
    else if (top + height > el.scrollTop + el.clientHeight) el.scrollTop = top + height - el.clientHeight;
    read();
  };
  return { box, height, rows, measure, count: choices.length, sel, picked: active, reveal, reset };
}
