// 管理 › Iridium's Agent block (kumo, 2026-12-07): a section a kind of agent, all unfolded at first;
// the ones folded by hand stay folded on this browser (manage-agents-folded: the kinds folded).
import { useSyncExternalStore } from "react";
import { keep, kept } from "./ui";

const KEY = "manage-agents-folded";
const subs = new Set<() => void>();

function read(): readonly string[] {
  try {
    const v: unknown = JSON.parse(kept(KEY) ?? "[]");
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === "string") : [];
  } catch {
    return [];
  }
}

let folded = read();

/** Folds or unfolds a kind's section, kept (none folded: nothing kept). */
export function setAgentFolded(agent: string, fold: boolean) {
  if (folded.includes(agent) === fold) return;
  folded = fold ? [...folded, agent] : folded.filter((a) => a !== agent);
  keep(KEY, folded.length ? JSON.stringify(folded) : null);
  for (const f of subs) f();
}

/** The kinds folded. */
export const agentFolds = () => folded;
export const useAgentFolds = () => useSyncExternalStore((f) => (subs.add(f), () => void subs.delete(f)), agentFolds, agentFolds);
