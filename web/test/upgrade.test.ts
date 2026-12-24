// @vitest-environment happy-dom
import { act, createElement } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { ApiError } from "../src/api/client";
import type { UpdateState } from "../src/api/types.gen";
import { setCarried } from "../src/store";
import {
  beginUpgrade,
  cancelUpgradeIfLive,
  checkServerReady,
  filesOf,
  isUpgrading,
  onChunkLoadFailure,
  resetUpgradeForTest,
  setReloadForTest,
  useUpgrading,
  waitReadyAndReload,
  watchUpgrade,
} from "../src/upgrade";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

beforeEach(() => {
  document.body.innerHTML = "";
  sessionStorage.clear();
  setCarried("link", null);
  setCarried("update", null);
  resetUpgradeForTest("/assets/index-old.js");
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
  sessionStorage.clear();
  setCarried("link", null);
  setCarried("update", null);
  resetUpgradeForTest(null);
});

describe("in-SPA upgrade curtain and readiness-gated reload", () => {
  test("activates immediately on beginUpgrade, clears on synchronous live ApiError, and latches on restarting/starting", async () => {
    vi.stubGlobal("fetch", () => new Promise(() => {})); // keep poll waiting
    watchUpgrade();

    const seen: boolean[] = [];
    function Probe() {
      const u = useUpgrading();
      seen.push(u);
      return createElement("div", { "data-upgrading": String(u) });
    }
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    await act(async () => root.render(createElement(Probe)));
    expect(seen.at(-1)).toBe(false);

    // Server is live; user clicks Update -> curtain activates immediately.
    setCarried("link", { live: true, rtt: 12 });
    setCarried("update", { current: "v1.0.0", phase: "idle", available: true, source: true } satisfies UpdateState);
    await act(async () => beginUpgrade());
    expect(isUpgrading()).toBe(true);
    expect(host.firstElementChild?.getAttribute("data-upgrading")).toBe("true");

    // Synchronous validation/permission rejection (e.g. 403/409) while live lifts the curtain.
    await act(async () => cancelUpgradeIfLive(new ApiError(403, "forbidden", { error: "forbidden" })));
    expect(isUpgrading()).toBe(false);
    expect(host.firstElementChild?.getAttribute("data-upgrading")).toBe("false");

    // Carried update transitioning to "restarting" latches the curtain on.
    await act(async () => {
      setCarried("update", { current: "v1.0.0", latest: "v1.1.0", phase: "restarting", available: false, source: true } satisfies UpdateState);
    });
    expect(isUpgrading()).toBe(true);
    expect(host.firstElementChild?.getAttribute("data-upgrading")).toBe("true");

    act(() => root.unmount());
  });

  test("intercepts vite:preloadError while disconnected or starting without calling premature location.reload", () => {
    let reloads = 0;
    setReloadForTest(() => { reloads++; });
    vi.stubGlobal("fetch", () => new Promise(() => {}));
    watchUpgrade();

    setCarried("link", { live: false, rtt: null, starting: true });
    const ev = new CustomEvent("vite:preloadError", { cancelable: true });
    onChunkLoadFailure(ev);

    expect(ev.defaultPrevented).toBe(true);
    expect(reloads).toBe(0);
    expect(isUpgrading()).toBe(true);
  });

  test("readiness gate requires 2x health 200, non-starting HTML, and 200 JS bundle before saving state and reloading", async () => {
    let healthCount = 0;
    let docPhase: "starting-hdr" | "starting-meta" | "live" = "starting-hdr";
    let jsPhase: "503" | "html-fallback" | "js-ok" = "503";

    vi.stubGlobal("fetch", async (url: string) => {
      if (url === "/_ir/health") {
        healthCount++;
        // First attempt flaps: 1st 200, 2nd 503. Subsequent attempts return 200.
        if (healthCount === 2) {
          return new Response(JSON.stringify({ ok: false, starting: true }), { status: 503 });
        }
        return new Response(JSON.stringify({ ok: true }), { status: 200 });
      }
      if (url === "/") {
        if (docPhase === "starting-hdr") {
          return new Response("<!doctype html><html><body>starting</body></html>", {
            status: 200,
            headers: { "content-type": "text/html; charset=utf-8", "X-Iridium-Starting": "1" },
          });
        }
        if (docPhase === "starting-meta") {
          return new Response('<!doctype html><html><head><meta name="ir-starting" content="1"></head></html>', {
            status: 200,
            headers: { "content-type": "text/html; charset=utf-8" },
          });
        }
        return new Response('<!doctype html><html><head><script type="module" src="/assets/index-new.js"></script></head><body><div id="root"></div></body></html>', {
          status: 200,
          headers: { "content-type": "text/html; charset=utf-8" },
        });
      }
      if (url === "/assets/index-new.js") {
        if (jsPhase === "503") return new Response("starting", { status: 503 });
        if (jsPhase === "html-fallback") {
          return new Response("<!doctype html>", { status: 200, headers: { "content-type": "text/html" } });
        }
        return new Response("export {};", { status: 200, headers: { "content-type": "application/javascript" } });
      }
      return new Response("not found", { status: 404 });
    });

    // 1) Flapping health (200 then 503) -> not ready.
    expect((await checkServerReady(5)).ready).toBe(false);
    // 2) Health 200x2, but / has X-Iridium-Starting: 1 -> not ready.
    expect((await checkServerReady(5)).ready).toBe(false);
    // 3) / has <meta name="ir-starting" content="1"> -> not ready.
    docPhase = "starting-meta";
    expect((await checkServerReady(5)).ready).toBe(false);
    // 4) / is live HTML, but JS bundle returns 503 -> not ready.
    docPhase = "live";
    expect((await checkServerReady(5)).ready).toBe(false);
    // 5) JS bundle returns text/html fallback -> not ready.
    jsPhase = "html-fallback";
    expect((await checkServerReady(5)).ready).toBe(false);

    // 6) JS bundle returns 200 application/javascript -> waitReadyAndReload saves data-keep fields & reloads once!
    jsPhase = "js-ok";
    const field = document.createElement("textarea");
    field.dataset.keep = "composer:c-up";
    field.value = "in-flight draft";
    document.body.append(field);

    const reloadedFor: (string | null)[] = [];
    setReloadForTest(() => reloadedFor.push(sessionStorage.getItem("reloadedFor")));
    setCarried("link", { live: false, rtt: null, starting: true });
    beginUpgrade();
    const ok = await waitReadyAndReload({
      pollMs: 5,
      gapMs: 5,
    });
    expect(ok).toBe(true);
    expect(reloadedFor).toEqual(["/assets/index-new.js"]);
    expect(sessionStorage.getItem("ir:over")).toContain("in-flight draft");
  });

  const page = (entry: string) => `<!doctype html><html><head><script type="module" src="${entry}"></script></head><body><div id="root"></div></body></html>`;
  const up = (entry: string) => async (url: string) => {
    if (url === "/_ir/health") return new Response("{}", { status: 200 });
    if (url === "/") return new Response(page(entry), { status: 200, headers: { "content-type": "text/html" } });
    return new Response("", { status: 200, headers: { "content-type": "application/javascript" } });
  };

  test("an install that fails after \"restarting\" was said lifts the curtain", () => {
    vi.stubGlobal("fetch", () => new Promise(() => {}));
    watchUpgrade();
    setCarried("link", { live: true, rtt: 12 });
    setCarried("update", { current: "v1.0.0", phase: "restarting", available: false, source: true } satisfies UpdateState);
    expect(isUpgrading()).toBe(true);
    setCarried("update", { current: "v1.0.0", phase: "failed", error: "disk full", available: true, source: true } satisfies UpdateState);
    expect(isUpgrading()).toBe(false);
  });

  test("a page that saw neither the restart nor the gap loads once the daemon says a newer version, its scripts the same", async () => {
    const there = up("/assets/index-old.js");
    let looks = 0;
    vi.stubGlobal("fetch", (url: string) => (url === "/" && looks++, there(url)));
    let reloads = 0;
    setReloadForTest(() => { reloads++; });
    watchUpgrade();
    setCarried("link", { live: true, rtt: 12 });
    setCarried("update", { current: "v1.0.0", phase: "idle", available: true, source: true } satisfies UpdateState);
    beginUpgrade();
    const done = waitReadyAndReload({ pollMs: 5, gapMs: 1 });
    // The old daemon is as ready, looked at again and again: not begun yet.
    await vi.waitFor(() => expect(looks).toBeGreaterThan(3), { timeout: 10_000 });
    expect(reloads).toBe(0);
    setCarried("update", { current: "v1.1.0", phase: "idle", available: false, source: true } satisfies UpdateState);
    expect(await done).toBe(true);
    expect(reloads).toBe(1);
  });

  test("the files fetched before the load: the first screen's and the home page's, not the later parts'", () => {
    const html = '<head><meta name="home" content="/assets/home-1.js /assets/planet-engine-1.js"><script type="module" src="/assets/index-1.js"></script><meta name="later" content="/assets/chat-1.js"></head>';
    expect(filesOf(html)).toEqual(["/assets/index-1.js", "/assets/home-1.js", "/assets/planet-engine-1.js"]);
    expect(filesOf('<script type="module" src="/assets/index-1.js"></script>')).toEqual(["/assets/index-1.js"]);
  });

  test("the new build's files come before the load, and the stream stays shut from the gap till then", async () => {
    const socks: { onclose: (() => void) | null; close: () => void }[] = [];
    vi.stubGlobal("WebSocket", class { static OPEN = 1; static CONNECTING = 0; static CLOSED = 3; readyState = 0; onclose = null; constructor() { socks.push(this); } close() {} });
    let back = false, looks = 0;
    let came: ((r: Response) => void) | undefined;
    const order: string[] = [];
    vi.stubGlobal("fetch", async (url: string) => {
      looks++;
      if (!back) return new Response('{"code":"starting"}', { status: 503 });
      if (url === "/") return new Response(page("/assets/index-new.js").replace("</head>", '<link rel="modulepreload" crossorigin href="/assets/lib-new.js"><meta name="later" content="/assets/chat-new.js"></head>'), { status: 200, headers: { "content-type": "text/html" } });
      if (url === "/assets/lib-new.js") return new Promise<Response>((r) => (came = r));
      return new Response("", { status: 200, headers: { "content-type": "application/javascript" } });
    });
    vi.resetModules();
    const { beginUpgrade, setReloadForTest, waitReadyAndReload, watchUpgrade } = await import("../src/upgrade");
    const { follow, beat } = await import("../src/stream");
    setReloadForTest(() => order.push("load"));
    follow(null);
    expect(socks.length).toBe(1);
    watchUpgrade();
    beginUpgrade();
    const done = waitReadyAndReload({ pollMs: 5, gapMs: 1 });
    socks[0]!.onclose!();
    beat();
    follow("c1");
    const from = looks;
    await vi.waitFor(() => expect(looks).toBeGreaterThan(from + 1), { timeout: 10_000 });
    back = true;
    await vi.waitFor(() => expect(came).toBeDefined(), { timeout: 10_000 });
    order.push("lib");
    came!(new Response("", { status: 200 }));
    expect(await done).toBe(true);
    expect(order).toEqual(["lib", "load"]);
    expect(socks.length).toBe(1);
    vi.resetModules();
  });

  test("a page whose words stop halfway is given up in time, not waited for", async () => {
    vi.useFakeTimers();
    vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
      if (url === "/_ir/health") return new Response("{}", { status: 200 });
      const body = new ReadableStream({ start: (c) => init?.signal?.addEventListener("abort", () => c.error(new Error("aborted"))) });
      return new Response(body, { status: 200, headers: { "content-type": "text/html" } });
    });
    let got: unknown = "stuck";
    void checkServerReady(1).then((r) => (got = r));
    await vi.runAllTimersAsync();
    expect(got).toEqual({ ready: false, nextEntry: null });
  });
});
