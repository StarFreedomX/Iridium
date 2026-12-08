// A row whose folder is gone (docs/channels.md "路径不存在"): in 归档 with 路径不存在 after its
// name, 重新检查 in its menu in place of 恢复, no restore key; a group whose folder is gone says it
// after its name; the channel's composer is one line, the path and 重新检查.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { Session } from "../src/api/types.gen";
import { FolderGone } from "../src/chat/channel/key";
import { t } from "../src/i18n";
import { Sidebar } from "../src/sidebar";
import { buildTree } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const S = (id: string, cwd: string, workspace: number, more: Partial<Session> = {}): Session => ({ id, agent: "claude", cwd, status: "idle", hosted: true, live: false, updatedAt: 0, title: id, workspace, channel: true, ...more });

beforeEach(() => {
  vi.spyOn(api, "favorites").mockResolvedValue({ channels: [] });
  vi.spyOn(api, "apps").mockResolvedValue({ apps: [], logins: [], invites: [] });
  vi.spyOn(api, "me").mockResolvedValue({ id: "me", app: "ir_web", login: "me", local: true } as never);
  queryClient.setQueryData(["me"], { id: "me", app: "ir_web", login: "me", local: true });
  vi.spyOn(api, "workspaces").mockResolvedValue([]);
  vi.spyOn(api, "settings").mockResolvedValue({} as never);
});
afterEach(() => {
  vi.restoreAllMocks();
  document.body.innerHTML = "";
});

async function render(node: React.ReactNode) {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  await act(async () => root.render(<QueryClientProvider client={queryClient}><Tooltip.Provider>{node}</Tooltip.Provider></QueryClientProvider>));
  return { host, root };
}

test("the sidebar: a gone row in 归档, said after its name, 重新检查 for 恢复; a gone group said", async () => {
  const list = [S("gone", "/w/old", 1, { title: "old one", archived: true, gone: true }), S("busy", "/w/old", 1, { title: "at work", status: "running", live: true }), S("kept", "/w/kept", 2, { title: "kept one", archived: true })];
  const tree = buildTree(list, [{ id: 1, name: "old", path: "/w/old", gone: true }, { id: 2, name: "kept", path: "/w/kept" }], "未归类", 0, new Map());
  expect(tree.archived.map((s) => s.id).sort()).toEqual(["gone", "kept"]);
  const { host, root } = await render(
    <Sidebar tree={tree} expanded={() => true} toggle={() => {}} more={() => 0} showMore={() => {}} foldBack={() => {}} selected="" onSelect={() => {}} phone={false} searching={false} search={null} onSearch={() => {}} confirms={[]} onConfirm={() => {}} wsPlus={(_w, el) => el} me={null} chatCode={() => {}} panelsCode={() => {}} />,
  );
  const rows = [...host.querySelectorAll<HTMLElement>('[role="treeitem"]')];
  const gone = rows.find((el) => el.textContent?.includes("old one"))!;
  const kept = rows.find((el) => el.textContent?.includes("kept one"))!;
  const group = [...host.querySelectorAll<HTMLElement>('[data-flip^="w:"]')].find((el) => el.textContent?.startsWith("old"))!;
  expect(gone.textContent).toContain(t("row.gone"));
  expect(kept.textContent).not.toContain(t("row.gone"));
  expect(group.textContent).toContain(t("row.gone"));
  // Archived by hand: one press brings it back; gone: no such key.
  expect(kept.querySelector(`[aria-label="${t("menu.unarchive")}"]`)).toBeTruthy();
  expect(gone.querySelector(`[aria-label="${t("menu.unarchive")}"]`)).toBeNull();
  await act(async () => void gone.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 10, clientY: 10 })));
  const items = [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].map((el) => el.textContent ?? "");
  expect(items).toContain(t("channel.recheck"));
  expect(items).not.toContain(t("menu.unarchive"));
  await act(async () => root.unmount());
});

test("the composer's place: the path and 重新检查, which looks again", async () => {
  const recheck = vi.spyOn(api, "recheck").mockResolvedValue({ gone: false });
  const { host, root } = await render(<FolderGone s={S("c", "/srv/proj", 1, { gone: true, archived: true })} />);
  expect(host.textContent).toContain(t("channel.gone", { path: "/srv/proj" }));
  const key = [...host.querySelectorAll("button")].find((b) => b.textContent === t("channel.recheck"))!;
  await act(async () => key.click());
  expect(recheck).toHaveBeenCalledWith("c");
  await act(async () => root.unmount());
});
