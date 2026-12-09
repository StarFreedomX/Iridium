import { useCallback, useLayoutEffect, useRef, useState, type RefObject } from "react";

const OVERSCAN = 8;

/** The viewport in list coordinates. Observe a header too when its height moves the list. */
export function useViewport(list?: RefObject<HTMLElement | null>, header?: RefObject<HTMLElement | null>) {
  const box = useRef<HTMLDivElement>(null);
  const [view, setView] = useState({ top: 0, height: 640 });
  const read = useCallback(() => {
    const pane = box.current!;
    const height = pane.clientHeight;
    if (!height) return; // A hidden pane keeps its last window.
    const top = Math.max(0, pane.scrollTop) - (list?.current?.offsetTop ?? 0);
    setView((v) => v.top === top && v.height === height ? v : { top, height });
  }, [list]);
  useLayoutEffect(() => {
    const pane = box.current!;
    let frame = 0;
    const scroll = () => {
      if (!frame) frame = requestAnimationFrame(() => {
        frame = 0;
        read();
      });
    };
    const resize = new ResizeObserver(read);
    resize.observe(pane);
    if (header?.current) resize.observe(header.current);
    pane.addEventListener("scroll", scroll);
    read();
    return () => {
      resize.disconnect();
      pane.removeEventListener("scroll", scroll);
      cancelAnimationFrame(frame);
    };
  }, [read, header]);
  const reset = useCallback(() => {
    const pane = box.current!;
    pane.scrollTop = 0;
    if (pane.clientHeight) read();
    else setView((v) => v.top === 0 ? v : { ...v, top: 0 });
  }, [read]);
  return { box, view, read, reset };
}

/** Measure an unpadded row wrapper in layout pixels, unaffected by a dialog's opening scale. */
export function useRowHeight(initial: number | (() => number)) {
  const [height, setHeight] = useState(initial);
  const measure = useCallback((el: HTMLElement | null) => {
    if (!el) return;
    const resize = new ResizeObserver(([entry]) => {
      if (entry && entry.contentRect.height > 0) setHeight(entry.contentRect.height);
    });
    resize.observe(el);
    return () => resize.disconnect();
  }, []);
  return [height, measure] as const;
}

/** Pad the visible half-open interval and keep selected or focused rows in DOM order. */
export function virtualRows(count: number, from: number, to: number, kept: number[]) {
  const start = Math.max(0, Math.min(count, from) - OVERSCAN);
  const end = Math.min(count, to + OVERSCAN);
  const indices = new Set(kept);
  for (let i = start; i < end; i++) indices.add(i);
  return { start, end, indices: [...indices].sort((a, b) => a - b) };
}
