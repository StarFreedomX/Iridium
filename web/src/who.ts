// Who an id is (docs/link.md "重新设计"): the one place the page reads a Satori user's or a
// channel member's id for what it names, so that one of another Iridium's is what it is at home,
// drawn and handled as this one's own are (kumo, 2026-12-08: Kaede of another Iridium was drawn as
// a person). An id here is the id at its own Iridium, behind its node's app ID where it is a
// node's ("<node>/<id>"); which node, the row's own word says (_data.node, node), never a slash
// (an app's login is "<app>/<login>" here too): node.ts nodeOf.
import { SystemID, WebApp } from "./api/types.gen";
import { nodeOf, type Nodes, type Placed } from "./node";

/** What an id names: an agent (a session at its Iridium), a person (a login of the pages,
 *  ir_web), an app's login (or an app whole: login "*"), a command of a channel (script), or
 *  Iridium itself (system). */
export type WhoKind = "agent" | "person" | "app" | "script" | "system";

/** Who an id is. id: as it is here; local: as its own Iridium has it; node: the node it is of
 *  (its app's ID here), none for this Iridium's; session: an agent's, at its own Iridium; app,
 *  login: a login's (a person's app is ir_web; a bare id, a login alone); script: a command's
 *  name. */
export type Who = { kind: WhoKind; id: string; local: string; node?: string; session?: string; app?: string; login?: string; script?: string };

const AGENT = "agent:";
const SCRIPT = "script:";

/** Who x is: an id, or a row with its id (a Satori user, a channel's member) and its node. at:
 *  what says the node of an id that carries no word of its own (nodeOf). */
export function who(x: Placed, at?: Nodes): Who {
  const id = typeof x === "string" ? x : (x?.member ?? (typeof x?.id === "string" ? x.id : "")) || "";
  const node = nodeOf(x, at);
  const local = node && id.startsWith(`${node}/`) ? id.slice(node.length + 1) : id;
  return { ...kindOf(local), id, local, ...(node ? { node } : {}) };
}

function kindOf(local: string): Pick<Who, "kind" | "session" | "app" | "login" | "script"> {
  if (!local || local === SystemID || local === "iridium") return { kind: "system" };
  if (local.startsWith(AGENT)) return { kind: "agent", session: local.slice(AGENT.length) };
  if (local.startsWith(SCRIPT)) return { kind: "script", script: local.slice(SCRIPT.length) };
  const i = local.indexOf("/");
  if (i < 0) return { kind: "person", login: local };
  const app = local.slice(0, i);
  const login = local.slice(i + 1);
  return { kind: app === WebApp && login !== "*" ? "person" : "app", app, login };
}

/** The session of this Iridium's that x names: an agent's here (one a node runs for this one too:
 *  its id is this one's, "agent:<session>", its row's node only where it runs); none for anyone
 *  else, an agent of a node's among them ("<node>/agent:<session>": its session is there, no route
 *  here takes it). */
export function localSession(x: Placed, at?: Nodes): string | undefined {
  const w = who(x, at);
  return w.kind === "agent" && (!w.node || w.id === w.local) ? w.session : undefined;
}

/** What may be done here with an agent (kumo, 2026-12-08: a node's agent is drawn by the same code
 *  as one of this Iridium's, these off): its record opened, its turn stopped, its model and mode
 *  set, its profile edited or kept as a role, its asks answered, its work's line opened (its steps
 *  read from its record), its lamp, context and quota (its state read), its usage opened. */
export type Can = { record: boolean; stop: boolean; model: boolean; edit: boolean; ask: boolean; open: boolean; lamp: boolean; usage: boolean };
/** All of it: a session of this Iridium's. */
export const CAN_ALL: Can = { record: true, stop: true, model: true, edit: true, ask: true, open: true, lamp: true, usage: true };
/** None of it. */
export const CAN_NONE: Can = { record: false, stop: false, model: false, edit: false, ask: false, open: false, lamp: false, usage: false };
/** An agent of a node's (its session there), what its node gives one of this Iridium's people of
 *  it, by "<node>/<session>" (recordID; docs/link.md "谁"; kumo, 2026-12-08: 远端和本地一样): its
 *  work's line opened and its record's window (上下文), read from its record; its state read (its
 *  lamp, context ring, quota bars: chats.ts nodeStateAhead); what one of its channel's people
 *  does to it there, done there as this one's login: its turn
 *  stopped, its model and effort set, its asks of one's own turns answered, its profile edited
 *  (edit.tsx, by recordID: its card, what wakes it, its memories, kept as a role). Its usage is
 *  its node's. */
export const CAN_NODE: Can = { ...CAN_NONE, open: true, lamp: true, record: true, stop: true, model: true, edit: true, ask: true };
/** What may be done here with the agent x names: all of it where its session is this Iridium's
 *  (localSession), a node's agent's line opened (CAN_NODE), none else. */
export const canOf = (x: Placed, at?: Nodes): Can => {
  if (localSession(x, at) !== undefined) return CAN_ALL;
  const w = who(x, at);
  return w.kind === "agent" && w.node ? CAN_NODE : CAN_NONE;
};

/** Where an agent's record is read here, of its session (as its own Iridium has it) and node:
 *  the session's id, a node's "<node>/<session>" (block.list and block.get go there). */
export const recordID = (session: string, node?: string) => (node ? `${node}/${session}` : session);

/** An agent's member id as it is here, of its session and node: "agent:<session>", a node's
 *  "<node>/agent:<session>". */
export const agentID = (a: { session: string; node?: string }) => (a.node ? `${a.node}/${AGENT}${a.session}` : `${AGENT}${a.session}`);

/** The member id of the agent whose record is rec (recordID): "agent:<session>", a node's
 *  "<node>/agent:<session>". */
export const agentOfRecord = (rec: string) => {
  const i = rec.lastIndexOf("/");
  return agentID(i < 0 ? { session: rec } : { session: rec.slice(i + 1), node: rec.slice(0, i) });
};
