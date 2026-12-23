// Whose settings a part of the page shows (docs/link.md "管对方的设置"): this Iridium's, or a linked
// one's (server.tsx ServerScope). What is drawn in it, its answers, its carried states and what it
// asks are that one's; no answer of one is another's.
import { createContext, use } from "react";

/** The linked Iridium's node ID; "" this one. */
export const ServerCtx = createContext("");
export const useServer = () => use(ServerCtx);
/** The computer whose settings they are, by its app's ID: one with no Iridium of its own to ask, told
 *  by this one; "" none (serverswitch.tsx). */
export const ComputerCtx = createContext("");
/** This part is another Iridium's settings. */
export const useFar = () => use(ServerCtx) !== "";

const INTERNAL = "/v1/internal/";

/** Where url of server node is asked here (internal/nodes/{node}/settings/{path}); this Iridium's
 *  own as it is. Not of the internal API: it throws, never sent to this one. */
export function atURL(url: string, node: string): string {
  if (!node) return url;
  if (!url.startsWith(INTERNAL)) throw new Error(`not of the settings: ${url}`);
  return `${INTERNAL}nodes/${node}/settings/${url.slice(INTERNAL.length)}`;
}

/** A carried state's key (store.ts) at server node. */
export const carriedAt = (node: string, key: string) => (node ? `${node}@${key}` : key);
