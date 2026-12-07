// Messages folded (kumo, 2026-11-21): by hand from a message's menu (折叠, 展开), kept in this
// browser per channel; none of themselves (kumo, 2026-12-07). A message is "m<number>", a row of
// an agent's own record "b<at>".
import { createContext, useSyncExternalStore } from "react";
import { keep, kept } from "../ui";

type Way = "folded" | "open";
const KEY = (scope: string) => `folds:${scope}`;
/** How many messages a channel keeps the way of, the latest set. */
const KEEP = 400;
const ways = new Map<string, Record<string, Way>>();
const subs = new Set<() => void>();

function load(scope: string): Record<string, Way> {
  let w = ways.get(scope);
  if (w) return w;
  try {
    w = JSON.parse(kept(KEY(scope)) ?? "{}") as Record<string, Way>;
  } catch {
    w = {};
  }
  ways.set(scope, w);
  return w;
}

/** How message id of scope was last set by hand; none: as it comes of itself. */
export const foldOf = (scope: string, id: string): Way | undefined => load(scope)[id];

/** Message id of scope folded or opened by hand. */
export function setFold(scope: string, id: string, folded: boolean) {
  const w = { ...load(scope) };
  delete w[id]; // the latest set last: the oldest go first past KEEP
  w[id] = folded ? "folded" : "open";
  const ids = Object.keys(w);
  for (const k of ids.slice(0, Math.max(0, ids.length - KEEP))) delete w[k];
  ways.set(scope, w);
  keep(KEY(scope), JSON.stringify(w));
  for (const f of subs) f();
}

const subscribe = (f: () => void) => (subs.add(f), () => void subs.delete(f));

/** Fold is a message's way: folded or not, and the way to set it by hand. */
export type Fold = { folded: boolean; set: (folded: boolean) => void };

/** Message id of scope: folded as set by hand. */
export function useFold(scope: string, id: string): Fold {
  const way = useSyncExternalStore(subscribe, () => foldOf(scope, id));
  return { folded: way === "folded", set: (f) => setFold(scope, id, f) };
}

/** The fold of the message a menu (copyable.tsx) is on: its 折叠 or 展开. A menu inside it (a
 *  file's) has none. */
export const FoldMenu = createContext<Fold | null>(null);
