// The agent kinds a channel can use here and on linked Iridiums.
import type { Agent, AgentInfo, App, Apps, Login } from "./api/types.gen";
import { isComputer } from "./data";
import { isSeat } from "./chat/channel/setup";
import { AGENTS } from "./ui";

/** A shared login named for a harness offers that kind of agent. */
export const farKind = (l: Login) => (AGENTS.includes(l.id as Agent) ? (l.id as Agent) : undefined);

/** What app (another Iridium) shares here that may be added: approved, no seat of the old way. */
export const farShared = (app: App, logins: Login[]) => logins.filter((l) => l.app === app.id && (app.shares ?? []).includes(l.id) && (l.approvedAt || 0) > 0 && !isSeat(l.id));

/** The shared logins that offer agent kinds, in the order the invite panel shows them. */
export const sharedKinds = (app: App, logins: Login[]) =>
  farShared(app, logins).filter((l): l is Login & { id: Agent } => !!farKind(l));

/** For a remote channel, useAppsAt has already checked the channel host's grant.
 *  Local Bash access is independent of what the host offers through its peers. */
export const invitePeers = (d: Apps | null | undefined, full: boolean, far: boolean) =>
  (d?.apps ?? []).filter((a) => (far || full || a.linkGrant) && !isComputer(a) && a.type === "iridium" && sharedKinds(a, d?.logins ?? []).length > 0);

/** The hand and invitation menu use the same view of the channel's available harnesses. */
export function availableAgents(info: AgentInfo[] | null | undefined, apps?: Apps | null, full = true, far = false) {
  const peers = invitePeers(apps, full, far);
  const kinds = AGENTS.filter((k) => info?.some((a) => a.agent === k && !a.missing && !a.denied));
  const farNodes = peers
    .filter((a) => a.type === "iridium" && a.online && a.far)
    .map((app) => ({ app, kinds: sharedKinds(app, apps?.logins ?? []).map((l) => l.id) }));
  // Wait for both catalogues before hiding the invite action.
  const noAgents = !full && info !== undefined && apps !== undefined && kinds.length === 0 && peers.length === 0;
  return { kinds, farNodes, peers, noAgents };
}
