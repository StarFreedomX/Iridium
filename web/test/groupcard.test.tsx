// A group's folder is a key of its own (groupcard.tsx; kumo, 2026-12-08): pressed, its card, the
// row not folded; the card says where the folder is (本机 or that computer, connected, its system),
// its path as a place, its channels, 路径不存在 when gone. At another computer the folder carries
// its owner's face (OwnerBadge, the cloud before). A folder made a group from the file browser
// (guilds.ts makeGroup): its row named at once; refused, said why.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, ApiError, queryClient } from "../src/api/client";
import type { Apps, Session, Workspace } from "../src/api/types.gen";
import { groupWhy, makeGroup } from "../src/guilds";
import { t } from "../src/i18n";
import { Sidebar } from "../src/sidebar";
import { getCarried, setCarried } from "../src/store";
import { buildTree } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const toasts = vi.hoisted(() => [] as { title: string; description?: string }[]);
vi.mock("../src/toast", async (orig) => ({ ...(await orig<typeof import("../src/toast")>()), toast: (title: string, o?: { description?: string }) => void toasts.push({ title, description: o?.description }) }));

const S = (id: string, cwd: string, workspace: number, more: Partial<Session> = {}): Session => ({ id, agent: "claude", cwd, status: "idle", hosted: true, live: false, updatedAt: 0, title: id, workspace, channel: true, ...more });

const computer = (os: string, home: string) => ({ os, home, sep: "/", agents: [], seenAt: 0 });
const APPS: Apps = {
  apps: [
    { id: "host", name: "otae", host: true, online: true, usedToday: 0, computer: computer("linux", "/home/iridium") },
    { id: "m1", name: "kumo-mac", type: "computer", online: true, usedToday: 0, computer: computer("darwin", "/Users/kumo"), owner: { id: "u1", name: "Ann" } },
  ],
  logins: [{ app: "ir_web", id: "u1", name: "Ann", avatar: "/ann.png" } as Apps["logins"][number]],
  invites: [],
};

beforeEach(() => {
  toasts.length = 0;
  // Nothing else asked of a server: none is there.
  vi.spyOn(globalThis, "fetch").mockImplementation(async () => new Response("{}", { status: 404 }));
  vi.spyOn(api, "favorites").mockResolvedValue({ channels: [] });
  vi.spyOn(api, "apps").mockResolvedValue(APPS);
  queryClient.setQueryData(["apps"], APPS);
  vi.spyOn(api, "me").mockResolvedValue({ id: "me", app: "ir_web", login: "me", local: true } as never);
  queryClient.setQueryData(["me"], { id: "me", app: "ir_web", login: "me", local: true });
  vi.spyOn(api, "workspaces").mockResolvedValue([]);
  vi.spyOn(api, "settings").mockResolvedValue({} as never);
});
afterEach(() => {
  vi.restoreAllMocks();
  document.body.innerHTML = "";
});

const WS: Workspace[] = [
  { id: 1, name: "proj", path: "/w/proj" },
  { id: 2, name: "app", path: "m1:/Users/kumo/app", computer: "m1", computerName: "kumo-mac", folder: "/Users/kumo/app" },
  { id: 3, name: "old", path: "/w/old", gone: true },
];
const LIST = [S("a", "/w/proj", 1, { status: "running", live: true }), S("b", "/w/proj", 1), S("r", "/Users/kumo/app", 2, { computer: "m1", own: true }), S("o", "/w/old", 3)];

async function renderSidebar(toggle = vi.fn(), ws = WS, list = LIST) {
  const tree = buildTree(list, ws, "未归类", 0, new Map());
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  await act(async () =>
    root.render(
      <QueryClientProvider client={queryClient}>
        <Tooltip.Provider>
          <Sidebar tree={tree} expanded={() => false} toggle={toggle} more={() => 0} showMore={() => {}} foldBack={() => {}} selected="" onSelect={() => {}} phone={false} searching={false} search={null} onSearch={() => {}} confirms={[]} onConfirm={() => {}} wsPlus={(_w, el) => el} me={null} chatCode={() => {}} panelsCode={() => {}} />
        </Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  return { host, root };
}

/** The card a group's folder key opens: its text, its keys. */
async function openCard(host: HTMLElement, name: string) {
  const key = host.querySelector<HTMLButtonElement>(`button[aria-label="${t("group.infoOf", { name })}"]`);
  expect(key, name).toBeTruthy();
  await act(async () => key!.click());
  const pop = document.body.querySelector<HTMLElement>(".g-unfold");
  expect(pop).toBeTruthy();
  const keys = [...pop!.querySelectorAll("button")];
  const keyOf = (label: string) => keys.find((b) => b.textContent === label);
  return { pop: pop!, text: pop!.textContent ?? "", keyOf };
}

test("the folder key opens the group's card and does not fold the row", async () => {
  const toggle = vi.fn();
  const { host, root } = await renderSidebar(toggle);
  const { text, keyOf } = await openCard(host, "proj");
  expect(toggle).not.toHaveBeenCalled();
  // This server's: 本机 and its system, the path as a place, its channels, one at work.
  expect(text).toContain("proj");
  expect(text).toContain(t("group.here"));
  expect(text).toContain("Linux");
  expect(text).toContain("host:/w/proj");
  expect(text).toContain(t("group.channels", { n: 2 }));
  expect(text).toContain(t("group.working", { n: 1 }));
  expect(keyOf(t("group.openFolder"))).toBeTruthy();
  expect(keyOf(t("group.newChannel"))?.disabled).toBe(false);
  // No owner's face on a group of this server.
  const row = [...host.querySelectorAll<HTMLElement>('[data-flip^="w:"]')].find((el) => el.textContent?.startsWith("proj"))!;
  expect(row.querySelector("[data-owner]")).toBeNull();
  // The rest of the row still folds it.
  await act(async () => row.click());
  expect(toggle).toHaveBeenCalledTimes(1);
  await act(async () => root.unmount());
});

test("a group at another computer: its card names it, connected, its system; its owner's face on the folder", async () => {
  const { host, root } = await renderSidebar();
  const row = [...host.querySelectorAll<HTMLElement>('[data-flip^="w:"]')].find((el) => el.textContent?.startsWith("app"))!;
  const badge = row.querySelector<HTMLElement>("[data-owner]");
  expect(badge?.dataset.owner).toBe("Ann");
  expect(badge?.querySelector("img")?.getAttribute("src")).toBe("/ann.png");
  const { pop, text } = await openCard(host, "app");
  expect(text).toContain("kumo-mac");
  expect(text).toContain(t("group.connected"));
  expect(text).toContain("macOS");
  expect(text).toContain("kumo-mac:/Users/kumo/app");
  expect(text).toContain(t("group.channels", { n: 1 }));
  // The card's face carries the owner's face too.
  expect(pop.querySelector('[data-owner="Ann"] img')?.getAttribute("src")).toBe("/ann.png");
  await act(async () => root.unmount());
});

test("a group whose folder is gone: 路径不存在 after its path, no new channel", async () => {
  const { host, root } = await renderSidebar();
  const { text, keyOf } = await openCard(host, "old");
  expect(text).toContain("host:/w/old");
  expect(text).toContain(t("row.gone"));
  expect(keyOf(t("group.newChannel"))?.disabled).toBe(true);
  await act(async () => root.unmount());
});

test("a folder made a group: in the list at once, its row named in place with the folder's name", async () => {
  const made: Workspace = { id: 9, name: "fresh", path: "m1:/Users/kumo/fresh", computer: "m1", computerName: "kumo-mac", folder: "/Users/kumo/fresh" };
  const asked = vi.spyOn(api, "newGuild").mockResolvedValue(made);
  setCarried("guilds", { guilds: WS, folders: [] });
  expect(await makeGroup({ machine: "m1", path: "/Users/kumo/fresh" })).toEqual(made);
  expect(asked).toHaveBeenCalledWith({ path: "m1:/Users/kumo/fresh" });
  expect(getCarried<{ guilds: Workspace[] }>("guilds")?.guilds.map((w) => w.id)).toContain(9);
  const { host, root } = await renderSidebar(vi.fn(), [...WS, made]);
  const input = host.querySelector<HTMLInputElement>(`[data-flip="w:w9"] input[aria-label="${t("menu.rename")}"]`);
  expect(input?.value).toBe("fresh");
  expect(document.activeElement).toBe(input);
  // Taken once: drawn again, not named again.
  await act(async () => input!.blur());
  expect(host.querySelector(`[data-flip="w:w9"] input`)).toBeNull();
  await act(async () => root.unmount());
});

test("a group not made: why, in the page's words", async () => {
  const no = (status: number, code?: string) => new ApiError(status, code ?? String(status), code ? { code } : undefined);
  expect(groupWhy(no(422, "no_such_path"))).toBe(t("row.gone"));
  expect(groupWhy(no(409, "offline"))).toBe(t("group.offline"));
  expect(groupWhy(no(403, "forbidden"))).toBe(t("group.ownerOnly"));
  vi.spyOn(api, "newGuild").mockRejectedValue(no(409, "offline"));
  expect(await makeGroup({ machine: "m1", path: "/Users/kumo/x" })).toBeNull();
  expect(toasts).toEqual([{ title: t("group.notMade"), description: t("group.offline") }]);
});
