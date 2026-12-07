// The empty channel's hand (src/chat/channel/hand.tsx handOf; docs/前端设计规范.md "空频道"): the
// roles, the one this person used last first, then a card for each kind detected; at most eight; fewer
// than three, a kind again with another of its models.
import { expect, test } from "vitest";
import type { Agent, AgentChoices, Role, Session } from "../src/api/types.gen";
import { modelName } from "../src/chat/choices";
import { deck, handOf, kindsUsed, knownModel, MOST, MOST_PHONE } from "../src/chat/channel/hand";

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
  // A phone's: five, the same first.
  expect(keys(handOf(roles, ["claude", "pi"], none, name, MOST_PHONE))).toEqual(keys(hand).slice(0, 5));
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

test("a model's name never the words an agent gave in its place", () => {
  expect(modelName({ value: "default", name: "Use the default model (currently deepseek-v4-flash)" })).toBe("deepseek-v4-flash");
  expect(modelName({ value: "default", name: "Use the default model" })).toBe("");
  expect(modelName({ value: "opus", name: "Use the strongest" })).toBe("opus");
  expect(modelName({ value: "opus", name: "Opus 5.5" })).toBe("Opus 5.5");
  expect(modelName({ value: "unknown/unknown", name: "unknown/unknown" })).toBe("");
});

test("a placeholder is no model", () => {
  expect(["", "default", "unknown/unknown", "unknown"].map(knownModel)).toEqual([false, false, false, false]);
  expect(["opus", "deepseek/flash", "Opus 5.5"].map(knownModel)).toEqual([true, true, true]);
});

test("the phone's deck: at rest stacked and centred, a strip wider than the screen when many; one in front whole, its neighbours aside, toward the middle; the strip as wide whatever is in front", () => {
  const w = 390, cw = 120;
  for (const all of [2, 4, 9, 14]) {
    const rest = deck(all, w, cw, null);
    const xs = Array.from({ length: all }, (_, i) => rest.at(i));
    // Each a slice of the one after, never closer than 45% of a card (its name's start); centred on the strip.
    xs.slice(1).forEach((p, i) => (expect(p.x - xs[i]!.x).toBeGreaterThanOrEqual(cw * 0.45 - 0.001), expect(p.z).toBeGreaterThan(xs[i]!.z)));
    expect(xs[0]!.x - 0).toBeCloseTo(rest.track - (xs[all - 1]!.x + cw));
    expect(rest.track).toBeGreaterThanOrEqual(w);
    expect(rest.to).toBe(rest.rest);
    expect(rest.rest).toBe((rest.track - w) / 2);
    if (all <= 2) expect(rest.track).toBe(w);
    for (let f = 0; f < all; f++) {
      const d = deck(all, w, cw, f);
      expect(d.track).toBe(rest.track);
      // Close: one in front widens the deck by half a card at most.
      expect(d.at(all - 1).x - d.at(0).x - (rest.at(all - 1).x - rest.at(0).x)).toBeLessThanOrEqual(cw / 2);
      const me = d.at(f);
      expect(Math.max(...Array.from({ length: all }, (_, i) => d.at(i).z))).toBe(me.z);
      if (f > 0) expect(me.x - d.at(f - 1).x).toBeGreaterThanOrEqual(cw * 0.45 - 0.001);
      // The one after under it by its edge alone, its name clear; after it the later over the earlier.
      if (f < all - 1) expect(d.at(f + 1).x - me.x).toBeGreaterThanOrEqual(cw * 0.9);
      if (f < all - 2) expect(d.at(f + 2).z).toBeGreaterThan(d.at(f + 1).z);
      if (f > 1) expect(d.at(f - 1).z).toBeGreaterThan(d.at(f - 2).z);
      for (let i = 0; i < all; i++) expect(d.at(i).x).toBeGreaterThanOrEqual(0), expect(d.at(i).x + cw).toBeLessThanOrEqual(d.track);
      // Scrolled so it is in view, as near the middle as the strip lets it.
      expect(me.x - d.to).toBeGreaterThanOrEqual(0);
      expect(me.x + cw - d.to).toBeLessThanOrEqual(w);
    }
  }
});
