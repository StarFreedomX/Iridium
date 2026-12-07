// The home page (kumo, 2026-12-07; docs/前端设计规范.md "主页"): what the pane with no channel open
// shows, never scrolled. Its body: today's tokens large, and the last seven days drawn as one
// smooth line the pane's width, its ends and foot fading into the paper. Under it one floating
// capsule, a segment each with its own small picture: 进行中 (the faces at work, ringed green, or
// amber for a confirm), 额度 (a ring a window, nested), 电脑 (a dot each, green online), 文件 (the
// file browser), 在线 (logins online), the version (its changelog). A segment pressed opens its
// panel (panel.tsx), 文件 the file browser's window.
import { Dialog } from "@base-ui/react/dialog";
import { useQuery } from "../api/query";
import { useLayoutEffect, useRef, useState } from "react";
import type { Release } from "../api/types.gen";
import { useApps, useMachines, useManages, useUpdate } from "../data";
import { FileWindow } from "../file-window";
import { t, tIn, useLang, type Lang } from "../i18n";
import { createAt } from "../places";
import { quotaRead, useQuota } from "../quota";
import { openUsage } from "../route";
import { useList } from "../store";
import { agentName, cn, PHONE, tokens, useMedia } from "../ui";
import { usageQ } from "../usage";
import { Face } from "../chat/channel/face";
import { daysOf, useChangelog, useRunning, type Running } from "./data";
import { HomePanel, type Kind } from "./panel";

/** The line's height, and how far its top and foot keep from the edge. */
const H = 200, TOP = 22, FOOT = 8;

/** A day's one letter (一 … 日; M … S), from its date (YYYY-MM-DD). */
const dayLetter = (day: string, lang: Lang) => {
  const d = new Date(`${day}T12:00:00`);
  return lang === "en" ? "SMTWTFS"[d.getDay()]! : "日一二三四五六"[d.getDay()]!;
};

/** The last seven days as one smooth line (Catmull-Rom as cubic Béziers) the box's width: the
 *  days under the middle (at most 720 px), the line running on flat past both ends; today a dot. */
function Wave({ days }: { days: { day: string; n: number }[] }) {
  const lang = useLang();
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
  const y = (n: number) => H - FOOT - (n / most) * (H - TOP - FOOT);
  const at = days.map((d, i) => [x0 + (i * span) / Math.max(1, days.length - 1), y(d.n)] as const);
  const pts = at.length ? [[0, y(days[0]!.n * 0.6)] as const, ...at, [w, at.at(-1)![1]] as const] : [];
  let d = pts.length ? `M${pts[0]![0]},${pts[0]![1]}` : "";
  for (let i = 0; i < pts.length - 1; i++) {
    const p0 = pts[i - 1] ?? pts[i]!, p1 = pts[i]!, p2 = pts[i + 1]!, p3 = pts[i + 2] ?? p2, k = 0.17;
    d += ` C${p1[0] + (p2[0] - p0[0]) * k},${p1[1] + (p2[1] - p0[1]) * k} ${p2[0] - (p3[0] - p1[0]) * k},${p2[1] - (p3[1] - p1[1]) * k} ${p2[0]},${p2[1]}`;
  }
  const now = at.at(-1);
  const fade = "linear-gradient(90deg, transparent, #000 18%, #000 82%, transparent)";
  return (
    <div ref={box} className="w-full">
      {w > 0 && now && (
        <svg viewBox={`0 0 ${w} ${H}`} width={w} height={H} aria-hidden className="block" style={{ maskImage: fade, WebkitMaskImage: fade }}>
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
          <path d={`${d} L${w},${H} L0,${H} Z`} fill="url(#home-f)" />
          <path d={d} fill="none" stroke="url(#home-s)" strokeWidth={2.5} strokeLinecap="round" />
          <circle cx={now[0]} cy={now[1]} r={22} fill="url(#home-g)" />
          <circle cx={now[0]} cy={now[1]} r={5} fill="var(--paper)" stroke="var(--wave-b)" strokeWidth={2.5} />
        </svg>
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

/** A segment of the capsule: its picture, its number, its name; pressed, what it opens. */
function Seg({ open, pic, n, name }: { open: () => void; pic: React.ReactNode; n?: string; name: string }) {
  return (
    <button type="button" onClick={open} className="g-press relative flex shrink-0 items-center gap-2.5 rounded-full py-2 pr-4 pl-2.5 text-[13px] whitespace-nowrap outline-none hover:bg-[color-mix(in_srgb,var(--ink)_5%,transparent)] focus-visible:ring-2 focus-visible:ring-ink/20 [&+&]:before:absolute [&+&]:before:inset-y-[25%] [&+&]:before:-left-px [&+&]:before:w-px [&+&]:before:bg-edge [&+&]:before:content-['']">
      {pic}
      {n !== undefined && <b className="font-semibold tabular-nums">{n}</b>}
      <span className="text-ink-3">{name}</span>
    </button>
  );
}

/** The quota's windows as nested rings (at most three), each drawn as far as it is used. */
function Rings({ pcts }: { pcts: number[] }) {
  const colors = ["var(--ink)", "oklch(0.65 0.13 220)", "oklch(0.7 0.15 60)"];
  const rs = [10.5, 7, 3.5];
  return (
    <svg viewBox="0 0 24 24" className="size-[26px] -rotate-90" aria-hidden>
      {pcts.slice(0, 3).map((p, i) => {
        const r = rs[i]!, c = 2 * Math.PI * r;
        return (
          <g key={i}>
            <circle cx="12" cy="12" r={r} fill="none" stroke="var(--edge)" strokeWidth={2.4} />
            {p > 0 && <circle cx="12" cy="12" r={r} fill="none" stroke={colors[i]} strokeWidth={2.4} strokeLinecap="round" strokeDasharray={`${(c * Math.min(100, p)) / 100} ${c}`} />}
          </g>
        );
      })}
    </svg>
  );
}

const FOLDER = (
  <svg viewBox="0 0 24 24" className="size-[18px] fill-none stroke-ink" strokeWidth={1.6} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
    <path d="M4 7h6l2 2h8v9a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z" />
  </svg>
);

export function Home() {
  useLang();
  const phone = useMedia(PHONE);
  const full = useManages();
  const [open, setOpen] = useState<Kind | null>(null);
  const [kind, setKind] = useState<Kind>("run");
  const show = (k: Kind) => (setKind(k), setOpen(k));
  const list = useList();
  const first = list !== undefined && list.length === 0;
  const running = useRunning();
  const quota = useQuota();
  const usage = useQuery({ ...usageQ(7), enabled: full }).data;
  const days = daysOf(usage);
  const logs = useChangelog();
  const machines = useMachines(true);
  const logins = (useApps().data?.logins ?? []).filter((l) => (l.approvedAt ?? 1) > 0);
  const up = useUpdate().data;
  const pcts = quotaRead(quota).flatMap((q) => q.windows.map((w) => Math.round(w.percent)));
  const today = days.at(-1)?.n ?? 0;
  const week = days.reduce((n, d) => n + d.n, 0);
  const waveShown = full && !first && days.length > 1;
  const version = (up?.current ?? logs[0]?.version ?? "").replace(/^v/, "").replace(/[-+].*$/, "");
  const online = machines.filter((m) => m.online || !m.id).length;

  const bar = (
    <div className={cn("flex items-center rounded-full bg-paper p-1.5 shadow-[0_1px_2px_rgba(0,0,0,0.04),0_12px_36px_rgba(0,0,0,0.09),0_0_0_0.5px_var(--edge)]", phone && "no-bar max-w-full overflow-x-auto")}>
      <Seg open={() => show("run")} n={String(running.length)} name={t("home.running")} pic={<Faces rows={running} />} />
      {full && pcts.length > 0 && <Seg open={() => show("quota")} n={`${Math.max(...pcts)}%`} name={t("home.quota")} pic={<Rings pcts={pcts} />} />}
      <Seg
        open={() => show("status")}
        n={`${online}/${machines.length}`}
        name={t("home.stat.computers")}
        pic={
          <span className="grid grid-flow-col grid-rows-1 gap-[3px]">
            {machines.slice(0, 6).map((m, i) => (
              <i key={m.id || i} className={cn("size-1.5 rounded-full", m.online || !m.id ? "bg-(--run)" : "bg-edge")} />
            ))}
          </span>
        }
      />
      {full && <Seg open={() => createAt({ path: "" })} name={t("home.files")} pic={FOLDER} />}
      <Seg open={() => show("status")} n={String(logins.filter((l) => l.online).length)} name={t("home.isOnline")} pic={<i className="mx-0.5 size-2 rounded-full bg-(--run) shadow-[0_0_0_4px_color-mix(in_srgb,var(--run)_20%,transparent)]" />} />
      {version && <Seg open={() => show("log")} name={t("home.changelog")} pic={<b className="rounded-md bg-ink px-1.5 py-0.5 text-[11px] leading-4 font-semibold text-paper tabular-nums">{version}</b>} />}
    </div>
  );

  return (
    <div className="flex h-full min-h-0 w-full flex-col items-center justify-center gap-10 overflow-hidden [--wave-a:oklch(0.68_0.13_220)] [--wave-b:oklch(0.72_0.15_160)] dark:[--wave-a:oklch(0.74_0.12_220)] dark:[--wave-b:oklch(0.78_0.15_160)]">
      {waveShown && (
        <div className="w-full">
          <div className={cn("mx-auto mb-1 flex items-baseline justify-between", phone ? "w-[88%]" : "w-[min(720px,80%)]")}>
            <button type="button" onClick={() => openUsage()} className="g-press text-left outline-none">
              <b className={cn("font-light tracking-[-0.035em] tabular-nums", phone ? "text-4xl" : "text-5xl")}>{tokens(today)}</b>
              <small className="ml-2.5 text-[13px] text-ink-4">{t("home.tokensToday")}</small>
            </button>
            <small className="text-xs text-ink-4 tabular-nums">{t("home.week", { n: tokens(week) })}</small>
          </div>
          <Wave days={days} />
        </div>
      )}
      <div className={cn("flex justify-center", phone && "w-full px-4")}>{bar}</div>
      <Dialog.Root open={open !== null} onOpenChange={(o) => !o && setOpen(null)}>
        <FileWindow className={cn("@container", phone ? "h-[min(calc(640px*var(--s)),86dvh)]" : "h-[min(calc(720px*var(--s)),90dvh)] w-[min(calc(560px*var(--s)),94vw)]")}>
          <HomePanel kind={kind} done={() => setOpen(null)} />
        </FileWindow>
      </Dialog.Root>
    </div>
  );
}

/** The faces at work, overlapped: ringed green, or amber for one that waits on a confirm. */
function Faces({ rows }: { rows: Running[] }) {
  const shown = rows.filter((r) => r.s).slice(0, 3);
  if (!shown.length) return <i className="mx-1 size-2 rounded-full bg-edge" />;
  return (
    <span className="flex">
      {shown.map((r, i) => {
        const waits = !!r.need || r.s?.status === "waiting";
        return (
          <span key={r.s!.id} className={cn("rounded-full", i > 0 && "-ml-[7px]", waits ? "shadow-[0_0_0_2px_var(--paper),0_0_0_3.5px_var(--need)]" : "shadow-[0_0_0_2px_var(--paper),0_0_0_3.5px_var(--run)]")}>
            <Face id={r.s!.id} agent={r.s!.agent} size={22} />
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
