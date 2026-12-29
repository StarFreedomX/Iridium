// Agent colours are assigned by the hosting node. Local rows take precedence
// over cached state. For a linked agent use the hosting node's state.
import type { Color, SessionState } from "./api/types.gen";
import { useCarriedPick, useRowField } from "./store";
import { isAgent, localSession, recordID, recordOf } from "./who";

export function useAgentColor(a: { session: string; member: string; node?: string; person?: boolean } | undefined): Color | undefined {
  const here = a && !a.person ? localSession(a) : undefined;
  const color = useRowField(here, (row) => row && (row.color ?? ""));
  const id = a && !a.person ? (here ?? (a.member && isAgent(a.member) ? recordOf(a) : a.node && a.session ? recordID(a.session, a.node) : null)) : null;
  return useCarriedPick<SessionState, Color | undefined>(id ? "session:" + id : null, (st) => (color !== undefined && !st?.node ? color : st?.color) || undefined);
}
