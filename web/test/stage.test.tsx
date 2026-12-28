import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api } from "../src/api/client";
import type { WebPage } from "../src/api/types.gen";
import { StageKey, StageLayer, StageOverlay, StageSeat } from "../src/chat/channel/stage";
import { dropFrames, hideStage, openInlineWebPage, openStage, reloadStageStateForTest, resetStageStateForTest } from "../src/chat/channel/stagestate";
import { resetCUScreenMemoryForTest } from "../src/chat/channel/custream";
import { t } from "../src/i18n";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

/** What the queries tell their readers comes in a later task than the act that asked. */
const until = (so: () => unknown) =>
  vi.waitFor(async () => {
    await act(async () => {});
    expect(so()).toBeTruthy();
  }, { timeout: 10_000, interval: 5 });

let box: HTMLDivElement;
let root: Root;

function setViewport(phone: boolean) {
  Object.defineProperty(window, "matchMedia", {
    writable: true,
    value: (query: string) => ({
      matches: phone && query.includes("max-width"),
      media: query,
      onchange: null,
      addEventListener: () => {},
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false,
    }),
  });
}

function makeQC() {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: Infinity } },
  });
  qc.setQueryData(["me"], { id: "node/kumo", name: "kumo", host: true, admin: true });
  qc.setQueryData(["apps"], { apps: [], logins: [] });
  qc.setQueryData(["cu-hosts"], []);
  return qc;
}

beforeEach(() => {
  box = document.createElement("div");
  document.body.appendChild(box);
  root = createRoot(box);
  resetStageStateForTest();
  resetCUScreenMemoryForTest();
  setCarried("cu:ch-stage", null);
  setCarried("webpages:ch-stage", null);
});

afterEach(() => {
  act(() => root.unmount());
  box.remove();
  vi.restoreAllMocks();
});

describe("Unified StageKey & StageOverlay (ICU + interactive web pages)", () => {
  test("StageKey hides on phone when idle, and is there once there is a web page", async () => {
    setViewport(true);
    const qc = makeQC();
    qc.setQueryData(["webpages", "ch-stage"], { pages: [] });
    const spy = vi.spyOn(api, "webpages").mockResolvedValue({ pages: [] });

    await act(async () => {
      root.render(
        <QueryClientProvider client={qc}>
          <StageKey id="ch-stage" />
        </QueryClientProvider>,
      );
    });
    expect(box.querySelector("button")).toBeNull();

    const page: WebPage = {
      id: "wp_demo",
      scope: "channel",
      target: "ch-stage",
      title: "进程看板",
      kind: "service",
      port: 3001,
      proc_state: "running",
      access: "all",
      allowed: true,
      can_manage: true,
      serve_url: "/w/tok123/",
      created_at: 1000,
      updated_at: 2000,
    };
    spy.mockResolvedValue({ pages: [page] });
    await act(async () => {
      qc.setQueryData(["webpages", "ch-stage"], { pages: [page] });
      await qc.invalidateQueries({ queryKey: ["webpages", "ch-stage"] });
    });
    await until(() => box.querySelector("button"));
  });

  test("StageOverlay: a page opens beside the chat in a sandbox of its own, maximized stays so when closed and opened again, and an HTML card opens in it", async () => {
    setViewport(false);
    const qc = makeQC();
    const channelPage: WebPage = {
      id: "wp_board",
      scope: "channel",
      target: "ch-stage",
      title: "任务面板",
      kind: "static",
      access: "all",
      allowed: true,
      can_manage: true,
      serve_url: "/w/tok_static/",
      created_at: 1000,
      updated_at: 3000,
    };
    const guildPage: WebPage = {
      id: "wp_guild",
      scope: "guild",
      target: "guild-1",
      title: "群组组件库",
      kind: "service",
      port: 6006,
      proc_state: "running",
      access: "all",
      allowed: true,
      can_manage: false,
      serve_url: "/w/tok_guild/",
      created_at: 1000,
      updated_at: 2500,
    };
    qc.setQueryData(["webpages", "ch-stage"], { pages: [channelPage, guildPage] });
    vi.spyOn(api, "webpages").mockResolvedValue({ pages: [channelPage, guildPage] });

    await act(async () => {
      root.render(
        <QueryClientProvider client={qc}>
          <StageKey id="ch-stage" />
          <StageOverlay id="ch-stage" />
        </QueryClientProvider>,
      );
    });

    expect(box.querySelector("aside:not([inert])")).not.toBeNull();
    const iframe = box.querySelector("iframe");
    expect(iframe).not.toBeNull();
    expect(iframe?.getAttribute("sandbox")).toContain("allow-scripts");
    expect(iframe?.getAttribute("sandbox")).not.toContain("allow-same-origin");
    expect(iframe?.getAttribute("src")).toContain("/w/tok_static/");

    // The group's page has a tab too.
    expect(box.textContent).toContain("群组组件库");

    const maxBtn = box.querySelector<HTMLButtonElement>(`button[aria-label="${t("stage.expand")}"]`);
    const maximized = () => box.querySelector(`aside:not([inert]) button[aria-label="${t("stage.collapse")}"]`);
    await act(async () => {
      maxBtn!.click();
    });
    expect(maximized()).not.toBeNull();

    // Closed by its key and opened again: maximized still.
    const trigger = box.querySelector<HTMLButtonElement>("[data-stage-trigger]")!;
    await act(async () => {
      trigger.click();
    });
    expect(box.querySelector("aside:not([inert])")).toBeNull();

    await act(async () => {
      trigger.click();
    });
    expect(maximized()).not.toBeNull();

    // Opening an inline HTML card switches stage directly to it while keeping remembered size.
    await act(async () => {
      openInlineWebPage("ch-stage", { id: "ref1", title: "交互图表", url: "/v1/internal/sessions/ch-stage/files/ref1?preview=html" });
    });
    const iframe2 = box.querySelector("iframe:not(.invisible)");
    expect(iframe2?.getAttribute("title")).toBe("交互图表");
    expect(iframe2?.getAttribute("src")).toContain("ref1");
    expect(maximized()).not.toBeNull();
  });

  test("a page's frame is the same one after its panel is closed, another tab or channel shown and the theme changed; a new address makes another", async () => {
    setViewport(false);
    const qc = makeQC();
    const page = (id: string, serve_url: string): WebPage => ({
      id, scope: "channel", target: "ch-stage", title: id, kind: "static", access: "all", allowed: true, serve_url, created_at: 1000, updated_at: 1000,
    });
    const lists: Record<string, WebPage[]> = { "ch-stage": [page("one", "/w/a/"), page("two", "/w/b/")], "ch-a": [page("other", "/w/c/")] };
    const list = (id: string, pages: WebPage[]) => qc.setQueryData(["webpages", id], { pages: (lists[id] = pages) });
    for (const [id, pages] of Object.entries(lists)) list(id, pages);
    vi.spyOn(api, "webpages").mockImplementation(async (o) => ({ pages: lists[o!.channel!]! }));
    const draw = (at: string) =>
      act(async () => root.render(<QueryClientProvider client={qc}>{at && <StageSeat key={at} id={at} />}<StageLayer /></QueryClientProvider>));
    const frame = (title: string) => box.querySelector<HTMLIFrameElement>(`iframe[title="${title}"]`);

    await draw("ch-stage");
    await act(async () => openStage("ch-stage", "one"));
    const one = frame("one")!;
    const src = one.src;
    await act(async () => openStage("ch-stage", "two"));
    const two = frame("two")!;
    await act(async () => hideStage("ch-stage", 1000));
    // A channel whose panel comes before this one's in the document, and then none.
    await draw("ch-a");
    await act(async () => openStage("ch-a", "other"));
    // One moved in the document would be the same element, loaded again all the same.
    const put: Node[] = [];
    const seen = new MutationObserver((all) => put.push(...all.flatMap((m) => [...m.addedNodes])));
    seen.observe(box, { childList: true, subtree: true });
    await draw("");
    await act(async () => void (document.documentElement.dataset.theme = "dark"));
    await draw("ch-stage");
    await act(async () => openStage("ch-stage", "one"));
    expect(frame("one")).toBe(one);
    expect(frame("two")).toBe(two);
    expect(one.src).toBe(src);
    expect(box.querySelector("iframe:not(.invisible)")).toBe(one);
    for (const m of seen.takeRecords()) put.push(...m.addedNodes);
    seen.disconnect();
    expect(put.filter((n) => n instanceof Element && n.matches("aside, iframe"))).toEqual([]);

    // Out of sight for as long as frames are kept: let go, the one in sight not.
    await act(async () => dropFrames(Date.now()));
    expect([frame("one"), frame("two"), frame("other")]).toEqual([one, null, null]);

    await act(async () => void list("ch-stage", [page("one", "/w/new/")]));
    await until(() => frame("one") && frame("one") !== one);
    delete document.documentElement.dataset.theme;
  });

  test("a shared page stays closed across its group and reopens in the same frame", async () => {
    setViewport(false);
    const qc = makeQC();
    const shared: WebPage = {
      id: "report", scope: "guild", target: "group", title: "Report", kind: "static",
      access: "all", allowed: true, serve_url: "/w/report/", created_at: 1000, updated_at: 1000,
    };
    for (const id of ["a", "b"]) qc.setQueryData(["webpages", id], { pages: [shared] });
    const draw = (id: string) =>
      act(async () => root.render(<QueryClientProvider client={qc}><StageKey id={id} /><StageOverlay id={id} /></QueryClientProvider>));
    const toggle = () => act(async () => box.querySelector<HTMLButtonElement>("[data-stage-trigger]")!.click());

    await draw("a");
    const first = box.querySelector("iframe");
    expect(first).not.toBeNull();
    await toggle();
    await draw("b");
    expect(box.querySelector("aside:not([inert])")).toBeNull();
    await toggle();
    expect(box.querySelectorAll("iframe")).toHaveLength(1);
    expect(box.querySelector("aside:not([inert]) iframe")).toBe(first);
  });

  test("a closed panel stays closed after a reload, and shows again only for a newer update", async () => {
    setViewport(false);
    const qc = makeQC();
    const page: WebPage = {
      id: "wp_board",
      scope: "channel",
      target: "ch-stage",
      title: "任务面板",
      kind: "static",
      access: "all",
      allowed: true,
      serve_url: "/w/tok_static/",
      created_at: 1000,
      updated_at: 3000,
    };
    const spy = vi.spyOn(api, "webpages").mockResolvedValue({ pages: [page] });
    qc.setQueryData(["webpages", "ch-stage"], { pages: [page] });
    await act(async () => {
      root.render(
        <QueryClientProvider client={qc}>
          <StageKey id="ch-stage" />
          <StageOverlay id="ch-stage" />
        </QueryClientProvider>,
      );
    });
    expect(box.querySelector("aside:not([inert])")).not.toBeNull();
    await act(async () => box.querySelector<HTMLButtonElement>("[data-stage-trigger]")!.click());
    expect(box.querySelector("aside:not([inert])")).toBeNull();

    await act(async () => reloadStageStateForTest());
    expect(box.querySelector("aside:not([inert])")).toBeNull();

    const newer = { pages: [{ ...page, updated_at: 4000 }] };
    spy.mockResolvedValue(newer);
    await act(async () => {
      qc.setQueryData(["webpages", "ch-stage"], newer);
      await qc.invalidateQueries({ queryKey: ["webpages", "ch-stage"] });
    });
    await until(() => box.querySelector("aside:not([inert])"));
  });

  test("the size one dragged the panel to outlives a reload and Maximize, and a double click clears it", async () => {
    setViewport(false);
    const qc = makeQC();
    const page: WebPage = {
      id: "wp_board",
      scope: "channel",
      target: "ch-stage",
      title: "任务面板",
      kind: "static",
      access: "all",
      allowed: true,
      serve_url: "/w/tok_static/",
      created_at: 1000,
      updated_at: 3000,
    };
    vi.spyOn(api, "webpages").mockResolvedValue({ pages: [page] });
    vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(500);
    vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(400);
    qc.setQueryData(["webpages", "ch-stage"], { pages: [page] });
    await act(async () => {
      root.render(
        <QueryClientProvider client={qc}>
          <StageOverlay id="ch-stage" />
        </QueryClientProvider>,
      );
    });
    const aside = () => box.querySelector<HTMLElement>("aside:not([inert])")!;
    const corner = () => box.querySelector<HTMLElement>('[data-stage-edge="corner"]')!;
    const at = (type: string, x: number, y: number) =>
      act(async () => void corner().dispatchEvent(new PointerEvent(type, { bubbles: true, button: 0, clientX: x, clientY: y })));

    // Pressed and let go without a move: nothing changes.
    await at("pointerdown", 300, 300);
    await at("pointerup", 300, 300);
    expect(aside().style.width).toBe("");

    await at("pointerdown", 300, 300);
    await at("pointermove", 200, 350);
    await at("pointerup", 200, 350);
    const dragged = aside().style.width;
    expect(dragged).not.toBe("");

    await act(async () => reloadStageStateForTest());
    expect(aside().style.width).toBe(dragged);

    const press = (label: string) => act(async () => box.querySelector<HTMLButtonElement>(label)!.click());
    await press(`button[aria-label="${t("stage.expand")}"]`);
    expect(aside().style.width).toBe("");
    await press(`button[aria-label="${t("stage.collapse")}"]`);
    expect(aside().style.width).toBe(dragged);

    await act(async () => void corner().dispatchEvent(new MouseEvent("dblclick", { bubbles: true })));
    expect(aside().style.width).toBe("");
  });
});
