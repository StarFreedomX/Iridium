// The queries of what other Iridiums share with this one over a Link (docs/link.md "共享";
// shared.tsx draws it), apart so that the page fetches the list ahead without the window's code.
import { api, queryClient } from "./api/client";
import type { Agent, Shared, SharedMessage } from "./api/types.gen";
import { keptQuery } from "./data";

/** What each Iridium linked here shares with this one (GET internal/shared), kept in this browser
 *  too: drawn at once from the copy kept, asked afresh all the same. */
export const sharedQ = { queryKey: ["shared"], staleTime: 30_000, ...keptQuery<Shared[]>("shared", api.shared) };
/** The newest page of channel id that Iridium app shares. */
export const sharedPageQ = (app: string, id: string) => ({ queryKey: ["shared", app, id], queryFn: () => api.sharedPage(app, id), staleTime: 15_000, retry: false });
/** How often the newest page is read again while its window is open: what is answered there shows. */
export const SHARED_POLL = 4_000;

/** Messages a and b as one, by number, oldest first; b's copy of one in both. */
export function mergeShared(a: readonly SharedMessage[], b: readonly SharedMessage[]): SharedMessage[] {
  const by = new Map<number, SharedMessage>();
  for (const m of a) by.set(m.seq, m);
  for (const m of b) by.set(m.seq, m);
  return [...by.values()].sort((x, y) => x.seq - y.seq);
}

/** The names an @ offers in a shared channel: who said something in msgs, each once, the latest
 *  first; agent, its kind (none: a person). */
export function sharedNames(msgs: readonly SharedMessage[]): { name: string; agent?: Agent }[] {
  const seen = new Set<string>();
  const out: { name: string; agent?: Agent }[] = [];
  for (let i = msgs.length - 1; i >= 0; i--) {
    const m = msgs[i]!;
    if (!m.who || seen.has(m.who)) continue;
    seen.add(m.who);
    out.push(m.agent ? { name: m.who, agent: m.agent } : { name: m.who });
  }
  return out;
}

/** The list fetched ahead (nothing again while it is fresh). */
export const sharedAhead = () => void queryClient.prefetchQuery(sharedQ).catch(() => {});
/** A channel's newest page fetched ahead: resolves once it came, or failed. */
export const pageAhead = (app: string, id: string) => queryClient.prefetchQuery(sharedPageQ(app, id)).catch(() => {});
