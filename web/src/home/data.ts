// What the home page's blocks show (home.tsx; kumo, 2026-12-07), each worked out once here so the
// card and its panel (panel.tsx) say the same.
import { useQuery } from "../api/query";
import { api } from "../api/client";
import type { Need, Release, Session, Usage } from "../api/types.gen";
import { useApps, useMachines, useUpdate } from "../data";
import { usePublic } from "../publicaccess";
import { useConfirms, useList } from "../store";
import { t } from "../i18n";
import { isComputer } from "../data";

/** The changelog built in (docs/changelog.md), the latest first: it changes only with Iridium. */
export const changelogQ = { queryKey: ["changelog"], queryFn: () => api.changelog(), staleTime: Infinity, retry: false } as const;
export const useChangelog = (): Release[] => useQuery(changelogQ).data ?? [];

/** Sessions at work, a confirm awaited first; and the confirms that are no session's. */
export type Running = { s?: Session; need?: Need; channel?: Session };
const WORKS = new Set(["running", "compacting", "starting", "waiting"]);
export function useRunning(): Running[] {
  const list = useList() ?? [];
  const needs = useConfirms();
  const byId = new Map(list.map((s) => [s.id, s]));
  const at = list.filter((s) => !s.archived && !s.channel && WORKS.has(s.status));
  const rows: Running[] = at.map((s) => ({ s, channel: s.in?.map((c) => byId.get(c)).find(Boolean) }));
  const theirs = new Set(at.map((s) => s.id));
  const loose = needs.filter((n) => !n.session || !theirs.has(n.session)).map((need) => ({ need, s: need.session ? byId.get(need.session) : undefined }));
  const waits = (r: Running) => !!r.need || r.s?.status === "waiting";
  return [...loose, ...rows].sort((a, b) => Number(waits(b)) - Number(waits(a)) || (b.s?.updatedAt ?? 0) - (a.s?.updatedAt ?? 0));
}

/** The six numbers of 状态: computers, logins, passkeys, apps, the public address, the version. */
export type Stat = { key: "computers" | "logins" | "passkeys" | "apps" | "public" | "version"; n: string; sub: string };
export function useStats(): Stat[] {
  const d = useApps().data;
  const machines = useMachines(true);
  const pub = usePublic();
  const up = useUpdate().data;
  const logins = (d?.logins ?? []).filter((l) => (l.approvedAt ?? 1) > 0);
  const passkeys = logins.reduce((n, l) => n + (l.passkeys ?? 0), 0);
  const apps = (d?.apps ?? []).filter((a) => !a.web && !a.host && !isComputer(a) && !a.far);
  const host = (origin: string) => origin.replace(/^https?:\/\//, "").replace(/\/$/, "");
  return [
    { key: "computers", n: String(machines.length), sub: t("home.online", { n: machines.filter((m) => m.online || !m.id).length }) },
    { key: "logins", n: String(logins.length), sub: t("home.online", { n: logins.filter((l) => l.online).length }) },
    { key: "passkeys", n: String(passkeys), sub: passkeys ? "" : t("home.none") },
    { key: "apps", n: String(apps.length), sub: apps[0]?.name ?? "" },
    { key: "public", n: pub?.origin ? t("home.on") : t("home.off"), sub: pub?.origin ? host(pub.origin) : "" },
    { key: "version", n: (up?.current ?? "").replace(/^v/, "").replace(/[-+].*$/, "") || "—", sub: up?.available ? t("home.newer") : up?.current ? t("home.latest") : "" },
  ];
}

/** The last seven days' tokens, a number a day (today last), from the usage (usage.tsx's own
 *  query: its window opens on what is here). */
export function daysOf(u: Usage | undefined): { day: string; n: number }[] {
  if (!u) return [];
  const sum = new Map<string, number>();
  for (const r of u.rows) sum.set(r.day, (sum.get(r.day) ?? 0) + r.input + r.output + r.cacheRead + r.cacheWrite);
  return u.days.map((day) => ({ day, n: sum.get(day) ?? 0 }));
}

/** The tips, in the page's language (i18n home.tip.*). */
export const TIPS = ["home.tip.1", "home.tip.2", "home.tip.3", "home.tip.4", "home.tip.5", "home.tip.6"] as const;
