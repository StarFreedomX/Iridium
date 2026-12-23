// The inbox's requests of no row (an app's pairing, a secret, a Link): the page's own, so that they
// are those of now where the sidebar is not drawn. A phone draws it only in its sheet's list (#197).
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { queryClient } from "../src/api/client";
import type { Need, Session } from "../src/api/types.gen";
import { InboxList, useKeepLoose } from "../src/sidebar";
import { setCarried, useConfirms } from "../src/store";
import { buildTree } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const need = (id: string, extra: Partial<Need> = {}): Need => ({ id, kind: "link_confirm", name: `peer-${id}`, asker: "x", createdAt: 1, expiresAt: 9e15, ...extra });
const ask = (...pending: Need[]) => act(() => setCarried("needs", { pending }));
const row: Session = { id: "s1", agent: "claude", cwd: "/w", status: "idle", hosted: true, live: true, updatedAt: 1, workspace: 1, channel: true };
const tree = buildTree([row], [{ id: 1, name: "g", path: "/w" }], "none", 0, new Map());

/** The page with its sheet on the inbox: no Sidebar anywhere. */
function Page({ inbox }: { inbox: boolean }) {
  useKeepLoose(useConfirms(), tree);
  return inbox ? <InboxList sheet selected="" onSelect={() => {}} onConfirm={() => {}} chatCode={() => {}} close={() => {}} /> : null;
}

let host: HTMLElement;
let root: Root;
const draw = (inbox: boolean) => act(() => root.render(<QueryClientProvider client={queryClient}><Tooltip.Provider><Page inbox={inbox} /></Tooltip.Provider></QueryClientProvider>));
const shown = () => [...host.querySelectorAll("[data-flip^='in:c:']")].map((e) => e.getAttribute("data-flip")!.slice(5));

beforeEach(() => {
  host = document.body.appendChild(document.createElement("div"));
  root = createRoot(host);
  setCarried("list", [row]);
  setCarried("side", { needs: [], done: [], running: [], favs: [], asks: 0 });
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
  for (const k of ["needs", "list", "side"]) setCarried(k, undefined);
});

test("a request made before the inbox is opened is there as it opens, the sidebar never drawn", () => {
  draw(false);
  ask(need("a"));
  draw(true);
  expect(shown()).toEqual(["a"]);
});

test("while it is open, one answered elsewhere goes and a new one comes", () => {
  ask(need("a"));
  draw(true);
  expect(shown()).toEqual(["a"]);
  ask(need("b"));
  expect(shown()).toEqual(["b"]);
  ask();
  expect(shown()).toEqual([]);
});

test("one of a session with a row here is that row's, not a request of its own", () => {
  ask(need("a", { session: "s1" }), need("b", { session: "gone" }));
  draw(true);
  expect(shown()).toEqual(["b"]);
});
