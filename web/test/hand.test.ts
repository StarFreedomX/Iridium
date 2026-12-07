// The empty channel's hand (src/chat/channel/hand.tsx handOf; docs/前端设计规范.md "空频道"): the
// roles, the most recently used first, then a card for each kind detected; at most eight; fewer
// than three, a kind again with another of its models.
import { expect, test } from "vitest";
import type { Agent, AgentChoices, Role } from "../src/api/types.gen";
import { handOf, MOST } from "../src/chat/channel/hand";

const role = (id: string, agent: Agent, used?: number, model?: string): Role => ({ id, name: id, agent, used, model });
const name = (k: Agent) => k;
const none = () => undefined;
const keys = (cards: { key: string }[]) => cards.map((c) => c.key);

test("roles by their last use, then each kind", () => {
  const roles = [role("a", "claude"), role("b", "dsh", 5), role("c", "codex", 9), role("d", "pi")];
  expect(keys(handOf(roles, ["claude", "codex", "dsh"], none, name))).toEqual(["role:c", "role:b", "role:a", "role:d", "kind:claude", "kind:codex", "kind:dsh"]);
});

test("at most eight, the roles first", () => {
  const roles = Array.from({ length: 10 }, (_, i) => role(`r${i}`, "claude", i));
  const hand = handOf(roles, ["claude", "pi"], none, name);
  expect(hand).toHaveLength(MOST);
  expect(hand[0]!.key).toBe("role:r9");
  expect(hand.every((c) => c.role)).toBe(true);
  expect(handOf(roles.slice(0, 7), ["claude", "pi"], none, name).map((c) => c.key).slice(-1)).toEqual(["kind:claude"]);
});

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
