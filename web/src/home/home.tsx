// The home page (kumo, 2026-12-07; docs/前端设计规范.md "主页"): what the pane with no channel open
// shows, never scrolled. Its body: today's tokens large, and the last seven days drawn as one
// smooth line the pane's width, its ends and foot fading into the paper. Under it one floating
// capsule, a segment each with its own small picture: 进行中 (the faces at work, ringed green, or
// amber for a confirm), 额度 (a ring a window, nested), 电脑 (a dot each, green online), 文件 (the
// file browser), 在线 (logins online), the version (its changelog). A segment pressed opens its
// panel (panel.tsx), 文件 the file browser's window.
//
// It is never still (kumo, 2026-12-07: 一直在动，好看、灵动): the line swells and settles like
// water, two faint lines behind it moving out of step, a light running along it, today's dot
// breathing. And it answers: opened, the line draws itself left to right and the number
// counts up; as a turn ends the usage is asked again, the number and today's point going over to
// the new value; today's dot breathes while an agent works; the quota segment turns through its
// windows a few seconds each; pointed at, the line shows that day's tokens. Reduced motion: none
// of it moves, the values are simply set.
import { Dialog } from "@base-ui/react/dialog";
import { useQuery } from "../api/query";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { queryClient } from "../api/client";
import { reduced } from "../motion";
import type { Release } from "../api/types.gen";
import { useManages, useUpdate } from "../data";
import { FileWindow } from "../file-window";
import { t, tIn, useLang, type Lang } from "../i18n";
import { createAt } from "../places";
import { useQuota, windowName } from "../quota";
import { openUsage } from "../route";
import { useList } from "../store";
import { agentName, AGENTS, cn, PHONE, tokens, useMedia } from "../ui";
import { usageQ } from "../usage";
import { Face } from "../chat/channel/face";
import { useFun } from "../fun";
import { useMe } from "../data";
import { Climbers, type Walker } from "./climbers";
import { homeQ, useChangelog, useHomeSums, useRunning, type Running } from "./data";
import { HomePanel, type Kind } from "./panel";

/** The line's height, and how far its top and foot keep from the edge. */
const H = 200, TOP = 22, FOOT = 8;

/** Values that go over to new ones (ease-out, ms long) rather than jump; from 0 the first time.
 *  Reduced motion: at once. */
function useTween(to: number[], ms = 700): number[] {
  const [now, setNow] = useState<number[]>(() => (reduced() ? to : to.map(() => 0)));
  const from = useRef(now);
  const key = to.join(",");
  useEffect(() => {
    if (reduced()) return void ((from.current = to), setNow(to));
    const start = from.current, t0 = performance.now();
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
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, ms]);
  return now;
}

/** A day's one letter (一 … 日; M … S), from its date (YYYY-MM-DD). */
const dayLetter = (day: string, lang: Lang) => {
  const d = new Date(`${day}T12:00:00`);
  return lang === "en" ? "SMTWTFS"[d.getDay()]! : "日一二三四五六"[d.getDay()]!;
};

/** The last seven days as one smooth line (Catmull-Rom as cubic Béziers) the box's width: the
 *  days under the middle (at most 720 px), the line running on flat past both ends; today a dot. */
function Wave({ days, busy, walkers }: { days: { day: string; n: number }[]; busy: boolean; walkers?: Walker[] }) {
  const lang = useLang();
  const vals = useTween(days.map((d) => d.n), 900);
  const [hover, setHover] = useState<number | null>(null);
  // The water's time, in seconds: the line and its shadows move with it, some 30 frames a second.
  const [tick, setTick] = useState(0);
  useEffect(() => {
    if (reduced()) return;
    let raf = 0, last = 0;
    const t0 = performance.now();
    const step = (t: number) => {
      if (t - last > 33) ((last = t), setTick((t - t0) / 1000));
      raf = requestAnimationFrame(step);
    };
    raf = requestAnimationFrame(step);
    return () => cancelAnimationFrame(raf);
  }, []);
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
  const most = Math.max(1, ...days.map((d) => d.n));
  const v = (i: number) => vals[i] ?? 0;
  const y = (n: number) => H - FOOT - (n / most) * (H - TOP - FOOT);
  const at = days.map((_, i) => [x0 + (i * span) / Math.max(1, days.length - 1), y(v(i))] as const);
  // A smooth line (Catmull-Rom as cubic Béziers) through the days, run on flat past both ends,
  // each point lifted by a slow swell: amp px, at speed, out of phase by its place.
  type Seg4 = [readonly [number, number], readonly [number, number], readonly [number, number], readonly [number, number]];
  const line = (amp: number, speed: number, phase: number, segs?: Seg4[]) => {
    const sw = (x: number, i: number) => Math.sin(tick * speed + phase + i * 0.9 + x * 0.004) * amp;
    const base = at.length ? [[0, y(v(0) * 0.6)] as const, ...at, [w, at.at(-1)![1]] as const] : [];
    const pts = base.map(([x, yy], i) => [x, yy + sw(x, i)] as const);
    let d = pts.length ? `M${pts[0]![0]},${pts[0]![1]}` : "";
    for (let i = 0; i < pts.length - 1; i++) {
      const p0 = pts[i - 1] ?? pts[i]!, p1 = pts[i]!, p2 = pts[i + 1]!, p3 = pts[i + 2] ?? p2, k = 0.17;
      const c1 = [p1[0] + (p2[0] - p0[0]) * k, p1[1] + (p2[1] - p0[1]) * k] as const, c2 = [p2[0] - (p3[0] - p1[0]) * k, p2[1] - (p3[1] - p1[1]) * k] as const;
      segs?.push([p1, c1, c2, p2]);
      d += ` C${c1[0]},${c1[1]} ${c2[0]},${c2[1]} ${p2[0]},${p2[1]}`;
    }
    return d;
  };
  const segs: Seg4[] = [];
  const d = line(3, 0.9, 0, segs);
  // The line's height at x: its segment's t found by halving (x grows with t along each).
  const yAt = (x: number) => {
    const sg = segs.find((g) => x >= g[0][0] && x <= g[3][0]) ?? (x < (segs[0]?.[0][0] ?? 0) ? segs[0] : segs.at(-1));
    if (!sg) return H;
    const bz = (a: number, b: number, c: number, e: number, u: number) => (1 - u) ** 3 * a + 3 * (1 - u) ** 2 * u * b + 3 * (1 - u) * u * u * c + u ** 3 * e;
    let lo = 0, hi = 1;
    for (let n = 0; n < 14; n++) {
      const mid = (lo + hi) / 2;
      if (bz(sg[0][0], sg[1][0], sg[2][0], sg[3][0], mid) < x) lo = mid;
      else hi = mid;
    }
    return bz(sg[0][1], sg[1][1], sg[2][1], sg[3][1], (lo + hi) / 2);
  };
  const peaks = at.filter((_, i) => i > 0 && i < at.length - 1 && v(i) > v(i - 1) && v(i) > v(i + 1)).map((p) => p[0]);
  const valleys = at.filter((_, i) => i > 0 && i < at.length - 1 && v(i) < v(i - 1) && v(i) < v(i + 1)).map((p) => p[0]);
  const shadowA = line(9, 0.55, 1.7);
  const shadowB = line(14, 0.37, 3.9);
  const lift = at.length ? Math.sin(tick * 0.9 + (at.length) * 0.9 + (at.at(-1)![0]) * 0.004) * 3 : 0;
  const last = at.at(-1);
  const now = last && ([last[0], last[1] + lift] as const);
  const fade = "linear-gradient(90deg, transparent, #000 18%, #000 82%, transparent)";
  return (
    <div ref={box} className="w-full">
      {w > 0 && now && (
        <div className="relative">
        <svg
          viewBox={`0 0 ${w} ${H}`}
          width={w}
          height={H}
          aria-hidden
          className="block"
          style={{ maskImage: fade, WebkitMaskImage: fade }}
          onPointerMove={(e) => {
            const x = e.clientX - e.currentTarget.getBoundingClientRect().left;
            const i = Math.round(((x - x0) / Math.max(1, span)) * (days.length - 1));
            setHover(i >= 0 && i < days.length && Math.abs(x - (at[i]?.[0] ?? -999)) < span / days.length ? i : null);
          }}
          onPointerLeave={() => setHover(null)}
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
          <path d={shadowB} fill="none" stroke="var(--wave-a)" strokeOpacity={0.14} strokeWidth={1.5} className="motion-safe:animate-[home-in_1200ms_ease-out_500ms_backwards]" />
          <path d={shadowA} fill="none" stroke="var(--wave-b)" strokeOpacity={0.22} strokeWidth={1.5} className="motion-safe:animate-[home-in_1200ms_ease-out_400ms_backwards]" />
          <path d={`${d} L${w},${H} L0,${H} Z`} fill="url(#home-f)" className="motion-safe:animate-[home-in_700ms_ease-out_300ms_backwards]" />
          <path d={d} fill="none" stroke="url(#home-s)" strokeWidth={2.5} strokeLinecap="round" pathLength={1} strokeDasharray="1 0" className="motion-safe:animate-[home-draw_1100ms_cubic-bezier(.4,0,.2,1)_backwards]" />
          {/* A light running along the line, left to right, again and again. */}
          <path d={d} fill="none" stroke="#fff" strokeOpacity={0.85} strokeWidth={3.5} strokeLinecap="round" pathLength={1} strokeDasharray="0.05 0.95" className="hidden motion-safe:inline motion-safe:animate-[home-run_5s_linear_1.2s_infinite_backwards]" />
          {hover !== null && at[hover] && (
            <g className="pointer-events-none">
              <line x1={at[hover][0]} x2={at[hover][0]} y1={at[hover][1] + 8} y2={H} stroke="var(--ink)" strokeOpacity={0.15} />
              <circle cx={at[hover][0]} cy={at[hover][1]} r={3.5} fill="var(--ink)" />
              <text x={at[hover][0]} y={at[hover][1] - 12} textAnchor="middle" className="fill-ink text-[12px] font-semibold tabular-nums">{tokens(days[hover]!.n)}</text>
            </g>
          )}
          <circle cx={now[0]} cy={now[1]} r={22} fill="url(#home-g)" className={cn("origin-center [transform-box:fill-box]", busy ? "motion-safe:animate-[home-breathe_1.6s_ease-in-out_infinite]" : "motion-safe:animate-[home-breathe_3.2s_ease-in-out_infinite]")} />
          <circle cx={now[0]} cy={now[1]} r={5} fill="var(--paper)" stroke="var(--wave-b)" strokeWidth={2.5} className="motion-safe:animate-[home-in_400ms_ease-out_900ms_backwards]" />
        </svg>
        {walkers && walkers.length > 0 && <Climbers walkers={walkers} y={yAt} from={x0} to={x0 + span} peaks={peaks} valleys={valleys} />}
        </div>
      )}
      <div className="relative mx-auto mt-1.5 h-5" style={{ width: span || undefined }}>
        {days.map((x, i) => {
          const today = i === days.length - 1;
          return (
            <span key={x.day} className={cn("absolute grid h-5 min-w-5 -translate-x-1/2 place-items-center rounded-full px-1 text-[11px] tabular-nums", today ? "bg-ink font-semibold text-paper" : "text-ink-4")} style={{ left: `${(i * 100) / Math.max(1, days.length - 1)}%` }}>
              {dayLetter(x.day, lang)}
            </span>
          );
        })}
      </div>
    </div>
  );
}

/** A segment of the capsule: its picture, its number, its name; pressed, what it opens. On a
 *  phone its picture and number alone, its name in its label, so the capsule fits one row. */
function Seg({ open, pic, n, name, sub, phone }: { open: () => void; pic: React.ReactNode; n?: string; name: string; sub?: React.ReactNode; phone?: boolean }) {
  if (phone)
    return (
      <button type="button" onClick={open} aria-label={n === undefined ? name : `${n} ${name}`} title={name} className="g-press relative flex shrink-0 items-center gap-1 rounded-full px-1.5 py-2 text-[13px] whitespace-nowrap outline-none hover:bg-[color-mix(in_srgb,var(--ink)_5%,transparent)] focus-visible:ring-2 focus-visible:ring-ink/20 [&+&]:before:absolute [&+&]:before:inset-y-[25%] [&+&]:before:-left-px [&+&]:before:w-px [&+&]:before:bg-edge [&+&]:before:content-['']">
        {pic}
        {n !== undefined && <b className="font-semibold tabular-nums">{n}</b>}
      </button>
    );
  return (
    <button type="button" onClick={open} className="g-press relative flex shrink-0 items-center gap-2.5 rounded-full py-2 pr-4 pl-2.5 text-[13px] whitespace-nowrap outline-none hover:bg-[color-mix(in_srgb,var(--ink)_5%,transparent)] focus-visible:ring-2 focus-visible:ring-ink/20 [&+&]:before:absolute [&+&]:before:inset-y-[25%] [&+&]:before:-left-px [&+&]:before:w-px [&+&]:before:bg-edge [&+&]:before:content-['']">
      {pic}
      {n !== undefined && <b className="font-semibold tabular-nums">{n}</b>}
      <span className="text-ink-3">{name}</span>
      {sub}
    </button>
  );
}

/** One quota window's ring, drawn as far as it is used; it turns to a new value. */
function Ring({ pct, small }: { pct: number; small?: boolean }) {
  const r = 9, c = 2 * Math.PI * r;
  return (
    <svg viewBox="0 0 24 24" className={cn("-rotate-90", small ? "size-[20px]" : "size-[24px]")} aria-hidden>
      <circle cx="12" cy="12" r={r} fill="none" stroke="var(--edge)" strokeWidth={3} />
      <circle cx="12" cy="12" r={r} fill="none" stroke="var(--ink)" strokeWidth={3} strokeLinecap="round" strokeDasharray={`${(c * Math.max(0.5, Math.min(100, pct))) / 100} ${c}`} className="transition-[stroke-dasharray] duration-700 ease-out" />
    </svg>
  );
}

/** How long each quota window is shown before the next. */
const TURN = 4000;

const FOLDER = (
  <svg viewBox="0 0 24 24" className="size-[18px] fill-none stroke-ink" strokeWidth={1.6} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
    <path d="M4 7h6l2 2h8v9a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z" />
  </svg>
);

export function Home() {
  useLang();
  const phone = useMedia(PHONE);
  const full = useManages();
  // Known not to manage (a guest): 文件 is not drawn (the file browser is not its). Not known yet:
  // drawn all the same, the values "—" till they come, so the capsule is as long from its first
  // draw (kumo, 2026-12-07: refreshed, the bar widened as they came).
  const meNow = useMe().data;
  const shut = !!meNow && !full;
  const [open, setOpen] = useState<Kind | null>(null);
  const [kind, setKind] = useState<Kind>("run");
  const show = (k: Kind) => (setKind(k), setOpen(k));
  const list = useList();
  const running = useRunning();
  // The numbers drawn are the home route's sums, every login's (kumo, 2026-12-07: a guest sees
  // them too); the full quota and usage, one that manages', asked ahead for the panels and the
  // usage window they open.
  const sums = useHomeSums();
  useQuota();
  useQuery({ ...usageQ(7), enabled: full });
  const days = (sums?.days ?? []).map((d) => ({ day: d.day, n: d.tokens }));
  const logs = useChangelog();
  const up = useUpdate().data;
  const wins = [...(sums?.quota ?? [])].sort((a, b) => AGENTS.indexOf(a.agent) - AGENTS.indexOf(b.agent)).map((w) => ({ name: windowName(w.agent, w), pct: Math.round(w.percent) }));
  // The quota segment turns through its windows.
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    if (wins.length < 2 || reduced()) return;
    const id = setInterval(() => setTurn((n) => n + 1), TURN);
    return () => clearInterval(id);
  }, [wins.length]);
  const win = wins.length ? wins[turn % wins.length]! : undefined;
  // A turn ended (fewer at work): the usage asked again, its new values gone over to.
  const busyN = running.filter((r) => r.s && r.s.status !== "waiting").length;
  const was = useRef(busyN);
  useEffect(() => {
    if (busyN < was.current) {
      void queryClient.invalidateQueries({ queryKey: usageQ(7).queryKey });
      void queryClient.invalidateQueries({ queryKey: homeQ.queryKey });
    }
    was.current = busyN;
  }, [busyN]);
  const today = days.at(-1)?.n ?? 0;
  const [shownToday] = useTween([today]);
  const week = days.reduce((n, d) => n + d.n, 0);
  // Installed just now, no usage yet: the capsule alone.
  const first = list !== undefined && list.length === 0 && week === 0;
  const waveShown = !first && days.length > 1;
  const version = (up?.current ?? sums?.version ?? logs[0]?.version ?? "").replace(/^v/, "").replace(/[-+].*$/, "");
  const computers = sums?.computers ?? 0, online = Math.min(computers, sums?.computersOnline ?? 0);
  // 风味装饰: you and up to three agents walk the line (climbers.tsx), the agents picked at random once.
  const fun = useFun();
  const me = meNow;
  const pool = (list ?? []).filter((x) => !x.archived && !x.channel && x.agent);
  const [pick] = useState(() => Math.random());
  const walkers: Walker[] | undefined = fun && !reduced()
    ? [
        ...(me?.avatar ? [{ key: "me", avatar: me.avatar }] : []),
        ...[...pool].sort((a, b) => ((a.id.charCodeAt(0) * 31 + pick * 97) % 7) - ((b.id.charCodeAt(0) * 31 + pick * 97) % 7)).slice(0, 3).map((x) => ({ key: x.id, session: x.id, agent: x.agent })),
      ]
    : undefined;

  const bar = (
    <div className={cn("flex items-center rounded-full bg-paper shadow-[0_1px_2px_rgba(0,0,0,0.04),0_12px_36px_rgba(0,0,0,0.09),0_0_0_0.5px_var(--edge)]", phone ? "no-bar max-w-full overflow-x-auto p-1" : "p-1.5")}>
      <Seg phone={phone} open={() => show("run")} n={String(running.length)} name={t("home.running")} pic={<Faces rows={running} small={phone} />} />
      <Seg
        phone={phone}
        open={() => show("quota")}
        n={win ? `${win.pct}%` : "—"}
        name={t("home.quota")}
        pic={<Ring pct={win?.pct ?? 0} small={phone} />}
        sub={
          // As wide whichever window is shown: the capsule keeps its length as they turn.
          <span key={win?.name} className="w-28 truncate text-[11px] text-ink-4 motion-safe:animate-[home-in_400ms_ease-out]">
            {win?.name}
          </span>
        }
      />
      <Seg
        phone={phone}
        open={() => show("status")}
        n={sums ? `${online}/${computers}` : "—"}
        name={t("home.stat.computers")}
        pic={
          <span className="grid grid-flow-col grid-rows-1 gap-[3px]">
            {Array.from({ length: Math.min(computers, phone ? 4 : 6) }, (_, i) => (
              <i key={i} className={cn("size-1.5 rounded-full transition-colors duration-500", i < online ? "bg-(--run)" : "bg-edge")} />
            ))}
          </span>
        }
      />
      {!shut && <Seg phone={phone} open={() => createAt({ path: "" })} name={t("home.files")} pic={FOLDER} />}
      <Seg phone={phone} open={() => show("status")} n={sums ? String(sums.loginsOnline) : "—"} name={t("home.isOnline")} pic={<i className="mx-0.5 size-2 rounded-full bg-(--run) shadow-[0_0_0_4px_color-mix(in_srgb,var(--run)_20%,transparent)]" />} />
      <Seg phone={phone} open={() => show("log")} name={t("home.changelog")} pic={<b className="min-w-[46px] rounded-md bg-ink px-1.5 py-0.5 text-center text-[11px] leading-4 font-semibold text-paper tabular-nums">{version || "—"}</b>} />
    </div>
  );

  return (
    <div className="flex h-full min-h-0 w-full flex-col items-center justify-center gap-10 overflow-hidden [--wave-a:oklch(0.68_0.13_220)] [--wave-b:oklch(0.72_0.15_160)] dark:[--wave-a:oklch(0.74_0.12_220)] dark:[--wave-b:oklch(0.78_0.15_160)]">
      {waveShown && (
        <div className="w-full">
          <div className={cn("mx-auto mb-1 flex items-baseline justify-between", phone ? "w-[88%]" : "w-[min(720px,80%)]")}>
            <button type="button" onClick={() => openUsage()} className="g-press text-left outline-none">
              <b className={cn("font-light tracking-[-0.035em] tabular-nums", phone ? "text-4xl" : "text-5xl")}>{tokens(Math.round(shownToday ?? 0))}</b>
              <small className="ml-2.5 text-[13px] text-ink-4">{t("home.tokensToday")}</small>
            </button>
            <small className="text-xs text-ink-4 tabular-nums">{t("home.week", { n: tokens(week) })}</small>
          </div>
          <Wave days={days} busy={busyN > 0} walkers={walkers} />
        </div>
      )}
      <div className={cn("flex justify-center", phone && "w-full px-3")}>{bar}</div>
      <Dialog.Root open={open !== null} onOpenChange={(o) => !o && setOpen(null)}>
        <FileWindow className={cn("@container", phone ? "h-[min(calc(640px*var(--s)),86dvh)]" : "h-[min(calc(720px*var(--s)),90dvh)] w-[min(calc(560px*var(--s)),94vw)]")}>
          <HomePanel kind={kind} done={() => setOpen(null)} />
        </FileWindow>
      </Dialog.Root>
    </div>
  );
}

/** The faces at work, overlapped: ringed green, or amber for one that waits on a confirm. */
function Faces({ rows, small }: { rows: Running[]; small?: boolean }) {
  const shown = rows.filter((r) => r.s).slice(0, 3);
  // As wide as three faces however many: the capsule keeps its length as they come and go.
  const wide = small ? "w-[42px]" : "w-[52px]";
  if (!shown.length) return <span className={cn("flex justify-center", wide)}><i className="size-2 rounded-full bg-edge" /></span>;
  return (
    <span className={cn("flex", wide)}>
      {shown.map((r, i) => {
        const waits = !!r.need || r.s?.status === "waiting";
        return (
          <span key={r.s!.id} className={cn("rounded-full motion-safe:animate-[home-in_350ms_ease-out]", i > 0 && (small ? "-ml-[6px]" : "-ml-[7px]"), waits ? "shadow-[0_0_0_2px_var(--paper),0_0_0_3.5px_var(--need)]" : "shadow-[0_0_0_2px_var(--paper),0_0_0_3.5px_var(--run)]")}>
            <Face id={r.s!.id} agent={r.s!.agent} size={small ? 18 : 22} />
          </span>
        );
      })}
    </span>
  );
}

/** One at work: its face, its name, where and what; at the right how long, or 确认. */
export function RunRow({ r, onOpen }: { r: Running; onOpen?: () => void }) {
  const s = r.s;
  const waits = !!r.need || s?.status === "waiting";
  const where = r.channel ? r.channel.name || r.channel.title || "" : "";
  const what = r.need ? r.need.name || r.need.note || r.need.asker : (s?.last?.text ?? "");
  return (
    <span onClick={onOpen} className="flex min-w-0 items-center gap-2 py-0.5 text-sm">
      {s ? <Face id={s.id} agent={s.agent} size={18} /> : <span className="size-[18px] shrink-0 rounded-full bg-edge" />}
      <span className="shrink-0 font-medium">{s ? s.name || agentName(s.agent) : r.need?.asker}</span>
      <span className="min-w-0 flex-1 truncate text-ink-3">{[where, what].filter(Boolean).join(" ")}</span>
      <span className={cn("shrink-0 text-xs", waits ? "text-need" : "text-ink-3")}>{waits ? t("home.confirm") : t("home.working")}</span>
    </span>
  );
}

/** A version's first n entries, each with its kind. */
export function LogLines({ r, n, l, one }: { r: Release; n?: number; l?: Lang; one?: boolean }) {
  const ui = useLang();
  const lang = l ?? ui;
  const list = (lang === "en" ? r.en : r.zh).slice(0, n);
  return (
    <>
      {list.map((e, i) => (
        <span key={i} className="flex min-w-0 items-start gap-2 py-0.5 text-sm">
          <span className="mt-0.5 shrink-0 rounded-md bg-edge px-1.5 text-[10px] leading-4 text-ink-3">{tIn(lang, `home.kind.${e.kind}` as "home.kind.added")}</span>
          <span className={cn("min-w-0 flex-1", one && "truncate")}>{e.text}</span>
        </span>
      ))}
    </>
  );
}
