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
import { buildTree, keptTree, type Tree } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
type P = ComponentProps<typeof Sidebar>;
const ses = (id: string, workspace: number, extra: Partial<Session> = {}) =>
  ({ id, title: id, cwd: `/g${workspace}`, updatedAt: 100, agent: "claude", status: "idle", hosted: false, live: false, workspace, channel: true, ...extra }) as Session;
const groups = [1, 2, 3, 4, 5].map((id) => ({ id, name: `group ${id}`, path: `/g${id}` }));
const rows = groups.flatMap((g) => Array.from({ length: 9 }, (_, i) => ses(`c${g.id}-${i}`, g.id, { updatedAt: 100 - i })));
rows.push(...["f-0", "f-1"].map((id) => ses(id, 1, { cwd: "/g1/sub" })));
const treeOf = (l: Session[], ws: Parameters<typeof buildTree>[1] = groups) => buildTree(l, ws, "none", 0);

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
/** The list as it stands: what each row says and is, not the ids its keys go by, nor the lamp an
 *  idle one lets fade. */
const text = (n: Node): string =>
  n instanceof Element && n.matches(".row-lamp") && n.closest('[role="treeitem"]')?.getAttribute("aria-label")?.includes("空闲")
    ? ""
    : n instanceof Element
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

test("a channel that says something draws again its group alone", async () => {
  await show(base);
  drawn.length = 0;
  const said = rows.map((s) => (s.id === "c3-1" ? { ...s, updatedAt: 99.5, title: "said" } : s));
  const tree = keptTree(base.tree, treeOf(said));
  expect(tree.top.map((w) => w === base.tree.top.find((x) => x.key === w.key))).toEqual(groups.map((g) => g.id !== 3));
  await show({ ...base, tree });
  expect([...new Set(drawn)]).toEqual(["w3"]);
  expect(host.querySelector('[data-flip="s:c3-1"]')?.textContent).toContain("said");
  // In a folder: its folder is a new one, another at its side as it was.
  const deep = treeOf([...rows, ses("h-0", 1, { cwd: "/g1/other" })]);
  const next = keptTree(deep, treeOf([...rows.map((s) => (s.id === "f-0" ? { ...s, title: "said" } : s)), deep.top[0]!.rows.flatMap((r) => (r.kind === "folder" ? r.f.sessions : [])).find((s) => s.id === "h-0")!]));
  const folders = (t: Tree) => new Map(t.top[0]!.rows.flatMap((r) => (r.kind === "folder" ? [[r.f.name, r.f] as const] : [])));
  expect(folders(next).get("other")).toBe(folders(deep).get("other"));
  expect(folders(next).get("sub")).not.toBe(folders(deep).get("sub"));
  expect(folders(next).get("sub")!.sessions.map((s) => s.title)).toContain("said");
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
  // Each tree as the page makes it (app.tsx): the groups that did not change the ones they were.
  let list = rows;
  const change = (what: string, to: (l: Session[]) => Session[], ws: Parameters<typeof buildTree>[1] = groups) => {
    list = to(list);
    steps.push([what, { tree: treeOf(list, ws) }]);
  };
  const set = (id: string, x: Partial<Session>) => (l: Session[]) => l.map((s) => (s.id === id ? { ...s, ...x } : s));
  change("all as at first", (l) => l);
  change("one says something and is first", set("c2-4", { updatedAt: 200, title: "said" }));
  change("a subagent at work under one", (l) => [...set("c2-1", { live: true })(l), ses("k1", 2, { subagent: true, parent: "c2-1", channel: false, live: true })]);
  change("it is done", (l) => l.filter((s) => s.id !== "k1"));
  change("one it started waits", (l) => [...l, ses("h1", 3, { channel: false, launcher: "c3-1", status: "waiting" } as Partial<Session>)]);
  change("and waits no more", set("h1", { status: "idle" }));
  change("one moved to another group", set("c1-3", { workspace: 5, cwd: "/g5" }));
  change("one in a folder renamed", set("f-0", { title: "in the folder" }));
  change("one archived", set("c2-0", { archived: true }));
  change("a group in another", (l) => l, groups.map((g) => (g.id === 5 ? { ...g, parent: 3 } : g)));
  change("one in it says something", set("c5-1", { title: "said there" }), groups.map((g) => (g.id === 5 ? { ...g, parent: 3 } : g)));
  change("a group renamed", (l) => l, groups.map((g) => (g.id === 2 ? { ...g, name: "another" } : g)));
  for (const [what, change] of steps) {
    p = { ...p, ...change, ...(change.tree ? { tree: keptTree(p.tree, change.tree) } : {}) };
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
