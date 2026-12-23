// An agent's quota on its card, in its menu and beside its card in the hand (kumo, 2026-12-19/20): the
// account its model runs on, none to a guest.
import { Menu } from "@base-ui/react/menu";
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { queryClient } from "../src/api/client";
import { InPopup } from "../src/api/query";
import type { AgentQuota, QuotaWindow, Session, SessionState } from "../src/api/types.gen";
import { AgentCard, MemberItems } from "../src/chat/channel/members";
import { CU_HOME, CUScreenKey } from "../src/chat/channel/cuscreen";
import { CardQuotaBars } from "../src/chat/meters";
import { sessionQuotaQ } from "../src/chats";
import { t } from "../src/i18n";
import { setOwnNode } from "../src/places";
import { quotaFor, quotaQ, shortWindowTag, usageQuotaQ } from "../src/quota";
import { setCarried } from "../src/store";
import { MenuPortal } from "../src/ui";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const OWNER = { id: "home/me", node: "home", name: "Me", login: "me", app: "home", bash: true, shell: true, admin: true };
const GUEST = { id: "home/guest", node: "home", name: "Guest", login: "guest", app: "home", bash: false, shell: false, admin: false };
const SESSION: Session = { id: "s1", agent: "claude", cwd: "/w", status: "idle", hosted: true, live: true, updatedAt: 1 };
const LIVE: SessionState = { ...SESSION, model: "claude-sonnet-4", asks: [], tasks: [], queue: [], end: 0, proc: 1 };
const AGENT = { session: "s1", member: "home/agent:s1", agent: "claude" as const, nick: "builder", name: "Claude", status: "idle" as const, on: [] };

const CLAUDE_QUOTA: AgentQuota = {
  agent: "claude",
  at: Date.now() - 60_000,
  live: true,
  windows: [
    { group: "session", percent: 42, resetsAt: Date.now() + 3_600_000 },
    { group: "weekly", percent: 85, resetsAt: Date.now() + 86_400_000 },
    { group: "weekly", model: "Fable", percent: 20 },
  ],
};

const DSH_QUOTA: AgentQuota = {
  agent: "dsh",
  provider: "deepseek-official",
  at: Date.now() - 60_000,
  live: true,
  windows: [],
  balance: [{ currency: "CNY", total: 12.34, granted: 2.34, toppedUp: 10 }],
};

const DSH_MISTRAL_QUOTA: AgentQuota = {
  agent: "dsh",
  provider: "mistral",
  at: Date.now() - 30_000,
  live: true,
  windows: [{ group: "vibe", percent: 31 }],
};

const PI_CODEX_QUOTA: AgentQuota = {
  agent: "pi",
  provider: "openai-codex",
  at: Date.now() - 30_000,
  live: true,
  windows: [{ group: "weekly", percent: 24 }],
};

const PI_DEEPSEEK_QUOTA: AgentQuota = {
  agent: "pi",
  provider: "deepseek",
  at: Date.now() - 20_000,
  live: true,
  windows: [],
  balance: [{ currency: "CNY", total: 85, granted: 10, toppedUp: 75 }],
};

const roots: ReturnType<typeof createRoot>[] = [];
async function draw(node: ReactNode, inPopup = false): Promise<HTMLDivElement> {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  const tree = inPopup ? <InPopup value={true}>{node}</InPopup> : node;
  await act(async () =>
    root.render(
      <QueryClientProvider client={queryClient}>
        <Tooltip.Provider>{tree}</Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  return host;
}

const inMenu = (node: ReactNode) => (
  <Menu.Root open>
    <MenuPortal>
      <Menu.Positioner>
        <Menu.Popup>{node}</Menu.Popup>
      </Menu.Positioner>
    </MenuPortal>
  </Menu.Root>
);

beforeEach(() => {
  setOwnNode("home");
  queryClient.clear();
  vi.stubGlobal("fetch", async () => new Response("{}", { status: 404, headers: { "content-type": "application/json" } }));
  queryClient.setQueryData(["me"], OWNER);
  queryClient.setQueryData(["members", "c1"], { channel: "c1", multi: true, members: [], joined: true });
  queryClient.setQueryData(sessionQuotaQ("s1", LIVE.model).queryKey, CLAUDE_QUOTA);
  setCarried("list", [SESSION]);
  setCarried("session:s1", LIVE);
  location.hash = "#/s/c1";
});

afterEach(() => {
  for (const r of roots.splice(0)) act(() => r.unmount());
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
});

describe("shortWindowTag", () => {
  test("shortens spans and disambiguates shared model families", () => {
    const claude: QuotaWindow[] = [
      { group: "session", percent: 42 },
      { group: "weekly", percent: 85 },
      { group: "weekly", model: "Fable", percent: 20 },
    ];
    expect(claude.map((w) => shortWindowTag(w, claude))).toEqual(["5h", "7d", "Fable"]);

    const agy: QuotaWindow[] = [
      { group: "session", model: "Gemini", percent: 10 },
      { group: "weekly", model: "Gemini", percent: 50 },
      { group: "session", model: "Claude · GPT-OSS", percent: 30 },
    ];
    expect(agy.map((w) => shortWindowTag(w, agy))).toEqual(["Gemini 5h", "Gemini 7d", "Claude"]);
  });
});

describe("an agent's quota on its card and in its menu", () => {
  test("each window on the card; pressed, its details, from there the usage", async () => {
    const done = vi.fn();
    const el = await draw(<AgentCard channel="c1" a={AGENT} may done={done} />, true);
    expect(el.textContent).toContain("5h");
    expect(el.textContent).toContain("42%");
    expect(el.textContent).toContain("7d");
    expect(el.textContent).toContain("85%");
    expect(el.textContent).toContain("Fable");
    expect(el.textContent).toContain("20%");
    const trigger = [...el.querySelectorAll("button")].find((b) => b.getAttribute("aria-label")?.includes("42%"));
    expect(trigger).toBeTruthy();
    await act(async () => trigger!.click());
    expect(document.body.querySelectorAll('[role="meter"]').length).toBe(3);
    const stats = [...document.body.querySelectorAll("button")].find((b) => b.textContent?.includes(t("quota.stats")));
    expect(stats).toBeTruthy();
    await act(async () => stats!.click());
    expect(done).toHaveBeenCalledOnce();
    expect(location.hash).toBe("#/settings/usage");
  });

  test("AgentCard shows balance for dsh only on deepseek-official models and hides it otherwise", async () => {
    setCarried("list", [{ ...SESSION, id: "d1", agent: "dsh" }]);
    setCarried("session:d1", { ...LIVE, id: "d1", agent: "dsh", model: "deepseek-official/deepseek-flash" });
    queryClient.setQueryData(sessionQuotaQ("d1", "deepseek-official/deepseek-flash").queryKey, DSH_QUOTA);
    const official = await draw(<AgentCard channel="c1" a={{ ...AGENT, session: "d1", member: "home/agent:d1", agent: "dsh" }} may done={() => {}} />, true);
    expect(official.textContent).toContain(t("quota.balance"));
    expect(official.textContent).toContain("12.34");

    // Non-official provider must never show the cached deepseek-official balance.
    setCarried("session:d1", { ...LIVE, id: "d1", agent: "dsh", model: "deepseek/deepseek-flash" });
    queryClient.setQueryData(sessionQuotaQ("d1", "deepseek/deepseek-flash").queryKey, DSH_QUOTA);
    const thirdParty = await draw(<AgentCard channel="c1" a={{ ...AGENT, session: "d1", member: "home/agent:d1", agent: "dsh" }} may done={() => {}} />, true);
    expect(thirdParty.textContent).not.toContain("12.34");

    // Plugin quota for dsh (e.g. mistral) shows its own windows instead of DeepSeek balance.
    setCarried("session:d1", { ...LIVE, id: "d1", agent: "dsh", model: "mistral/deepseek-flash" });
    queryClient.setQueryData(sessionQuotaQ("d1", "mistral/deepseek-flash").queryKey, DSH_MISTRAL_QUOTA);
    const mistral = await draw(<AgentCard channel="c1" a={{ ...AGENT, session: "d1", member: "home/agent:d1", agent: "dsh" }} may done={() => {}} />, true);
    expect(mistral.textContent).toContain("vibe");
    expect(mistral.textContent).toContain("31%");
    expect(mistral.textContent).not.toContain("12.34");
  });

  test("AgentCard and MemberItems show pi plugin quota matching the session provider", async () => {
    setCarried("list", [{ ...SESSION, id: "p1", agent: "pi" }]);
    setCarried("session:p1", { ...LIVE, id: "p1", agent: "pi", model: "openai-codex/gpt-5.4" });
    queryClient.setQueryData(sessionQuotaQ("p1", "openai-codex/gpt-5.4").queryKey, PI_CODEX_QUOTA);
    const pi = { ...AGENT, session: "p1", member: "home/agent:p1", agent: "pi" as const };
    const card = await draw(<AgentCard channel="c1" a={pi} may done={() => {}} />, true);
    expect(card.textContent).toContain("7d");
    expect(card.textContent).toContain("24%");
    await draw(inMenu(<MemberItems channel="c1" a={pi} may call={() => {}} ask={() => {}} />), true);
    expect(document.body.textContent).toContain("24%");
  });

  test("guest user sees no quota row on AgentCard or MemberItems", async () => {
    queryClient.setQueryData(["me"], GUEST);
    const guestCard = await draw(<AgentCard channel="c1" a={AGENT} may done={() => {}} />, true);
    expect(guestCard.textContent).not.toContain("42%");
    await draw(inMenu(<MemberItems channel="c1" a={AGENT} may call={() => {}} ask={() => {}} />), true);
    expect(document.body.textContent).not.toContain("42%");
  });

  test("the screen's key: in any channel and at home for one with the host, none for a guest", async () => {
    for (const id of ["c1", "other/c1", CU_HOME]) {
      const el = await draw(<CUScreenKey id={id} />);
      expect(el.querySelector(`button[aria-label="${t("cu.screen")}"]`)).toBeTruthy();
    }
    queryClient.setQueryData(["me"], GUEST);
    const guest = await draw(<CUScreenKey id="c1" />);
    expect(guest.querySelector(`button[aria-label="${t("cu.screen")}"]`)).toBeNull();
  });
});

describe("quotaFor provider matching", () => {
  test("matches provider-scoped pi and dsh quotas strictly by provider/ prefix", () => {
    const all = [CLAUDE_QUOTA, DSH_QUOTA, DSH_MISTRAL_QUOTA, PI_CODEX_QUOTA, PI_DEEPSEEK_QUOTA];
    expect(quotaFor(all, "claude", ["claude-sonnet-4"])).toBe(CLAUDE_QUOTA);
    expect(quotaFor(all, "dsh", ["deepseek-official/deepseek-flash"])).toBe(DSH_QUOTA);
    expect(quotaFor(all, "dsh", ["deepseek/deepseek-flash"])).toBeUndefined();
    expect(quotaFor(all, "dsh", ["deepseek-flash"])).toBeUndefined();
    expect(quotaFor(all, "dsh", ["mistral/deepseek-flash"])).toBe(DSH_MISTRAL_QUOTA);
    expect(quotaFor(all, "pi", ["openai-codex/gpt-5.4"])).toBe(PI_CODEX_QUOTA);
    expect(quotaFor(all, "pi", ["deepseek/deepseek-chat"])).toBe(PI_DEEPSEEK_QUOTA);
    expect(quotaFor(all, "pi", ["anthropic/claude-sonnet-4"])).toBeUndefined();
    expect(quotaFor(all, "pi", [])).toBeUndefined();
  });
});

describe("CardQuotaBars beside hand card avatar", () => {
  test("renders matching provider quotas for dsh and pi, nothing for unmatched/remote/guest", async () => {
    queryClient.setQueryData(quotaQ.queryKey, {
      agents: [
        CLAUDE_QUOTA,
        DSH_QUOTA,
        DSH_MISTRAL_QUOTA,
        PI_CODEX_QUOTA,
        PI_DEEPSEEK_QUOTA,
        {
          agent: "codex",
          at: Date.now(),
          live: true,
          windows: [
            { group: "session", percent: 25 },
            { group: "weekly", model: "GPT-5.3-Codex-Spark", percent: 70 },
          ],
        },
      ],
    });

    /** What the bars say (their name); none drawn, nothing. */
    const says = async (agent: "claude" | "codex" | "dsh" | "pi" | "agy", model: string, at: { node?: string; local?: boolean } = {}) =>
      (await draw(<CardQuotaBars agent={agent} using={[model]} local={at.local ?? true} node={at.node} picked={false} phone={false} />)).querySelector('[role="img"]')?.getAttribute("aria-label") ?? "";

    expect(await says("claude", "claude-sonnet-4")).toMatch(/42%.*85%.*20%/);
    // Only the windows its model counts in.
    const codex = await says("codex", "gpt-5.3-codex");
    expect(codex).toContain("25%");
    expect(codex).not.toContain("70%");
    // dsh: DeepSeek's own balance for its own models alone; a plugin's quota for its provider's.
    expect(await says("dsh", "deepseek-official/deepseek-flash")).toContain("12.34");
    expect(await says("dsh", "deepseek/deepseek-flash")).toBe("");
    expect(await says("dsh", "deepseek-flash")).toBe("");
    expect(await says("dsh", "mistral/deepseek-flash")).toContain("31%");
    // pi: each provider's.
    expect(await says("pi", "openai-codex/gpt-5.4")).toContain("24%");
    expect(await says("pi", "deepseek/deepseek-chat")).toContain("85.00");
    expect(await says("pi", "anthropic/claude-sonnet-4")).toBe("");

    // One of a linked node's: that node's account, never the one here.
    queryClient.setQueryData(usageQuotaQ("used").queryKey, {
      agents: [
        CLAUDE_QUOTA,
        {
          agent: "agy",
          node: "starfx",
          at: Date.now(),
          live: true,
          windows: [
            { group: "session", model: "Gemini", percent: 18 },
            { group: "weekly", model: "Gemini", percent: 36 },
            { group: "session", model: "Claude · GPT-OSS", percent: 90 },
          ],
        },
      ],
    });
    const far = await says("agy", "Gemini Carbon", { node: "starfx" });
    expect(far).toMatch(/18%.*36%/);
    expect(far).not.toContain("90%");
    expect(await says("claude", "claude-sonnet-4", { node: "starfx" })).toBe("");

    // Another Iridium's channel, and a guest: none.
    expect(await says("claude", "claude-sonnet-4", { local: false })).toBe("");
    queryClient.setQueryData(["me"], GUEST);
    expect(await says("claude", "claude-sonnet-4")).toBe("");
  });
});
