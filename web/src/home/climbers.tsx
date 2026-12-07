// Faces walk the home page's line (kumo, 2026-12-07): slower uphill, quicker down; at a peak a
// pause and a hop, then on or back; in a valley a little bounce; now and then two keep together,
// one behind the other. Only transform moves. 风味装饰 or not (kumo, 2026-12-08): the people online
// are the first of them, so they say who is online.
//
// Each face once at a time, never two the same (kumo, 2026-12-07), a walker keyed by its picture.
// The people online all walk (at most 8), never sent off; then faces of their own, then an agent's
// logo (the pool is in that order: walkersOf). Three at least, up to six with as many faces of
// their own, eight at most; steady: now and then one that is not a person walks off past the
// line's faded end and, a while later, another walks in from an edge; one going offline walks off,
// one coming online walks in. None appears or vanishes where it is. A face is never mirrored or turned: going back it is the same face. A hop is a soft
// eased arc, not a fall (kumo, 2026-12-07).
import { useEffect, useRef, useState } from "react";
import type { Agent } from "../api/types.gen";
import { Face } from "../chat/channel/face";
import { Avatar, Logo } from "../ui";

/** One who may walk: a face (an agent's session, or a picture), the picture it is (pic: two with
 *  the same are one), and whether it is its own (custom) or an agent's logo. */
export type Walker = { key: string; pic: string; custom: boolean; person?: boolean; session?: string; agent?: Agent; avatar?: string; name?: string; pattern?: string };
/** Before whom one is preferred: a person, a face of its own, a logo. */
const rank = (w: Walker) => (w.person ? 0 : w.custom ? 1 : 2);
type Mode = "walk" | "in" | "out";
type State = { w: Walker; x: number; dir: 1 | -1; speed: number; rest: number; hopAt: number; hopMs: number; hopH: number; with?: string; lastTurn: number; mode: Mode; up: number; upV: number };

const SIZE = 22;
/** The least air between two faces (px). */
const GAP_PX = 6;
/** Room above the line's box for a hop at its highest peak (px). */
export const HEAD = 28;
/** A hop's height at ms into it, of ms long and h high: up eased out, down eased in and out, then
 *  a small lift and settle. */
export function hopAt(ms: number, long: number, h: number): number {
  const p = ms / long;
  if (!(p > 0 && p < 1)) return 0;
  const out = (k: number) => 1 - (1 - k) ** 3, io = (k: number) => (k < 0.5 ? 4 * k ** 3 : 1 - (-2 * k + 2) ** 3 / 2);
  if (p < 0.42) return h * out(p / 0.42);
  if (p < 0.82) return h * (1 - io((p - 0.42) / 0.4));
  return h * 0.12 * Math.sin((Math.PI * (p - 0.82)) / 0.18);
}
/** How long one walks before one of them may go (s, at random between), and how long till the
 *  next comes in after (s). Sooner when a face of its own waits while a logo walks. */
const STAY = [24, 40] as const, GAP = [3, 7] as const, BETTER = [4, 7] as const;
const rnd = ([a, b]: readonly [number, number]) => a + Math.random() * (b - a);

/** walkers on the line y(x), the box `width` wide, between from and to; peaks and valleys: the x of its
 *  turns. pool: who may walk, in the order they are preferred. */
export function Climbers({ pool, y, width, from, to, peaks, valleys }: { pool: Walker[]; y: (x: number) => number; width: number; from: number; to: number; peaks: number[]; valleys: number[] }) {
  const yRef = useRef(y);
  yRef.current = y;
  const marks = useRef({ from, to, peaks, valleys, width, pool });
  marks.current = { from, to, peaks, valleys, width, pool };
  const st = useRef<State[]>([]);
  const [, draw] = useState(0);
  useEffect(() => {
    const t0 = performance.now();
    // When one may go next, and when the next may come in.
    let goAt = t0 + rnd(STAY) * 1000, comeAt = t0;
    // When each was last on the line: the one longest away comes in first.
    const seen = new Map<string, number>();
    const make = (w: Walker, x: number, dir: 1 | -1, mode: Mode): State => ({ w, x, dir, speed: 0.6 + Math.random() * 0.5, rest: 0, hopAt: 0, hopMs: 0, hopH: 0, lastTurn: 0, mode, up: 0, upV: 0 });
    let raf = 0, last = t0;
    // The line as it was the frame before: the ground moving under a face (the line going over to
    // other values) is told from the face walking along it.
    let before: ((x: number) => number) | undefined;
    const step = (t: number) => {
      const dt = Math.min(0.05, (t - last) / 1000);
      last = t;
      const { from: a, to: b, peaks: ps, valleys: vs, width: wide, pool: all } = marks.current;
      const f = yRef.current;
      const now = st.current;
      // On the line, by picture as well: never one in whose picture is there.
      const on = new Set(now.flatMap((s) => [s.w.key, s.w.pic]));
      const inPool = new Set(all.map((w) => w.key));
      // Who is no longer to be had walks off.
      for (const s of now) if (!inPool.has(s.w.key) && s.mode !== "out") ((s.mode = "out"), (s.dir = s.x < (a + b) / 2 ? -1 : 1), (s.with = undefined));
      const customs = all.filter((w) => w.custom).length, people = all.filter((w) => w.person).length;
      const want = Math.min(all.length, 8, Math.max(people, 3, Math.min(6, customs)));
      const staying = now.filter((s) => s.mode !== "out");
      const waiting = all.filter((w) => !on.has(w.key) && !on.has(w.pic));
      // Who comes in next: a person, then a face of its own, then a logo; the one longest away first.
      const away = (w: Walker) => seen.get(w.key) ?? 0;
      const next = [...waiting].sort((p, q) => rank(p) - rank(q) || away(p) - away(q));
      // One preferred waits while one less so walks: that one goes soon.
      const best = next[0] ? rank(next[0]) : 3;
      const better = staying.some((s) => rank(s.w) > best);
      if (better) goAt = Math.min(goAt, t + rnd(BETTER) * 1000);
      const moving = now.some((s) => s.mode !== "walk");
      if (staying.length < want && t >= comeAt) {
        if (t - t0 < 2500 && !now.length) {
          // The page just opened: the first ones are there at once, spread along the line.
          const first = next.slice(0, want);
          first.forEach((o, i) => now.push(make(o, a + ((b - a) * (i + 0.5)) / first.length, Math.random() < 0.5 ? 1 : -1, "walk")));
        } else if (next[0]) {
          const left = Math.random() < 0.5;
          now.push(make(next[0], left ? -SIZE : wide + SIZE, left ? 1 : -1, "in"));
          comeAt = t + 1500;
        }
      } else if (!moving && (staying.length > want || t >= goAt)) {
        // One goes: one too many, or another waits to take its place, as preferred or more so;
        // the least preferred first. A person is never sent off.
        const worst = Math.max(-1, ...staying.filter((s) => !s.w.person).map((s) => rank(s.w)));
        const can = worst >= 1 && (staying.length > want || best <= worst) ? staying.filter((s) => !s.w.person && rank(s.w) === worst) : [];
        const who = can[Math.floor(Math.random() * can.length)];
        if (who) {
          who.mode = "out";
          who.dir = who.x < (a + b) / 2 ? -1 : 1;
          who.with = undefined;
          who.rest = 0;
          comeAt = t + rnd(GAP) * 1000;
        }
        goAt = t + rnd(STAY) * 1000;
      }
      for (const s of now) {
        // The ground moved under it (kumo, 2026-12-08): rising, it carries the face up and gives it
        // a little lift; dropping away, the face is left above it and comes down onto it with a
        // small soft bounce. A spring, not gravity; up: px above the line.
        const moved = before ? f(s.x) - before(s.x) : 0; // + is down
        s.up += moved;
        if (s.up < 0) ((s.upV = Math.max(s.upV, Math.min(150, (-moved / Math.max(dt, 0.008)) * 0.4))), (s.up = 0));
        if (s.up > 0 || s.upV !== 0) {
          s.upV += (-60 * s.up - 9 * s.upV) * dt;
          s.up += s.upV * dt;
          if (s.up < 0) ((s.up = 0), (s.upV = s.upV < -25 ? -s.upV * 0.35 : 0));
          if (s.up < 0.2 && Math.abs(s.upV) < 4) ((s.up = 0), (s.upV = 0));
        }
        if (s.mode !== "walk") {
          // Coming in or going: on at an even pace, past the line's faded end.
          s.x += s.dir * 42 * s.speed * dt;
          if (s.mode === "in" && s.x >= a && s.x <= b) s.mode = "walk";
          continue;
        }
        if (s.rest > 0) {
          s.rest -= dt;
          continue;
        }
        // Keeping with another: a step behind it, its way.
        const mate = s.with !== undefined ? now.find((o) => o.w.key === s.with && o.mode === "walk") : undefined;
        if (s.with !== undefined && !mate) s.with = undefined;
        if (mate) {
          s.dir = mate.dir;
          const want = Math.max(a, Math.min(b, mate.x - mate.dir * (SIZE + GAP_PX)));
          s.x += Math.max(-1, Math.min(1, (want - s.x) / 8)) * 60 * dt;
          if (Math.random() < 0.002) s.with = undefined;
          continue;
        }
        // Never into another (kumo, 2026-12-08: two overlapped in a valley): one walking near
        // another ahead of it, closer than a face and a little, waits a moment or turns back; one
        // already over another steps off it. Two keeping together keep that apart too.
        const close = now.find((o) => o !== s && o.mode === "walk" && o.with !== s.w.key && Math.abs(o.x - s.x) < SIZE + GAP_PX && (o.x - s.x) * s.dir >= 0);
        if (close) {
          if (Math.abs(close.x - s.x) < SIZE * 0.8) s.x -= s.dir * 30 * dt;
          if (Math.random() < 0.5) s.dir = (s.dir * -1) as 1 | -1;
          else s.rest = 0.3 + Math.random() * 0.5;
          if (s.x < a) s.x = a;
          if (s.x > b) s.x = b;
          continue;
        }
        // Uphill slower, downhill quicker: by the slope under it.
        const slope = (f(s.x + s.dir * 4) - f(s.x)) / 4; // + is down on the page
        const v = 38 * s.speed * Math.max(0.35, Math.min(1.8, 1 + slope * 1.6));
        const nx = s.x + s.dir * v * dt;
        const near = (xs: number[]) => xs.find((p) => (s.x - p) * (nx - p) <= 0);
        const peak = near(ps), valley = near(vs);
        s.x = nx;
        if (peak !== undefined && t - s.lastTurn > 1500) {
          s.lastTurn = t;
          s.rest = 1 + Math.random() * 0.8;
          ((s.hopAt = t), (s.hopMs = 850), (s.hopH = 12));
          if (Math.random() < 0.4) s.dir = (s.dir * -1) as 1 | -1;
        } else if (valley !== undefined && t - s.lastTurn > 1200) {
          s.lastTurn = t;
          ((s.hopAt = t), (s.hopMs = 600), (s.hopH = 4));
        }
        if (s.x < a) ((s.x = a), (s.dir = 1));
        if (s.x > b) ((s.x = b), (s.dir = -1));
        // Now and then it falls in with one near it.
        if (Math.random() < 0.0015) {
          const o = now.find((o) => o !== s && o.mode === "walk" && o.with !== s.w.key && Math.abs(o.x - s.x) < 120);
          if (o) s.with = o.w.key;
        }
      }
      // Never one over another (kumo, 2026-12-08: two overlapped by the line's end): any two closer
      // than a face and GAP_PX, walking in or out too, are eased apart, half each, a bound held.
      const order = now.filter((o) => o.mode !== "out").sort((p, q) => p.x - q.x);
      for (let k = 0; k + 1 < order.length; k++) {
        const l = order[k]!, r = order[k + 1]!, short = SIZE + GAP_PX - (r.x - l.x);
        if (short <= 0) continue;
        const step = Math.min(short / 2, 90 * dt);
        l.x -= step;
        r.x += step;
        if (l.mode === "walk" && l.x < a) ((r.x += a - l.x), (l.x = a));
        if (r.mode === "walk" && r.x > b) ((l.x -= r.x - b), (r.x = b));
      }
      // Gone past the edge: off the line.
      st.current = now.filter((s) => {
        const gone = s.mode === "out" && (s.x < -SIZE * 1.5 || s.x > wide + SIZE * 1.5);
        if (gone) seen.set(s.w.key, t);
        return !gone;
      });
      for (const s of st.current) seen.set(s.w.key, t);
      before = f;
      draw((n) => n + 1);
      raf = requestAnimationFrame(step);
    };
    raf = requestAnimationFrame(step);
    return () => cancelAnimationFrame(raf);
  }, []);
  // They fade as they pass the line's ends, as the line does.
  const fade = "linear-gradient(90deg, transparent, #000 9%, #000 91%, transparent)";
  const t = performance.now();
  return (
    <div aria-hidden className="pointer-events-none absolute inset-x-0 bottom-0" style={{ top: -HEAD, maskImage: fade, WebkitMaskImage: fade }}>
      {st.current.map((s) => {
        const w = s.w;
        // Standing on the line: its foot at the line's height there.
        const yy = HEAD + y(s.x) - SIZE + 0.5 - hopAt(t - s.hopAt, s.hopMs, s.hopH) - s.up;
        const logo = !w.person && !w.session && !w.avatar && !!w.agent;
        // A glyph face (an emoji on a pale ground, its version "g…") drawn larger, so the emoji
        // fills the circle and no pale ground rims it (kumo, 2026-12-08: like a plate).
        const glyph = /^p:g/.test(w.pic);
        const face = w.person ? <Avatar src={w.avatar} name={w.name} pattern={w.pattern} size={SIZE} /> : w.session && w.agent ? <Face id={w.session} agent={w.agent} size={SIZE} /> : w.avatar ? <img src={w.avatar} alt="" draggable={false} className="block size-full object-cover" /> : null;
        return (
          <span key={w.key} className="absolute top-0 left-0 block will-change-transform motion-safe:animate-[home-in_600ms_ease-out]" style={{ transform: `translate(${s.x - SIZE / 2}px, ${yy}px)`, width: SIZE, height: SIZE }}>
            {logo ? (
              // An agent's mark alone, no disc under it.
              <span className="block leading-none drop-shadow-[0_1px_1.5px_rgba(0,0,0,0.18)] [&>*]:block"><Logo agent={w.agent!} size={SIZE} /></span>
            ) : (
              // Its picture filling the circle; a hairline of paper and a small soft shadow.
              <span className="block size-full overflow-hidden rounded-full shadow-[0_0_0_1.5px_var(--paper),0_1px_3px_rgba(0,0,0,0.16)]">
                <span className="block size-full [&>*]:block" style={glyph ? { transform: "scale(1.55)" } : undefined}>{face}</span>
              </span>
            )}
          </span>
        );
      })}
    </div>
  );
}
