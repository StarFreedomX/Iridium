// The empty channel's hand (src/chat/channel/hand.tsx handOf; docs/前端设计规范.md "空频道"): the
// roles, the one this person used last first, then a card for each kind detected; at most eight; fewer
// than three, a kind again with another of its models.
import { expect, test } from "vitest";
import type { Agent, AgentChoices, Role, Session } from "../src/api/types.gen";
import { agentModelCards, applyDecor, handOf, kindsUsed, serverRoleCards, smallHand, stageOf } from "../src/chat/channel/hand";

const role = (id: string, agent: Agent, used?: number, model?: string, persona?: string): Role => ({ id, name: id, agent, used, model, persona });
const name = (k: Agent) => k;
const keys = (cards: { key: string }[]) => cards.map((c) => c.key);

test("fewer than three: a kind again with another model, the ones used first", () => {
  const claude: AgentChoices = {
    efforts: [],
    models: [{ value: "opus", name: "Opus", default: true }, { value: "sonnet", name: "Sonnet" }, { value: "haiku", name: "Haiku" }],
    ran: "opus",
    picked: { haiku: "low" },
  };
  const codex: AgentChoices = { efforts: [], models: [{ value: "gpt", name: "GPT", default: true }, { value: "mini", name: "Mini" }] };
  const asked = (k: Agent) => (k === "claude" ? claude : k === "codex" ? codex : undefined);
  const one = handOf([], ["claude"], asked, name);
  expect(keys(one)).toEqual(["kind:claude", "kind:claude:haiku", "kind:claude:sonnet"]);
  expect(one[1]!.body).toEqual({ agent: "claude", model: "haiku" });
  expect(one[1]!.model).toBe("Haiku");
  expect(keys(handOf([], ["claude", "codex"], asked, name))).toEqual(["kind:claude", "kind:codex", "kind:claude:haiku"]);
  // A role of it runs haiku: not shown again as a kind's.
  expect(keys(handOf([role("r", "claude", 0, "haiku")], ["claude"], asked, name))).toEqual(["role:r", "kind:claude", "kind:claude:sonnet"]);
  // No model known besides: as many as there are, never two alike.
  expect(keys(handOf([], ["pi"], asked, name))).toEqual(["kind:pi"]);
});

test("the kinds this person started, the last first; none of a channel, a subagent or another's", () => {
  const row = (id: string, agent: Agent, at: number, more: Partial<Session> = {}): Session => ({ id, agent, cwd: "/", status: "idle", hosted: true, live: false, updatedAt: at, opener: "me", ...more });
  const used = kindsUsed([row("a", "claude", 5), row("b", "codex", 9), row("c", "claude", 7, { createdAt: 3 }), row("d", "pi", 99, { opener: "you" }), row("e", "dsh", 99, { subagent: true }), row("f", "claude", 99, { channel: true })], "me");
  expect([...used]).toEqual([["claude", 5], ["codex", 9]]);
  expect(kindsUsed([row("a", "claude", 5)], undefined).size).toBe(0);
});

test("mixes local and linked node roles and kinds by recent use, then roles before kinds and local before linked", () => {
  const cards = handOf(
    [role("loc-old", "claude", 10, undefined, "p"), role("loc-new", "claude", 0, undefined, "p")],
    ["claude", "codex"],
    () => undefined,
    name,
    8,
    {
      used: new Map([["codex", 30]]),
      far: [
        {
          id: "n1",
          name: "otae",
          roles: [role("far-hot", "claude", 50, undefined, "p"), role("far-unshared", "pi", 99, undefined, "p"), role("far-idle", "claude", 0, undefined, "p")],
          kinds: ["claude", "dsh"],
        },
      ],
      farKindsUsed: { "n1/dsh": 20 },
    },
  );
  // Used descending: far-hot(50) -> local codex(30) -> far dsh(20) -> loc-old(10);
  // Unused: local role(loc-new) -> far role(far-idle) -> local kind(claude) -> far kind(claude).
  // far-unshared(pi) is excluded because n1 does not share pi.
  expect(keys(cards)).toEqual([
    "far:n1:role:far-hot",
    "kind:codex",
    "far:n1:kind:dsh",
    "role:loc-old",
    "role:loc-new",
    "far:n1:role:far-idle",
    "kind:claude",
    "far:n1:kind:claude",
  ]);
  expect(cards[0]!.body).toEqual({ node: "n1", agent: "claude", role: "far-hot" });
  expect(cards[0]!.node).toEqual({ id: "n1", name: "otae" });
  expect(cards[2]!.body).toEqual({ node: "n1", agent: "dsh" });
  expect(cards[2]!.node).toEqual({ id: "n1", name: "otae" });
});

test("serverRoleCards lists all shared roles sorted by recent use and falls back to kinds when empty", () => {
  const farRoles = serverRoleCards(
    {
      id: "n1",
      name: "starfx",
      kinds: ["agy"],
      roles: [role("r-old", "agy", 10), role("r-hot", "agy", 50), role("r-unshared", "claude", 99)],
    },
    name,
  );
  expect(keys(farRoles)).toEqual(["far:n1:role:r-hot", "far:n1:role:r-old"]);
  expect(farRoles[0]!.body).toEqual({ node: "n1", agent: "agy", role: "r-hot" });

  const fallback = serverRoleCards({ id: "", name: "Kumo-2", kinds: ["claude", "codex"], roles: [] }, name);
  expect(keys(fallback)).toEqual(["kind:claude", "kind:codex"]);
});

test("agentModelCards expands all known models into cards with preset/attach overrides", () => {
  const choices: AgentChoices = {
    efforts: ["low", "high"],
    models: [
      { value: "hydrogen", name: "Gemini 4 Hydrogen", default: true },
      { value: "neon", name: "Gemini 4 Neon" },
      { value: "carbon", name: "Carbon" },
    ],
  };
  const cards = agentModelCards("agy", choices, name, { id: "n1", name: "starfx" }, { preset: "ptc" });
  expect(cards.map((c) => c.name)).toEqual(["Gemini 4 Hydrogen", "Gemini 4 Neon", "Carbon"]);
  expect(cards.map((c) => c.key)).toEqual(["far:n1:kind:agy", "far:n1:kind:agy:neon", "far:n1:kind:agy:carbon"]);
  expect(cards[0]!.body).toEqual({ node: "n1", agent: "agy", model: "hydrogen", preset: "ptc" });
  expect(cards[2]!.body).toEqual({ node: "n1", agent: "agy", model: "carbon", preset: "ptc" });
});

test("handOf restores recent non-role model, effort, preset and avatar ahead of bare default kind", () => {
  const cards = handOf(
    [role("r1", "claude", 10)],
    ["claude"],
    () => undefined,
    name,
    8,
    {
      far: [{ id: "n1", name: "starfx", roles: [], kinds: ["agy"] }],
      farKindsUsed: { "n1/agy": 80 },
      recent: [
        {
          node: "n1",
          agent: "agy",
          model: "carbon",
          effort: "high",
          avatar: "/v1/internal/agents/agy/avatar?model=carbon&node=n1",
          used: 90,
        },
      ],
    },
  );
  // Restored carbon card ranks first with exact model, effort and avatar; bare far:n1:kind:agy
  // is demoted to the unused tail instead of showing default Gemini 4 Hydrogen ahead of r1.
  expect(cards[0]!.key).toBe("far:n1:kind:agy:carbon");
  expect(cards[0]!.avatar).toBe("/v1/internal/agents/agy/avatar?model=carbon&node=n1");
  expect(cards[0]!.body).toEqual({ node: "n1", agent: "agy", model: "carbon", effort: "high" });
  expect(cards[1]!.key).toBe("role:r1");
  expect(cards.at(-1)!.key).toBe("far:n1:kind:agy");
});

test("handOf prefers persona-less role cards over duplicate plain model cards, while keeping roles with personas separate", () => {
  const agyChoices: AgentChoices = {
    efforts: ["low", "high"],
    models: [
      { value: "MODEL_H", name: "Gemini 4 Hydrogen", default: true },
      { value: "MODEL_N", name: "Gemini 4 Neon", resolved: "gemini-4-neon" },
    ],
  };
  const cards = handOf(
    [role("local-plain", "claude", 5)],
    ["claude", "codex"],
    () => undefined,
    name,
    8,
    {
      used: new Map([["claude", 40]]),
      far: [
        {
          id: "n1",
          name: "starfx",
          roles: [
            // Persona-less role matching Gemini 4 Neon via alias/value: suppresses plain MODEL_N card and lifts recency.
            role("koito", "agy", 10, "MODEL_N"),
            // Role WITH persona on Hydrogen: must NOT suppress plain Hydrogen card.
            role("reviewer", "agy", 5, "MODEL_H", "Review code strictly."),
          ],
          kinds: ["agy", "codex"],
        },
      ],
      recent: [
        { node: "n1", agent: "agy", model: "gemini-4-neon", effort: "high", used: 100 },
        { node: "n1", agent: "codex", used: 90 },
        { node: "n1", agent: "agy", model: "MODEL_H", effort: "medium", used: 20 },
      ],
      choices: (k, node) => (node === "n1" && k === "agy" ? agyChoices : undefined),
    },
  );
  // koito inherits the 100 recency from the suppressed plain gemini-4-neon launch; plain MODEL_N is gone.
  expect(cards[0]!.key).toBe("far:n1:role:koito");
  expect(cards[1]!.key).toBe("far:n1:kind:codex");
  // Local bare kind:claude is suppressed by persona-less local-plain role, which inherits claude's recency (40).
  expect(cards[2]!.key).toBe("role:local-plain");
  expect(keys(cards)).not.toContain("far:n1:kind:agy:gemini-4-neon");
  expect(keys(cards)).not.toContain("kind:claude");
  // Hydrogen has a role WITH a persona, so both the plain MODEL_H card and the persona role stay.
  expect(keys(cards)).toContain("far:n1:kind:agy:MODEL_H");
  expect(keys(cards)).toContain("far:n1:role:reviewer");
});

test("handOf filters hidden non-role and far-role tombstones unless launched more recently", () => {
  const agyChoices: AgentChoices = {
    efforts: [],
    models: [{ value: "MODEL_H", name: "Gemini 4 Hydrogen", default: true }, { value: "MODEL_N", name: "Gemini 4 Neon" }],
  };
  const cards = handOf(
    [],
    ["claude", "codex"],
    () => undefined,
    name,
    8,
    {
      far: [{ id: "n1", name: "starfx", roles: [role("r-hide", "agy", 50, "MODEL_N", "p")], kinds: ["agy", "codex"] }],
      recent: [
        { node: "n1", agent: "agy", model: "MODEL_N", used: 80 },
        { node: "n1", agent: "agy", model: "MODEL_N", hidden: true, used: 100 },
        { node: "n1", agent: "agy", model: "MODEL_H", hidden: true, used: 100 },
        { node: "n1", agent: "agy", role: "r-hide", hidden: true, used: 100 },
        { agent: "codex", hidden: true, used: 100 },
        // Re-launched AFTER being hidden: must reappear.
        { node: "n1", agent: "codex", used: 200 },
        { node: "n1", agent: "codex", hidden: true, used: 100 },
      ],
      choices: (k, node) => (node === "n1" && k === "agy" ? agyChoices : undefined),
    },
  );
  expect(keys(cards)).toEqual(["far:n1:kind:codex", "kind:claude"]);
});

test("handOf excludes decor cards while including unbound behaviour role cards on the latest kind", () => {
  const cards = handOf(
    [
      { id: "d1", kind: "decor", name: "", agent: "" as Agent, agentName: "Haruka", color: "#e22b30" },
      { id: "r-gen", name: "Architect", agent: "" as Agent, persona: "design carefully", used: 50 },
      role("r-bound", "claude", 10, "opus", "code"),
    ],
    ["claude", "codex"],
    () => undefined,
    name,
    8,
    { used: new Map([["codex", 80], ["claude", 20]]) },
  );
  expect(keys(cards)).not.toContain("role:d1");
  const gen = cards.find((c) => c.key === "role:r-gen")!;
  expect(gen).toBeDefined();
  expect(gen.agent).toBe("codex");
  expect(gen.body).toEqual({ agent: "codex", role: "r-gen" });
});

test("applyDecor overlays appearance without touching role, agent, model or effort", () => {
  const roleCard: Role = { id: "r1", name: "Supervisor", agent: "claude", model: "opus", effort: "high", color: "#014b13", persona: "review" };
  const decor: Role = { id: "d1", kind: "decor", name: "", agent: "" as Agent, agentName: "Haruka", color: "#e22b30", avatar: "/v1/internal/roles/d1/avatar" };
  const src = { key: "role:r1", name: "Claude", agent: "claude" as const, role: roleCard, body: { role: "r1" } };
  const picked = { ...src, body: { role: "r1", model: "sonnet", effort: "medium", nick: "Mina", color: "#014b13" } };

  const dressed = applyDecor(src, picked, decor);
  expect(dressed.decor?.id).toBe("d1");
  expect(dressed.body).toEqual({ role: "r1", decor: "d1", model: "sonnet", effort: "medium", nick: "Haruka", color: "#e22b30" });

  const undressed = applyDecor(src, dressed, undefined, { nick: "Yuki", color: "blue" });
  expect(undressed.decor).toBeUndefined();
  expect(undressed.body).toEqual({ role: "r1", model: "sonnet", effort: "medium", nick: "Yuki", color: "#014b13" });
});

test("handOf always binds a concrete fixed model (last used, else catalog default/first) onto recommended cards", () => {
  const codexChoices: AgentChoices = {
    efforts: ["low", "high"],
    models: [
      { value: "gpt-6.3-astra", name: "GPT-6.3-Astra", default: true },
      { value: "gpt-6.2-sol", name: "GPT-6.2-Sol" },
    ],
  };
  const claudeChoices: AgentChoices = {
    efforts: [],
    models: [{ value: "claude-sonnet", name: "Claude Sonnet" }],
  };
  const cards = handOf(
    [{ id: "r-nomodel", name: "星辰龙", agent: "codex", persona: "review", used: 50 }],
    ["codex", "claude"],
    () => undefined,
    name,
    8,
    {
      recent: [{ agent: "codex", model: "gpt-6.2-sol", used: 90 }],
      choices: (k) => (k === "codex" ? codexChoices : k === "claude" ? claudeChoices : undefined),
    },
  );
  // Model-less role card inherits last used model for codex ("gpt-6.2-sol").
  const roleCard = cards.find((c) => c.key === "role:r-nomodel")!;
  expect(roleCard.body.model).toBe("gpt-6.2-sol");
  expect(roleCard.model).toBe("GPT-6.2-Sol");
  // Unused claude kind card gets its first known model ("claude-sonnet").
  const claudeCard = cards.find((c) => c.key === "kind:claude")!;
  expect(claudeCard.body.model).toBe("claude-sonnet");
  expect(claudeCard.model).toBe("Claude Sonnet");
});

test("the small cards where the pane has little room, two whole on each side of a split", () => {
  expect(smallHand(0)).toBe(false); // not measured yet
  expect(smallHand(498, 460)).toBe(true); // an unfolded foldable, the sidebar beside it
  expect(smallHand(900, 380)).toBe(true); // a low window
  expect(smallHand(900, 700)).toBe(false);
  for (const w of [498, 592, 640, 900]) {
    const cw = smallHand(w, 700) ? 112 : 164, s = stageOf(6, 6, w, cw);
    expect(s.leftSlot(1).x + cw).toBeLessThanOrEqual(s.leftW + (smallHand(w, 700) ? 0 : 25));
  }
});
