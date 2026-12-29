// The list's changes made here (docs/前端设计规范.md "侧栏状态与变更", kumo, 2026-11-26): drawn at
// once, and kept over every list the stream brings till that list has them: one the server made
// before the change (on its way as it was sent) does not draw the row back as it was, then
// changed again. Undone, and said, only if the server refused it. A row being made (the "+")
// stands in its place at once, under the id it will have once the server has made it.
import { api, currentMemberID } from "./api/client";
import type { ChannelNeed, NodeRows, Session, SessionPatch, Side, SideRow } from "./api/types.gen";
import { sortList } from "./reorder";
import { isFar } from "./node";
import { getCarried, setCarried } from "./store";
import { oneID } from "./who";

type Change = {
  /** The rows changed, and how. */
  ids: Set<string>;
  patch: Partial<Session>;
  /** Person member ID (canonical oneID) whose reply drops only itself from scoped channel needs. */
  answerBy?: string;
  /** A row standing in for one being made, till the list has it; before: the rows listed as it
   *  began (a row of its folder not among them, listed before its id is known, is it). */
  add?: Session;
  before?: Set<string>;
  /** Sent and taken by the server: dropped once a list has it (or after LATE). */
  done: boolean;
};

/** Drop member (and any unscoped need) from s's channel need marks; returns s unchanged when not targeted. */
export function dropMemberNeed(s: Session, member: string): Session {
  if (!s.needs) return s;
  const who = member ? oneID(member) : "";
  const all: ChannelNeed[] = [
    {
      needs: s.needs,
      ...(s.needsFor ? { needsFor: s.needsFor } : {}),
      ...(s.needsNames ? { needsNames: s.needsNames } : {}),
    },
    ...(s.needsMore ?? []),
  ];
  let changed = false;
  const kept: ChannelNeed[] = [];
  for (const n of all) {
    if (!n.needsFor?.length) {
      changed = true;
      continue;
    }
    if (!who) {
      kept.push(n);
      continue;
    }
    const hasNames = n.needsNames?.length === n.needsFor.length;
    const nextFor: string[] = [];
    const nextNames: string[] = [];
    let hit = false;
    for (let i = 0; i < n.needsFor.length; i++) {
      const f = n.needsFor[i]!;
      if (oneID(f) === who) {
        hit = true;
      } else {
        nextFor.push(f);
        if (hasNames) nextNames.push(n.needsNames![i]!);
      }
    }
    if (!hit) {
      kept.push(n);
      continue;
    }
    changed = true;
    if (nextFor.length > 0) {
      kept.push({
        needs: n.needs,
        needsFor: nextFor,
        ...(hasNames ? { needsNames: nextNames } : n.needsNames ? { needsNames: n.needsNames } : {}),
      });
    }
  }
  if (!changed) return s;
  if (!kept.length) {
    return { ...s, needs: "", needsFor: undefined, needsNames: undefined, needsMore: undefined };
  }
  const [first, ...rest] = kept;
  return {
    ...s,
    needs: first!.needs,
    needsFor: first!.needsFor,
    needsNames: first!.needsNames,
    needsMore: rest.length ? rest : undefined,
  };
}

/** How long a change taken by the server is drawn over lists that do not have it yet, at most. */
export const LATE = 10_000;
/** The id a row being made stands under till the server says its own. */
export const MAKING = "making:";

const changes = new Set<Change>();
const listeners = new Set<() => void>();
let version = 0;
/** The list as the server last gave it. */
let server: Session[] | undefined;
/** The remote node rows as the server last gave them over the stream. */
let serverNodes: NodeRows | undefined;
/** The side inbox/favorites snapshot as the server last gave it over the stream. */
let serverSide: Side | undefined;

/** Subscribe to pending change updates (used by fallback remote-row readers). */
export function onPending(fn: () => void): () => void {
  listeners.add(fn);
  return () => void listeners.delete(fn);
}

/** Monotonic counter bumped on every pending overlay mutation. */
export const pendingVersion = () => version;

/** list with the changes made here over it. */
function over(list: Session[]): Session[] {
  if (!changes.size) return list;
  let out = list;
  let moved = false;
  for (const c of changes) {
    if (c.add && !out.some((s) => s.id === c.add!.id || isIt(c, s))) (out = [c.add, ...out]), (moved = true);
    if (c.ids.size) {
      out = out.map((s) =>
        !c.ids.has(s.id) ? s : c.answerBy !== undefined ? dropMemberNeed(s, c.answerBy) : { ...s, ...c.patch },
      );
    }
    if ("order" in c.patch || "pinned" in c.patch) moved = true;
  }
  // Sorted again as the server sorts it, where a row moved or came.
  return moved ? sortList(out) : out;
}

/** Remote node rows with the remote channel changes made here drawn over them. */
export function overNodeRows(nr: NodeRows): NodeRows {
  if (!changes.size || !nr.channels.length) return nr;
  let touched = false;
  let channels = nr.channels;
  for (const c of changes) {
    if (!c.ids.size) continue;
    let hit = false;
    for (const s of channels) {
      if (c.ids.has(s.id)) {
        hit = true;
        break;
      }
    }
    if (!hit) continue;
    touched = true;
    channels = channels.map((s) =>
      !c.ids.has(s.id) ? s : c.answerBy !== undefined ? dropMemberNeed(s, c.answerBy) : { ...s, ...c.patch },
    );
  }
  return touched ? { ...nr, channels } : nr;
}

/** Side inbox/favorites with pending channel need clears drawn over it. */
export function overSide(side: Side): Side {
  if (!changes.size) return side;
  const clearedAll = new Set<string>();
  const answeredMe = new Map<string, Session | undefined>();
  const me = currentMemberID() ? oneID(currentMemberID()) : "";
  const curRows = baseList();
  for (const c of changes) {
    if ("needs" in c.patch && none(c.patch.needs) === undefined) {
      for (const id of c.ids) clearedAll.add(id);
    } else if (c.answerBy !== undefined && (!me || !c.answerBy || me === c.answerBy)) {
      for (const id of c.ids) {
        const cur = curRows?.find((s) => s.id === id) ?? baseNodes()?.channels.find((s) => s.id === id);
        answeredMe.set(id, cur ? dropMemberNeed(cur, c.answerBy) : undefined);
      }
    }
  }
  if (!clearedAll.size && !answeredMe.size) return side;
  const hasReq = new Set((side.requests ?? []).map((q) => q.channel).filter(Boolean));
  let touched = false;
  const strip = (rows: SideRow[]): SideRow[] => {
    if (!rows.length) return rows;
    let changed = false;
    const out = rows.map((r) => {
      if (clearedAll.has(r.id)) {
        if (!r.needs) return r;
        changed = true;
        const next: SideRow = { ...r, needs: undefined, needsNames: undefined, needsMe: undefined };
        if (next.lamp === "waiting" && !hasReq.has(r.id)) next.lamp = "idle";
        return next;
      }
      if (!answeredMe.has(r.id) || !r.needs) return r;
      const after = answeredMe.get(r.id);
      const stillNeeds = after?.needs || undefined;
      const stillNames = stillNeeds ? after?.needsNames : undefined;
      const nextLamp = r.lamp === "waiting" && r.needsMe !== false && !hasReq.has(r.id) ? "idle" : r.lamp;
      if (r.needs === stillNeeds && r.lamp === nextLamp && !r.needsMe) return r;
      changed = true;
      return { ...r, needs: stillNeeds, needsNames: stillNames, needsMe: undefined, lamp: nextLamp };
    });
    if (changed) touched = true;
    return changed ? out : rows;
  };
  let needs = side.needs;
  if (needs?.length) {
    let changed = false;
    const out: SideRow[] = [];
    for (const r of needs) {
      if (clearedAll.has(r.id) && r.needs) {
        changed = true;
        if (r.at === "me" || hasReq.has(r.id)) {
          out.push({ ...r, needs: undefined, needsNames: undefined, needsMe: undefined, asked: hasReq.has(r.id) || undefined, lamp: hasReq.has(r.id) ? r.lamp : "idle" });
        }
        continue;
      }
      if (answeredMe.has(r.id) && r.needs && r.needsMe !== false) {
        changed = true;
        const after = answeredMe.get(r.id);
        const stillNeeds = after?.needs || undefined;
        if (r.at === "me" || hasReq.has(r.id)) {
          out.push({
            ...r,
            needs: stillNeeds,
            needsNames: stillNeeds ? after?.needsNames : undefined,
            needsMe: undefined,
            asked: hasReq.has(r.id) || undefined,
            lamp: hasReq.has(r.id) ? r.lamp : "idle",
          });
        }
        continue;
      }
      out.push(r);
    }
    if (changed) {
      touched = true;
      needs = out;
    }
  }
  const favs = strip(side.favs);
  const done = strip(side.done);
  const running = strip(side.running);
  const unread = side.unread ? strip(side.unread) : side.unread;
  return touched ? { ...side, needs, favs, done, running, unread } : side;
}

/** Whether s is the row c stands in for, listed (the list may come before the answer that names
 *  it): new since c began, a channel, in its folder. */
const isIt = (c: Change, s: Session) => !!c.before && c.add!.id.startsWith(MAKING) && !c.before.has(s.id) && !!s.channel && (!c.add!.cwd && c.add!.workspace ? s.workspace === c.add!.workspace : s.cwd === c.add!.cwd) && (s.computer ?? "") === (c.add!.computer ?? "");

/** Whether list has the patched state for every id in ids (or the row is gone, e.g. archived). */
function hasIds(list: Session[], ids: string[], c: Change): boolean {
  return ids.every((id) => {
    const s = list.find((x) => x.id === id);
    if (!s) return true;
    if (c.answerBy !== undefined) return dropMemberNeed(s, c.answerBy) === s;
    return Object.entries(c.patch).every(([k, v]) => none(s[k as keyof Session]) === none(v));
  });
}

/** Whether c has landed in the latest server snapshot(s) covering its target rows. */
function sideSettled(side: Side, ids: string[], c: Change): boolean {
  if (c.answerBy !== undefined) {
    const me = currentMemberID() ? oneID(currentMemberID()) : "";
    if (me && c.answerBy && me !== c.answerBy) return true;
    return !side.needs?.some((r) => ids.includes(r.id) && !!r.needs && r.needsMe !== false);
  }
  if (!("needs" in c.patch) || none(c.patch.needs) !== undefined) return true;
  const hasNeed = (rows?: SideRow[]) => !!rows?.some((r) => ids.includes(r.id) && !!r.needs);
  return !hasNeed(side.needs) && !hasNeed(side.favs) && !hasNeed(side.done) && !hasNeed(side.running) && !hasNeed(side.unread);
}

function settledIn(c: Change): boolean {
  if (c.add) return !!server && server.some((s) => s.id === c.add!.id);
  const localIds: string[] = [];
  const farIds: string[] = [];
  for (const id of c.ids) (isFar(id) ? farIds : localIds).push(id);
  if (localIds.length && (!server || !hasIds(server, localIds, c))) return false;
  if (localIds.length && serverSide && !sideSettled(serverSide, localIds, c)) return false;
  if (farIds.length && (!serverNodes || !hasIds(serverNodes.channels, farIds, c))) return false;
  return localIds.length > 0 || farIds.length > 0;
}

/** A field's value as the server says it: "", false and nothing are all its absence. */
const none = (v: unknown) => (v === "" || v === false || v == null ? undefined : v);

const baseList = () => server ?? getCarried<Session[]>("list")?.filter((s) => !s.id.startsWith(MAKING));
const baseNodes = () => serverNodes ?? getCarried<NodeRows>("noderows");
const baseSide = () => serverSide ?? getCarried<Side>("side");

const redraw = () => {
  version++;
  const base = baseList();
  if (base) setCarried("list", over(base));
  const nodes = baseNodes();
  if (nodes) setCarried("noderows", overNodeRows(nodes));
  const side = baseSide();
  if (side) setCarried("side", overSide(side));
  listeners.forEach((f) => f());
};

/** The list the stream brought: the changes it has dropped, the rest drawn over it. */
export function fromServer(list: Session[]): Session[] {
  server = list;
  for (const c of changes) if (c.done && settledIn(c)) changes.delete(c);
  return over(list);
}

/** The remote node rows the stream brought: settled remote changes dropped, pending ones kept over it. */
export function fromServerNodeRows(nr: NodeRows): NodeRows {
  const norm: NodeRows = {
    guilds: nr.guilds ?? [],
    channels: nr.channels ?? [],
    ...(nr.nodes ? { nodes: nr.nodes } : {}),
  };
  serverNodes = norm;
  for (const c of changes) if (c.done && settledIn(c)) changes.delete(c);
  return overNodeRows(norm);
}

/** The side inbox/favorites snapshot the stream brought: settled need clears dropped, pending kept. */
export function fromServerSide(side: Side): Side {
  serverSide = side;
  for (const c of changes) if (c.done && settledIn(c)) changes.delete(c);
  return overSide(side);
}

function settle(c: Change) {
  c.done = true;
  if (settledIn(c)) changes.delete(c);
  else setTimeout(() => changes.delete(c) && redraw(), LATE);
  redraw();
}

/** Rows ids changed as patch says, drawn so at once; send tells the server. Refused: drawn back
 *  as they were, and the error thrown on (the caller says it). */
export async function change<T>(ids: string | string[], patch: Partial<Session>, send: () => Promise<T>): Promise<T> {
  const c: Change = { ids: new Set([ids].flat()), patch, done: false };
  changes.add(c);
  redraw();
  try {
    const out = await send();
    settle(c);
    return out;
  } catch (e) {
    changes.delete(c);
    redraw();
    throw e;
  }
}

/** Rows ids patched (archived, restored, pinned, renamed, tagged, moved): drawn so at once, each
 *  told the server (SessionPatch; a channel's by channel.update, a session's by its own route),
 *  as change. */
export const patchSessions = (ids: string | string[], patch: SessionPatch & Partial<Session>) =>
  change(ids, patch as Partial<Session>, () => {
    const rows = server ?? getCarried<Session[]>("list") ?? [];
    // A node's channel (node.ts isFar): channel.update, done there.
    return Promise.all([ids].flat().map((id) => api.patch(id, patch, isFar(id) || !!rows.find((s) => s.id === id)?.channel)));
  });

// Moving a channel also changes its default folder. Preview both together, but never
// send cwd: an explicit directory change would move existing agents as well.
export function moveChannel(s: Session, w: { id: number; root: string; machine?: string }, position: Pick<SessionPatch, "pinned" | "order">) {
  const patch = { workspace: w.id, ...position };
  const preview = !s.computer && !w.machine && w.root ? { ...patch, cwd: w.root } : patch;
  return change(s.id, preview, () => api.patch(s.id, patch, true));
}

const CLEAR_NEED: Partial<Session> = { needs: "", needsFor: undefined, needsNames: undefined, needsMore: undefined };

/** Clear a channel's need-user mark optimistically across list, noderows, and side inbox. */
export const clearChannelNeed = (id: string) => change(id, CLEAR_NEED, () => api.patchChannel(id, { need: "" }));

/** Optimistically drop the speaking member from a channel's need-user marks while sending a reply;
 *  touches nothing when the speaker is not among the wait targets; rolls back if keep(out) is false
 *  or send fails. */
export async function optimisticClearNeed<T>(
  id: string,
  send: () => Promise<T>,
  keep?: (out: T) => boolean,
  member = currentMemberID(),
): Promise<T> {
  const who = member ? oneID(member) : "";
  const cur = baseList()?.find((s) => s.id === id) ?? baseNodes()?.channels.find((s) => s.id === id);
  if (!cur || dropMemberNeed(cur, who) === cur) return send();
  const c: Change = { ids: new Set([id]), patch: {}, answerBy: who, done: false };
  changes.add(c);
  redraw();
  try {
    const out = await send();
    if (keep && !keep(out)) {
      changes.delete(c);
      redraw();
    } else {
      settle(c);
    }
    return out;
  } catch (e) {
    changes.delete(c);
    redraw();
    throw e;
  }
}

let made = 0;
let makingActive = 0;
const bornFrom = new Map<string, string>();

/** Whether a new row is currently being created in flight (making). */
export const isMaking = () => makingActive > 0;
/** Previous temporary flip key ("s:making:N") that settled into flip ("s:<id>"), if any. */
export const wasFlip = (flip: string) => bornFrom.get(flip);

/** Allocate a temporary making id and track in-flight creation across both local and remote rows. */
export function beginMaking() {
  const tempId = `${MAKING}${++made}`;
  makingActive++;
  let ended = false;
  return {
    tempId,
    finish(id: string | null) {
      if (ended) return;
      ended = true;
      makingActive = Math.max(0, makingActive - 1);
      if (id) {
        bornFrom.set(`s:${id}`, `s:${tempId}`);
        if (bornFrom.size > 100) bornFrom.delete(bornFrom.keys().next().value!);
      }
    },
  };
}

/** A row being made (row: what it will look like), standing in the list at once; make makes it
 *  and gives its id (null: not made, said already). Made: the row stands under that id till the
 *  list has it. Not made: gone. */
export async function making(row: Omit<Session, "id">, make: () => Promise<string | null>): Promise<string | null> {
  const was = baseList() ?? [];
  const { tempId, finish } = beginMaking();
  const c: Change = { ids: new Set(), patch: {}, add: { ...row, id: tempId } as Session, before: new Set(was.map((s) => s.id)), done: false };
  changes.add(c);
  redraw();
  let id: string | null = null;
  try {
    id = await make();
  } finally {
    finish(id);
    if (id) {
      c.add = { ...c.add!, id };
      settle(c);
    } else {
      changes.delete(c);
      redraw();
    }
  }
  return id;
}

/** For the tests: nothing pending, no list known. */
export function reset() {
  changes.clear();
  makingActive = 0;
  bornFrom.clear();
  server = undefined;
  serverNodes = undefined;
  serverSide = undefined;
  version = 0;
}
