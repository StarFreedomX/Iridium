// The settings of a linked Iridium (at.ts, serverswitch.tsx): what its page may ask, which servers
// may be picked, and the frame over this one's settings.
import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { queryClient } from "../src/api/client";
import type { App, Apps, Settings } from "../src/api/types.gen";
import { atURL } from "../src/at";
import { setLang } from "../src/i18n";
import { ServerFrame, ServerPick } from "../src/serverswitch";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const NODE = "bezws27lqpb3rnkp";

describe("atURL", () => {
  test("every request of the internal API is that Iridium's, its query kept", () => {
    expect(atURL("/v1/internal/apps?all=1", NODE)).toBe(`/v1/internal/nodes/${NODE}/settings/apps?all=1`);
    expect(atURL("/v1/internal/apps", "")).toBe("/v1/internal/apps");
  });
  test("what is not of it is never sent to this one", () => {
    expect(() => atURL("/v1/message.create", NODE)).toThrow();
    expect(atURL("/v1/message.create", "")).toBe("/v1/message.create");
  });
});

const roots: Root[] = [];
async function draw(node: ReactNode) {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  await act(async () => root.render(<QueryClientProvider client={queryClient}>{node}</QueryClientProvider>));
  return host;
}

const peer = (id: string, name: string, more: Partial<App>) => ({ id, name, type: "iridium", online: true, usedToday: 0, ...more }) as App;
const MEMBER = { admin: true, bash: true } as App["linkGrant"];
const give = (apps: App[]) => {
  queryClient.setQueryData(["apps"], { apps, ownName: "Home", logins: [], invites: [] } as unknown as Apps);
  queryClient.setQueryData(["settings"], { linkOrder: [] } as unknown as Settings);
};

beforeEach(() => {
  setLang("zh");
  queryClient.clear();
  queryClient.setDefaultOptions({ queries: { staleTime: Infinity, retry: false } });
});
afterEach(() => {
  for (const r of roots.splice(0)) act(() => r.unmount());
  document.body.innerHTML = "";
  vi.useRealTimers();
});

describe("ServerPick", () => {
  test("no Link: no key", async () => {
    give([]);
    expect((await draw(<ServerPick onServer={() => {}} />)).querySelector("[data-server-pick]")).toBeNull();
  });
  test("one row: the name opens the server's own page, the arrows the servers; no Link, no arrows", async () => {
    const open = vi.fn();
    const onServer = vi.fn();
    const page = { selected: false, open, update: true };
    give([]);
    const alone = await draw(<ServerPick onServer={onServer} page={page} />);
    expect(alone.querySelector("[data-server-pick]")).toBeNull();
    give([peer("a", "Alpha", { linkGrant: MEMBER })]);
    const host = await draw(<ServerPick onServer={onServer} page={page} />);
    const name = host.querySelector<HTMLElement>('[data-flip="settings:ir"]')!;
    expect(name.textContent).toBe("Home");
    expect(name.querySelector('[aria-label="有新版本"], .bg-err')).not.toBeNull();
    await act(async () => name.click());
    expect(open).toHaveBeenCalledOnce();
    expect(document.querySelector('[role="menu"]')).toBeNull();
    await act(async () => host.querySelector<HTMLElement>("[data-server-pick]")!.click());
    await act(async () => [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((x) => x.textContent!.includes("Alpha"))!.click());
    expect(onServer).toHaveBeenCalledExactlyOnceWith("a");
    expect(open).toHaveBeenCalledOnce();
  });
  test("the focus gone to a server's frame: the servers' menu shuts", async () => {
    give([peer("a", "Alpha", { linkGrant: MEMBER })]);
    const host = await draw(<ServerPick onServer={() => {}} />);
    const key = host.querySelector<HTMLElement>("[data-server-pick]")!;
    await act(async () => key.click());
    expect(key.getAttribute("aria-expanded")).toBe("true");
    await act(async () => void dispatchEvent(new Event("blur")));
    expect(key.getAttribute("aria-expanded")).toBe("false");
  });
  test("one not connected, and one where this login is no Member, cannot be picked", async () => {
    give([peer("a", "Alpha", { linkGrant: MEMBER }), peer("b", "Beta", { linkGrant: MEMBER, online: false }), peer("c", "Gamma", { linkGrant: { bash: true } as App["linkGrant"] })]);
    const onServer = vi.fn();
    const host = await draw(<ServerPick onServer={onServer} />);
    const key = host.querySelector<HTMLElement>("[data-server-pick]")!;
    expect(key.textContent).toContain("Home");
    await act(async () => key.click());
    const items = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')];
    const of = (n: string) => items.find((x) => x.textContent!.includes(n))!;
    expect(items).toHaveLength(4);
    expect(of("Beta").textContent).toContain("已断开");
    expect(of("Beta").getAttribute("aria-disabled")).toBe("true");
    expect(of("Gamma").textContent).toContain("无成员权限");
    expect(of("Gamma").getAttribute("aria-disabled")).toBe("true");
    await act(async () => of("Alpha").click());
    expect(onServer).toHaveBeenCalledExactlyOnceWith("a");
  });
});

describe("ServerFrame", () => {
  // The source WebKit gives a word said in tail position: this page itself.
  const say = (word: object, { from = NODE, origin = location.origin } = {}) =>
    act(async () => void dispatchEvent(new MessageEvent("message", { data: { ir: "server", from, ...word }, origin, source: window })));
  test("shown once its page says it is drawn; its picks and its shut are this page's", async () => {
    const onServer = vi.fn();
    const onClose = vi.fn();
    const host = await draw(<ServerFrame node={NODE} onServer={onServer} onClose={onClose} />);
    const box = host.querySelector<HTMLElement>("[data-server-frame]")!;
    const frame = host.querySelector("iframe")!;
    expect(frame.getAttribute("src")).toBe(`/server.html?node=${NODE}#/settings`);
    expect(box.className).toContain("opacity-0");
    await say({ ready: true }, { origin: "https://elsewhere.example" });
    await say({ ready: true }, { from: "another" });
    expect(box.className).toContain("pointer-events-none");
    await say({ ready: true });
    expect(box.className).not.toContain("pointer-events-none");
    await say({ pick: { node: "", tab: "looks" } });
    expect(onServer).toHaveBeenLastCalledWith("", "looks");
    await say({ pick: { node: "x", tab: "nonsense" } });
    expect(onServer).toHaveBeenLastCalledWith("x", undefined);
    await say({ close: true });
    expect(onClose).toHaveBeenCalledOnce();
  });
});
