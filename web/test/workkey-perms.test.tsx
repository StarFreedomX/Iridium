import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, knowMe } from "../src/api/client";
import type { SessionState, TurnHolder } from "../src/api/types.gen";
import type { AgentRow } from "../src/chat/channel/lib";
import { lendActs } from "../src/chat/channel/menu";
import { lendWork, unlendWork, WorkKey } from "../src/chat/channel/workkey";
import { t } from "../src/i18n";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const CH = "ch-perm";
const SID = "s-agent";
const ME = { id: "home/kumo", name: "kumo", app: "home", node: "home", login: "kumo", local: false, public: false, admin: true, bash: true, usedToday: 0 };

const agent: AgentRow = { session: SID, member: `home/agent:${SID}`, agent: "claude", nick: "Keiji", name: "Keiji", status: "running", on: [] };

const makeState = (turnHolders?: TurnHolder[], turnRevoked?: boolean): SessionState =>
  ({
    id: SID,
    agent: "claude",
    cwd: "",
    status: "running",
    hosted: true,
    live: true,
    updatedAt: 1,
    asks: [],
    tasks: [],
    queue: [],
    end: 0,
    proc: 1,
    ...(turnHolders ? { turnHolders } : {}),
    ...(turnRevoked ? { turnRevoked } : {}),
  }) as unknown as SessionState;

let qc: QueryClient;
const roots: ReturnType<typeof createRoot>[] = [];

beforeEach(() => {
  qc = new QueryClient({ defaultOptions: { queries: { enabled: false, retry: false } } });
  knowMe(ME);
  qc.setQueryData(["me"], ME);
});

afterEach(async () => {
  while (roots.length) {
    const r = roots.pop()!;
    await act(async () => r.unmount());
  }
  unlendWork(CH);
  qc.clear();
  document.body.innerHTML = "";
  vi.restoreAllMocks();
});

async function draw(ui: ReactNode) {
  const host = document.createElement("div");
  document.body.appendChild(host);
  const root = createRoot(host);
  roots.push(root);
  await act(async () =>
    root.render(
      <QueryClientProvider client={qc}>
        <Tooltip.Provider>{ui}</Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  return host;
}

test("WorkKey offers only the viewer a way to revoke their permission", async () => {
  const holders: TurnHolder[] = [
    { who: "home/kumo", name: "kumo", role: "member", initiator: true },
    { who: "home/alice", name: "alice", role: "member" },
    { who: "home/guest", name: "guest", role: "restricted" },
  ];
  lendWork(CH, { agents: [agent], stateAt: () => makeState(holders), msgs: [], jump: () => {}, may: true, solo: true });
  const revoke = vi.spyOn(api, "revokeTurnPermission").mockResolvedValue({ ok: true, changed: true, turnHolders: holders.slice(1), turnRevoked: false });

  const el = await draw(<WorkKey id={CH} />);
  expect(el.querySelector('[data-testid="work-perm-bar"]')).toBeNull();

  // Open popup and verify Line 2 shows all holders, only viewer's own chip has the revoke button.
  const trigger = el.querySelector<HTMLButtonElement>("button")!;
  await act(async () => {
    trigger.click();
    await Promise.resolve();
  });
  const strip = document.body.querySelector(`[data-testid="turn-perms-${SID}"]`);
  expect(strip).toBeTruthy();
  expect(strip!.textContent).toContain(t("bar.perms"));
  expect(strip!.textContent).toContain("kumo");
  expect(strip!.textContent).toContain("alice");
  expect(strip!.textContent).toContain("guest");
  expect(strip!.textContent).toContain(t("access.user"));
  const revokeBtns = strip!.querySelectorAll<HTMLButtonElement>(`button[aria-label="${t("bar.revokePerm")}"]`);
  expect(revokeBtns).toHaveLength(1);

  await act(async () => revokeBtns[0]!.click());
  expect(revoke).toHaveBeenCalledWith(SID);
});

test("WorkKey shows empty permission label when all holders were revoked", async () => {
  lendWork(CH, { agents: [agent], stateAt: () => makeState([], true), msgs: [], jump: () => {}, may: true, solo: true });
  const el = await draw(<WorkKey id={CH} />);

  const trigger = el.querySelector<HTMLButtonElement>("button")!;
  await act(async () => {
    trigger.click();
    await Promise.resolve();
  });
  const strip = document.body.querySelector(`[data-testid="turn-perms-${SID}"]`);
  expect(strip?.textContent).toContain(t("bar.noPerm"));
  expect(strip?.querySelector("button")).toBeNull();
});

test("the one holder left has no way to revoke", async () => {
  const holders: TurnHolder[] = [{ who: "home/kumo", name: "kumo", role: "member", initiator: true }];
  lendWork(CH, { agents: [agent], stateAt: () => makeState(holders), msgs: [], jump: () => {}, may: true, solo: true });
  const el = await draw(<WorkKey id={CH} />);

  const trigger = el.querySelector<HTMLButtonElement>("button")!;
  await act(async () => {
    trigger.click();
    await Promise.resolve();
  });
  const strip = document.body.querySelector(`[data-testid="turn-perms-${SID}"]`);
  expect(strip?.textContent).toContain("kumo");
  expect(strip?.querySelector("button")).toBeNull();
});

test("WorkKey's rows call their agent in the composer, by what calls it, the panel shut; no key where nothing may be said", async () => {
  const unnamed: AgentRow = { session: "s2", member: "home/agent:s2", agent: "claude", nick: "Opus", call: "home/agent:s2", name: "Opus", status: "running", on: [] };
  const back = () => ({ ...makeState(), tasks: [{ id: "t1", kind: "shell", description: "sleep 9", since: 1 }] }) as unknown as SessionState;
  lendWork(CH, { agents: [agent, unnamed], stateAt: back, msgs: [], jump: () => {}, may: true, solo: false });
  const keys = () => [...document.body.querySelectorAll<HTMLElement>(`[role="menuitem"][aria-label="${t("channel.call")}"]`)];
  const frame = () => act(async () => void (await new Promise((r) => requestAnimationFrame(() => r(undefined)))));

  const call = vi.fn();
  const takeBack = lendActs(CH, { call });
  const el = await draw(<WorkKey id={CH} />);
  const trigger = el.querySelector<HTMLButtonElement>("button")!;
  for (const [i, to] of ["Keiji", "home/agent:s2"].entries()) {
    await act(async () => trigger.click());
    expect(keys()).toHaveLength(2);
    await act(async () => keys()[i]!.click());
    await frame();
    expect(call).toHaveBeenLastCalledWith(to);
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
  }
  expect(call).toHaveBeenCalledTimes(2);

  takeBack();
  await act(async () => trigger.click());
  expect(document.body.querySelector(".wb-task")).toBeTruthy();
  expect(keys()).toHaveLength(0);
});
