// 只看自己 (kumo, 2026-12-23): the sidebar's rows cut to one's own, by its key beside the 群组 / 最近
// one, kept on this device alone. Only what is drawn: the whole list is still what the search, the
// unread and the inbox go by, and what one may see is the server's (docs/access.md).
import { useMemo, useRef } from "react";
import { needForMe } from "./ui";
import type { Session } from "./api/types.gen";
import { ownsComputer, useMachines, useMe } from "./data";
import { deviceSetting } from "./devicesetting";
import { useConfirms } from "./store";
import { keptTree, madeByHand, mineTree, type Tree, type WsNode } from "./tree";
import { useNamedIn } from "./unread";
import { oneID, useBinds } from "./who";

export const onlyMine = deviceSetting<"" | "1">("ir.onlyMine", (v) => (v === "1" ? "1" : ""), "");

/** The key's press: on, or off again. */
export const toggleMine = () => onlyMine.set(onlyMine.now() ? "" : "1");

/** t with one's own rows alone while 只看自己 is on: the channels one made or spoke in, those that
 *  name or wait on one, the one open here; the groups with any, or at one's own computer. */
export function useMineTree(t: Tree, open: string | null): Tree {
  const on = onlyMine.use() === "1";
  const me = useMe().data;
  const machines = useMachines();
  const confirms = useConfirms();
  const named = useNamedIn();
  const binds = useBinds();
  const last = useRef<Tree>(undefined);
  return useMemo(() => {
    if (!on || !me) return t;
    const self = oneID(me.id);
    const asked = new Set(confirms.map((c) => c.session));
    // An ask is its agent's session's: the row that carries it (tree.ts member, hung).
    for (const [s, at] of t.member) if (asked.has(s)) asked.add(at);
    for (const [at, ss] of t.hung) if (ss.some((s) => asked.has(s.id))) asked.add(at);
    const mine = (s: Session) =>
      s.id === open || !!s.voices?.some((v) => oneID(v) === self) || asked.has(s.id) || named.includes(s.id) || (!!s.needs && needForMe(s, me.id));
    const own = (w: WsNode) => madeByHand.has(w.id) || (!!w.machine && ownsComputer(me, machines.find((m) => m.id === w.machine)));
    return (last.current = keptTree(last.current, mineTree(t, mine, own)));
  }, [on, t, open, me, machines, confirms, named, binds]);
}
