// What of the settings one sees, and how many of each: the window's list (manage.tsx) and the
// small panel (settings.tsx) by the same.
import { useQuery } from "./api/query";
import type { App } from "./api/types.gen";
import { ofWeb } from "./apps";
import { useServer } from "./at";
import { canUseHost, canUseAll, isComputer, manages as managesApps, secretsQ, useApps, useMe } from "./data";
import { useAppearances, useTemplates } from "./libraries";

/** The computers, the host first: each pairing one of its own (docs/node.md "名字"). */
export function useComputers(): App[] {
  const apps = useApps().data?.apps ?? [];
  return [...apps.filter((a) => a.host), ...apps.filter((a) => !a.host && isComputer(a))];
}

export function useSettingsSight() {
  const server = useServer();
  const me = useMe().data;
  const data = useApps().data;
  const manages = managesApps(me);
  const bash = canUseHost(me);
  // A guest's: its own (kumo, 2026-12-02: a guest has computers of its own too) and those shared
  // with it.
  const computers = useComputers().filter((a) => (a.host ? manages || bash : manages || (!!me?.login && (a.owner?.id === me.login || !!a.users?.includes(me.login)))));
  const logins = manages ? (data?.logins ?? []).filter((l) => ofWeb(l, server)) : [];
  // 凭据: every login of this node in person (its own and those shared with it; docs/access.md).
  const seesSecrets = bash || !!me?.web;
  const secrets = useQuery({ ...secretsQ, enabled: seesSecrets }).data?.secrets;
  const roles = [...useTemplates(), ...useAppearances()];
  const seesRoles = canUseAll(me) || (me?.guilds?.length ?? 0) > 0;
  return { manages, bash, computers, remoteComputers: computers.filter((a) => !a.host), logins, seesSecrets, secrets, roles, seesRoles };
}
