import type { QueryClient } from "@tanstack/react-query";
import { api, queryClient } from "./api/client";
import type { App } from "./api/types.gen";
import { useQuery } from "./api/query";
import { getCarried, useCarried } from "./store";
import { keptQuery, agentsAt, canUseAll, useMe } from "./data";
import { hostPersonasQ } from "./persona";
import { t } from "./i18n";
import { toast, errText } from "./toast";
import { openRoles } from "./rolesopen";

type Library = "templates" | "appearances";
const version = (k: Library) => getCarried<number>(k) ?? 0;

export const templatesQ = (node?: string, channel?: string, rev = version("templates")) => ({
  queryKey: ["templates", rev, node ?? "", channel ?? ""],
  staleTime: 30_000,
  ...keptQuery(["templates", node, channel].join(":"), (client) => client.templates(node, channel)),
});

export function useTemplates(node?: string, channel?: string) {
  const v = useCarried<number>("templates") ?? 0;
  const me = useMe().data;
  const enabled = !!node || canUseAll(me) || !!me?.guilds?.length;
  const result = useQuery({ ...templatesQ(node, channel, v), enabled });
  return enabled ? (result.data ?? []) : [];
}

export const appearancesQ = (node?: string, channel?: string, rev = version("appearances")) => ({
  queryKey: ["appearances", rev, node ?? "", channel ?? ""],
  staleTime: 30_000,
  ...keptQuery(["appearances", node, channel].join(":"), (client) => client.appearances(node, channel)),
});

export function useAppearances(node?: string, channel?: string) {
  const v = useCarried<number>("appearances") ?? 0;
  const me = useMe().data;
  const enabled = !!node || canUseAll(me) || !!me?.guilds?.length;
  const result = useQuery({ ...appearancesQ(node, channel, v), enabled });
  return enabled ? (result.data ?? []) : [];
}

export const rolePeers = (apps: readonly App[]) =>
  apps.filter((a) => a.type === "iridium" && a.far && (!!a.shares?.length || !!a.linkGrant?.admin || !!a.linkGrant?.all || !!a.linkGrant?.bash));

export function prefetchRoles(node?: string, channel?: string, qc = queryClient) {
  void qc.prefetchQuery(templatesQ(node, channel));
  void qc.prefetchQuery(appearancesQ(node, channel));
}
export function rolesAheadAt(qc: QueryClient) {
  prefetchRoles(undefined, undefined, qc);
  void qc.prefetchQuery(hostPersonasQ);
  for (const a of rolePeers(qc.getQueryData<{ apps: App[] }>(["apps"])?.apps ?? [])) prefetchRoles(a.id, undefined, qc);
}
export function rolesBoardAhead() {
  void import("./manage").catch(() => {});
  rolesAheadAt(queryClient);
}
export function prefetchLinkedHand(node: string, channel: string) {
  prefetchRoles(node);
  void queryClient.prefetchQuery(agentsAt(channel));
  void queryClient.prefetchQuery(recentKindsQ(channel));
}

async function saveCard(kind: Library, session: string, over?: string) {
  try {
    const input = { session, over };
    const saved = kind === "templates" ? await api.newTemplate(input) : await api.newAppearance(input);
    // The toast can open the editor before the list or its next revision arrives.
    const key = kind === "templates" ? templatesQ().queryKey : appearancesQ().queryKey;
    queryClient.setQueryData<(typeof saved)[]>(key, (old) => [...(old ?? []).filter((x) => x.id !== saved.id), saved]);
    void queryClient.invalidateQueries({ queryKey: [kind] });
    toast(t(kind === "templates" ? "profile.roleSaved" : "profile.decorSaved"), { description: saved.name, open: () => openRoles(kind + ":" + saved.id) });
    return saved;
  } catch (e) {
    toast(t("err.action"), { error: true, description: errText(e) });
  }
}
export const saveAsTemplate = (session: string, over?: string) => saveCard("templates", session, over);
export const saveAsAppearance = (session: string, over?: string) => saveCard("appearances", session, over);

export const recentKindsQ = (channel?: string, v = getCarried<number>("modeluses") ?? 0) => ({
  queryKey: ["modeluses", v, channel ?? ""],
  staleTime: 30_000,
  ...keptQuery("modeluses:" + (channel ?? ""), (client) => client.recentKindsUsed(channel)),
});
