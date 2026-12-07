// The home page (kumo, 2026-12-07; docs/前端设计规范.md "主页"): what the pane with no channel open
// shows. One small card in the middle, never scrolled: 进行中 (asks first, three rows), 状态 (six
// numbers), 额度 beside 近 7 天用量, Tips with the game's key beside 更新日志. A first install (no
// channel, no session yet) has the agents detected in place of 进行中, and no usage. Too short a
// window drops 更新日志, then Tips, then the usage, from the foot up. In the portrait layout one
// column, 状态 and 额度 a row of small keys each. Each block pressed opens its panel (panel.tsx);
// the usage its own window.
import { Dialog } from "@base-ui/react/dialog";
import { useQuery } from "../api/query";
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import type { Release } from "../api/types.gen";
import { agentsQ, useManages } from "../data";
import { FileWindow } from "../file-window";
import { openGame } from "../game/open";
import { t, tIn, useLang, type Lang } from "../i18n";
import { quotaRead, useQuota, windowName } from "../quota";
import { openUsage } from "../route";
import { useList } from "../store";
import { agentName, cn, Logo, PHONE, tokens, useMedia } from "../ui";
import { usageQ } from "../usage";
import { Face } from "../chat/channel/face";
import { daysOf, TIPS, useChangelog, useRunning, useStats, type Running } from "./data";
import { HomePanel, type Kind } from "./panel";

/** A block: its head (name, and what is at its right), pressed its panel. */
function Block({ name, right, open, wide, className, children }: { name: string; right?: ReactNode; open: () => void; wide?: boolean; className?: string; children: ReactNode }) {
  return (
    <button type="button" onClick={open} className={cn("g-press flex min-w-0 flex-col rounded-xl bg-fill px-3 py-2.5 text-left outline-none hover:g-picked focus-visible:g-picked", wide && "col-span-2", className)}>
      <span className="mb-1.5 flex w-full items-center justify-between gap-2 text-[11px] leading-4 text-ink-3">
        <span>{name}</span>
        {right !== undefined && <span className="tabular-nums">{right}</span>}
      </span>
      {children}
    </button>
  );
}

/** A small key of a row (the portrait layout's 状态 and 额度). */
const CHIP = "g-press flex shrink-0 items-center gap-1.5 rounded-lg bg-fill px-2.5 py-1.5 text-xs whitespace-nowrap outline-none hover:g-picked";

/** How much is dropped, from the foot up, for the card to fit: 0 none; 1 the changelog; 2 the
 *  tips too; 3 the usage too. */
const DROPS = 3;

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
  const stats = useStats();
  const quota = useQuota();
  const usage = useQuery({ ...usageQ(7), enabled: full }).data;
  const days = daysOf(usage);
  const logs = useChangelog();
  const agents = useQuery(agentsQ).data ?? [];
  // The tip shown, a new one now and then.
  const [tip, setTip] = useState(0);
  useEffect(() => {
    const id = setInterval(() => setTip((n) => (n + 1) % TIPS.length), 8000);
    return () => clearInterval(id);
  }, []);
  // From the foot up, what does not fit goes (never a scroll): measured before each paint.
  const outer = useRef<HTMLDivElement>(null);
  const inner = useRef<HTMLDivElement>(null);
  const [drop, setDrop] = useState(0);
  const roomAt = useRef(0);
  useLayoutEffect(() => {
    const o = outer.current, i = inner.current;
    if (!o || !i) return;
    const fit = () => {
      const room = o.clientHeight;
      // Taller than when it last dropped one: all back, measured again.
      if (room > roomAt.current + 1 && drop > 0) return void ((roomAt.current = room), setDrop(0));
      if (i.scrollHeight > room + 1 && drop < DROPS) return void ((roomAt.current = room), setDrop((d) => d + 1));
    };
    fit();
    const ro = new ResizeObserver(fit);
    ro.observe(o);
    return () => ro.disconnect();
  });
  const quotas: { key: string; name: string; short: string; pct: number; money?: string }[] = quotaRead(quota).flatMap((q) => [
    ...q.windows.map((w) => ({ key: `${q.agent}:${q.account ?? ""}:${w.group}:${w.model ?? ""}`, name: windowName(q.agent, w), short: agentName(q.agent), pct: Math.round(w.percent) })),
    ...(q.balance ?? []).map((b) => ({ key: `${q.agent}:${b.currency}`, name: `${agentName(q.agent)} ${t("home.balance")}`, short: agentName(q.agent), pct: -1, money: `${b.currency === "CNY" ? "¥" : "$"}${b.total.toFixed(2)}` })),
  ]);
  const today = days.at(-1)?.n ?? 0;
  const most = Math.max(1, ...days.map((d) => d.n));
  const latest = logs[0];
  const usageShown = full && !first && drop < 3;
  const tipsShown = drop < 2;
  const logShown = drop < 1 && !!latest;

  const runBlock =
    running.length > 0 ? (
      <Block wide name={t("home.running")} right={running.length > 3 ? t("home.all", { n: running.length }) : undefined} open={() => show("run")}>
        {running.slice(0, 3).map((r) => (
          <RunRow key={r.need?.id ?? r.s?.id} r={r} />
        ))}
      </Block>
    ) : null;
  const agentBlock = (
    <Block wide name="Agent" right={t("home.ready", { n: agents.filter((a) => !a.missing).length, all: agents.length })} open={() => show("status")}>
      {agents.map((a) => (
        <span key={a.agent} className="flex min-w-0 items-center gap-2 py-0.5 text-sm">
          <Logo agent={a.agent} size={16} className={cn(a.missing && "opacity-40 grayscale")} />
          <span className={cn("min-w-0 flex-1 truncate font-medium", a.missing && "text-ink-3")}>{a.name || agentName(a.agent)}</span>
          <span className="shrink-0 text-xs text-ink-3">{a.missing ? t("home.notInstalled") : t("home.installed")}</span>
        </span>
      ))}
    </Block>
  );
  const quotaRows = quotas.slice(0, 3).map((q) => (
    <span key={q.key} className="my-0.5 block">
      <span className="flex justify-between gap-2 text-xs">
        <span className="min-w-0 truncate">{q.name}</span>
        <span className="shrink-0 text-ink-3 tabular-nums">{q.pct >= 0 ? `${q.pct}%` : q.money}</span>
      </span>
      {q.pct >= 0 && (
        <span className="mt-1 block h-[3px] overflow-hidden rounded-full bg-edge">
          <span className="block h-full rounded-full bg-ink" style={{ width: `${Math.max(1, q.pct)}%` }} />
        </span>
      )}
    </span>
  ));
  const tipBlock = tipsShown && (
    <Block name="Tips" right={`${tip + 1} / ${TIPS.length}`} open={() => show("tips")} wide={!logShown}>
      <span key={tip} className="g-fade line-clamp-2 min-h-10 text-sm leading-5">{t(TIPS[tip]!)}</span>
      <span className="mt-1.5 flex items-center justify-between">
        <span className="flex gap-1">
          {TIPS.map((k, i) => (
            <span key={k} className={cn("size-1.5 rounded-full", i === tip ? "bg-ink" : "bg-edge")} />
          ))}
        </span>
        <span
          role="button"
          tabIndex={0}
          onClick={(e) => (e.stopPropagation(), openGame())}
          onKeyDown={(e) => e.key === "Enter" && (e.stopPropagation(), openGame())}
          className="g-press rounded-md bg-paper px-2 py-0.5 text-xs hover:g-picked"
        >
          Game
        </span>
      </span>
    </Block>
  );
  const logBlock = logShown && latest && (
    <Block name={t("home.changelog")} right={t("home.entries", { n: latest.zh.length })} open={() => show("log")} wide={!tipsShown}>
      <span className="text-sm font-semibold tabular-nums">{latest.version}</span>
      <LogLines r={latest} n={2} one />
    </Block>
  );

  return (
    <div ref={outer} className="flex h-full min-h-0 w-full items-center justify-center overflow-hidden px-4">
      <div ref={inner} className={cn("w-full", phone ? "max-w-md" : "max-w-[460px]")}>
        {phone ? (
          <div className="flex flex-col gap-2.5">
            {first ? agentBlock : runBlock}
            <div className="no-bar -mx-4 flex gap-2 overflow-x-auto px-4">
              {stats.slice(0, 5).map((s) => (
                <button key={s.key} type="button" onClick={() => show("status")} className={CHIP}>
                  <span className="text-ink-3">{t(`home.stat.${s.key}`)}</span>
                  <span className="font-medium tabular-nums">{s.n}</span>
                </button>
              ))}
            </div>
            {full && (quotas.length > 0 || (usageShown && today > 0)) && (
              <div className="no-bar -mx-4 flex gap-2 overflow-x-auto px-4">
                {quotas.map((q) => (
                  <button key={q.key} type="button" onClick={() => show("quota")} className={CHIP}>
                    <span className="text-ink-3">{q.short}</span>
                    <span className="font-medium tabular-nums">{q.pct >= 0 ? `${q.pct}%` : q.money}</span>
                  </button>
                ))}
                {usageShown && (
                  <button type="button" onClick={() => openUsage()} className={CHIP}>
                    <span className="text-ink-3">{t("home.today")}</span>
                    <span className="font-medium tabular-nums">{tokens(today)}</span>
                  </button>
                )}
              </div>
            )}
            {tipsShown && <div className="grid">{tipBlock}</div>}
            {logShown && latest && (
              <button type="button" onClick={() => show("log")} className="g-press flex items-center gap-2 rounded-xl bg-fill px-3 py-2.5 text-left text-sm outline-none hover:g-picked">
                <span className="font-medium">{t("home.changelog")}</span>
                <span className="min-w-0 flex-1 truncate text-ink-3 tabular-nums">
                  {latest.version} {t("home.entries", { n: latest.zh.length })}
                </span>
              </button>
            )}
          </div>
        ) : (
          <div className="grid grid-cols-2 gap-2">
            {first ? agentBlock : runBlock}
            <Block wide name={t("home.status")} open={() => show("status")}>
              <span className="grid grid-cols-6 gap-1.5">
                {stats.map((s) => (
                  <span key={s.key} className="flex min-w-0 flex-col rounded-lg bg-paper px-1.5 py-1.5">
                    <small className="truncate text-[10px] leading-3.5 text-ink-3">{t(`home.stat.${s.key}`)}</small>
                    <b className={cn("truncate leading-5 font-semibold tabular-nums", s.n.length > 5 ? "text-xs" : "text-sm")}>{s.n}</b>
                    <small className="truncate text-[10px] leading-3.5 text-ink-3">{s.sub || " "}</small>
                  </span>
                ))}
              </span>
            </Block>
            {full && quotas.length > 0 && (
              <Block name={t("home.quota")} open={() => show("quota")} wide={!usageShown}>
                {quotaRows}
              </Block>
            )}
            {usageShown && (
              <Block name={t("home.usage")} right={t("home.todayN", { n: tokens(today) })} open={() => openUsage()} wide={quotas.length === 0}>
                <span className="mt-1 flex h-10 items-end gap-1">
                  {days.map((d, i) => (
                    <span key={d.day} className={cn("flex-1 rounded-[3px]", i === days.length - 1 ? "bg-ink" : "bg-edge")} style={{ height: `${Math.max(4, (d.n / most) * 100)}%` }} />
                  ))}
                </span>
              </Block>
            )}
            {tipBlock}
            {logBlock}
          </div>
        )}
      </div>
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
