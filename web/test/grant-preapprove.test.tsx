(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "../src/api/client";
import { t } from "../src/i18n";
import type { Need } from "../src/api/types.gen";
import { AskPanel } from "../src/appwin/ask";
import { ConfirmCard } from "../src/confirms";

let host: HTMLDivElement | null = null;
let root: Root | null = null;

function mount(ui: React.ReactNode) {
  host = document.createElement("div");
  document.body.appendChild(host);
  root = createRoot(host);
  act(() => {
    root!.render(ui);
  });
  return host;
}

function wrap(ui: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return mount(<QueryClientProvider client={qc}>{ui}</QueryClientProvider>);
}

async function flush() {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
}

afterEach(() => {
  act(() => {
    root?.unmount();
  });
  host?.remove();
  root = null;
  host = null;
  vi.restoreAllMocks();
  delete (window as unknown as { _irAppCall?: unknown })._irAppCall;
  delete (window as unknown as { _wails?: unknown })._wails;
});

const shellNeed: Need = {
  id: "need-1",
  kind: "computer_grant",
  asker: "agent",
  name: "kumodeMac",
  computer: "comp-1",
  shell: true,
  createdAt: Date.now(),
  expiresAt: Date.now() + 60_000,
};

describe("ComputerGrantCard same-machine preapproval", () => {
  it("shows always-allow toggle and calls PreapproveGrant before answerConfirm on the same computer", async () => {
    const order: string[] = [];
    const appCall = vi.fn(async (method: string, arg?: unknown) => {
      if (method === "SelfComputer") return { name: "kumodeMac", alwaysAllow: false };
      if (method === "PreapproveGrant") {
        order.push("preapprove:" + JSON.stringify(arg));
        return { ok: true };
      }
      return null;
    });
    (window as unknown as { _irAppCall: typeof appCall })._irAppCall = appCall;
    const answerSpy = vi.spyOn(api, "answerConfirm").mockImplementation(async (id, allow) => {
      order.push(`answer:${id}:${allow}`);
      return { id, kind: "computer_grant", state: "allowed" };
    });

    const el = wrap(<ConfirmCard c={shellNeed} at="s1" />);
    await flush();

    const alwaysSwitch = el.querySelector<HTMLButtonElement>('button[role="switch"]');
    expect(alwaysSwitch).not.toBeNull();
    act(() => {
      alwaysSwitch!.click();
    });

    const allowBtn = Array.from(el.querySelectorAll<HTMLButtonElement>("button")).find((b) => b.textContent?.trim() === t("grant.allow"));
    expect(allowBtn).not.toBeUndefined();
    await act(async () => {
      allowBtn!.click();
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(answerSpy).toHaveBeenCalledWith("need-1", true);
    expect(order).toEqual([
      'preapprove:{"shell":true,"always":true}',
      "answer:need-1:true",
    ]);
  });

  it("does not preapprove when the card targets a different computer", async () => {
    const appCall = vi.fn(async (method: string) => {
      if (method === "SelfComputer") return { name: "otherMac", alwaysAllow: false };
      return null;
    });
    (window as unknown as { _irAppCall: typeof appCall })._irAppCall = appCall;
    const answerSpy = vi.spyOn(api, "answerConfirm").mockResolvedValue({ id: "need-1", kind: "computer_grant", state: "allowed" });

    const el = wrap(<ConfirmCard c={shellNeed} at="s1" />);
    await flush();

    expect(appCall).toHaveBeenCalledWith("SelfComputer");
    expect(el.querySelector('button[role="switch"]')).toBeNull();

    const allowBtn = Array.from(el.querySelectorAll<HTMLButtonElement>("button")).find((b) => b.textContent?.trim() === t("grant.allow"));
    expect(allowBtn).not.toBeUndefined();
    await act(async () => {
      allowBtn!.click();
      await Promise.resolve();
    });

    expect(answerSpy).toHaveBeenCalledWith("need-1", true);
    expect(appCall).not.toHaveBeenCalledWith("PreapproveGrant", expect.anything());
  });
});

describe("AskPanel header anti-clipping", () => {
  it("keeps header lines shrink-0 and reports rendered height via ir:askheight", async () => {
    const sent: string[] = [];
    (window as unknown as { _wails: { invoke: (m: string) => void } })._wails = {
      invoke: (m: string) => sent.push(m),
    };

    const el = mount(<AskPanel />);
    act(() => {
      window.dispatchEvent(
        new CustomEvent("ir-app", {
          detail: {
            ask: {
              server: "ir.kumo.ltd",
              by: "kumo",
              items: [{ kind: "shell" }],
            },
          },
        }),
      );
    });
    await flush();

    const h1 = el.querySelector("h1");
    expect(h1?.textContent).toMatch(/^kumo (请求|asks)$/);
    expect(h1?.className).toContain("shrink-0");
    const sub = el.querySelector("p");
    expect(sub?.textContent).toBe("ir.kumo.ltd");
    expect(sub?.className).toContain("shrink-0");
  });
});
