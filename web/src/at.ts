// Whose settings this page is of (docs/link.md "管对方的设置"). server.html?node=<node> is the
// settings page of a linked Iridium, in a frame of its own over this one's (serverswitch.tsx): every
// request of it is that Iridium's, asked through this one as this login, never one of this one's.
// The page of its own is what keeps the two apart: no state, cache or request of one is the other's.

/** The linked Iridium this page is the settings of; "" this Iridium's own page. */
export const AT = (() => {
  if (typeof location === "undefined" || location.pathname !== "/server.html") return "";
  const node = new URLSearchParams(location.search).get("node") ?? "";
  return /^[a-z2-7]{16}$/.test(node) ? node : "";
})();

/** This page is another Iridium's settings. */
export const FAR = AT !== "";

const INTERNAL = "/v1/internal/";

/** Where url of that Iridium is asked here (internal/nodes/{node}/settings/{path}); as it is on this
 *  Iridium's own page. Not of the internal API: it throws, never sent to this one. */
export function atURL(url: string, node = AT): string {
  if (!node || !url.startsWith("/v1/")) return url;
  if (!url.startsWith(INTERNAL)) throw new Error(`not of the settings: ${url}`);
  return `${INTERNAL}nodes/${node}/settings/${url.slice(INTERNAL.length)}`;
}

/** What the frame tells the page it is in: drawn, another server picked (node "": this one's own
 *  settings; tab: at which page), or shut. from: its AT. By that the page knows it, not by the
 *  message's source: in WebKit a postMessage made in tail position has the parent as its source. */
export type FrameWord = { ir: "server"; from: string; ready?: true; close?: true; pick?: { node: string; tab?: string } };
export const tellPage = (w: Omit<FrameWord, "ir" | "from">) => window.parent.postMessage({ ir: "server", from: AT, ...w } satisfies FrameWord, location.origin);
