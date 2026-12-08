// The groups and channels another Iridium (a node) shares, in this one's sidebar and pages
// (docs/node.md "目标"): read by Satori's guild.list and channel.list, the rows with _data.node
// kept (noderows.ts); a group of a node after this one's own, keyed by its ID here, never one of
// this one's numbers (tree.ts withNodes); nothing made, moved or archived there; a channel opened
// by its ID "<node>/<ID>", its members by guild.member.list, its file links read through the node.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, queryClient, speakAs } from "../src/api/client";
import type { App, Session, Workspace } from "../src/api/types.gen";
import { t } from "../src/i18n";
import { isFar } from "../src/node";
import { heard, nodeRowsQ, readNodeRows, readSoon, READ_EVERY, type NodeRows } from "../src/noderows";
import { hashOf, parse } from "../src/route";
import { blockOf } from "../src/satori";
import { LINK, placed } from "../src/chat/gallery-lib";
import { Sidebar, sessionActions } from "../src/sidebar";
import { newChannelThere } from "../src/create";
import { buildTree, flat, nodeGroupKey, withNodes } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const S = (id: string, workspace: number, more: Partial<Session> = {}): Session => ({ id, agent: "claude", cwd: "/w", status: "idle", hosted: true, live: false, updatedAt: 1, title: id, workspace, channel: true, ...more });
const ws: Workspace[] = [
  { id: 1, name: "proj", path: "/w" },
  { id: 9, name: "临时", path: "/home/u/Iridium", scratch: true },
];
const local = [S("a", 1), S("tmp", 9, { cwd: "/home/u/Iridium" }), S("loose", 0, { cwd: "/elsewhere" })];
// A node's: group 1 there (the number this one's proj has too), its channels "<node>/<ID>".
const BEE: NodeRows = {
  guilds: [{ id: 1, name: "theirs", path: "", node: "bee" }],
  channels: [S("bee/c1", 1, { cwd: "", node: "bee", updatedAt: 5 }), S("bee/c2", 1, { cwd: "", node: "bee", updatedAt: 9 }), S("bee/c3", 2, { cwd: "", node: "bee" })],
};

const json = (v: unknown) => new Response(JSON.stringify(v), { status: 200, headers: { "content-type": "application/json" } });

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  queryClient.clear();
  document.body.innerHTML = "";
});

describe("the tree", () => {
  test("a node's group after this one's own, before 临时 and 未归类; keyed by its node, apart from this one's group of the same number", () => {
    const tr = withNodes(buildTree(local, ws, "未归类", 0, new Map()), BEE.guilds, BEE.channels);
    expect(tr.top.map((w) => w.key)).toEqual(["w1", nodeGroupKey("bee", 1), "w9", "w0"]);
    const far = tr.top[1]!;
    expect(far).toMatchObject({ key: "wbee/1", id: 1, name: "theirs", node: "bee" });
    // Its channels, the latest first; one of a group not shared is not drawn.
    expect(far.rows.map((r) => (r.kind === "session" ? r.s.id : ""))).toEqual(["bee/c2", "bee/c1"]);
    expect(tr.top[0]!.rows.map((r) => (r.kind === "session" ? r.s.id : ""))).toEqual(["a"]);
    expect(flat(tr).map((s) => s.id)).toEqual(["a", "bee/c2", "bee/c1", "tmp", "loose"]);
    expect(tr.top).toEqual(tr.workspaces);
  });
  test("none shared, or as last known: the tree as it was; offline said", () => {
    const tr = buildTree(local, ws, "未归类", 0, new Map());
    expect(withNodes(tr, [], [])).toBe(tr);
    const off = withNodes(tr, [{ ...BEE.guilds[0]!, offline: true }], BEE.channels);
    expect(off.top[1]!.offline).toBe(true);
  });
});

describe("reading them", () => {
  beforeEach(() => speakAs("ir_web", "k1"));

  test("every page of guild.list and channel.list; the nodes' rows alone", async () => {
    const asked: string[] = [];
    vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
      const body = JSON.parse(String(init.body ?? "{}")) as { next?: string };
      asked.push(`${url} ${body.next ?? ""}`);
      if (url.endsWith("/guild.list")) return json({ data: [{ id: "1", name: "proj", _data: { id: 1, name: "proj", path: "/w" } }, { id: "bee/1", name: "theirs", _data: { id: 1, name: "theirs", path: "", node: "bee", offline: true } }] });
      if (!body.next) return json({ data: [{ id: "a", type: 0, _data: S("a", 1) }], next: "100" });
      return json({ data: [{ id: "bee/c1", type: 0, _data: S("bee/c1", 1, { node: "bee", cwd: "" }) }] });
    });
    const got = await readNodeRows();
    expect(got.guilds).toEqual([{ id: 1, name: "theirs", path: "", node: "bee", offline: true }]);
    expect(got.channels.map((c) => c.id)).toEqual(["bee/c1"]);
    expect(asked.sort()).toEqual(["/v1/channel.list ", "/v1/channel.list 100", "/v1/guild.list "]);
  });

  test("events of a node's channels coming fast: read again once, and once more after it", async () => {
    vi.useFakeTimers();
    const read = vi.spyOn(queryClient, "fetchQuery").mockImplementation(() => new Promise((r) => setTimeout(() => r(BEE), 100)) as never);
    readSoon();
    readSoon();
    readSoon();
    await vi.advanceTimersByTimeAsync(READ_EVERY);
    expect(read).toHaveBeenCalledTimes(1);
    expect(read.mock.calls[0]![0]).toMatchObject({ queryKey: nodeRowsQ.queryKey });
    // One asked while it reads: once more after.
    readSoon();
    await vi.advanceTimersByTimeAsync(100 + READ_EVERY + 100);
    expect(read).toHaveBeenCalledTimes(2);
  });

  test("read again for a node's group renamed or a word said in its channel; not for a piece still being written, nor this one's own group", async () => {
    vi.useFakeTimers();
    const read = vi.spyOn(queryClient, "fetchQuery").mockImplementation(() => Promise.resolve(BEE) as never);
    const after = async (e: Parameters<typeof heard>[0]) => {
      read.mockClear();
      heard(e);
      await vi.advanceTimersByTimeAsync(READ_EVERY + 10);
      return read.mock.calls.length;
    };
    expect(await after({ type: "guild-updated", guild: { id: "bee/1", name: "renamed" } })).toBe(1);
    expect(await after({ type: "guild-updated", guild: { id: "1", name: "mine" } })).toBe(0);
    expect(await after({ type: "message-updated", channel: { id: "bee/c1" }, message: { id: "5", content: "wri", _data: { writing: true } } })).toBe(0);
    expect(await after({ type: "message-updated", channel: { id: "bee/c1" }, message: { id: "5", content: "written" } })).toBe(1);
  });
});

describe("a node's channel", () => {
  beforeEach(() => speakAs("ir_web", "k1"));

  test("its ID round-trips in the address", () => {
    expect(isFar("bee/c1")).toBe(true);
    expect(isFar("c1")).toBe(false);
    const h = hashOf({ name: "chat", id: "bee/c1" });
    expect(h).toBe("#/s/bee%2Fc1");
    expect(parse(h.slice(1))).toEqual({ name: "chat", id: "bee/c1" });
  });

  test("its members by guild.member.list (_data.channel_id), each a person with its node", async () => {
    let body: unknown;
    vi.stubGlobal("fetch", async (url: string, init: RequestInit) => {
      expect(url).toBe("/v1/guild.member.list");
      body = JSON.parse(String(init.body));
      return json({ data: [{ user: { id: "bee/agent:s1", name: "Mio", avatar: "/v1/internal/nodes/bee/avatar?src=x", _data: { node: "bee" } }, nick: "mio" }, { user: { id: "bee/ann", name: "Ann", _data: { node: "bee" } } }, { user: { id: "k1", name: "kumo" } }] });
    });
    const ms = await api.members("bee/c1");
    expect(body).toEqual({ _data: { channel_id: "bee/c1" } });
    expect(ms).toEqual({
      channel: "bee/c1",
      joined: true,
      me: "k1",
      members: [
        { member: "bee/agent:s1", name: "mio", avatar: "/v1/internal/nodes/bee/avatar?src=x", node: "bee" },
        { member: "bee/ann", name: "Ann", node: "bee" },
        { member: "k1", name: "kumo" },
      ],
    });
    // How far each has read is the node's: none asked here.
    expect(await api.reads("bee/c1")).toEqual({ channel: "bee/c1", end: 0, readers: [] });
  });

  test("its menu: as one here's, each done there (docs/link.md \"对方 agent 的操作\")", () => {
    const labels = sessionActions(S("bee/c1", 1, { node: "bee" }), () => {}).map((x) => x.label);
    expect(labels).toEqual([t("menu.archive"), t("menu.favorite"), t("menu.pin"), t("menu.quiet"), t("menu.rename"), t("menu.copyId")]);
    expect(sessionActions(S("a", 1), () => {}).map((x) => x.label)).toContain(t("menu.archive"));
  });
});

describe("file links", () => {
  test("a node's link (ir:<node>/<id>) is its ref, read through the node; this one's as before", () => {
    const at = (path: string) => blockOf({ id: "1", content: `<img src="internal:ir_web/files/abcdefgh23" path="${path}" title="x.png" kind="image"/>` }).files?.[0]?.ref;
    expect(at("ir:bee/abcdefgh23")).toBe("bee/abcdefgh23");
    expect(at("ir:abcdefgh23")).toBe("abcdefgh23");
    expect(at("/home/u/x.png")).toBe("abcdefgh23");
    expect(api.fileURL("bee/c1", "bee/abcdefgh23")).toBe("/v1/internal/sessions/bee%2Fc1/files/bee%2Fabcdefgh23");
    expect(LINK.exec("ir:bee/abcdefgh23")?.[1]).toBe("bee/abcdefgh23");
    expect(LINK.exec("ir:abcdefgh23")?.[1]).toBe("abcdefgh23");
    expect(LINK.exec("ir:session/abcdefgh23")).toBeNull();
    expect(placed("![a](ir:abcdefgh23) ![b](<ir:bee/abcdefgh22>) `![c](ir:bee/abcdefgh24)`")).toEqual(["abcdefgh23", "bee/abcdefgh22"]);
  });
});

describe("in the sidebar", () => {
  const BEE_APP = { id: "bee", name: "Bee", type: "iridium", online: false, usedToday: 0 } as App;
  beforeEach(() => {
    vi.spyOn(api, "favorites").mockResolvedValue({ channels: [] });
    vi.spyOn(api, "apps").mockResolvedValue({ apps: [BEE_APP], logins: [], invites: [] });
    queryClient.setQueryData(["me"], { id: "me", app: "ir_web", login: "me", local: true });
    queryClient.setQueryData(["apps"], { apps: [BEE_APP], logins: [], invites: [] });
    vi.spyOn(api, "workspaces").mockResolvedValue([]);
    vi.spyOn(api, "settings").mockResolvedValue({} as never);
    // The sidebar's update key asks this too: none here (no daemon to ask).
    vi.spyOn(api, "update").mockResolvedValue(null as never);
  });

  test("its group with its node's badge, 已断开, its + not pressed; its rows greyed, badged, moved as one here; its menu without what changes it", async () => {
    const tree = withNodes(buildTree([S("a", 1)], [ws[0]!], "未归类", 0, new Map()), BEE.guilds, BEE.channels);
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Tooltip.Provider>
            <Sidebar tree={tree} expanded={() => true} toggle={() => {}} more={() => 0} showMore={() => {}} foldBack={() => {}} selected="" onSelect={() => {}} phone={false} searching={false} search={null} onSearch={() => {}} confirms={[]} onConfirm={() => {}} wsPlus={(_w, el) => el} me={null} chatCode={() => {}} panelsCode={() => {}} />
          </Tooltip.Provider>
        </QueryClientProvider>,
      ),
    );
    const group = host.querySelector<HTMLElement>(`[data-flip="w:${nodeGroupKey("bee", 1)}"]`)!;
    expect(group).toBeTruthy();
    expect(group.textContent).toContain("theirs");
    expect(group.textContent).toContain(t("status.offline"));
    expect(group.querySelector('[data-node="bee"]')).toBeTruthy();
    // Its + as this one's group's (a channel made there: create.tsx newChannelThere), not pressed
    // while its node is not connected.
    const plus = [...host.querySelectorAll<HTMLButtonElement>(`[aria-label="${t("nav.newHere", { ws: "theirs" })}"]`)];
    expect(plus.length).toBe(1);
    expect(plus[0]!.disabled).toBe(true);
    expect(host.querySelectorAll(`[aria-label="${t("nav.newHere", { ws: "proj" })}"]`).length).toBe(1);
    const row = host.querySelector<HTMLElement>('[data-flip="s:bee/c2"]')!;
    expect(row.querySelector('[data-node="bee"]')).toBeTruthy();
    expect(row.getAttribute("draggable")).toBe(host.querySelector<HTMLElement>('[data-flip="s:a"]')!.getAttribute("draggable"));
    // The group's menu: nothing to archive, rename or copy there, so none opens; this one's has them.
    const menuAt = async (el: HTMLElement) => {
      await act(async () => void el.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 10, clientY: 10 })));
      return [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].map((el) => el.textContent ?? "");
    };
    expect(await menuAt(group)).toEqual([]);
    expect(document.body.querySelector('[role="menu"]')).toBeNull();
    expect(await menuAt(host.querySelector<HTMLElement>('[data-flip="w:w1"]')!)).toContain(t("menu.rename"));
    await act(async () => root.unmount());
  });
});

describe("made and moved there (docs/link.md \"对方 agent 的操作\")", () => {
  test("a channel made in its group: channel.create of bee/1, its id bee/…, its rows read again", async () => {
    speakAs("ir_web", "me");
    const sent: { url: string; body?: unknown }[] = [];
    const was = globalThis.fetch;
    globalThis.fetch = (async (u: RequestInfo | URL, init?: RequestInit) => {
      const url = String(u);
      sent.push({ url, ...(init?.body ? { body: JSON.parse(String(init.body)) } : {}) });
      const out = url.endsWith("/channel.create") ? { id: "bee/c9", name: "", type: 0 } : { data: [] };
      return new Response(JSON.stringify(out), { headers: { "content-type": "application/json" } });
    }) as typeof fetch;
    try {
      expect(await newChannelThere("bee", 1)).toBe("bee/c9");
    } finally {
      globalThis.fetch = was;
    }
    expect(sent.find((x) => x.url.endsWith("/channel.create"))?.body).toEqual({ guild_id: "bee/1" });
    expect(sent.some((x) => x.url.endsWith("/channel.list"))).toBe(true);
  });

  test("its rows in the order they were moved to, the pinned first", () => {
    const g = { id: 1, name: "theirs", path: "", node: "bee" } as Workspace;
    const rows = [S("bee/c1", 1, { node: "bee", updatedAt: 50 }), S("bee/c2", 1, { node: "bee", updatedAt: 10, order: 90 }), S("bee/c3", 1, { node: "bee", updatedAt: 5, pinned: true })];
    const tree = withNodes(buildTree([], [], "未归类", 0, new Map()), [g], rows);
    const w = tree.workspaces.find((x) => x.node === "bee")!;
    expect(w.rows.map((r) => (r.kind === "session" ? r.s.id : ""))).toEqual(["bee/c3", "bee/c2", "bee/c1"]);
  });
});
