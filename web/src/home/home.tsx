// The home page (kumo, 2026-12-07; docs/前端设计规范.md "主页"): what the pane with no channel open
// shows, never scrolled. At its top right 状态 in a white strip, 更新日志 a small card left of it;
// in the middle the file browser (filebrowser.tsx, embedded); at the foot 额度 and 近 7 天用量 side
// by side. All white, on the paper, no grey fills (kumo: 先进简约, 不要用灰色). A first install (no
// channel, no session yet) has the agents detected in place of 额度. In the portrait layout one
// column: 状态 a row of small keys, the browser, 额度 a row of keys. A card pressed opens its
// panel (panel.tsx); the usage its own window.
import { Dialog } from "@base-ui/react/dialog";
import { useQuery } from "../api/query";
import { lazy, Suspense, useState, type ReactNode } from "react";
import type { Release } from "../api/types.gen";
import { agentsQ, useManages } from "../data";
import { FileWindow } from "../file-window";
import { loadFileBrowser } from "../filebrowser-trigger";
import { t, tIn, useLang, type Lang } from "../i18n";
import { quotaRead, useQuota, windowName } from "../quota";
import { openUsage } from "../route";
import { useList } from "../store";
import { agentName, cn, Logo, PHONE, tokens, useMedia } from "../ui";
import { usageQ } from "../usage";
import { Face } from "../chat/channel/face";
import { daysOf, useChangelog, useStats, type Running } from "./data";
import { HomePanel, type Kind } from "./panel";

const FileBrowser = lazy(() => loadFileBrowser().then((m) => ({ default: m.default })));

/** A white card on the paper: a hairline and a soft shadow, no fill of grey. */
const CARD = "rounded-2xl bg-paper shadow-[0_1px_2px_rgba(0,0,0,0.04),0_6px_24px_rgba(0,0,0,0.06),0_0_0_0.5px_var(--edge)]";

/** A card's head: its name small and spaced, what is at its right. */
function Head({ name, right }: { name: string; right?: ReactNode }) {
  return (
    <span className="mb-2 flex w-full items-center justify-between gap-2 text-[11px] leading-4 font-semibold tracking-[0.06em] text-ink-4">
      <span>{name}</span>
      {right !== undefined && <span className="font-medium tracking-normal tabular-nums">{right}</span>}
    </span>
  );
}

/** A card pressed opens its panel. */
function Card({ open, className, children }: { open: () => void; className?: string; children: ReactNode }) {
  return (
    <button type="button" onClick={open} className={cn(CARD, "g-press flex min-w-0 flex-col px-4 py-3 text-left outline-none focus-visible:ring-2 focus-visible:ring-ink/20", className)}>
      {children}
    </button>
  );
}

/** A small key of a row (the portrait layout's 状态 and 额度). */
const CHIP = cn(CARD, "g-press flex shrink-0 items-center gap-1.5 rounded-xl px-3 py-2 text-xs whitespace-nowrap outline-none");

export function Home() {
  useLang();
  const phone = useMedia(PHONE);
  const full = useManages();
  const [open, setOpen] = useState<Kind | null>(null);
  const [kind, setKind] = useState<Kind>("status");
  const show = (k: Kind) => (setKind(k), setOpen(k));
  const list = useList();
  const first = list !== undefined && list.length === 0;
  const stats = useStats();
  const quota = useQuota();
  const usage = useQuery({ ...usageQ(7), enabled: full }).data;
  const days = daysOf(usage);
  const logs = useChangelog();
  const agents = useQuery(agentsQ).data ?? [];
  const quotas: { key: string; name: string; short: string; pct: number; money?: string }[] = quotaRead(quota).flatMap((q) => [
    ...q.windows.map((w) => ({ key: `${q.agent}:${q.account ?? ""}:${w.group}:${w.model ?? ""}`, name: windowName(q.agent, w), short: agentName(q.agent), pct: Math.round(w.percent) })),
    ...(q.balance ?? []).map((b) => ({ key: `${q.agent}:${b.currency}`, name: `${agentName(q.agent)} ${t("home.balance")}`, short: agentName(q.agent), pct: -1, money: `${b.currency === "CNY" ? "¥" : "$"}${b.total.toFixed(2)}` })),
  ]);
  const today = days.at(-1)?.n ?? 0;
  const most = Math.max(1, ...days.map((d) => d.n));
  const latest = logs[0];
  const usageShown = full && !first;

  const status = (
    <Card open={() => show("status")} className="min-w-0 flex-1 basis-[440px]">
      <Head name={t("home.status")} />
      <span className="grid grid-cols-6 gap-3">
        {stats.map((s) => (
          <span key={s.key} className="flex min-w-0 flex-col">
            <small className="truncate text-[11px] leading-4 text-ink-3">{t(`home.stat.${s.key}`)}</small>
            <b className={cn("truncate leading-6 font-semibold tabular-nums", s.n.length > 5 ? "text-sm" : "text-base")}>{s.n}</b>
            <small className="truncate text-[11px] leading-4 text-ink-4">{s.sub || " "}</small>
          </span>
        ))}
      </span>
    </Card>
  );
  const log = latest && (
    <Card open={() => show("log")} className="w-52 shrink-0">
      <Head name={t("home.changelog")} right={t("home.entries", { n: latest.zh.length })} />
      <span className="text-base leading-6 font-semibold tabular-nums">{latest.version}</span>
      <LogLines r={latest} n={1} one />
    </Card>
  );
  const quotaCard = first ? (
    <Card open={() => show("status")}>
      <Head name="Agent" right={t("home.ready", { n: agents.filter((a) => !a.missing).length, all: agents.length })} />
      {agents.map((a) => (
        <span key={a.agent} className="flex min-w-0 items-center gap-2 py-0.5 text-sm">
          <Logo agent={a.agent} size={16} className={cn(a.missing && "opacity-40 grayscale")} />
          <span className={cn("min-w-0 flex-1 truncate font-medium", a.missing && "text-ink-3")}>{a.name || agentName(a.agent)}</span>
          <span className="shrink-0 text-xs text-ink-3">{a.missing ? t("home.notInstalled") : t("home.installed")}</span>
        </span>
      ))}
    </Card>
  ) : (
    full && quotas.length > 0 && (
      <Card open={() => show("quota")}>
        <Head name={t("home.quota")} />
        {quotas.slice(0, 3).map((q) => (
          <span key={q.key} className="my-0.5 block">
            <span className="flex justify-between gap-2 text-xs">
              <span className="min-w-0 truncate">{q.name}</span>
              <span className="shrink-0 text-ink-3 tabular-nums">{q.pct >= 0 ? `${q.pct}%` : q.money}</span>
            </span>
            {q.pct >= 0 && (
              <span className="mt-1 block h-[3px] overflow-hidden rounded-full bg-[color-mix(in_srgb,var(--ink)_8%,transparent)]">
                <span className="block h-full rounded-full bg-ink" style={{ width: `${Math.max(1, q.pct)}%` }} />
              </span>
            )}
          </span>
        ))}
      </Card>
    )
  );
  const usageCard = usageShown && (
    <Card open={() => openUsage()}>
      <Head name={t("home.usage")} right={t("home.todayN", { n: tokens(today) })} />
      <span className="mt-1 flex h-14 items-end gap-1.5">
        {days.map((d, i) => (
          <span key={d.day} className={cn("flex-1 rounded-[4px]", i === days.length - 1 ? "bg-(--run)" : "bg-[color-mix(in_srgb,var(--run)_24%,var(--paper))]")} style={{ height: `${Math.max(5, (d.n / most) * 100)}%` }} />
        ))}
      </span>
    </Card>
  );
  const browser = full && (
    <div className={cn(CARD, "@container relative flex min-h-0 flex-1 flex-col overflow-hidden")}>
      <Suspense fallback={null}>
        <FileBrowser machine="" path="" embedded />
      </Suspense>
    </div>
  );

  return (
    <div className="flex h-full min-h-0 w-full flex-col gap-3 overflow-hidden px-4 pt-2 pb-4 sm:px-6">
      {phone ? (
        <>
          <div className="no-bar -mx-4 flex shrink-0 gap-2 overflow-x-auto px-4 py-1">
            {stats.map((s) => (
              <button key={s.key} type="button" onClick={() => show("status")} className={CHIP}>
                <span className="text-ink-3">{t(`home.stat.${s.key}`)}</span>
                <span className="font-semibold tabular-nums">{s.n}</span>
              </button>
            ))}
          </div>
          {browser || <div className="flex-1" />}
          {full && (quotas.length > 0 || (usageShown && today > 0)) && (
            <div className="no-bar -mx-4 flex shrink-0 gap-2 overflow-x-auto px-4 py-1">
              {quotas.map((q) => (
                <button key={q.key} type="button" onClick={() => show("quota")} className={CHIP}>
                  <span className="text-ink-3">{q.short}</span>
                  <span className="font-semibold tabular-nums">{q.pct >= 0 ? `${q.pct}%` : q.money}</span>
                </button>
              ))}
              {usageShown && (
                <button type="button" onClick={() => openUsage()} className={CHIP}>
                  <span className="text-ink-3">{t("home.today")}</span>
                  <span className="font-semibold tabular-nums">{tokens(today)}</span>
                </button>
              )}
            </div>
          )}
        </>
      ) : (
        <>
          <div className="flex shrink-0 items-stretch justify-end gap-3">
            {log}
            {status}
          </div>
          {browser || <div className="flex-1" />}
          {(quotaCard || usageCard) && (
            <div className="grid shrink-0 grid-cols-2 gap-3">
              {quotaCard || <span />}
              {usageCard || <span />}
            </div>
          )}
        </>
      )}
      <Dialog.Root open={open !== null} onOpenChange={(o) => !o && setOpen(null)}>
        <FileWindow className={cn("@container", phone ? "h-[min(calc(640px*var(--s)),86dvh)]" : "h-[min(calc(720px*var(--s)),90dvh)] w-[min(calc(560px*var(--s)),94vw)]")}>
          <HomePanel kind={kind} done={() => setOpen(null)} />
        </FileWindow>
      </Dialog.Root>
    </div>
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
