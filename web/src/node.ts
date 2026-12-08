// Where a thing is (docs/node.md "目标"): this Iridium, or a node, another Iridium linked here. A
// node is its app here (type iridium): its agents and users are that app's logins
// ("<app>/<login>"), its channels and groups here "<app>/<ID>", a session it runs for this one
// carries its app's ID (Session.node). The one place that reads it (nodeOf): when the server marks
// what it brings from a node (Satori's _data.node), only this changes.
import type { App } from "./api/types.gen";

/** The app type a node is here (docs/link.md: a Link is the other's Satori app). */
export const NODE_TYPE = "iridium";

/** A node as a face's badge and a card show it: its app's ID, name and face (none: Iridium's
 *  mark, ui.tsx PeerFace), and whether it is connected now. */
export type NodeInfo = { id: string; name: string; face?: string; online: boolean };

/** What may say where it is: an ID ("<app>/<login>", "<app>/<channel>"), or a row with its node
 *  (a session, a channel's member, a Satori user, channel or guild) or with its ID. */
export type Placed = string | { node?: string | null; _data?: { node?: string } | null; member?: string; id?: string | number } | null | undefined;

/** The node x is on, by its app's ID; undefined: this Iridium. A row's own word first (_data.node,
 *  node), else its ID "<app>/…" whose app is a node (its logins, its channels and groups). An
 *  agent's member ID ("agent:<session>") says nothing by itself: its session's row does
 *  (nodebadge.tsx useNode). */
export function nodeOf(x: Placed, apps?: readonly Pick<App, "id" | "type">[]): string | undefined {
  if (!x) return undefined;
  if (typeof x === "object") return x._data?.node || x.node || nodeOf(x.member ?? (typeof x.id === "string" ? x.id : undefined), apps);
  const i = x.indexOf("/");
  if (i <= 0) return undefined;
  const app = x.slice(0, i);
  return apps?.some((a) => a.id === app && a.type === NODE_TYPE) ? app : undefined;
}

/** Node id as the apps have it; one not among them (gone, not listed yet): its ID as its name,
 *  no face, not connected. */
export function nodeIn(id: string, apps?: readonly Pick<App, "id" | "name" | "avatar" | "online">[]): NodeInfo {
  const a = apps?.find((x) => x.id === id);
  return { id, name: a?.name || id, face: a?.avatar || undefined, online: !!a?.online };
}

/** A channel or group of a node, by its ID here ("<node>/<ID>", docs/node.md "目标"); this
 *  Iridium's own channels have no slash in theirs. */
export const isFar = (id: string | null | undefined) => !!id && id.indexOf("/") > 0;

/** A node's badge across, on a face size across. */
export const badgeSize = (face: number) => Math.max(8, Math.round(face * 0.45));
