// The 额度 board (kumo, 2026-12-08; docs/前端设计规范.md "额度"): every agent's quota in one window
// (file-window.tsx), opened from the home capsule's 额度 and the ⋯ menu (quota.ts openQuotaBoard).
// A block a kind of agent: its logo and name, the account it runs under (small), each window one
// calm row (its name, a slim bar, the percent; when it resets under it), a balance as an amount,
// when it was read and a key that reads it again. Rows are as tall whatever they say; a new read
// glides each bar to its new length. Kinds that report a quota but have none read: one quiet line
// at the foot. A guest: the home page's windows (percent alone), as the capsule draws them.
import { useEffect } from "react";
import { RotateCw } from "lucide-react";
import { useQuery } from "./api/query";
import type { Agent, AgentQuota, Balance, QuotaWindow } from "./api/types.gen";
import { useAgents, useApps, useManages } from "./data";
import { homeQ } from "./home/data";
import { t, useLang, type Lang } from "./i18n";
import { quotaKey, quotaRead, refreshQuota, useQuota, useReading, useRefreshQuota, windowName } from "./quota";
import { agentName, AGENTS, cn, Logo, useMinute } from "./ui";

/** Read longer ago than this and no process of it running: its read time fainter. */
const STALE = 15 * 60_000;

/** The formats, made once each. */
const formats = new Map<string, Intl.DateTimeFormat>();
function fmt(lang: Lang, kind: "time" | "day" | "dayTime"): Intl.DateTimeFormat {
  const key = lang + kind;
  let f = formats.get(key);
  if (!f) {
    const o: Intl.DateTimeFormatOptions = kind === "time" ? { hour: "2-digit", minute: "2-digit" } : kind === "day" ? { month: lang === "zh" ? "long" : "short", day: "numeric" } : { month: lang === "zh" ? "long" : "short", day: "numeric", hour: "2-digit", minute: "2-digit" };
    formats.set(key, (f = new Intl.DateTimeFormat(lang === "zh" ? "zh-CN" : "en", o)));
  }
  return f;
}
const sameDay = (a: number, b: number) => new Date(a).toDateString() === new Date(b).toDateString();
/** A time read: its clock time today, else its day and time. */
const readTime = (at: number, lang: Lang, now: number) => fmt(lang, sameDay(at, now) ? "time" : "dayTime").format(at);

/** When a window resets, in words: 40 分钟后、3 小时后, past a day its date (12月9日); its time
 *  gone, 已重置. One kept from an earlier read (cached) says when that read was. */
export function resetNote(w: QuotaWindow, lang: Lang, now = Date.now()): string {
  const parts: string[] = [];
  if (w.resetsAt) {
    const m = Math.ceil((w.resetsAt - now) / 60_000);
    if (m <= 0) parts.push(t("quota.wasReset"));
    else if (m < 60) parts.push(t("quota.inMin", { n: m }));
    else if (m < 24 * 60) parts.push(t("quota.inHour", { n: Math.min(23, Math.round(m / 60)) }));
    else parts.push(t("quota.onDay", { date: fmt(lang, "day").format(w.resetsAt) }));
  }
  if (w.cached && w.at && !(w.resetsAt && w.resetsAt <= now)) parts.push(t("quota.readAt", { time: readTime(w.at, lang, now) }));
  return parts.join(" · ");
}

/** An amount in its currency: ¥9.83, $1.20. */
const money = (currency: string, n: number) => {
  try {
    return n.toLocaleString(document.documentElement.lang || undefined, { style: "currency", currency, currencyDisplay: "narrowSymbol" });
  } catch {
    return `${n.toFixed(2)} ${currency}`;
  }
};

/** A window's percent's tones, fill and text: ink, amber from 80%, red from 95%. */
const tone = (pct: number) => (pct >= 95 ? ["bg-err", "text-err"] : pct >= 80 ? ["bg-need", "text-need"] : ["bg-ink", "text-ink"]);

/** A row's columns: the name, the bar (or the amount), the percent; the note under the bar. */
const ROW = "grid grid-cols-[minmax(0,7.5rem)_minmax(0,1fr)_3.25rem] items-center gap-x-4 @max-sm:grid-cols-[minmax(0,5.5rem)_minmax(0,1fr)_3rem] @max-sm:gap-x-3";

/** A window's name in its agent's block: the agent's name left out ("5 小时", "7 天 Fable"). */
function shortName(agent: Agent, w: QuotaWindow) {
  const full = windowName(agent, w), head = `${agentName(agent)} `;
  return full.startsWith(head) ? full.slice(head.length) : full;
}

function WindowRow({ agent, w, lang, now }: { agent: Agent; w: QuotaWindow; lang: Lang; now: number }) {
  const pct = Math.max(0, Math.round(w.percent));
  const [fill, text] = tone(pct);
  const name = shortName(agent, w);
  return (
    <li className={ROW}>
      <span title={name} className="truncate text-sm leading-5 text-ink-2">
        {name}
      </span>
      <span role="meter" aria-label={windowName(agent, w)} aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100} className="relative block h-1.5 overflow-hidden rounded-full bg-edge">
        {/* Read again: the fill glides to its new length and tone. */}
        <span className={cn("absolute inset-0 origin-left rounded-full transition-[transform,background-color] duration-(--dur-4) ease-(--ease-out)", fill)} style={{ transform: `scaleX(${Math.min(100, pct) / 100})` }} />
      </span>
      <span className={cn("text-right text-sm leading-5 tabular-nums transition-colors duration-(--dur-2)", text)}>{pct}%</span>
      {/* Always there, said or not: a reset time coming later moves nothing. */}
      <span className="col-span-2 col-start-2 mt-1 h-4 truncate text-xs leading-4 text-ink-3 tabular-nums">{resetNote(w, lang, now)}</span>
    </li>
  );
}

function BalanceRow({ b, several }: { b: Balance; several: boolean }) {
  return (
    <li className={ROW}>
      <span className="truncate text-sm leading-5 text-ink-2">{several ? `${t("quota.balance")} ${b.currency}` : t("quota.balance")}</span>
      <span className="col-span-2 text-right text-[15px] leading-5 font-medium tabular-nums">{money(b.currency, b.total)}</span>
      <span className="col-span-2 col-start-2 mt-1 h-4 truncate text-right text-xs leading-4 text-ink-3 tabular-nums">{t("quota.balanceParts", { paid: money(b.currency, b.toppedUp), given: money(b.currency, b.granted) })}</span>
    </li>
  );
}

/** When an account was read; 读取中 while it is read again (refreshQuota), a quick one saying
 *  nothing. */
function ReadAt({ q, lang, now }: { q: AgentQuota; lang: Lang; now: number }) {
  const reading = useReading(q.agent);
  if (!q.at) return null;
  const stale = !q.live && now - q.at > STALE;
  return (
    <span key={String(reading)} className={cn("g-fade shrink-0 text-xs tabular-nums", stale && !reading ? "text-ink-4" : "text-ink-3")}>
      {reading ? t("quota.reading") : t("quota.readOn", { time: readTime(q.at, lang, now) })}
    </span>
  );
}

/** An account's windows and balance. */
function Rows({ q, lang, now }: { q: AgentQuota; lang: Lang; now: number }) {
  const balance = q.balance ?? [];
  return (
    <ul className="m-0 grid list-none gap-3 p-0">
      {balance.map((b) => (
        <BalanceRow key={b.currency} b={b} several={balance.length > 1} />
      ))}
      {q.windows.map((w) => (
        <WindowRow key={quotaKey(q, w)} agent={q.agent} w={w} lang={lang} now={now} />
      ))}
    </ul>
  );
}

const account = (q: AgentQuota) => [q.account, q.plan || q.planType].filter(Boolean).join(" · ");

/** A kind of agent: its logo, name and account, when read and the key to read again, its rows;
 *  several accounts, each under its own line. */
function AgentBlock({ agent, qs, lang, now, full }: { agent: Agent; qs: AgentQuota[]; lang: Lang; now: number; full: boolean }) {
  const one = qs.length === 1 ? qs[0]! : undefined;
  const reading = useReading(agent);
  return (
    <section aria-label={agentName(agent)} className="grid gap-3">
      <div className="flex min-h-7 items-center gap-2.5">
        <Logo agent={agent} size={18} />
        <span className="min-w-0 flex-1 truncate">
          <span className="text-[15px] font-medium">{agentName(agent)}</span>
          {/* Narrow: under the name, whole. */}
          {one && account(one) && <span className="ml-2 text-xs text-ink-3 @max-sm:ml-0 @max-sm:block @max-sm:truncate">{account(one)}</span>}
        </span>
        {one && <ReadAt q={one} lang={lang} now={now} />}
        {full && (
          <button type="button" aria-label={t("quota.refresh")} title={t("quota.refresh")} onClick={() => refreshQuota(agent)} className="g-press -mr-1.5 grid size-7 shrink-0 place-items-center rounded-md text-ink-3 hover:g-picked hover:text-ink pointer-coarse:size-9">
            <RotateCw size={14} className={cn(reading && "animate-spin")} />
          </button>
        )}
      </div>
      {one ? (
        <Rows q={one} lang={lang} now={now} />
      ) : (
        qs.map((q) => (
          <div key={q.account ?? ""} className="grid gap-2.5">
            <div className="flex min-w-0 items-center gap-3">
              <span className="min-w-0 flex-1 truncate text-xs text-ink-2">{account(q) || "—"}</span>
              <ReadAt q={q} lang={lang} now={now} />
            </div>
            <Rows q={q} lang={lang} now={now} />
          </div>
        ))
      )}
    </section>
  );
}

/** The board, inside its window (app.tsx QuotaMount). Opened, each agent's quota is read again
 *  (refreshQuota: once a minute at most), drawn meanwhile as last read. */
export function QuotaBoard() {
  const lang = useLang();
  const now = useMinute();
  const full = useManages();
  const quota = useQuota();
  // A guest reads no account's quota: the home page's windows, percent alone.
  const home = useQuery({ ...homeQ, enabled: !full }).data;
  const host = useApps().data?.apps.find((a) => a.host)?.computer?.agents;
  const refresh = useRefreshQuota(host);
  useEffect(() => void refresh(), []); // eslint-disable-line react-hooks/exhaustive-deps
  const infos = useAgents().data ?? undefined;
  const read: AgentQuota[] = full
    ? quotaRead(quota)
    : (home?.quota ?? []).reduce<AgentQuota[]>((all, w) => {
        let q = all.find((x) => x.agent === w.agent);
        if (!q) all.push((q = { agent: w.agent, windows: [], at: 0, live: false }));
        if (!q.windows.some((x) => x.group === w.group && (x.model ?? "") === (w.model ?? ""))) q.windows.push({ group: w.group, model: w.model, percent: w.percent });
        return all;
      }, []);
  const kinds = AGENTS.filter((a) => read.some((q) => q.agent === a));
  // Those that report a quota where they are installed, with none read (not signed in, never run).
  const none = full ? AGENTS.filter((a) => !kinds.includes(a) && infos?.some((i) => i.agent === a && i.quota && !i.missing)) : [];
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="px-6 pt-5 pb-3 @max-sm:px-5 @max-sm:pt-4">
        <span className="font-semibold">{t("quota.title")}</span>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-6 pt-2 pb-6 @max-sm:px-5">
        {kinds.length === 0 && none.length === 0 ? (
          <p className="m-0 py-10 text-center text-sm text-ink-3">{t("quota.none")}</p>
        ) : (
          <div className="grid gap-9">
            {kinds.map((a) => (
              <AgentBlock key={a} agent={a} qs={read.filter((q) => q.agent === a)} lang={lang} now={now} full={full} />
            ))}
            {none.length > 0 && (
              <p className="m-0 flex min-w-0 items-center gap-2 text-xs text-ink-3">
                {none.map((a) => (
                  <Logo key={a} agent={a} size={14} className="opacity-60" />
                ))}
                <span className="truncate">
                  {none.map(agentName).join(lang === "zh" ? "、" : ", ")} · {t("quota.none")}
                </span>
              </p>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
