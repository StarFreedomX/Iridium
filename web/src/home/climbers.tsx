// Faces walk the home page's line (kumo, 2026-12-07): slower uphill, quicker down; at a peak slower
// and a hop, then on or back; in a valley a little bounce; never a halt; now and then two keep together,
// one behind the other. 风味装饰 or not (kumo, 2026-12-08): the people online are the first of
// them, so they say who is online. A small toy (kumo, 2026-12-08, 2026-12-22): now and then one leaps
// at another's head, which may brace, step aside or hop up to meet it; a stomped one tumbles off, goes
// in a few sparks and drops back in elsewhere; a face pressed and dragged is lifted and follows the
// pointer, let go it is thrown up into the sky above the line, bouncing elastically off all four
// boundaries before landing back on it; a light tap anywhere emits a gentle wave that scatters all
// faces outward and blasts nearby ones flying.
//
// What each does, and when, is walk.ts (a state machine, one act at a time); this draws it: one
// rAF loop (paused when hidden), styles cached and written only when changed, React only when who
// walks changes.
import { useEffect, useImperativeHandle, useLayoutEffect, useRef, useState } from "react";
import { Face } from "../chat/channel/face";
import { Avatar, lastTouched, Logo } from "../ui";
import { dwell, type Planet } from "../../../internal/webapp/web/planet.js";
import { pictureOf, worn } from "./worn";
import { SIZE, drag, grab, heldOne, look, makeWorld, nearFace, release, shock, tick, unwear, wear, type Look, type Scene, type Walker, type World } from "./walk";

export { hopAt, type Walker } from "./walk";

const SPARKS = 6;
const reduced = () => typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;

type Painted = { tx: number; ty: number; op: number; z: number; grab: boolean; rot: number; sx: number; sy: number; sparkOn: boolean; sparkP: number };
const painted = new WeakMap<HTMLElement, Painted>();

/** Writes a walker's look to its element (and its body, its sparks), skipping untouched styles
 *  without reading back normalized CSSOM strings from the DOM. */
function paint(el: HTMLElement, l: Look) {
  const r = (n: number) => Math.round(n * 100) / 100;
  const tx = r(l.x - SIZE / 2), ty = r(l.y - SIZE), op = r(l.op), z = l.z, grab = l.grab;
  const rot = r(l.rot), sx = r(l.sx), sy = r(l.sy);
  const sparkOn = l.spark >= 0 && l.spark < 1, sparkP = sparkOn ? r(l.spark) : -1;
  let prev = painted.get(el);
  if (!prev) {
    prev = { tx: NaN, ty: NaN, op: NaN, z: NaN, grab: !grab, rot: NaN, sx: NaN, sy: NaN, sparkOn: !sparkOn, sparkP: NaN };
    painted.set(el, prev);
  }
  if (prev.tx !== tx || prev.ty !== ty) {
    prev.tx = tx;
    prev.ty = ty;
    el.style.transform = `translate3d(${tx}px,${ty}px,0)`;
  }
  if (prev.op !== op) {
    prev.op = op;
    el.style.opacity = String(op);
  }
  if (prev.z !== z) {
    prev.z = z;
    el.style.zIndex = String(z);
  }
  if (prev.grab !== grab) {
    prev.grab = grab;
    el.style.pointerEvents = grab ? "auto" : "none";
  }
  const body = el.firstElementChild as HTMLElement | null, sparks = el.lastElementChild as HTMLElement | null;
  if (body && (prev.rot !== rot || prev.sx !== sx || prev.sy !== sy)) {
    prev.rot = rot;
    prev.sx = sx;
    prev.sy = sy;
    body.style.transform = `rotate(${rot}deg) scale(${sx},${sy})`;
  }
  if (!sparks || sparks === body) return;
  if (prev.sparkOn !== sparkOn) {
    prev.sparkOn = sparkOn;
    sparks.style.display = sparkOn ? "block" : "none";
  }
  if (!sparkOn || prev.sparkP === sparkP) return;
  prev.sparkP = sparkP;
  const p = l.spark, e = 1 - (1 - p) ** 3;
  const children = sparks.children;
  for (let i = 0; i < children.length; i++) {
    const c = children[i] as HTMLElement;
    const a = ((i + 0.25) / SPARKS) * Math.PI * 2, d = 4 + 18 * e;
    c.style.transform = `translate(${r(Math.cos(a) * d)}px,${r(Math.sin(a) * d * 0.8 - 6 * e)}px) scale(${r(1 - 0.7 * p)})`;
    c.style.opacity = String(r(1 - p));
  }
}

/** What the planet over the line tells of the faces it wears (planet.js). */
export type Wearing = {
  onLift: (key: string, clientX: number, clientY: number, pointerId: number) => boolean;
  onOff: (key: string) => void;
};
/** Held still on the planet, how far a hand may waver and drift (px): a finger more than a mouse.
 *  A finger hides the face under it, so there it is drawn this much higher. */
const STILL = { touch: 28, mouse: 16 }, OVER_FINGER = 40;
/** The ring round one held on the planet: how long till it goes on. */
const RING = 13;

/** walkers on the line y(x), the box `width` wide, between from and to; peaks and valleys: the x
 *  of its turns. pool: who may walk, in the order they are preferred. */
/** point: the pointer in the box (or null), read each frame; onNear: told when it comes within a
 *  face's reach, or one is held or flying, and when no longer (the line's readout hides then).
 *  shockRef: receives viewport (clientX, clientY) taps anywhere on the home page; onTap: called
 *  when a face itself is tapped without dragging so it emits the same wave and blast. */
export function Climbers({
  pool,
  y,
  width,
  from,
  to,
  peaks,
  valleys,
  point,
  onNear,
  shockRef,
  onTap,
  planet,
  wearing,
}: {
  pool: Walker[];
  y: (x: number) => number;
  width: number;
  from: number;
  to: number;
  peaks: number[];
  valleys: number[];
  point?: React.RefObject<{ x: number; y: number } | null>;
  onNear?: (near: boolean) => void;
  shockRef?: React.MutableRefObject<((clientX: number, clientY: number) => void) | null>;
  onTap?: (clientX: number, clientY: number) => void;
  planet?: Planet | null;
  wearing?: React.RefObject<Wearing | null>;
}) {
  const layer = useRef<HTMLDivElement>(null);
  // The highest a foot may go: right under the page's top edge above the line's box.
  const sky = useRef(-120);
  const scene = useRef<Scene>(null!);
  scene.current = { pool, g: y, a: from, b: to, w: width, sky: sky.current, peaks, valleys, calm: reduced() };
  const world = useRef<World>(null!);
  world.current ??= makeWorld(Math.random, worn.keys());
  const els = useRef(new Map<string, HTMLElement>());
  const told = useRef(onNear);
  told.current = onNear;
  const tapRef = useRef(onTap);
  tapRef.current = onTap;
  const down = useRef<{ key: string; x: number; y: number; t: number; dragged: boolean } | null>(null);
  // The one in hand: where the hand is, how long it has been still on the planet, its picture made ready.
  const hand = useRef<{ key: string; x: number; y: number; touch: boolean; still: ReturnType<typeof dwell>; pic?: Promise<ImageBitmap | null>; at: number } | null>(null);
  const take = (key: string, e: { clientX: number; clientY: number }, touch: boolean, pic?: ImageBitmap) => {
    const el = els.current.get(key);
    hand.current = { key, x: e.clientX, y: e.clientY, touch, still: dwell(touch ? STILL.touch : STILL.mouse), pic: pic ? Promise.resolve(pic) : el && pictureOf(el), at: 0 };
  };
  const ring = useRef<SVGSVGElement>(null);
  const over = useRef(planet);
  over.current = planet;
  const [shown, setShown] = useState<Walker[]>([]);
  const measure = () => {
    const el = layer.current;
    if (!el) return;
    const top = (el.closest("[data-sky]") ?? document.body).getBoundingClientRect().top;
    sky.current = top - el.getBoundingClientRect().top + SIZE + 2;
  };
  const sc = () => ({ ...scene.current, sky: sky.current });
  useLayoutEffect(() => {
    measure();
    const el = layer.current, top = el?.closest("[data-sky]");
    const ro = new ResizeObserver(measure);
    if (el) ro.observe(el);
    if (top) ro.observe(top);
    return () => ro.disconnect();
  }, []);
  useLayoutEffect(() => {
    if (!shockRef) return;
    shockRef.current = (cx: number, cy: number) => {
      const el = layer.current;
      if (!el) return;
      measure();
      const r = el.getBoundingClientRect();
      shock(world.current, cx - r.left, cy - r.top, sc());
    };
    return () => {
      shockRef.current = null;
    };
  }, [shockRef]);
  useEffect(() => {
    let raf = 0, last = performance.now(), keys = "", wasNear = false;
    let before: ((x: number) => number) | undefined;
    const frame = (now: number) => {
      raf = 0;
      if (document.hidden) return;
      const wd = world.current, cur = { ...scene.current, sky: sky.current, before: before === scene.current.g ? undefined : before };
      tick(wd, cur, (now - last) / 1000);
      last = now;
      before = scene.current.g;
      const k = wd.ws.map((s) => s.w.key).join("\n");
      if (k !== keys) ((keys = k), setShown(wd.ws.map((s) => s.w)));
      const h = hand.current, pl = over.current;
      let on = 0;
      if (h) {
        // On the planet as it is seen: where the face is, over the finger.
        const up = h.touch ? OVER_FINGER : 0, there = !!pl?.over(h.x, h.y - up);
        h.at = on = h.still.at(h.x, h.y, now, there);
        if (!heldOne(wd, h.key, there ? up : 0, cur)) hand.current = null;
        else if (on >= 1) stick(h, h.y - (there ? up : 0));
      }
      for (const s of wd.ws) {
        const el = els.current.get(s.w.key);
        if (!el) continue;
        const l = look(s, cur.w, wd.t);
        if (on && s.w.key === h!.key) {
          // It swells as it goes, and trembles at the last.
          const k = 1 + 0.55 * on * on, shake = on > 0.6 && !cur.calm ? (on - 0.6) * 3 : 0;
          ((l.sx *= k), (l.sy *= k));
          l.x += Math.sin(now * 0.07) * shake;
          l.y += (SIZE / 2) * (k - 1) + Math.cos(now * 0.061) * shake;
          const r = ring.current;
          if (r) {
            r.style.transform = `translate3d(${l.x}px,${l.y - SIZE / 2 - (SIZE / 2) * (k - 1)}px,0) scale(${((SIZE / 2) * l.sx + 5) / RING})`;
            r.style.opacity = String(Math.min(1, on * 12));
            (r.lastElementChild as SVGElement).style.strokeDashoffset = String(1 - on);
          }
        }
        paint(el, l);
      }
      if (!on && ring.current && ring.current.style.opacity !== "0") ring.current.style.opacity = "0";
      const p = point?.current, isNear = nearFace(wd.ws, p?.x, p?.y);
      if (isNear !== wasNear) ((wasNear = isNear), told.current?.(isNear));
      raf = requestAnimationFrame(frame);
    };
    const onVis = () => {
      if (document.hidden) {
        if (raf) ((cancelAnimationFrame(raf)), (raf = 0));
      } else if (!raf) {
        last = performance.now();
        raf = requestAnimationFrame(frame);
      }
    };
    document.addEventListener("visibilitychange", onVis);
    if (!document.hidden) raf = requestAnimationFrame(frame);
    return () => {
      document.removeEventListener("visibilitychange", onVis);
      if (raf) cancelAnimationFrame(raf);
    };
  }, []);
  /** Held long enough: the planet wears it. */
  const stick = (h: NonNullable<typeof hand.current>, y: number) => {
    const wd = world.current, w = wd.ws.find((s) => s.w.key === h.key)?.w;
    hand.current = null;
    if (!w || !h.pic) return;
    void h.pic.then((pic) => {
      const pl = over.current;
      if (!pic || !pl || !wd.ws.some((s) => s.w.key === h.key && s.act.k === "held")) return;
      // Kept before the planet says where on it: said then (home.tsx).
      worn.set(h.key, { key: h.key, on: pl.name, dir: [0, 0, 1], up: [0, 1, 0], walker: w, pic });
      down.current = null;
      wear(wd, h.key);
      pl.stick(h.key, pic, h.x, y, SIZE * 1.7);
      navigator.vibrate?.(15);
    });
  };
  // Taken off the planet: in hand again, or (another put in its place) let fall.
  useImperativeHandle(wearing, () => {
    const back = (key: string, cx: number, cy: number, held: boolean) => {
      const was = worn.get(key), el = layer.current;
      if (!was || !el) return null;
      worn.delete(key);
      measure();
      const r = el.getBoundingClientRect();
      unwear(world.current, was.walker, cx - r.left, cy - r.top, held, sc());
      return was;
    };
    return {
      onOff: (key) => {
        const r = layer.current?.getBoundingClientRect();
        if (r) back(key, r.left + width * 0.75, r.top - 20, false);
      },
      onLift: (key, cx, cy, id) => {
        const was = back(key, cx, cy, true);
        if (!was) return false;
        take(key, { clientX: cx, clientY: cy }, lastTouched(), was.pic);
        const at = (e: PointerEvent) => {
          const r = layer.current?.getBoundingClientRect();
          return r && ([e.clientX - r.left, e.clientY - r.top] as const);
        };
        const move = (e: PointerEvent) => {
          const p = e.pointerId === id && at(e);
          if (!p) return;
          if (hand.current?.key === key) ((hand.current.x = e.clientX), (hand.current.y = e.clientY));
          drag(world.current, key, p[0], p[1], e.timeStamp, sc());
        };
        const held = (e: TouchEvent) => e.cancelable && e.preventDefault();
        const end = (e: PointerEvent) => {
          if (e.pointerId !== id) return;
          removeEventListener("pointermove", move);
          removeEventListener("pointerup", end);
          removeEventListener("pointercancel", end);
          removeEventListener("touchmove", held);
          if (hand.current?.key === key) hand.current = null;
          release(world.current, key, e.timeStamp, sc());
        };
        addEventListener("pointermove", move);
        addEventListener("pointerup", end);
        addEventListener("pointercancel", end);
        addEventListener("touchmove", held, { passive: false });
        return true;
      },
    };
  });
  // The pointer in the line's box.
  const at = (e: React.PointerEvent) => {
    const r = layer.current!.getBoundingClientRect();
    return [e.clientX - r.left, e.clientY - r.top] as const;
  };
  return (
    <div ref={layer} aria-hidden className="pointer-events-none absolute inset-0 isolate select-none [-webkit-touch-callout:none] [&_img]:[-webkit-user-drag:none]">
      {shown.map((w) => {
        const logo = !w.person && !w.session && !w.avatar && !!w.agent;
        // A glyph face (an emoji on a pale ground, its version "g…") drawn larger, so the emoji
        // fills the circle and no pale ground rims it (kumo, 2026-12-08: like a plate).
        const glyph = /^p:g/.test(w.pic);
        const face = w.person ? <Avatar src={w.avatar} name={w.name} pattern={w.pattern} size={SIZE} /> : w.session && w.agent ? <Face id={w.session} agent={w.agent} size={SIZE} /> : w.avatar ? <img src={w.avatar} alt="" draggable={false} className="block size-full object-cover" /> : null;
        const key = w.key;
        return (
          <span
            key={key}
            data-walker=""
            ref={(el) => {
              if (!el) return void els.current.delete(key);
              els.current.set(key, el);
              const s = world.current.ws.find((o) => o.w.key === key);
              if (s) paint(el, look(s, scene.current.w, world.current.t));
            }}
            className="absolute top-0 left-0 block cursor-grab touch-none select-none will-change-transform active:cursor-grabbing"
            style={{ width: SIZE, height: SIZE, opacity: 0 }}
            onPointerDown={(e) => {
              if (e.pointerType === "mouse" && e.button !== 0) return;
              measure();
              const [px, py] = at(e);
              if (!grab(world.current, key, px, py, e.timeStamp, sc())) return;
              down.current = { key, x: e.clientX, y: e.clientY, t: e.timeStamp, dragged: false };
              take(key, e, e.pointerType !== "mouse");
              e.preventDefault();
              getSelection()?.removeAllRanges();
              e.currentTarget.setPointerCapture(e.pointerId);
            }}
            onMouseDown={(e) => e.preventDefault()}
            onDragStart={(e) => e.preventDefault()}
            onPointerMove={(e) => {
              if (!e.currentTarget.hasPointerCapture(e.pointerId)) return;
              if (down.current?.key === key && !down.current.dragged && Math.hypot(e.clientX - down.current.x, e.clientY - down.current.y) >= 6) {
                down.current.dragged = true;
              }
              if (hand.current?.key === key) ((hand.current.x = e.clientX), (hand.current.y = e.clientY));
              const [px, py] = at(e);
              drag(world.current, key, px, py, e.timeStamp, sc());
            }}
            onPointerUp={(e) => {
              const d = down.current;
              if (hand.current?.key === key) hand.current = null;
              if (d?.key === key) down.current = null;
              release(world.current, key, e.timeStamp, sc());
              if (d && d.key === key && !d.dragged && e.timeStamp - d.t < 240 && Math.hypot(e.clientX - d.x, e.clientY - d.y) < 6) {
                tapRef.current?.(e.clientX, e.clientY);
              }
            }}
            onPointerCancel={(e) => {
              if (hand.current?.key === key) hand.current = null;
              if (down.current?.key === key) down.current = null;
              release(world.current, key, e.timeStamp, sc());
            }}
            onLostPointerCapture={(e) => {
              if (hand.current?.key === key) hand.current = null;
              if (down.current?.key === key) down.current = null;
              release(world.current, key, e.timeStamp, sc());
            }}
          >
            {/* Its body: turned and squashed from the foot. */}
            <span className="block size-full origin-bottom">
              {logo ? (
                <span className="block leading-none drop-shadow-[0_1px_1.5px_rgba(0,0,0,0.18)] [&>*]:block"><Logo agent={w.agent!} size={SIZE} /></span>
              ) : (
                <span className="block size-full overflow-hidden rounded-face shadow-[0_0_0_1.5px_var(--paper),0_1px_3px_rgba(0,0,0,0.16)]">
                  <span data-glyph={glyph || undefined} className="block size-full [&>*]:block" style={glyph ? { transform: "scale(1.55)" } : undefined}>{face}</span>
                </span>
              )}
            </span>
            {/* Its sparks, when it goes. */}
            <span className="pointer-events-none absolute top-1/2 left-1/2 hidden">
              {Array.from({ length: SPARKS }, (_, i) => (
                <i key={i} className={i % 2 ? "absolute -m-[2px] block size-1 rounded-full bg-(--wave-deep)" : "absolute -m-[2.5px] block size-[5px] rounded-full bg-(--wave-a) shadow-[0_0_4px_var(--wave-b)]"} />
              ))}
            </span>
          </span>
        );
      })}
      <svg ref={ring} viewBox="-15 -15 30 30" width={30} height={30} className="absolute -top-3.75 -left-3.75 z-4 overflow-visible fill-none [stroke-width:2.2]" style={{ opacity: 0 }}>
        <circle r={RING} stroke="oklch(1 0 0 / 0.35)" />
        <circle r={RING} stroke="oklch(1 0 0)" pathLength={1} strokeDasharray="1 1" strokeDashoffset={1} strokeLinecap="round" transform="rotate(-90)" />
      </svg>
    </div>
  );
}
