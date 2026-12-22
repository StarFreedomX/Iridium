// The home page (kumo, 2026-12-07; docs/前端设计规范.md "主页"): what the pane with no channel open
// shows, never scrolled. Its body: today's tokens large, and the last seven days drawn as one
// smooth line the pane's width, its ends and foot fading into the paper. Under it one floating
// capsule, a segment each with its own small picture: 额度 (each agent's logo and its small quota
// bars, as on an agent member's row, all at once), 文件 (the file browser), a terminal at
// this computer, the version (its changelog). A segment pressed opens its panel (panel.tsx), 文件
// the file browser's window. 进行中, 电脑 and 在线 are not drawn (kumo, 2026-12-07, 12-08); their
// panels stay. Who is online walks the line (climbers.tsx).
//
// It is never still, but moves only as it means something (kumo, 2026-12-07: 不要做那么多无意义的
// 动向): one line, no shadows, no light running; it only breathes slowly, its colour turning
// through soft hues (waveHue: held a while, then over to the next; never green), today's dot
// breathing (quicker while an agent works). And it answers: opened, the line draws itself left to
// right and the number counts up; as a turn ends the usage is asked again, the number and today's
// point going over to the new value; pointed at, the line shows that day's tokens; lightly tapped
// anywhere on the canvas, it emits a soft ripple wave that scatters all faces outward and blasts
// nearby ones flying (kumo, 2026-12-22). The capsule itself keeps still: no segment turns or
// changes its length (kumo, 2026-12-07).
import { waveTint } from "../wavehue";
import { useQuery } from "../api/query";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { api, queryClient } from "../api/client";
import { reduced } from "../motion";
import { HomeOnlineMax, type Agent, type HomeLogin, type HomeWindow, type Role, type Session } from "../api/types.gen";
import { t, useLang, type Lang } from "../i18n";
import { createAt } from "../places";
import { providerName, useQuota } from "../quota";
import { openSettings, openUsage } from "../route";
import { BookOpen } from "lucide-react";
import { useCarried, useList } from "../store";
import { personPattern } from "../who";
import { useRoles } from "../roles";
import { agentName, cn, keep, kept, Logo, PHONE, TerminalIcon, tokens, useMedia } from "../ui";
import { CompactQuota, DockFolderIcon, DockPadIcon, MobileDockBar, pagesOf, quotaByAgent, useHomeDock, type DockExtras } from "../mobiledock";
import { usageAhead, usageQ } from "../usage";
import { Face } from "../chat/channel/face";
import { MiniBars } from "../chat/meters";
import { openTermAt, termAhead } from "../tty/open";
import { PULL } from "../sheet";
import { openGame } from "../game/open";
import { useChoices, useFun } from "../fun";
import { PLANETS, placed, type Layout } from "../../../internal/webapp/web/planet.js";
import { PlanetDots, usePlanet, type Planet } from "../planet";
import { useUpgrading } from "../upgrade";
import { worn } from "./worn";
import { Climbers, type Walker, type Wearing } from "./climbers";
import { homeQ, useRunning, type Running } from "./data";
import { LogLines, VersionKey } from "./version";

export { LogLines, pagesOf };

/** The line's height, and how far its top and foot keep from the edge. */
// The foot leaves room under a day of none: the stroke, today's dot and its glow whole (kumo,
// 2026-12-08: a zero day's line sat on the box's edge, half cut).
const BOX_H = 214, TOP = 22, FOOT = 26;

/** Values that go over to new ones (ease-out, ms long) rather than jump; initial sets where each
 *  starts the first time (0 by default). Reduced motion: at once. */
function useTween(to: number[], ms = 700, initial?: (v: number, i: number) => number): number[] {
  const [now, setNow] = useState<number[]>(() => (reduced() ? to : to.map((v, i) => (initial ? initial(v, i) : 0))));
  const from = useRef(now);
  const key = to.join(",");
  useEffect(() => {
    if (reduced()) return void ((from.current = to), setNow(to));
    const start = from.current, t0 = performance.now();
    if (to.every((x, i) => Math.abs(x - (start[i] ?? 0)) < 1e-4)) return;
    let raf = 0;
    const step = (t: number) => {
      const k = Math.min(1, (t - t0) / ms), e = 1 - (1 - k) ** 3;
      const v = to.map((x, i) => (start[i] ?? 0) + (x - (start[i] ?? 0)) * e);
      from.current = v;
      setNow(v);
      if (k < 1) raf = requestAnimationFrame(step);
    };
    raf = requestAnimationFrame(step);
    return () => cancelAnimationFrame(raf);
  }, [key, ms]);
  return now;
}

/** Isolated count-up so its 700ms rAF never re-renders the dock, quota bars, or walkers. */
function TodayNumber({ today, phone }: { today: number; phone: boolean }) {
  const [shown] = useTween([today]);
  return <b className={cn("font-light tracking-[-0.04em] tabular-nums", phone ? "text-5xl" : "text-6xl")}>{tokens(Math.round(shown ?? 0))}</b>;
}

type Ripple = { id: number; x: number; y: number };

/** Delicate concentric dual-ring water wave with a translucent radial wash, running entirely on the
 *  compositor thread (transform + opacity) in the home curve's active hue. */
function HomeRipples({ ripples, onDone }: { ripples: Ripple[]; onDone: (id: number) => void }) {
  if (!ripples.length) return null;
  return (
    <div aria-hidden data-home-ripples className="pointer-events-none absolute inset-0 z-20 overflow-hidden">
      {ripples.map((r) => (
        <svg
          key={r.id}
          viewBox="0 0 520 520"
          className="pointer-events-none absolute -mt-[260px] -ml-[260px] size-[520px] overflow-visible"
          style={{ left: r.x, top: r.y }}
        >
          <defs>
            <radialGradient id={`hr-w-${r.id}`} cx="50%" cy="50%" r="50%">
              <stop offset="0%" stopColor="var(--wave-b)" stopOpacity="0" />
              <stop offset="66%" stopColor="var(--wave-b)" stopOpacity="0" />
              <stop offset="88%" stopColor="var(--wave-b)" stopOpacity="0.14" />
              <stop offset="100%" stopColor="var(--wave-a)" stopOpacity="0" />
            </radialGradient>
            <linearGradient id={`hr-s-${r.id}`} x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" stopColor="var(--wave-a)" />
              <stop offset="100%" stopColor="var(--wave-b)" />
            </linearGradient>
          </defs>
          <circle
            cx="260"
            cy="260"
            r="238"
            fill={`url(#hr-w-${r.id})`}
            className="origin-center [transform-box:fill-box] animate-[home-ripple-wash_780ms_cubic-bezier(0.16,1,0.3,1)_forwards]"
          />
          <circle
            cx="260"
            cy="260"
            r="238"
            fill="none"
            stroke={`url(#hr-s-${r.id})`}
            strokeWidth="1.35"
            vectorEffect="non-scaling-stroke"
            onAnimationEnd={() => onDone(r.id)}
            className="origin-center [transform-box:fill-box] animate-[home-ripple-ring_780ms_cubic-bezier(0.16,1,0.3,1)_forwards]"
          />
          <circle
            cx="260"
            cy="260"
            r="238"
            fill="none"
            stroke="var(--wave-a)"
            strokeWidth="0.9"
            vectorEffect="non-scaling-stroke"
            className="origin-center [transform-box:fill-box] animate-[home-ripple-echo_760ms_cubic-bezier(0.16,1,0.3,1)_70ms_both]"
          />
        </svg>
      ))}
    </div>
  );
}

/** The slopes of a monotone cubic through pts (x growing): each the weighted mean of the slopes
 *  either side, none where the line turns, held to three times the lesser (Fritsch–Carlson). */
export function monotone(pts: readonly (readonly [number, number])[]): number[] {
  const n = pts.length;
  if (n < 2) return pts.map(() => 0);
  const h = (i: number) => pts[i + 1]![0] - pts[i]![0];
  const s = (i: number) => (h(i) ? (pts[i + 1]![1] - pts[i]![1]) / h(i) : 0);
  const out = pts.map((_, i) => {
    if (i === 0 || i === n - 1) return 0;
    const s0 = s(i - 1), s1 = s(i), h0 = h(i - 1), h1 = h(i);
    if (s0 * s1 <= 0) return 0;
    const p = (s0 * h1 + s1 * h0) / (h0 + h1);
    return Math.sign(s0) * Math.min(Math.abs(s0), Math.abs(s1), 0.5 * Math.abs(p)) * 2;
  });
  // The ends: as d3's, half way from the slope next to them to the chord's.
  out[0] = h(0) ? (3 * s(0) - out[1]!) / 2 : 0;
  out[n - 1] = h(n - 2) ? (3 * s(n - 2) - out[n - 2]!) / 2 : 0;
  // Held so the ends turn no further than their chords.
  if (out[0]! * s(0) < 0) out[0] = 0;
  if (out[n - 1]! * s(n - 2) < 0) out[n - 1] = 0;
  return out;
}

/** The line at rest, for the planet over it: its box, where the days are, how high it is at x. */
type Curve = { el: HTMLElement; w: number; x0: number; span: number; y: (x: number) => number };

/** Where the planet rises: from behind the line, where that is lowest toward the right, a good half
 *  of it over the line (kumo, 2026-12-22); it goes down behind the line as another comes. */
function risen(root: HTMLElement, c: Curve): Layout {
  const b = c.el.getBoundingClientRect(), r0 = root.getBoundingClientRect(), left = b.left - r0.left, top = b.top - r0.top;
  const slim = c.w < 600, R = Math.min(142, c.w * 0.27);
  const [from, to, best] = slim ? [0.5 * c.w, 0.7 * c.w, 0.66 * c.w] : [c.x0 + c.span * 0.62, c.x0 + c.span * 0.84, c.x0 + c.span * 0.8];
  const base = (x: number, r: number) => (c.y(x - r * 0.6) + c.y(x) + c.y(x + r * 0.6)) / 3;
  let cx = best;
  for (let x = from; x <= to; x += (to - from) / 12) if (base(x, R) > base(cx, R) + 4) cx = x;
  // Under the number on a slim page, under the page's top on a wide one.
  const r = Math.max(64, Math.min(R, (base(cx, R) + (slim ? 0 : top - 40)) / (slim ? 1.75 : 1.58)));
  const places = Object.fromEntries(
    PLANETS.map((n) => {
      const p = placed(n, 0, 0, r * (n === "saturn" ? 0.92 : 1), { flat: 0.36, tilt: -0.24, tile: 0, least: slim ? 10.5 : 15 });
      return [n, { ...p, cx: left + cx, cy: top + base(cx, p.r) - p.r * 0.42 }];
    }),
  ) as Layout["places"];
  const wide = r * 2.4, x = Math.max(0, left + cx - wide), y = Math.max(0, top + base(cx, r) - r * 2.1), w = Math.min(root.clientWidth, left + cx + wide) - x, h = top + base(cx, r) + r * 1.1 - y;
  for (const p of Object.values(places)) ((p.cx -= x), (p.cy -= y));
  return { box: [x, y, w, h], places, move: { gone: [r * 0.25, r * 2.3], away: [r * 0.25, r * 2.3], seq: true, face: 0.3 } };
}

/** A day's one letter (一 … 日; M … S), from its date (YYYY-MM-DD). */
const dayLetter = (day: string, lang: Lang) => {
  const d = new Date(`${day}T12:00:00`);
  return lang === "en" ? "SMTWTFS"[d.getDay()]! : "日一二三四五六"[d.getDay()]!;
};

/** The last seven days as one smooth line (Catmull-Rom as cubic Béziers) the box's width: the
 *  days under the middle (at most 720 px), the line running on flat past both ends; today a dot. */
function Wave({
  days,
  busy,
  walkers,
  faces,
  tall,
  shockRef,
  onTap,
  planet,
  wearing,
  onCurve,
  turning,
}: {
  days: { day: string; n: number }[];
  busy: boolean;
  walkers?: Walker[];
  faces?: boolean;
  tall?: boolean;
  shockRef?: React.MutableRefObject<((clientX: number, clientY: number) => void) | null>;
  onTap?: (clientX: number, clientY: number) => void;
  planet?: Planet | null;
  wearing?: React.RefObject<Wearing | null>;
  onCurve?: (c: Curve) => void;
  turning?: boolean;
}) {
  // The walkers with 风味装饰 alone (kumo, 2026-12-08), faded in and out; gone a while after off.
  const [walking, setWalking] = useState(!!faces);
  useEffect(() => {
    if (faces) return void setWalking(true);
    const t = setTimeout(() => setWalking(false), 450);
    return () => clearTimeout(t);
  }, [faces]);
  // On a phone a touch taller (kumo, 2026-12-08: more room between the line and its days).
  const H = tall ? BOX_H + 26 : BOX_H;
  const lang = useLang();
  const peakTarget = Math.max(1, ...days.map((d) => d.n));
  // Single tween loop for all day points and the scale ceiling together (half the rAF / setState work).
  const tweened = useTween(
    [...days.map((d) => d.n), peakTarget],
    900,
    (val, idx) => (idx === days.length ? val : 0),
  );
  const [hover, setHover] = useState<number | null>(null);
  const hoverRef = useRef<number | null>(null);
  const point = useRef<{ x: number; y: number } | null>(null);
  const [near, setNear] = useState(false);
  const lastDay = useRef<number | null>(null);
  if (hover !== null) lastDay.current = hover;
  const day = lastDay.current;
  const box = useRef<HTMLDivElement>(null);
  const [w, setW] = useState(0);
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const ro = new ResizeObserver(() => setW(el.clientWidth));
    ro.observe(el);
    setW(el.clientWidth);
    return () => ro.disconnect();
  }, []);
  const span = Math.min(720, w * 0.8), x0 = (w - span) / 2;
  const top = walkers ? TOP + 18 : TOP;
  const curveKey = `${w}:${H}:${top}:${days.length}:${tweened.join(",")}`;
  const { d, at, peaks, valleys, yAt } = useMemo(() => {
    const most = Math.max(1, tweened[days.length] ?? peakTarget);
    const v = (i: number) => tweened[i] ?? 0;
    const y = (n: number) => H - FOOT - (n / most) * (H - top - FOOT);
    const ptsAt = days.map((_, i) => [x0 + (i * span) / Math.max(1, days.length - 1), y(v(i))] as const);
    type Seg4 = [readonly [number, number], readonly [number, number], readonly [number, number], readonly [number, number]];
    const segs: Seg4[] = [];
    const pts = ptsAt.length ? [[0, y(v(0) * 0.6)] as const, ...ptsAt, [w, ptsAt.at(-1)![1]] as const] : [];
    let pathD = pts.length ? `M${pts[0]![0]},${pts[0]![1]}` : "";
    const m = monotone(pts);
    for (let i = 0; i < pts.length - 1; i++) {
      const p1 = pts[i]!, p2 = pts[i + 1]!, h = (p2[0] - p1[0]) / 3;
      const c1 = [p1[0] + h, p1[1] + m[i]! * h] as const, c2 = [p2[0] - h, p2[1] - m[i + 1]! * h] as const;
      segs.push([p1, c1, c2, p2]);
      pathD += ` C${c1[0]},${c1[1]} ${c2[0]},${c2[1]} ${p2[0]},${p2[1]}`;
    }
    const bz = (a: number, b: number, c: number, e: number, u: number) => (1 - u) ** 3 * a + 3 * (1 - u) ** 2 * u * b + 3 * (1 - u) * u * u * c + u ** 3 * e;
    const evalY = (x: number) => {
      const sg = segs.find((g) => x >= g[0][0] && x <= g[3][0]) ?? (x < (segs[0]?.[0][0] ?? 0) ? segs[0] : segs.at(-1));
      if (!sg) return H;
      let lo = 0, hi = 1;
      for (let n = 0; n < 12; n++) {
        const mid = (lo + hi) / 2;
        if (bz(sg[0][0], sg[1][0], sg[2][0], sg[3][0], mid) < x) lo = mid;
        else hi = mid;
      }
      return bz(sg[0][1], sg[1][1], sg[2][1], sg[3][1], (lo + hi) / 2);
    };
    // Pre-sample a 2px lookup table so physics queries yAt(x) in O(1) without per-call binary search.
    const step = 2;
    const count = w > 0 && segs.length ? Math.ceil(w / step) + 1 : 0;
    const table = new Float32Array(Math.max(1, count));
    if (count > 0) {
      for (let i = 0; i < count; i++) table[i] = evalY(Math.min(w, i * step));
    } else {
      table[0] = H;
    }
    const lastIdx = table.length - 1;
    const fastY = (x: number) => {
      if (lastIdx <= 0) return H;
      if (x <= 0) return table[0]!;
      if (x >= w) return table[lastIdx]!;
      const f = x / step, idx = f | 0, frac = f - idx;
      const a = table[idx]!, b = table[idx < lastIdx ? idx + 1 : lastIdx]!;
      return a + (b - a) * frac;
    };
    const pks = ptsAt.filter((_, i) => i > 0 && i < ptsAt.length - 1 && v(i) > v(i - 1) && v(i) > v(i + 1)).map((p) => p[0]);
    const vls = ptsAt.filter((_, i) => i > 0 && i < ptsAt.length - 1 && v(i) < v(i - 1) && v(i) < v(i + 1)).map((p) => p[0]);
    return { d: pathD, at: ptsAt, peaks: pks, valleys: vls, yAt: fastY };
  }, [curveKey]);
  // Where the line comes to rest: the planet stands by that, not by the line as it grows.
  const restKey = `${w}:${H}:${top}:${days.map((d) => d.n).join(",")}`;
  useLayoutEffect(() => {
    const el = box.current;
    if (!el || !w || !days.length) return;
    const y = (n: number) => H - FOOT - (n / peakTarget) * (H - top - FOOT);
    const pts = [[0, y(days[0]!.n * 0.6)] as const, ...days.map((d, i) => [x0 + (i * span) / Math.max(1, days.length - 1), y(d.n)] as const), [w, y(days.at(-1)!.n)] as const];
    const m = monotone(pts);
    onCurve?.({
      el,
      w,
      x0,
      span,
      y: (x) => {
        let i = 0;
        while (i < pts.length - 2 && x > pts[i + 1]![0]) i++;
        const a = pts[i]!, b = pts[i + 1]!, h = Math.max(1, b[0] - a[0]), u = Math.min(1, Math.max(0, (x - a[0]) / h));
        return (2 * u ** 3 - 3 * u * u + 1) * a[1] + (u ** 3 - 2 * u * u + u) * h * m[i]! + (3 * u * u - 2 * u ** 3) * b[1] + (u ** 3 - u * u) * h * m[i + 1]!;
      },
    });
  }, [restKey]);
  const now = at.at(-1);
  const fade = "linear-gradient(90deg, transparent, #000 18%, #000 82%, transparent)";
  return (
    <div ref={box} className="w-full">
      {w > 0 && now && (
        <div
          className="relative"
          onPointerMove={(e) => {
            const r = e.currentTarget.getBoundingClientRect();
            const x = e.clientX - r.left, y = e.clientY - r.top;
            point.current = { x, y };
            const i = Math.round(((x - x0) / Math.max(1, span)) * (days.length - 1));
            const next = i >= 0 && i < days.length && Math.abs(x - (at[i]?.[0] ?? -999)) < span / days.length ? i : null;
            if (next !== hoverRef.current) {
              hoverRef.current = next;
              setHover(next);
            }
          }}
          onPointerLeave={() => {
            point.current = null;
            if (hoverRef.current !== null) {
              hoverRef.current = null;
              setHover(null);
            }
          }}
        >
        {/* The page's own paper under the line, whole to both sides and down past the days: the planet
            behind it shows above the line alone, its edge a little soft. */}
        {planet && (
          <svg viewBox={`0 0 ${w} ${H}`} width={w} height={H} aria-hidden className="pointer-events-none absolute inset-0 -z-1 overflow-visible">
            <defs>
              <path id="home-u" d={`${d} L${w},${H + 200} L0,${H + 200} Z`} />
            </defs>
            <use href="#home-u" fill="var(--paper)" />
            {[2, 4, 7].map((n) => <use key={n} href="#home-u" y={-n} fill="var(--paper)" fillOpacity={0.14} />)}
          </svg>
        )}
        <svg
          viewBox={`0 0 ${w} ${H}`}
          width={w}
          height={H}
          aria-hidden
          className="block"
          style={{ maskImage: fade, WebkitMaskImage: fade }}
        >
          <defs>
            <linearGradient id="home-s" x1="0" x2="1">
              <stop offset=".15" stopColor="var(--wave-a)" />
              <stop offset=".85" stopColor="var(--wave-b)" />
            </linearGradient>
            <linearGradient id="home-f" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0" stopColor="var(--wave-b)" stopOpacity=".2" />
              <stop offset="1" stopColor="var(--wave-b)" stopOpacity="0" />
            </linearGradient>
            <radialGradient id="home-g">
              <stop offset="0" stopColor="var(--wave-b)" stopOpacity=".35" />
              <stop offset="1" stopColor="var(--wave-b)" stopOpacity="0" />
            </radialGradient>
          </defs>
          {/* One line, breathing slowly (its light alone; kumo, 2026-12-07: 不要做那么多无意义的动向). */}
          <g className="motion-safe:animate-[home-glow_6s_ease-in-out_1.2s_infinite]">
            <path d={`${d} L${w},${H} L0,${H} Z`} fill="url(#home-f)" className="motion-safe:animate-[home-in_700ms_ease-out_300ms_backwards]" />
            <path d={d} fill="none" stroke="url(#home-s)" strokeWidth={2.5} strokeLinecap="round" pathLength={1} strokeDasharray="1 0" className="motion-safe:animate-[home-draw_1100ms_cubic-bezier(.4,0,.2,1)_backwards]" />
          </g>
          <circle cx={now[0]} cy={now[1]} r={22} fill="url(#home-g)" className={cn("origin-center [transform-box:fill-box]", busy ? "motion-safe:animate-[home-breathe_3s_ease-in-out_infinite]" : "motion-safe:animate-[home-breathe_6s_ease-in-out_infinite]")} />
          <circle cx={now[0]} cy={now[1]} r={5} fill="var(--paper)" stroke="var(--wave-b)" strokeWidth={2.5} className="motion-safe:animate-[home-in_400ms_ease-out_900ms_backwards]" />
        </svg>
        {walkers && walking && (
          <div className={cn("pointer-events-none absolute inset-0 transition-opacity duration-400 ease-(--ease-out)", faces ? "opacity-100" : "opacity-0")}>
            <Climbers pool={walkers} y={yAt} width={w} from={x0} to={x0 + span} peaks={peaks} valleys={valleys} point={point} onNear={setNear} shockRef={shockRef} onTap={onTap} planet={planet} wearing={wearing} />
          </div>
        )}
        {/* The day pointed at: over the faces walking (kumo, 2026-12-08: one passing hid it), its
            number on a little paper. */}
        {day !== null && at[day] && days[day] && (
          <svg viewBox={`0 0 ${w} ${H}`} width={w} height={H} aria-hidden className={cn("pointer-events-none absolute inset-0 overflow-visible transition-opacity duration-150 ease-out", hover !== null && !near && !turning ? "opacity-100" : "opacity-0")}>
            <line x1={at[day][0]} x2={at[day][0]} y1={at[day][1] + 8} y2={H} stroke="var(--ink)" strokeOpacity={0.15} />
            <circle cx={at[day][0]} cy={at[day][1]} r={3.5} fill="var(--ink)" stroke="var(--paper)" strokeWidth={1.5} />
            <rect x={at[day][0] - (tokens(days[day].n).length * 7.4 + 12) / 2} y={at[day][1] - 29} width={tokens(days[day].n).length * 7.4 + 12} height={19} rx={9.5} fill="var(--paper)" fillOpacity={0.92} />
            <text x={at[day][0]} y={at[day][1] - 15.5} textAnchor="middle" className="fill-ink text-[12px] font-semibold tabular-nums">{tokens(days[day].n)}</text>
          </svg>
        )}
        </div>
      )}
      <div className={cn("relative mx-auto h-5", tall ? "mt-3" : "mt-1.5")} style={{ width: span || undefined }}>
        {days.map((x, i) => {
          const today = i === days.length - 1;
          return (
            <span key={x.day} className={cn("absolute grid h-5 min-w-5 -translate-x-1/2 place-items-center rounded-full px-1 text-[11px] tabular-nums", today ? "bg-(--wave-deep) font-semibold text-(--wave-on,#fff)" : "text-ink-4")} style={{ left: `${(i * 100) / Math.max(1, days.length - 1)}%` }}>
              {dayLetter(x.day, lang)}
            </span>
          );
        })}
      </div>
    </div>
  );
}

/** A segment of the capsule: its picture, its number, its name; pressed, what it opens. On a
 *  phone its picture and number alone, its name in its label, so the capsule fits one row. bare:
 *  its picture alone, its name in its label (the terminal, the version). nw: the number's width,
 *  room to spare, so the capsule keeps its length as it changes. ahead: what it opens, fetched as
 *  it is pointed at or pressed. */
/** A segment's look: a key in the capsule, a hairline between it and the one before. */
// No grey pill under a key pointed at (kumo, 2026-12-08: a frame round a frame, 外面这一圈好丑): its
// name and picture go from faint to ink instead; a focus ring for the keyboard alone.
const SEG_LOOK = "group g-press relative flex shrink-0 items-center rounded-full py-2 text-[13px] whitespace-nowrap outline-none focus-visible:ring-2 focus-visible:ring-ink/20 [&+&]:before:absolute [&+&]:before:inset-y-[25%] [&+&]:before:-left-px [&+&]:before:w-px [&+&]:before:bg-edge [&+&]:before:content-['']";

function Seg({ open, pic, n, nw, name, phone, bare, ahead, big }: { open: () => void; pic: React.ReactNode; n?: string; nw?: string; name: string; phone?: boolean; bare?: boolean; ahead?: () => void; big?: boolean }) {
  const num = n !== undefined && <b className={cn("text-center font-semibold tabular-nums", nw)}>{n}</b>;
  const keys = { type: "button" as const, onClick: open, onPointerEnter: ahead, onFocus: ahead, onPointerDown: ahead, title: name };
  // big: the computer's floating capsule, a size up (kumo, 2026-12-08: it looked too small).
  const look = cn(SEG_LOOK, big && "py-2.5 text-[14px]");
  if (phone || bare)
    return (
      <button {...keys} aria-label={n === undefined ? name : `${n} ${name}`} className={cn(look, phone ? "gap-1 px-1.5" : big ? "gap-3 px-3" : "gap-2.5 px-2.5")}>
        {pic}
        {num}
      </button>
    );
  return (
    <button {...keys} className={cn(look, big ? "gap-3 pr-5 pl-3" : "gap-2.5 pr-4 pl-2.5")}>
      {pic}
      {num}
      <span className="text-ink-3 transition-colors duration-(--dur-1) group-hover:text-ink">{name}</span>
    </button>
  );
}

/** When the home last asked for a newer release (this browser), and how often it may. */
const UPDATE_AT = "ir:homeUpdateAt", UPDATE_EVERY = 10 * 60_000;

const quotaSize = (small?: boolean, big?: boolean) => ({ logo: small ? 13 : big ? 17 : 15, width: small ? 22 : big ? 46 : 40, bar: small ? 3 : 4 });

/** One agent's group: its logo and its bars. */
function QuotaGroup({ agent, provider, wins, small, big }: { agent: Agent; provider?: string; wins: HomeWindow[]; small?: boolean; big?: boolean }) {
  const { logo, width, bar } = quotaSize(small, big);
  return (
    <span className="flex items-center gap-1.5" title={providerName(provider)}>
      <Logo agent={agent} size={logo} />
      <MiniBars q={{ agent, provider }} windows={wins} stale={false} width={width} bar={bar} className="shrink-0" />
    </span>
  );
}

function QuotaGroups({ wins, small, big }: { wins: HomeWindow[] | undefined; small?: boolean; big?: boolean }) {
  const groups = quotaByAgent(wins);
  const { logo, width } = quotaSize(small, big);
  if (!groups.length) return <span className="text-center font-semibold text-ink-3" style={{ minWidth: logo + width + 6 }}>—</span>;
  return (
    <span className={cn("flex items-center", small ? "gap-1.5" : "gap-3")}>
      {groups.map(({ key, agent, provider, wins }) => (
        <QuotaGroup key={key} agent={agent} provider={provider} wins={wins} small={small} big={big} />
      ))}
    </span>
  );
}

/** onList: the portrait layout's (a phone's, a narrow window's): its sessions' sheet brought out,
 *  by a key at the foot's left and a swipe up on the foot. */
export function Home({ onList, dockExtras }: { onList?: () => void; dockExtras?: DockExtras } = {}) {
  const portrait = !!onList;
  const lang = useLang();
  const phone = useMedia(PHONE);
  const { full, shut, shell, sums, up, version, newer } = useHomeDock();
  const list = useList();
  const running = useRunning();
  // The numbers drawn are the home route's sums, every login's (kumo, 2026-12-07: a guest sees
  // them too); the full quota and usage, one that manages', asked ahead for the panels and the
  // usage window they open.
  useQuota();
  useQuery({ ...usageQ(7), enabled: full });
  // Everyone's tokens (kumo, 2026-12-08: no 只看我).
  const days = (sums?.days ?? []).map((d) => ({ day: d.day, n: d.tokens }));
  // Come to, the home asks once whether a newer release is out, as the settings' update row does
  // (one that manages, a source known), at most once in UPDATE_EVERY (kumo, 2026-12-08); one found
  // is the version badge's mark.
  const mayLook = full && !!up?.source;
  useEffect(() => {
    if (!mayLook || up?.phase === "checking" || up?.phase === "downloading" || up?.phase === "restarting") return;
    if (Date.now() - Number(kept(UPDATE_AT) ?? 0) < UPDATE_EVERY) return;
    keep(UPDATE_AT, String(Date.now()));
    void api.checkUpdate().catch(() => {}); // quiet: the settings' row says it failed
  }, [mayLook]);
  // A turn ended (fewer at work): the usage asked again, its new values gone over to.
  const busyN = running.filter((r) => r.s && r.s.status !== "waiting").length;
  const was = useRef(busyN);
  useEffect(() => {
    if (busyN < was.current) {
      void queryClient.invalidateQueries({ queryKey: ["usage"] });
      void queryClient.invalidateQueries({ queryKey: homeQ.queryKey });
    }
    was.current = busyN;
  }, [busyN]);
  const today = days.at(-1)?.n ?? 0;
  const week = days.reduce((n, d) => n + d.n, 0);
  // Installed just now, no usage yet: the capsule alone (everyone's, whichever is shown).
  const first = list !== undefined && list.length === 0 && week === 0;
  const waveShown = !first && days.length > 1;
  // With 风味装饰 (kumo, 2026-12-08: off, none), the people online walk the line, then faces of
  // agents and roles (climbers.tsx, walkersOf).
  const enabled = useFun();
  const fun = useChoices().walkers && enabled;
  const faces = useCarried<Record<string, string>>("faces");
  const roles = useRoles();
  const [seed] = useState(() => Math.random());
  // Asked anew as the list changes; the faces walking are not set back by it (Climbers keeps them).
  const online = sums?.online;
  const walkers = useMemo(() => walkersOf(list ?? [], faces, roles, online ?? [], seed), [list, faces, roles, online, seed]);
  const root = useRef<HTMLDivElement>(null);
  // The planet rising from behind the line, the same as the login page's (planet.tsx).
  const [curve, setCurve] = useState<Curve | null>(null);
  const curveNow = useRef(curve);
  curveNow.current = curve;
  const wearing = useRef<Wearing | null>(null);
  const [turning, setTurning] = useState(false);
  const planet = usePlanet(root, waveShown && !!curve, () => ({
    layout: () => risen(root.current!, curveNow.current!),
    busy: setTurning,
    // Under the line it is not seen: not to be had there.
    blocked: (e) => {
      const c = curveNow.current!, b = c.el.getBoundingClientRect();
      return e.clientY - b.top > c.y(e.clientX - b.left);
    },
    stuck: () => (fun ? [...worn.values()] : []),
    onStuck: (s) => {
      const of = worn.get(s.key);
      if (of) worn.set(s.key, { ...of, ...s });
    },
    onOff: (key) => (wearing.current ? wearing.current.onOff(key) : void worn.delete(key)),
    onLift: (key, x, y, id) => !!wearing.current?.onLift(key, x, y, id),
  }));
  useLayoutEffect(() => planet?.layout(), [planet, curve]);
  const upgrading = useUpgrading();
  useEffect(() => planet?.pause(upgrading), [planet, upgrading]);
  useLayoutEffect(() => waveTint(root.current), []);

  // Gentle click ripple waves + shockwave impulse into Climbers.
  const shockRef = useRef<((clientX: number, clientY: number) => void) | null>(null);
  const [ripples, setRipples] = useState<Ripple[]>([]);
  const nextRipple = useRef(1);
  const rippleTimers = useRef(new Map<number, ReturnType<typeof setTimeout>>());
  const removeRipple = useCallback((id: number) => {
    const timer = rippleTimers.current.get(id);
    if (timer) {
      clearTimeout(timer);
      rippleTimers.current.delete(id);
    }
    setRipples((prev) => (prev.some((r) => r.id === id) ? prev.filter((r) => r.id !== id) : prev));
  }, []);
  useEffect(() => () => {
    for (const timer of rippleTimers.current.values()) clearTimeout(timer);
    rippleTimers.current.clear();
  }, []);
  const emitWave = useCallback(
    (clientX: number, clientY: number) => {
      const el = root.current;
      if (!el) return;
      const r = el.getBoundingClientRect();
      const id = nextRipple.current++;
      setRipples((prev) => [...prev.slice(-5), { id, x: clientX - r.left, y: clientY - r.top }]);
      rippleTimers.current.set(id, setTimeout(() => removeRipple(id), 900));
      shockRef.current?.(clientX, clientY);
    },
    [removeRipple],
  );

  // The bar's form by the room it has, not the screen's (kumo, 2026-12-07: a narrow pane cut it
  // at both ends): the full one when its keys fit the bar, else pictures and numbers alone, as on
  // a phone; never wider than the pane (scrolled sideways inside itself at the least). The full
  // keys' width is taken while they are drawn, kept while the short ones are.
  const cap = useRef<HTMLDivElement>(null);
  const [narrow, setNarrow] = useState(false);
  const fullW = useRef(0), isNarrow = useRef(false), upright = useRef(portrait);
  upright.current = portrait;
  useLayoutEffect(() => {
    const p = root.current, c = cap.current;
    if (!p || !c) return;
    const check = () => {
      if (!isNarrow.current) fullW.current = [...c.children].reduce((n, e) => n + (e as HTMLElement).offsetWidth, 0) + 16;
      // Portrait: the bar's own width; a computer's floating capsule: the pane's, less its margins.
      const n = fullW.current > (upright.current ? c.clientWidth : p.clientWidth - 32);
      if (n !== isNarrow.current) ((isNarrow.current = n), setNarrow(n));
    };
    const ro = new ResizeObserver(check);
    ro.observe(p);
    ro.observe(c);
    check();
    return () => ro.disconnect();
  }, []);
  const tight = phone || narrow;
  // A computer's capsule full, a size up.
  const big = !portrait && !tight;
  // The 额度 keys open the usage window, whose 额度 has every agent's (kumo, 2026-12-08: no board
  // of its own); its first figures asked for as they are pointed at.
  const toUsage = () => openUsage();
  const bar = portrait ? (
    // Portrait: permanent bottom dock sharing exact geometry, opaque bg-paper, and float shadow
    // with overlay MobileCapsule so swiping up to open Sheet never bleeds through or blinks.
    <div ref={cap} data-home-bar className="float relative flex min-h-(--phone-dock-h) w-full max-w-full items-stretch overflow-hidden rounded-(--phone-dock-radius) bg-paper text-sm text-ink select-none touch-pan-x [-webkit-touch-callout:none]">
      <MobileDockBar
        {...dockExtras}
        homeTint
        quota={sums?.quota}
        onList={onList}
        onQuota={toUsage}
        onTerm={shell ? () => void openTermAt("") : undefined}
        onFiles={!shut ? () => createAt({ path: "" }) : undefined}
        onGame={openGame}
        version={version}
        newer={newer}
      />
    </div>
  ) : (
    // A computer: a capsule floating under the line (kumo, 2026-12-08: the composer's place there
    // 完全不行).
    <div ref={cap} data-home-bar className={cn("no-bar flex max-w-full items-center overflow-x-auto rounded-full bg-paper shadow-[0_1px_2px_rgba(0,0,0,0.04),0_12px_36px_rgba(0,0,0,0.09),0_0_0_0.5px_var(--edge)]", tight ? "p-1" : "p-2")}>
      <Seg phone={tight} big={big} open={toUsage} ahead={() => usageAhead()} name={t("home.quota")} pic={tight ? <CompactQuota wins={sums?.quota} small /> : <QuotaGroups wins={sums?.quota} small={tight} big={big} />} />
      {shell && <Seg phone={tight} big={big} bare open={() => void openTermAt("")} ahead={termAhead} name={t("tty.title")} pic={<TerminalIcon size={big ? 21 : 18} strokeWidth={1.6} className="text-ink-2 transition-colors duration-(--dur-1) group-hover:text-ink" />} />}
      {!shut && <Seg phone={tight} big={big} open={() => createAt({ path: "" })} name={t("home.files")} pic={<DockFolderIcon big={big} />} />}
      {/* 导览 (kumo #554): the settings' guide page. */}
      <Seg phone={tight} big={big} open={() => openSettings("guide")} ahead={dockExtras?.onSettingsAhead} name={t("guide.title")} pic={<BookOpen size={big ? 21 : 18} strokeWidth={1.6} className="text-ink-2 transition-colors duration-(--dur-1) group-hover:text-ink" />} />
      <Seg phone={tight} big={big} bare open={openGame} name={t("game.open")} pic={<DockPadIcon small={tight} big={big} />} />
      <VersionKey version={version} phone={tight} big={big} newer={newer} />
    </div>
  );

  // Never selected (kumo, 2026-12-08: a face dragged lit the number and the line grey).
  const top = waveShown && (
    <div className="w-full select-none [-webkit-touch-callout:none]">
      {/* The number, larger than the two small lines at its right (今日 tokens over 近 7 天 …,
          left-aligned to each other, the lower on the number's baseline: an inline-block's
          baseline is its last line's; kumo, 2026-12-08). */}
      <div className={cn("mx-auto mb-1", phone ? "w-[88%]" : "w-[min(720px,80%)]")}>
        <button type="button" onClick={() => openUsage()} className="g-press text-left outline-none">
          <TodayNumber today={today} phone={phone} />
          <span className="ml-3 inline-block align-baseline text-ink-4">
            <span className="block text-[13px] leading-[1.25]">{t("home.tokensToday")}</span>
            <span className="block text-xs leading-[1.25] tabular-nums">{t("home.week", { n: tokens(week) })}</span>
          </span>
        </button>
      </div>
      <Wave days={days} busy={busyN > 0} walkers={walkers} faces={fun} tall={portrait} shockRef={shockRef} onTap={emitWave} planet={planet} wearing={wearing} onCurve={setCurve} turning={turning} />
    </div>
  );

  return (
    // data-sky: the top of the room a face thrown may fly in (climbers.tsx).
    <div
      ref={root}
      data-sky
      onPointerDown={(e) => {
        if ((e.pointerType === "mouse" && e.button !== 0) || e.defaultPrevented) return;
        const target = e.target as Element | null;
        if (target?.closest?.("button, a, input, textarea, select, [role='button'], [data-walker], [data-sheet-pull], [data-home-bar]")) return;
        emitWave(e.clientX, e.clientY);
      }}
      className={cn("relative isolate flex h-full min-h-0 w-full flex-col items-center overflow-hidden [&>.ir-planet]:-z-1", !portrait && "justify-center gap-10")}
    >
      <HomeRipples ripples={ripples} onDone={removeRipple} />
      {waveShown && <PlanetDots planet={planet} zh={lang === "zh"} className="absolute top-1 right-3 z-1" />}
      {portrait ? (
        <>
          {/* The line and the number in the room above the foot, a little below its middle, nearer
              the bar (kumo, 2026-12-08). */}
          <div className="flex min-h-0 w-full flex-1 flex-col justify-center pt-[12dvh]">{top}</div>
          {/* The foot as a chat's composer stands (z-41 above Sheet z-40, below MobileCapsule z-45):
              a swipe up on it pulls Sheet up cleanly behind this dock without ever covering it. */}
          <div {...{ [PULL]: "" }} className="phone-dock-inset relative z-41 w-full shrink-0 px-2.5 sm:px-5">
            <div className="chat-scope mx-auto max-w-(--chat-w)">{bar}</div>
          </div>
        </>
      ) : (
        <>
          {top}
          {/* Room round it for its shadow. */}
          <div className="-my-4 flex w-full min-w-0 justify-center px-4 py-4">{bar}</div>
        </>
      )}
    </div>
  );
}

export { waveHue } from "../wavehue";

/** Who may walk the line, in the order they are preferred, never two of one picture (kumo,
 *  2026-12-08): the logins online first (the home summary's, the most lately seen first, at most
 *  8), each its own picture, or with none its letter (a person's of this node, its pattern face, as the page
 *  draws one elsewhere); then the faces of their own (an agent's session's or its model's, by the
 *  carried faces; a role's); then an agent's logo, one a kind (a session whose face is its logo).
 *  seed: the order of those that are not people among themselves, the same while the page is
 *  open. */
export function walkersOf(list: Session[], faces: Record<string, string> | undefined, roles: Role[], online: HomeLogin[], seed: number): Walker[] {
  const out: Walker[] = [];
  const had = new Set<string>();
  // A picture's version: the same picture is the same version, wherever it is kept.
  const pic = (url: string) => "p:" + (/[?&]v=([^&]+)/.exec(url)?.[1] ?? url);
  // Keyed by the picture: the same one reached two ways (a session's, its role's, a login's) is
  // one walker, whichever way it is had now.
  const add = (w: Walker) => !had.has(w.pic) && (had.add(w.pic), out.push({ ...w, key: w.pic }));
  const mix = (id: string) => {
    let h = Math.floor(seed * 1e9);
    for (const c of id) h = (Math.imul(h ^ c.charCodeAt(0), 2654435761) >>> 0);
    return h;
  };
  const by = <T,>(xs: T[], id: (x: T) => string) => [...xs].sort((p, q) => mix(id(p)) - mix(id(q)));
  for (const l of online.slice(0, HomeOnlineMax)) {
    add({ key: l.id, pic: l.avatar ? pic(l.avatar) : "u:" + l.id, custom: true, person: true, avatar: l.avatar, name: l.name, pattern: personPattern(l.id) });
  }
  const agents = by(list.filter((x) => !x.archived && !x.channel && x.agent), (x) => x.id);
  const own = (x: Session) => !!faces?.[x.id];
  const custom: Walker[] = [];
  for (const x of agents) if (own(x)) custom.push({ key: x.id, pic: "p:" + faces![x.id], custom: true, session: x.id, agent: x.agent });
  for (const r of roles) if (r.avatar) custom.push({ key: "role:" + r.id, pic: pic(r.avatar), custom: true, avatar: r.avatar });
  by(custom, (w) => w.key).forEach(add);
  for (const x of agents) if (!own(x)) add({ key: "logo:" + x.agent, pic: "logo:" + x.agent, custom: false, agent: x.agent });
  return out;
}

/** One at work: its face, its name, where and what; at the right how long, or 确认. */
export function RunRow({ r, onOpen }: { r: Running; onOpen?: () => void }) {
  const s = r.s;
  const waits = !!r.need || s?.status === "waiting";
  const where = r.channel ? r.channel.name || r.channel.title || "" : "";
  const what = r.need ? r.need.name || r.need.note || r.need.asker : (s?.last?.text ?? "");
  return (
    <span onClick={onOpen} className="flex min-w-0 items-center gap-2 py-0.5 text-sm">
      {s ? <Face id={s.id} agent={s.agent} size={18} /> : <span className="size-[18px] shrink-0 rounded-face bg-edge" />}
      <span className="shrink-0 font-medium">{s ? s.name || agentName(s.agent) : r.need?.asker}</span>
      <span className="min-w-0 flex-1 truncate text-ink-3">{[where, what].filter(Boolean).join(" ")}</span>
      <span className={cn("shrink-0 text-xs", waits ? "text-need" : "text-ink-3")}>{waits ? t("home.confirm") : t("home.working")}</span>
    </span>
  );
}
