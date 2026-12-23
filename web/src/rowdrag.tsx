// A settings list put in order by hand (reorder.ts): its rows' drag and the line where one would land.
import { useLayoutEffect, useRef, useState, type RefObject } from "react";
import { dropTarget, endDrag, startDrag, touchDrag, useDragged, useOver, type Dragged, type Edge, type Over } from "./reorder";
import { cn, useLongPress } from "./ui";

type Handlers = Record<string, unknown> & { onPointerDown?: (e: React.PointerEvent<HTMLElement>) => void };

/** A row dragged among those of its kind and lane: with a mouse, or a finger that held it. on: it may
 *  be; land: another row (from) dropped at this one's (to) edge. extra: the row's own props. */
export function useRowDrag(kind: Dragged["kind"], id: string, lane: string, on: boolean, land: (from: string, to: string, edge: Edge) => void): { dragging: boolean; extra: Handlers } {
  const dragging = useDragged(kind, id);
  const lp = useLongPress(() => {}, { onHeldMove: on ? (el, from, pid) => touchDrag({ kind, id, lane }, el, from, pid) : undefined });
  if (!on) return { dragging, extra: {} };
  return {
    dragging,
    extra: {
      ...lp,
      ...dropTarget(kind, id, lane, (d, edge) => land(d.id, id, edge)),
      draggable: true,
      onDragStart: (e: React.DragEvent<HTMLElement>) => {
        e.dataTransfer.effectAllowed = "move";
        e.dataTransfer.setData("text/plain", id);
        startDrag({ kind, id, lane }, e.currentTarget);
      },
      onDragEnd: endDrag,
    },
  };
}

/** The line where a dragged row would land, gliding from row to row of list (positioned, its rows marked by useRowDrag). */
export function DropLine({ list }: { list: RefObject<HTMLDivElement | null> }) {
  const over = useOver();
  const [at, setAt] = useState({ x: 0, y: 0, w: 0, glide: false, on: false });
  const was = useRef<Over | null>(null);
  useLayoutEffect(() => {
    const root = list.current;
    const el = over && root?.querySelector<HTMLElement>(`[data-place="${CSS.escape(over.line)}"]`);
    if (el && root) {
      const pad = parseFloat(getComputedStyle(el).paddingLeft) || 0;
      const line = { x: el.offsetLeft + pad, y: el.offsetTop + (over.edge === "bottom" ? el.offsetHeight : 0) - 1, w: el.offsetWidth - pad, on: true };
      setAt((a) => ({ ...line, glide: was.current !== null && a.on }));
    } else if (over) setAt((a) => (a.on ? { ...a, on: false } : a));
    was.current = over;
  }, [over, list]);
  return (
    <div
      aria-hidden
      className={cn("pointer-events-none absolute top-0 left-0 z-10 h-0.5 rounded-full bg-ink-2 duration-(--dur-2) ease-(--ease-out) motion-reduce:transition-none", at.glide ? "transition-[transform,width,opacity]" : "transition-opacity")}
      style={{ transform: `translate(${at.x}px, ${at.y}px)`, width: at.w, opacity: over && at.on ? 1 : 0 }}
    />
  );
}
