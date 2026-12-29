(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "../src/api/client";
import type { Ask, Need } from "../src/api/types.gen";
import { Asks } from "../src/chat/asks";
import { ConfirmCard, useHeldConfirms } from "../src/confirms";
import { t } from "../src/i18n";

let host: HTMLDivElement | null = null;
let root: Root | null = null;

function wrap(ui: React.ReactNode, qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })) {
  host = document.createElement("div");
  document.body.appendChild(host);
  root = createRoot(host);
  act(() => {
    root!.render(<QueryClientProvider client={qc}>{ui}</QueryClientProvider>);
  });
  return host;
}

const until = (f: () => void) =>
  vi.waitFor(async () => {
    await act(async () => new Promise((r) => setTimeout(r)));
    f();
  }, 10_000);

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
  window.dispatchEvent(new CustomEvent("ir-app", { detail: {} }));
});

function makeConnectNeed(id: string): Need {
  return {
    id,
    kind: "computer_connect",
    asker: "Shinichi",
    session: "s-1",
    name: "Kumo-2",
    shell: true,
    path: "Z:\\project\\业余无线电工具箱",
    note: "审计无线电工具箱代码",
    createdAt: Date.now(),
    expiresAt: Date.now() + 600_000,
    computerConnect: {
      target: "n1/ichiryu",
      targetName: "ICHIRYU",
      server: "Kumo-2",
      origin: "n1/kumo",
      originName: "kumo",
      shell: true,
      path: "Z:\\project\\业余无线电工具箱",
      note: "审计无线电工具箱代码",
    },
  };
}

describe("ComputerConnectCard", () => {
  it("discloses permissions clearly and authorizes this desktop computer in one click with animation states", async () => {
    (window as unknown as { _wails: { invoke: (m: string) => void } })._wails = { invoke: () => {} };
    const appCall = vi.fn(async (method: string) => {
      if (method === "AuthorizeComputer") return { ok: true, name: "JasonYiL" };
      return null;
    });
    (window as unknown as { _irAppCall: typeof appCall })._irAppCall = appCall;
    act(() => {
      window.dispatchEvent(
        new CustomEvent("ir-app", {
          detail: {
            app: "ir-app",
            version: "0.3.1",
            name: "JasonYiL",
            os: "windows",
            update: "",
            servers: [
              {
                url: "https://ir.kumo.ltd",
                host: "ir.kumo.ltd",
                current: true,
                joined: false,
                status: "未接入",
                shell: false,
                roots: [],
                computer: "JasonYiL",
              },
            ],
          },
        }),
      );
    });

    const joinSpy = vi.spyOn(api, "joinCode").mockResolvedValue({
      code: "JOINCODE1234",
      expiresAt: Date.now() + 600_000,
    });
    let finishWait!: (v: { id: string; kind: "computer_connect"; name: string; state: string }) => void;
    vi.spyOn(api, "waitNeed").mockImplementation(
      () =>
        new Promise((resolve) => {
          finishWait = resolve;
        }),
    );

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    qc.setQueryData(["me"], { id: "n1/ichiryu", login: "ichiryu", name: "ICHIRYU", app: "n1", node: "n1", admin: false, bash: false, public: true });
    qc.setQueryData(["apps"], { apps: [], logins: [], invites: [] });
    qc.setQueryData(["sessions"], []);

    const el = wrap(<ConfirmCard c={makeConnectNeed("cc-1")} at="s-1" />, qc);

    // Explicit disclosure (需写明): server, shell permissions + folder-only caveat, folder path, owner/revocation, and shareOrigin switch ON by default with persistence + turn-impact notice.
    expect(el.textContent).toContain("JasonYiL");
    expect(el.textContent).toContain("Kumo-2");
    expect(el.textContent).toContain("审计无线电工具箱代码");
    expect(el.textContent).toContain("Z:\\project\\业余无线电工具箱");
    expect(el.textContent).toContain(t("computerConnect.permShell"));
    expect(el.textContent).toContain(t("computerConnect.scopeShellNote"));
    expect(el.textContent).toContain(t("computerConnect.shareOrigin", { name: "kumo" }));
    expect(el.textContent).toContain(t("computerConnect.shareOriginHint", { name: "kumo" }));

    const shareSwitch = el.querySelector<HTMLButtonElement>('button[role="switch"]');
    expect(shareSwitch?.getAttribute("aria-checked")).toBe("true");

    const stage = () => el.querySelector("[data-computer-connect]");
    expect(stage()?.getAttribute("data-phase")).toBe("idle");

    const allowBtn = Array.from(el.querySelectorAll<HTMLButtonElement>("button")).find(
      (b) => b.textContent?.trim() === t("computerConnect.allowThis"),
    );
    expect(allowBtn).toBeDefined();
    act(() => allowBtn!.click());

    await until(() => {
      // shareOrigin defaults to true so the turn triggered by kumo can immediately use the newly connected computer.
      expect(joinSpy).toHaveBeenCalledWith({ need: "cc-1", computer: undefined, shareOrigin: true });
      expect(appCall).toHaveBeenCalledWith("AuthorizeComputer", {
        code: "JOINCODE1234",
        shell: true,
        path: "Z:\\project\\业余无线电工具箱",
      });
      expect(stage()?.getAttribute("data-phase")).toBe("connecting");
    });

    act(() => {
      finishWait({ id: "cc-1", kind: "computer_connect", name: "JasonYiL", state: "allowed" });
    });

    await until(() => {
      expect(stage()?.getAttribute("data-phase")).toBe("connected");
    });
  });

  it("unfolds a single-line OS-switchable Lite Bash command in browser mode and respects turning shareOrigin off", async () => {
    const joinSpy = vi.spyOn(api, "joinCode").mockResolvedValue({
      code: "WEBCODE999",
      expiresAt: Date.now() + 600_000,
    });
    vi.spyOn(api, "waitNeed").mockImplementation(() => new Promise(() => {}));

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    qc.setQueryData(["me"], { id: "n1/ichiryu", login: "ichiryu", name: "ICHIRYU", app: "n1", node: "n1", admin: false, bash: false, public: true });
    qc.setQueryData(["apps"], { apps: [], logins: [], invites: [] });
    qc.setQueryData(["sessions"], []);

    const el = wrap(<ConfirmCard c={makeConnectNeed("cc-2")} at="s-1" />, qc);

    // Toggle persistent grant OFF explicitly before requesting the command.
    const shareSwitch = el.querySelector<HTMLButtonElement>('button[role="switch"]');
    expect(shareSwitch?.getAttribute("aria-checked")).toBe("true");
    act(() => shareSwitch!.click());
    expect(shareSwitch?.getAttribute("aria-checked")).toBe("false");

    const scriptBtn = Array.from(el.querySelectorAll<HTMLButtonElement>("button")).find(
      (b) => b.textContent?.trim() === t("computerConnect.allowScript"),
    );
    expect(scriptBtn).toBeDefined();
    act(() => scriptBtn!.click());

    await until(() => {
      expect(joinSpy).toHaveBeenCalledWith({ need: "cc-2", shareOrigin: false });
      const pre = el.querySelector("pre");
      expect(pre?.textContent).toContain("/connect.ps1");
      expect(pre?.textContent).toContain("WEBCODE999");
      expect(pre?.textContent).toContain("--root 'Z:\\project\\业余无线电工具箱'");
    });

    const unixTab = Array.from(el.querySelectorAll<HTMLButtonElement>("button")).find(
      (b) => b.textContent?.trim() === "macOS / Linux",
    );
    expect(unixTab).toBeDefined();
    act(() => unixTab!.click());
    await until(() => {
      expect(el.querySelector("pre")?.textContent).toContain("/connect.sh");
      expect(el.querySelector("pre")?.textContent).not.toContain("--root");
      expect(el.textContent).toContain(t("computerConnect.scriptCrossOS"));
    });
  });

  it("keeps the connected state visible in its own channel when live needs clears, never leaks into other channels or ask queues, and leaves no residue", async () => {
    vi.spyOn(api, "joinCode").mockResolvedValue({
      code: "CH1CODE777",
      expiresAt: Date.now() + 600_000,
    });
    let resolved = false;
    vi.spyOn(api, "waitNeed").mockImplementation((id, waitSec) => {
      if (id === "cc-3" && (resolved || waitSec === 0)) {
        return Promise.resolve({
          id: "cc-3",
          kind: "computer_connect",
          name: "JasonYiL",
          state: resolved ? "allowed" : "pending",
        });
      }
      return new Promise(() => {});
    });

    const otherAsk: Ask = {
      requestId: "req-other",
      kind: "question",
      tool: "ask_user",
      card: { id: "card-other", kind: "question", title: "Question", summary: ["Which branch?"], options: [] },
      input: { questions: [{ question: "Which branch?", options: [{ label: "main" }] }] },
    };

    function ChannelConfirmSlot({ place, session, confirms }: { place: string; session: string; confirms: Need[] }) {
      const shown = useHeldConfirms(confirms, place);
      if (!shown.length) return null;
      return <Asks session={session} place={place} asks={[]} cwd="/" confirms={confirms} />;
    }

    function Harness({ live, view }: { live: Need[]; view: "ch-1" | "ch-2" }) {
      return (
        <div>
          {view === "ch-1" ? (
            <div data-testid="ch-1">
              <ChannelConfirmSlot place="ch-1:s-1" session="s-1" confirms={live} />
            </div>
          ) : (
            <div data-testid="ch-2">
              <ChannelConfirmSlot place="ch-2:s-2" session="s-2" confirms={[]} />
              {/* AskQueue mounts Asks without confirms prop */}
              <Asks session="s-2" asks={[otherAsk]} cwd="/" />
              {/* Same agent session s-1 in another channel ch-2 must also never inherit ch-1's held card */}
              <Asks session="s-1" asks={[otherAsk]} cwd="/" />
              <ChannelConfirmSlot place="ch-2:s-1" session="s-1" confirms={[]} />
            </div>
          )}
        </div>
      );
    }

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    qc.setQueryData(["me"], { id: "n1/ichiryu", login: "ichiryu", name: "ICHIRYU", app: "n1", node: "n1", admin: false, bash: false, public: true });
    qc.setQueryData(["apps"], { apps: [], logins: [], invites: [] });
    qc.setQueryData(["sessions"], []);

    const need = makeConnectNeed("cc-3");
    const el = wrap(<Harness live={[need]} view="ch-1" />, qc);

    const scriptBtn = Array.from(el.querySelectorAll<HTMLButtonElement>("button")).find(
      (b) => b.textContent?.trim() === t("computerConnect.allowScript"),
    );
    expect(scriptBtn).toBeDefined();
    act(() => scriptBtn!.click());

    await until(() => {
      expect(el.querySelector("[data-testid='ch-1'] [data-computer-connect]")?.getAttribute("data-phase")).toBe("connecting");
    });

    // Server resolves the need: live confirms becomes [] BEFORE the 25s waitNeed long-poll resolves.
    resolved = true;
    act(() => {
      root!.render(
        <QueryClientProvider client={qc}>
          <Harness live={[]} view="ch-1" />
        </QueryClientProvider>,
      );
    });

    // Card remains mounted in ch-1 showing the "connected" animation instead of vanishing at 0ms.
    await until(() => {
      const card = el.querySelector("[data-testid='ch-1'] [data-computer-connect]");
      expect(card).not.toBeNull();
      expect(card?.getAttribute("data-phase")).toBe("connected");
      expect(card?.textContent).toContain("JasonYiL");
    });

    // After the connected animation finishes, the card unmounts cleanly from ch-1.
    await until(() => {
      expect(el.querySelector("[data-computer-connect]")).toBeNull();
    });

    // Switching away while another script card (cc-4) is waiting immediately drops its hold without leaking to ch-2 or lingering.
    const need4 = makeConnectNeed("cc-4");
    act(() => {
      root!.render(
        <QueryClientProvider client={qc}>
          <Harness live={[need4]} view="ch-1" />
        </QueryClientProvider>,
      );
    });
    const scriptBtn4 = Array.from(el.querySelectorAll<HTMLButtonElement>("button")).find(
      (b) => b.textContent?.trim() === t("computerConnect.allowScript"),
    );
    act(() => scriptBtn4!.click());
    await until(() => {
      expect(el.querySelector("[data-testid='ch-1'] [data-computer-connect]")?.getAttribute("data-phase")).toBe("connecting");
    });

    // Switch to ch-2 where agents have open questions: ch-2 never shows ch-1's card, and ch-1's hold was purged on unmount.
    act(() => {
      root!.render(
        <QueryClientProvider client={qc}>
          <Harness live={[]} view="ch-2" />
        </QueryClientProvider>,
      );
    });
    expect(el.querySelector("[data-testid='ch-2']")?.textContent).toContain("Which branch?");
    expect(el.querySelector("[data-computer-connect]")).toBeNull();

    act(() => {
      root!.render(
        <QueryClientProvider client={qc}>
          <Harness live={[]} view="ch-1" />
        </QueryClientProvider>,
      );
    });
    expect(el.querySelector("[data-computer-connect]")).toBeNull();
  });
});
