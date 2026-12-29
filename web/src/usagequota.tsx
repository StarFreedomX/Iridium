// The usage window's 额度 (kumo, 2026-12-08; docs/前端设计规范.md "用量里的额度"): under the 模型
// table, each agent's quota windows, one slim bar each (its logo and name, the percent used), the
// used part split by who used it: the 来源 list's sources in their colours. Per-source shares are
// computed once on the backend (QuotaWindow.shares) so display and quota-limit enforcement share
// one exact calculation. What the list has no colour for is 其他.
import type { Agent, AgentQuota, QuotaWindow } from "./api/types.gen";
import { t, useLang } from "./i18n";
import { creditsValue, money, quotaLimitNote, QuotaLimitVeil, windowNote } from "./chat/meters";
import { providerName, quotaAccountKey, quotaKey, windowName } from "./quota";
import { agentName, AGENTS, cn, Logo, PeerFace, ServerFace, Tip } from "./ui";
import { VIA } from "./usagevia";
import { isBotLogin } from "./who";

/** The 其他 part's key: turns no source is known for. */
export const OTHER = "\u0002other";

/** Orders a window's server-computed per-source shares in the 来源 list's order, folding unknown
 *  sources into 其他 last. When byVia is true (the 来源-grouped view), Link callers match their
 *  via+VIA+terminal key so they keep their own colour and name. */
export function shares(w: QuotaWindow, known: (id: string) => boolean, order: readonly string[], byVia = true): [string, number][] {
  const pct = Math.max(0, Math.min(100, w.percent));
  if (pct <= 0) return [];
  if (!w.shares || w.shares.length === 0) return [[OTHER, pct]];
  const by = new Map<string, number>();
  for (const s of w.shares) {
    if (s.percent <= 0) continue;
    const candidate = byVia && s.via && !isBotLogin(s.via) ? s.via + VIA + s.terminal : s.terminal;
    const id = candidate && known(candidate) ? candidate : OTHER;
    by.set(id, (by.get(id) ?? 0) + s.percent);
  }
  if (by.size === 0) return [[OTHER, pct]];
  const rank = (id: string) => (id === OTHER ? Infinity : order.indexOf(id) < 0 ? order.length : order.indexOf(id));
  return [...by].sort((a, b) => rank(a[0]) - rank(b[0]) || b[1] - a[1]);
}

/** A row's tone at its end: the percent's text, amber from 80%, red from 95% (as the bars elsewhere). */
const toneText = (pct: number) => (pct >= 95 ? "text-err" : pct >= 80 ? "text-need" : "text-ink");

/** One window: its agent's logo and name, the percent used; under it the bar, its used part in
 *  its sources' colours, gliding as they change, with an optional outer blocker veil for limits. */
function ShareRow({ agent, w, label, parts, color, name }: { agent: Agent; w: QuotaWindow; label: string; parts: [string, number][]; color: (id: string) => string; name: (id: string) => string }) {
  const lang = useLang();
  const pct = Math.max(0, Math.round(w.percent));
  // When it resets, as the bars' popover says it (otae, 2026-12-09); real effective cap beside it.
  const note = [windowNote(w, lang), quotaLimitNote(w.limit, lang)].filter(Boolean).join(" · ");
  return (
    <li className="flex flex-col gap-1.5">
      <span className="flex h-4 min-w-0 items-center gap-2 text-xs">
        <Logo agent={agent} size={12} />
        <span className="min-w-0 flex-1 truncate text-ink-2" title={label}>
          {label}
        </span>
        {note && <span className="shrink-0 text-ink-4 tabular-nums">{note}</span>}
        <span className={cn("shrink-0 tabular-nums transition-colors duration-(--dur-2)", toneText(pct))}>{pct}%</span>
      </span>
      <span role="meter" aria-label={label} aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100} className="relative flex h-1.5 w-full overflow-hidden rounded-full bg-fill">
        {/* Keep separators inside each share so their widths do not add to the total. */}
        {parts.map(([id, p]) => (
          <Tip key={id} label={`${name(id)} · ${Math.round(p)}%`}>
            <span className="block h-full shrink-0 not-first:[clip-path:inset(0_0_0_min(1px,25%))] transition-[width] duration-(--dur-4) ease-(--ease-out)" style={{ width: `${p}%`, background: color(id) }} />
          </Tip>
        ))}
        <QuotaLimitVeil limit={w.limit} percent={w.percent} />
      </span>
    </li>
  );
}

function BalanceRow({ agent, label, note, value }: { agent: Agent; label: string; note?: string; value: string }) {
  return (
    <li data-quota-balance="" className="flex flex-col gap-0.5">
      <span className="flex h-4 min-w-0 items-center gap-2 text-xs">
        <Logo agent={agent} size={12} />
        <span className="min-w-0 flex-1 truncate text-ink-2" title={label}>
          {label}
        </span>
        {note && <span className="shrink-0 text-ink-4 tabular-nums">{note}</span>}
        <span className="shrink-0 text-ink tabular-nums">{value}</span>
      </span>
    </li>
  );
}

type QuotaNodes = { order: readonly string[]; name: (id: string) => string; avatar: (id: string) => string | undefined };

const hasQuotaEntry = (q: AgentQuota) => q.windows.length > 0 || (q.balance?.length ?? 0) > 0 || (q.credits?.remaining ?? 0) > 0;

/** Quota windows and balances for the visible harnesses. The used scope groups them by execution node. */
export function UsageQuota({ qs, hidden, order, color, name, nodes }: { qs: AgentQuota[]; hidden: ReadonlySet<Agent>; order: readonly string[]; color: (id: string) => string | undefined; name: (id: string) => string; nodes?: QuotaNodes }) {
  useLang();
  const shown = AGENTS.flatMap((a) => (hidden.has(a) ? [] : qs.filter((q) => q.agent === a && hasQuotaEntry(q))));
  if (!shown.length) return null;
  const known = (id: string) => !!color(id);
  const paint = (id: string) => (id === OTHER ? "var(--ink-4)" : (color(id) ?? "var(--ink-4)"));
  const named = (id: string) => (id === OTHER ? t("usage.other") : name(id));
  const groups = new Map<string, AgentQuota[]>();
  for (const q of shown) {
    const id = q.node ?? "";
    const group = groups.get(id) ?? [];
    group.push(q);
    groups.set(id, group);
  }
  const ids = [...groups.keys()];
  if (nodes) {
    const rank = new Map(nodes.order.map((id, i) => [id, i]));
    rank.set("", -1);
    ids.sort((a, b) => (rank.get(a) ?? rank.size) - (rank.get(b) ?? rank.size) || nodes.name(a).localeCompare(nodes.name(b)) || a.localeCompare(b));
  }
  return (
    <section aria-label={t("quota.title")} className="g-fade flex flex-col gap-2">
      <span className="text-[length:calc(11px*var(--s))] leading-6 text-ink-4">{t("quota.title")}</span>
      {ids.map((id) => {
        const title = nodes && (ids.length > 1 || id !== "") ? nodes.name(id) : undefined;
        return (
          <div key={id} role={title ? "group" : undefined} aria-label={title} className="flex flex-col gap-2">
            {title && (
              <span className="flex min-w-0 items-center gap-1.5 text-xs text-ink-3">
                {id ? <PeerFace id={id} src={nodes?.avatar(id)} name={title} size={14} /> : <ServerFace size={14} />}
                <span className="truncate">{title}</span>
              </span>
            )}
            <ul className="m-0 flex list-none flex-col gap-3 p-0">
              {groups.get(id)!.flatMap((q) => {
                const head = providerName(q.provider) || agentName(q.agent);
                const acct = `${id}\u0000${quotaAccountKey(q)}`;
                return [
                  ...q.windows.map((w) => (
                    <ShareRow key={`${id}\u0000${quotaKey(q, w)}`} agent={q.agent} w={w} label={windowName(q.agent, w, q.provider)}
                      parts={shares(w, known, order, !nodes)}
                      color={paint} name={named} />
                  )),
                  ...(q.balance ?? []).map((b) => (
                    <BalanceRow
                      key={`${acct}\u0000bal:${b.currency}`}
                      agent={q.agent}
                      label={`${head} ${t("quota.balance")}`}
                      note={b.toppedUp > 0 && b.granted > 0 ? t("quota.balanceParts", { paid: money(b.currency, b.toppedUp), given: money(b.currency, b.granted) }) : undefined}
                      value={money(b.currency, b.total)}
                    />
                  )),
                  ...(q.credits && q.credits.remaining > 0 ? [
                    <BalanceRow
                      key={`${acct}\u0000credits`}
                      agent={q.agent}
                      label={`${head} ${t("quota.credits")}`}
                      value={creditsValue(q.credits)}
                    />,
                  ] : []),
                ];
              })}
            </ul>
          </div>
        );
      })}
    </section>
  );
}
