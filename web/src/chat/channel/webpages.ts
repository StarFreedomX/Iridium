import { api } from "../../api/client";
import type { WebPageSignal } from "../../api/types.gen";
import { getCarried } from "../../store";

/** Read only the list ahead. Remember which update was known before asking, so an
 *  update in flight still gets a chance to refresh the result. */
export const webpagesQ = (id: string, init?: RequestInit) => ({
  queryKey: ["webpages", id] as const,
  queryFn: async () => {
    const seenRev = getCarried<WebPageSignal>(`webpages:${id}`)?.rev;
    return { ...(await api.webpages({ channel: id }, init)), seenRev };
  },
  staleTime: 10_000,
});
