// The queries of what other Iridiums share with this one over a Link (docs/link.md "共享";
// shared.tsx draws it), apart so that the page fetches the list ahead without the window's code.
import { api, queryClient } from "./api/client";
import type { Shared } from "./api/types.gen";
import { keptQuery } from "./data";

/** What each Iridium linked here shares with this one (GET internal/shared), kept in this browser
 *  too: drawn at once from the copy kept, asked afresh all the same. */
export const sharedQ = { queryKey: ["shared"], staleTime: 30_000, ...keptQuery<Shared[]>("shared", api.shared) };
/** The newest page of channel id that Iridium app shares. */
export const sharedPageQ = (app: string, id: string) => ({ queryKey: ["shared", app, id], queryFn: () => api.sharedPage(app, id), staleTime: 15_000, retry: false });

/** The list fetched ahead (nothing again while it is fresh). */
export const sharedAhead = () => void queryClient.prefetchQuery(sharedQ).catch(() => {});
/** A channel's newest page fetched ahead: resolves once it came, or failed. */
export const pageAhead = (app: string, id: string) => queryClient.prefetchQuery(sharedPageQ(app, id)).catch(() => {});
