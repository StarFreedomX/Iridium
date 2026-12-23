// The list's groups drawn again only as what they show changes (sidebar.tsx Same): a channel opened
// draws the group it is in and the one left, not each of them with its menu, its card and its "+"
// (kumo, 2026-12-23: a third of what a press on a row took on a MacBook Neo). And none left as it
// was: after each change the list is as one drawn anew.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ComponentProps } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { Session } from "../src/api/types.gen";
import { setLang } from "../src/i18n";
import { setCarried } from "../src/store";
import { Sidebar } from "../src/sidebar";
import { buildTree } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
type P = ComponentProps<typeof Sidebar>;
const ses = (id: string, workspace: number, extra: Partial<Session> = {}) =>
  ({ id, title: id, cwd: `/g${workspace}`, updatedAt: 100, agent: "claude", status: "idle", hosted: false, live: false, workspace, channel: true, ...extra }) as Session;
const groups = [1, 2, 3, 4, 5].map((id) => ({ id, name: `group ${id}`, path: `/g${id}` }));
const rows = groups.flatMap((g) => Array.from({ length: 9 }, (_, i) => ses(`c${g.id}-${i}`, g.id, { updatedAt: 100 - i })));
rows.push(...["f-0", "f-1"].map((id) => ses(id, 1, { cwd: "/g1/sub" })));
const treeOf = (l: Session[]) => buildTree(l, groups, "none", 0);

let host: HTMLDivElement, root: Root;
const drawn: string[] = [];
const wsPlus: P["wsPlus"] = (w, el, open) => (drawn.push(w.key.split("/")[0]!), <span data-plus={open}>{el}</span>);
const none = () => {};
const base: P = {
  tree: treeOf(rows), expanded: (k) => k !== "archive" && k !== "w4", toggle: none, more: () => 0, showMore: none, foldBack: none, selected: "c1-0", onSelect: none,
  phone: false, searching: false, search: null, onSearch: none, confirms: [], onConfirm: none, wsPlus, me: null, chatCode: none, panelsCode: none,
};
const page = (p: P) => (
  <QueryClientProvider client={queryClient}>
    <Tooltip.Provider>
      <Sidebar {...p} />
    </Tooltip.Provider>
  </QueryClientProvider>
);
const show = (p: P) => act(async () => root.render(page(p)));
/** The list as it stands: what each row says and is, not the ids its keys go by. */
const text = (n: Node): string =>
  n instanceof Element
    ? `<${n.tagName}${[...n.attributes].filter((a) => !/^(id|style|aria-(controls|describedby|labelledby))$/.test(a.name)).map((a) => ` ${a.name}="${a.value}"`).sort().join("")}>${[...n.childNodes].map(text).join("")}`
    : (n.textContent ?? "");
const html = (el: Element) => text(el.querySelector('[role="tree"]')!);

beforeEach(() => {
  setCarried("side", undefined);
  setCarried("list", rows);
  vi.spyOn(api, "favorites").mockResolvedValue({ channels: [] });
  vi.spyOn(api, "apps").mockResolvedValue({ apps: [], logins: [], invites: [] });
  vi.spyOn(api, "workspaces").mockResolvedValue([]);
  vi.spyOn(api, "settings").mockResolvedValue({} as never);
  queryClient.setQueryData(["apps"], { apps: [], logins: [], invites: [] });
  queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, public: false, admin: true, bash: true, usedToday: 0 });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  drawn.length = 0;
});
afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
  setLang("zh");
  setCarried("list", undefined);
  vi.restoreAllMocks();
});

test("a channel opened draws again its group and the one left, no other", async () => {
  await show(base);
  expect(new Set(drawn).size).toBe(5);
  drawn.length = 0;
  await show({ ...base, selected: "c3-1" });
  expect([...new Set(drawn)].sort()).toEqual(["w1", "w3"]);
  expect([...host.querySelectorAll('[role="treeitem"][aria-selected="true"]')].map((e) => e.getAttribute("data-flip"))).toEqual(["s:c3-1"]);
  drawn.length = 0;
  await show({ ...base, selected: "c3-2" });
  expect([...new Set(drawn)]).toEqual(["w3"]);
});

test("after each change the list is as one drawn anew", async () => {
  await show(base);
  let p = base;
  const steps: [string, Partial<P>][] = [
    ["another group's channel", { selected: "c2-3" }],
    ["one folded away, shown under its group", { selected: "c3-8" }],
    ["one of a folded group", { selected: "c4-2" }],
    ["nothing open", { selected: "" }],
    ["one in a folder", { selected: "f-1" }],
    ["its folder folded", { expanded: (k) => k !== "archive" && k !== "w4" && k !== "w1/sub" }],
    ["a group folded", { expanded: (k) => k !== "archive" && k !== "w4" && k !== "w2" }],
    ["more of the folded shown", { more: (k) => (k === "w3" ? 5 : 0) }],
    ["one asked for", { confirms: [{ id: "n1", kind: "command", session: "c1-1" } as never] }],
    ["one renamed, one at work, one gone", { tree: treeOf(rows.filter((s) => s.id !== "c5-0").map((s) => (s.id === "c1-2" ? { ...s, title: "another name" } : s.id === "c3-0" ? { ...s, status: "running" } : s))) }],
    ["and open again", { selected: "c1-2" }],
  ];
  for (const [what, change] of steps) {
    p = { ...p, ...change };
    await show(p);
    const fresh = document.createElement("div");
    document.body.append(fresh);
    const r = createRoot(fresh);
    await act(async () => r.render(page(p)));
    expect(html(host), what).toBe(html(fresh));
    await act(async () => r.unmount());
    fresh.remove();
  }
  await act(async () => setLang("en"));
  await show({ ...p });
  expect(host.querySelector('[role="tree"] button[aria-label^="New"], [role="tree"] button[aria-label*="new" i]')).toBeTruthy();
});
