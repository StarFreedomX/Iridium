// Quota: every account read, each with its read time (AccountsQuota); which windows are a model's,
// which are drawn as bars; read again (quota.ts refreshQuota; kumo, 2026-12-04: entered, the bars
// were hours old), one out at a time an account, none again within a minute.
import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { queryClient } from "../src/api/client";
import type { AgentInfo, Quota } from "../src/api/types.gen";
import { AccountsQuota, barRows, QuotaBars, SessionQuotaRow } from "../src/chat/meters";
import { sessionQuotaQ } from "../src/chats";
import { t } from "../src/i18n";
import { compactQuotaBars } from "../src/mobiledock";
import { forgetRefreshes, quotaAgents, quotaRead, refreshQuota, windowFor } from "../src/quota";

/** This machine's own page, logged in as a person (docs/node.md "本机"). */
const LOCAL_ME = { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, public: false, admin: true, bash: true, usedToday: 0 };

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const roots: ReturnType<typeof createRoot>[] = [];
function draw(node: ReactNode): HTMLDivElement {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  act(() => root.render(<QueryClientProvider client={queryClient}>{node}</QueryClientProvider>));
  return host;
}
const flush = () => act(async () => void (await new Promise((r) => setTimeout(r, 0))));

const HOUR = 3_600_000;
const quota = (pct: number, at: number): Quota => ({
  agents: [
    { agent: "claude", account: "a@example.com", windows: [{ group: "session", percent: pct }, { group: "weekly", percent: 40 }], at, live: false },
    { agent: "dsh", windows: [], balance: [{ currency: "CNY", total: 9.5, granted: 0, toppedUp: 9.5 }], at, live: false },
  ],
});

beforeEach(() => {
  forgetRefreshes();
  queryClient.clear();
  queryClient.setQueryData(["me"], LOCAL_ME);
});
afterEach(() => {
  for (const r of roots.splice(0)) act(() => r.unmount());
  vi.unstubAllGlobals();
  vi.useRealTimers();
  document.body.innerHTML = "";
});

test("Iridium's quota: each account read, its agent, account and read time; none, nothing", () => {
  const q = quota(10, Date.now() - 2 * HOUR);
  expect(quotaRead(q).map((a) => a.agent)).toEqual(["claude", "dsh"]);
  // A balance alone comes with windows null (dsh, as the server said it): none, not a crash.
  const bare = { agents: [{ agent: "dsh", windows: null, balance: [{ currency: "CNY", total: 1 }], at: 1, live: false }] } as unknown as typeof q;
  expect(quotaRead(bare).map((a) => a.windows)).toEqual([[]]);
  // Read again: those Iridium's computer has that report a quota, and any read before.
  const infos = [{ agent: "claude", quota: true }, { agent: "pi", quota: false }, { agent: "codex", quota: true }] as AgentInfo[];
  expect(quotaAgents([{ agent: "claude" }, { agent: "pi" }], infos, q)).toEqual(["claude", "dsh"]);
  expect(quotaAgents([], infos, q)).toEqual(["claude", "dsh"]);
  queryClient.setQueryData(["quota"], q);
  const here = draw(<AccountsQuota />);
  expect(here.querySelectorAll("section")).toHaveLength(2);
  expect(here.textContent).toContain("a@example.com");
  expect(here.querySelectorAll('[role="meter"]')).toHaveLength(2);
  expect(here.textContent).toContain(t("quota.read", { ago: t("ago.hour", { n: 2 }) }));
  expect(here.textContent).toContain(t("quota.balance"));
  queryClient.setQueryData(["quota"], { agents: [] });
  expect(draw(<AccountsQuota />).textContent).toBe("");
  // One that ran at another computer (before 2026-12-04): no account's bars are its own.
  queryClient.setQueryData(sessionQuotaQ("s1").queryKey, q.agents[0]);
  expect(draw(<QuotaBars agent="claude" session="s1" usageAt={{}} machine="pc" live={false} using={[]} compact />).textContent).toBe("");
});

test("OpenCode Go's three windows are all said; one past its reset is empty again", () => {
  expect(quotaRead({ agents: [{
    agent: "opencode", provider: "opencode-go", windows: [{ group: "session", percent: 78, resetsAt: 1 }], at: 1, live: false,
  }] })[0]?.windows[0]?.percent).toBe(0);
  const model = "opencode-go/deepseek-v4.1-flash";
  queryClient.setQueryData(sessionQuotaQ("go", model).queryKey, {
    agent: "opencode", provider: "opencode-go", windows: [
      { group: "session", percent: 0 },
      { group: "weekly", percent: 38 },
      { group: "monthly", percent: 30 },
    ], at: Date.now(), live: true,
  });
  const el = draw(<QuotaBars agent="opencode" session="go" usageAt={{}} live using={[model]} compact />);
  expect(el.querySelector("button")?.getAttribute("aria-label")).toMatch(/OpenCode Go.*0%.*38%.*30%/);
});

test("the bars: the most used of each span, over an agent's models and over its nodes", () => {
  const agyWindows = [
    { group: "session", model: "Gemini", percent: 45 },
    { group: "weekly", model: "Gemini", percent: 22 },
    { group: "session", model: "Claude · GPT", percent: 0 },
    { group: "weekly", model: "Claude · GPT", percent: 0 },
  ];
  const [shortRow, longRow] = barRows(agyWindows);
  expect(shortRow).toEqual([{ group: "session", model: "Gemini", percent: 45 }]);
  expect(longRow).toEqual([{ group: "weekly", model: "Gemini", percent: 22 }]);

  // Multi-node HomeWindow entries merge per (group, model) by peak percent across nodes.
  expect(
    compactQuotaBars([
      { agent: "codex", node: "codex-a", group: "weekly", percent: 15 },
      { agent: "codex", node: "codex-b", group: "weekly", percent: 100 },
      { agent: "codex", node: "codex-c", group: "weekly", percent: 85 },
    ]),
  ).toEqual([null, 100]);
});

test("windowFor matches Orchestrator models to Gemini and prevents GPT-5.3-Codex prefix collision with Spark", () => {
  const gemini = { group: "session", model: "Gemini", percent: 35 };
  const thirdParty = { group: "session", model: "Claude · GPT", percent: 0 };
  for (const m of ["gemini-pro-orchestrator", "gemini-pro-orchestrator-neon", "Orchestrator (Carbon)", "Orchestrator (Neon)"]) {
    expect(windowFor(gemini, [m], [gemini, thirdParty])).toBe(true);
    expect(windowFor(thirdParty, [m], [gemini, thirdParty])).toBe(false);
  }
  const codexBase = { group: "weekly", model: "GPT-5.3-Codex", percent: 20 };
  const codexSpark = { group: "weekly", model: "GPT-5.3-Codex-Spark", percent: 65 };
  const both = [codexBase, codexSpark];
  expect(windowFor(codexBase, ["gpt-5.3-codex"], both)).toBe(true);
  expect(windowFor(codexSpark, ["gpt-5.3-codex"], both)).toBe(false);
  expect(windowFor(codexBase, ["gpt-5.3-codex-spark"], both)).toBe(false);
  expect(windowFor(codexBase, ["gpt-5.3-codex-spark"])).toBe(false);
  expect(windowFor(codexSpark, ["gpt-5.3-codex-spark"], both)).toBe(true);
});

test("sessions of one account share its quota: read again once for all of them (docs/前端设计规范.md 额度在打开时读)", async () => {
  const initial = {
    agent: "agy" as const,
    account: "team@example.com",
    windows: [
      { group: "session", model: "Gemini", percent: 28 },
      { group: "session", model: "Claude · GPT", percent: 0 },
    ],
    at: Date.now(),
    live: true,
  };
  // Prefetched without model (as nodeAgentsAhead does).
  queryClient.setQueryData(sessionQuotaQ("nodeA:s1").queryKey, initial);
  const cardRow = draw(<SessionQuotaRow agent="agy" session="nodeA:s1" usageAt={{}} live using={["Orchestrator (Neon)"]} />);
  await flush();
  expect(cardRow.textContent).toContain("28%");
  expect(cardRow.textContent).not.toContain("Claude");

  for (const id of ["s1", "s2", "s3", "s4", "s5"]) {
    queryClient.setQueryData(sessionQuotaQ(id).queryKey, {
      agent: "claude",
      account: "shared@example.com",
      windows: [{ group: "session", percent: 12 }],
      at: Date.now() - 10_000,
      live: true,
    });
  }
  const refreshed = {
    agent: "claude" as const,
    account: "shared@example.com",
    windows: [{ group: "session", percent: 44 }],
    at: Date.now(),
    live: true,
  };
  let sessionRefreshCalls = 0;
  vi.stubGlobal("fetch", async (url: string) => {
    if (String(url).includes("refresh=1")) sessionRefreshCalls++;
    return new Response(JSON.stringify(refreshed), { headers: { "content-type": "application/json" } });
  });
  for (const id of ["s1", "s2", "s3", "s4", "s5"]) refreshQuota("claude", id, queryClient, "claude-opus-4-6");
  await flush();
  expect(sessionRefreshCalls).toBe(1);
  for (const id of ["s1", "s2", "s3", "s4", "s5"]) {
    expect(queryClient.getQueryData<typeof refreshed>(sessionQuotaQ(id).queryKey)?.windows[0]?.percent).toBe(44);
  }
});
