// The empty channel's hand (src/chat/channel/hand.tsx handOf; docs/前端设计规范.md "空频道"): the
// roles, the one this person used last first, then a card for each kind detected; at most eight; fewer
// than three, a kind again with another of its models.
import { expect, test } from "vitest";
import type { Agent, AgentChoices, Role, Session } from "../src/api/types.gen";
import { deckAt, handOf, kindsUsed, knownModel, MOST } from "../src/chat/channel/hand";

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

test("the kinds this person started, the last first; none of a channel, a subagent or another's", () => {
  const row = (id: string, agent: Agent, at: number, more: Partial<Session> = {}): Session => ({ id, agent, cwd: "/", status: "idle", hosted: true, live: false, updatedAt: at, opener: "me", ...more });
  const used = kindsUsed([row("a", "claude", 5), row("b", "codex", 9), row("c", "claude", 7, { createdAt: 3 }), row("d", "pi", 99, { opener: "you" }), row("e", "dsh", 99, { subagent: true }), row("f", "claude", 99, { channel: true })], "me");
  expect([...used]).toEqual([["claude", 5], ["codex", 9]]);
  expect(kindsUsed([row("a", "claude", 5)], undefined).size).toBe(0);
});

test("a placeholder is no model", () => {
  expect(["", "default", "unknown/unknown", "unknown"].map(knownModel)).toEqual([false, false, false, false]);
  expect(["opus", "deepseek/flash", "Opus 5.5"].map(knownModel)).toEqual([true, true, true]);
});

test("the phone's deck: all of it in the width; one in front whole, over the rest, its neighbours pushed aside", () => {
  const w = 390, cw = 120;
  for (const all of [2, 4, 9]) {
    const rest = Array.from({ length: all }, (_, i) => deckAt(i, all, w, cw, null));
    expect(rest[0]!.x).toBeGreaterThanOrEqual(16);
    expect(rest[all - 1]!.x + cw).toBeLessThanOrEqual(w - 16);
    // Each a slice of the one after: in order, the later over the earlier.
    rest.slice(1).forEach((p, i) => (expect(p.x).toBeGreaterThan(rest[i]!.x), expect(p.z).toBeGreaterThan(rest[i]!.z)));
    for (let f = 0; f < all; f++) {
      const ps = Array.from({ length: all }, (_, i) => deckAt(i, all, w, cw, f));
      const me = ps[f]!;
      expect(me.x).toBe((w - cw) / 2);
      expect(Math.max(...ps.map((p) => p.z))).toBe(me.z);
      ps.forEach((p, i) => {
        expect(p.x).toBeGreaterThanOrEqual(16 - 0.001);
        expect(p.x + cw).toBeLessThanOrEqual(w - 16 + 0.001);
        if (i < f) expect(p.x).toBeLessThan(me.x - 40);
        if (i > f) expect(p.x).toBeGreaterThan(me.x + 40);
      });
    }
  }
});
