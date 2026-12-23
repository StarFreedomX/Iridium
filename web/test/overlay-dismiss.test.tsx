import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, test, vi } from "vitest";
import type { CUHostInfo } from "../src/api/types.gen";
import { CUScreenKey, CUScreenOverlay } from "../src/chat/channel/cuscreen";
import { StageOverlay } from "../src/chat/channel/stage";
import { resetStageStateForTest, StageHost } from "../src/chat/channel/stagestate";
import { resetCUScreenMemoryForTest } from "../src/chat/channel/custream";
import { LinkFiles, Linked } from "../src/chat/files";
import { t } from "../src/i18n";
import ProcsWindow from "../src/procs";
import { closeProcs, openProcs } from "../src/procsopen";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

function firePointerDown(target: Element) {
  const Ev = typeof PointerEvent === "function" ? PointerEvent : MouseEvent;
  const ev = new Ev("pointerdown", { bubbles: true, cancelable: true, button: 0 });
  Object.defineProperty(ev, "pointerType", { value: "mouse" });
  target.dispatchEvent(ev);
}

function makeClient() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  qc.setQueryData(["me"], { id: "node/kumo", admin: true, bash: true, shell: true });
  qc.setQueryData(["apps"], { apps: [], logins: [] });
  qc.setQueryData(["cuHosts"], [{ host: "host@otae", name: "otae", os: "linux", supported: true }] satisfies CUHostInfo[]);
  qc.setQueryData(["webpages", "ch-1"], { pages: [] });
  qc.setQueryData(["procs"], { procs: [], total: { at: Date.now(), cpuPercent: 0, memBytes: 0, count: 0 }, history: [] });
  return qc;
}

describe("Overlay outside-click dismiss, ICU running guard, and inline HTML stage host", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    closeProcs();
    setCarried("cu:ch-1", null);
    setCarried("session:agent-cu", null);
    resetCUScreenMemoryForTest();
    resetStageStateForTest();
  });

  test("ProcsWindow closes on outside pointerdown, ignores inside/trigger/overlay-keep", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const qc = makeClient();

    vi.stubGlobal("fetch", async () => Response.json({ procs: [], total: { at: Date.now(), cpuPercent: 0, memBytes: 0, count: 0 }, history: [] }));

    try {
      await act(async () => {
        openProcs();
        root.render(
          <QueryClientProvider client={qc}>
            <button type="button" data-procs-trigger="">trigger</button>
            <div data-overlay-keep="">popup</div>
            <div data-outside="">outside</div>
            <ProcsWindow />
          </QueryClientProvider>,
        );
      });

      expect(host.querySelector(`aside[aria-label="${t("procs.title")}"]`)).not.toBeNull();

      // Clicking inside, trigger, or portaled popup keeps ProcsWindow open.
      await act(async () => firePointerDown(host.querySelector(`aside[aria-label="${t("procs.title")}"]`)!));
      expect(host.querySelector(`aside[aria-label="${t("procs.title")}"]`)).not.toBeNull();

      await act(async () => firePointerDown(host.querySelector("[data-procs-trigger]")!));
      expect(host.querySelector(`aside[aria-label="${t("procs.title")}"]`)).not.toBeNull();

      await act(async () => firePointerDown(host.querySelector("[data-overlay-keep]")!));
      expect(host.querySelector(`aside[aria-label="${t("procs.title")}"]`)).not.toBeNull();

      // Clicking outside collapses ProcsWindow.
      await act(async () => firePointerDown(host.querySelector("[data-outside]")!));
      expect(host.querySelector(`aside[aria-label="${t("procs.title")}"]`)).toBeNull();
    } finally {
      await act(async () => root.unmount());
      host.remove();
    }
  });

  test("CU overlay collapses on outside click when idle, stays open while ICU agent runs, and stays closed after manual close", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const qc = makeClient();

    vi.stubGlobal("fetch", async (input: string | URL | Request) => {
      const url = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
      if (url.includes("/v1/internal/cu/hosts")) return Response.json([{ host: "host@otae", name: "otae", os: "linux", supported: true }]);
      if (url.includes("/v1/internal/cu/stream")) return new Response(new ReadableStream({ start() {} }), { status: 200 });
      if (url.includes("/v1/internal/webpages")) return Response.json({ pages: [] });
      return Response.json({});
    });

    try {
      await act(async () => {
        root.render(
          <QueryClientProvider client={qc}>
            <div data-outside="">outside</div>
            <CUScreenKey id="ch-1" />
            <CUScreenOverlay id="ch-1" />
          </QueryClientProvider>,
        );
      });

      const key = host.querySelector<HTMLButtonElement>("[data-cu-trigger]")!;
      const outside = host.querySelector("[data-outside]")!;

      // 1. Manual open with no ICU running -> outside click collapses it.
      await act(async () => key.click());
      expect(host.querySelector(`aside[aria-label="${t("cu.screen")}"]`)).not.toBeNull();
      await act(async () => firePointerDown(outside));
      expect(host.querySelector(`aside[aria-label="${t("cu.screen")}"]`)).toBeNull();

      // 2. Agent starts using ICU (auto-opens even after prior outside collapse) -> outside click keeps it open.
      await act(async () => {
        setCarried("session:agent-cu", { id: "agent-cu", status: "running" });
        setCarried("cu:ch-1", {
          active: true,
          host: "host@otae",
          liveCap: true,
          seq: 1,
          actions: [{ seq: 1, at: Date.now(), session: "agent-cu", op: "click", summary: "click", ok: true }],
        });
      });
      expect(host.querySelector(`aside[aria-label="${t("cu.screen")}"]`)).not.toBeNull();

      await act(async () => firePointerDown(outside));
      expect(host.querySelector(`aside[aria-label="${t("cu.screen")}"]`)).not.toBeNull();

      // 3. Manual close while ICU agent is still running -> closes and stays closed on subsequent ICU updates.
      await act(async () => key.click());
      expect(host.querySelector(`aside[aria-label="${t("cu.screen")}"]`)).toBeNull();

      await act(async () => {
        setCarried("cu:ch-1", {
          active: true,
          host: "host@otae",
          liveCap: true,
          seq: 2,
          actions: [{ seq: 2, at: Date.now(), session: "agent-cu", op: "type", summary: "type", ok: true }],
        });
      });
      expect(host.querySelector(`aside[aria-label="${t("cu.screen")}"]`)).toBeNull();

      // 4. Re-open manually, then ICU agent finishes (idle) -> outside click now collapses it.
      await act(async () => key.click());
      expect(host.querySelector(`aside[aria-label="${t("cu.screen")}"]`)).not.toBeNull();

      await act(async () => {
        setCarried("session:agent-cu", { id: "agent-cu", status: "idle" });
      });
      await act(async () => firePointerDown(outside));
      expect(host.querySelector(`aside[aria-label="${t("cu.screen")}"]`)).toBeNull();
    } finally {
      await act(async () => root.unmount());
      host.remove();
    }
  });

  test("inline HTML card from an agent message opens in the channel StageOverlay and closes on outside click", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    const qc = makeClient();

    vi.stubGlobal("fetch", async () => Response.json({ pages: [] }));

    try {
      await act(async () => {
        root.render(
          <QueryClientProvider client={qc}>
            <StageHost.Provider value="ch-1">
              <div data-outside="">outside</div>
              <StageOverlay id="ch-1" />
              <LinkFiles
                session="agent-own-session"
                files={[{ ref: "xbngh73xkm", name: "demo.html", path: "ir:xbngh73xkm", mime: "text/html", size: 1200, mtime: 1, kind: "file" }]}
              >
                <Linked id="xbngh73xkm" label="交互原型" inline={false} />
              </LinkFiles>
            </StageHost.Provider>
          </QueryClientProvider>,
        );
      });

      const openBtn = host.querySelector<HTMLButtonElement>("button[data-stage-trigger]")!;
      expect(openBtn).not.toBeNull();

      await act(async () => openBtn.click());
      const frame = host.querySelector<HTMLIFrameElement>('iframe[title="交互原型"]');
      expect(frame).not.toBeNull();
      expect(frame!.src).toContain("/sessions/agent-own-session/files/xbngh73xkm");
      expect(frame!.src).toContain("preview=html");

      // Clicking outside collapses the inline HTML stage overlay.
      await act(async () => firePointerDown(host.querySelector("[data-outside]")!));
      expect(host.querySelector('aside:not([inert]) iframe[title="交互原型"]')).toBeNull();
    } finally {
      await act(async () => root.unmount());
      host.remove();
    }
  });
});
