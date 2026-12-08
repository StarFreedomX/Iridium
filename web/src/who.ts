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

/** The session of this Iridium's that x names: an agent's here; none for anyone else, an agent of
 *  a node's among them (its session is there: no route here takes it). */
export function localSession(x: Placed, at?: Nodes): string | undefined {
  const w = who(x, at);
  return w.kind === "agent" && !w.node ? w.session : undefined;
}

/** An agent's member id as it is here, of its session and node: "agent:<session>", a node's
 *  "<node>/agent:<session>". */
export const agentID = (a: { session: string; node?: string }) => (a.node ? `${a.node}/${AGENT}${a.session}` : `${AGENT}${a.session}`);
