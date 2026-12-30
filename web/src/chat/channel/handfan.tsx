import { ChevronLeft, ChevronRight } from "lucide-react";
import { useLayoutEffect, useMemo, useRef, type ReactElement, type ReactNode, type RefObject } from "react";
import { t } from "../../i18n";
import { cn } from "../../ui";
import { WHEEL_PAUSE } from "../../wheelway";

/** Wheel geometry for a card centered at cx when the viewport center is at vx along a large
 *  fan-shaped wheel of radius R: returns live tilt angle (deg) and circular-arc drop (px). */
export function wheelArc(cx: number, vx: number, radius: number, maxDeg = 12) {
  const dx = cx - vx;
  const r = Math.max(-maxDeg, Math.min(maxDeg, (dx / radius) * (180 / Math.PI)));
  const rad = (r * Math.PI) / 180;
  const y = radius * (1 - Math.cos(rad));
  return { r, y };
}

const arcOf = (w: number) => (w < 520 ? { radius: Math.max(1100, w * 2.8), maxDeg: 11 } : { radius: Math.max(1800, w * 2.4), maxDeg: 12 });

// Include the rotated corner of a card still visible at the edge. Keep the
// same room when the title gives way to members or the library replaces models.
function fanFoot(w: number, cw: number) {
  const { radius, maxDeg } = arcOf(w);
  const { r, y } = wheelArc(w + cw / 2, w / 2, radius, maxDeg);
  return Math.ceil(y + (cw / 2) * Math.sin((r * Math.PI) / 180)) + 10;
}

export function handSize(w: number, h: number) {
  const nav = 44;
  const largeFoot = fanFoot(w, 164);
  const small = w < 640 || h < Math.max(430, 116 + 14 + 212 + largeFoot + nav);
  const cw = small ? (w < 358 ? 106 : 120) : 164;
  const ch = small ? 172 : 212;
  const foot = small ? fanFoot(w, cw) : largeFoot;
  const spare = h - ch - foot - nav;
  const head = Math.max(14, Math.min(small ? 22 : 28, spare - 116));
  const stackHeight = Math.max(116, Math.min(small ? 124 : 130, spare - head));
  return { w, small, cw, ch, foot, head, stackHeight };
}

/** The original fan's pitch keeps at least 86% of each card uncovered before
 * tilt. Center the full set if it fits, otherwise start at the left edge. */
function fanOf(all: number, w: number, cw: number) {
  const pad = w < 520 ? 20 : 32;
  const n = Math.max(1, all - 1);
  const minPitch = cw * 0.86;
  const maxPitch = cw * 0.94;
  const pitch = all > 1 ? Math.min(maxPitch, Math.max(minPitch, (w - 2 * pad - cw) / n)) : 0;
  const span = pitch * (all - 1) + cw;
  const overflow = span + 2 * pad > w;
  const track = Math.max(w, span + 2 * pad);
  const x0 = overflow ? pad : (track - span) / 2;
  const { radius, maxDeg } = arcOf(w);
  const slot = (i: number, scrollLeft = 0) => {
    const x = x0 + i * pitch;
    const vx = overflow ? scrollLeft + w / 2 : track / 2;
    const { r, y } = wheelArc(x + cw / 2, vx, radius, maxDeg);
    return { x, r, y };
  };
  return { track, pitch, overflow, slot };
}

// Keep the original fan's non-passive two-axis wheel handling. Once a swipe
// travels horizontally, its vertical drift (even a pure Y tick) cannot reverse it.
export function useHandWheel(ref: RefObject<HTMLElement | null>, active = true) {
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el || !active) return;
    let last = -Infinity;
    let horizontal = false;
    const onWheel = (e: WheelEvent) => {
      if (e.ctrlKey) return;
      const max = el.scrollWidth - el.clientWidth;
      if (max <= 0) return;
      const scale = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? Math.max(el.clientWidth, 1) : 1;
      const dx = e.deltaX * scale;
      const dy = e.deltaY * scale;
      if (e.timeStamp - last > WHEEL_PAUSE) horizontal = false;
      last = e.timeStamp;
      horizontal ||= Math.abs(dx) > 0 && Math.abs(dx) * 1.5 >= Math.abs(dy);
      e.preventDefault();
      const delta = horizontal ? dx : dy;
      const next = Math.max(0, Math.min(max, el.scrollLeft + delta));
      if (next !== el.scrollLeft) el.scrollLeft = next;
    };
    el.addEventListener("wheel", onWheel, { passive: false });
    return () => el.removeEventListener("wheel", onWheel);
  }, [ref, active]);
}

type FanProps = {
  page: string;
  size: ReturnType<typeof handSize>;
  lift: number;
  cards: ReactElement[];
  controls: ReactNode;
  raised?: string;
};

// Only one strip is mounted. Its model scroll offset stays in pixels, including
// mid-card positions, while a member's template or appearance library is open.
export function HandFan({ size, page, lift, cards, controls, raised }: FanProps) {
  const { w, small, cw, ch, head, foot } = size;
  const layout = useMemo(() => fanOf(cards.length, w, cw), [cards.length, w, cw]);
  const strip = useRef<HTMLDivElement>(null);
  const rail = useRef<HTMLDivElement>(null);
  const back = useRef<HTMLButtonElement>(null);
  const forward = useRef<HTMLButtonElement>(null);
  const positions = useRef(new Map<string, number>());
  useHandWheel(strip);
  useHandWheel(rail);
  // A late library response or a new recommendation can replace a slot without changing the count.
  const order = JSON.stringify(cards.map((card) => card.key));
  useLayoutEffect(() => {
    const el = strip.current!;
    const slots = el.firstElementChild!.children;
    let frame = 0;
    const sync = () => {
      frame = 0;
      const sl = el.scrollLeft;
      for (let i = 0; i < slots.length; i++) {
        const node = slots[i] as HTMLElement;
        const p = layout.slot(i, sl);
        node.style.transform = `translate3d(${p.x.toFixed(1)}px, ${p.y.toFixed(1)}px, 0) rotate(${p.r.toFixed(2)}deg)`;
      }
      if (back.current) back.current.disabled = sl < 1;
      if (forward.current) forward.current.disabled = sl >= layout.track - w - 1;
    };
    const scroll = () => {
      positions.current.set(page, el.scrollLeft);
      if (!frame) frame = requestAnimationFrame(sync);
    };
    const left = positions.current.get(page) ?? 0;
    if (el.scrollLeft !== left) el.scrollLeft = left;
    sync();
    el.addEventListener("scroll", scroll);
    return () => {
      el.removeEventListener("scroll", scroll);
      if (frame) cancelAnimationFrame(frame);
    };
  }, [layout, order, page, w]);

  const arrow = (dir: -1 | 1) => {
    const Icon = dir === -1 ? ChevronLeft : ChevronRight;
    return (
      layout.overflow &&
      !small && (
        <button
          type="button"
          ref={dir === -1 ? back : forward}
          aria-label={dir < 0 ? t("hand.previous") : t("hand.next")}
          className="g-press grid size-8 shrink-0 place-items-center rounded-full text-ink-3 hover:g-picked disabled:opacity-25"
          onClick={() => strip.current?.scrollBy({ left: dir * layout.pitch, behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth" })}
        >
          <Icon size={16} />
        </button>
      )
    );
  };
  return (
    <>
      <div
        ref={strip}
        data-model-strip=""
        className="no-bar relative isolate w-full shrink-0 overflow-x-auto overflow-y-hidden overscroll-x-contain"
        style={{ height: head + ch + foot + lift, marginTop: -lift, zIndex: lift ? 1 : undefined }}
      >
        <div key={page} className="g-fade relative h-full overflow-hidden" style={{ width: layout.track }}>
          {cards.map((card) => (
            <div
              key={card.key}
              className="absolute left-0 will-change-transform [contain:layout_style]"
              style={{ width: cw, height: ch, bottom: foot, zIndex: card.key === raised ? cards.length : undefined }}
            >
              {card}
            </div>
          ))}
        </div>
      </div>
      <div className="mx-auto flex h-11 w-full shrink-0 items-center justify-center gap-1 px-2 text-xs text-ink-2">
        {arrow(-1)}
        <div ref={rail} className={cn("no-bar flex min-w-0 items-center overflow-x-auto overscroll-x-contain p-1 [&>button]:shrink-0", small ? "gap-1" : "gap-2")}>
          {controls}
        </div>
        {arrow(1)}
      </div>
    </>
  );
}
