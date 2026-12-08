// The empty channel's hand (src/chat/channel/hand.tsx handOf; docs/前端设计规范.md "空频道"): the
// roles, the one this person used last first, then a card for each kind detected; at most eight; fewer
// than three, a kind again with another of its models.
import { expect, test } from "vitest";
import type { Agent, AgentChoices, Role, Session } from "../src/api/types.gen";
import { modelName } from "../src/chat/choices";
import { fanOf, handOf, LIFT_REST, liftStep, type Lift, kindsUsed, knownModel, MOST, MOST_PHONE } from "../src/chat/channel/hand";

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

test("the fan: centred, each a little apart (45% of a card at least), a strip wider than the pane when many; the middle upright, the ends turned and dropped", () => {
  for (const [w, cw] of [[390, 120], [950, 152], [1400, 152]] as const) {
    for (const all of [2, 4, 6, 9]) {
      const f = fanOf(all, w, cw);
      const xs = Array.from({ length: all }, (_, i) => f.slot(i));
      expect(f.track).toBeGreaterThanOrEqual(w);
      xs.slice(1).forEach((p, i) => (expect(p.x - xs[i]!.x).toBeGreaterThanOrEqual(cw * 0.45 - 0.001), expect(p.x - xs[i]!.x).toBeLessThanOrEqual(cw - 16 + 0.001)));
      expect(xs[0]!.x).toBeCloseTo(f.track - (xs[all - 1]!.x + cw));
      expect(xs[0]!.x).toBeGreaterThanOrEqual(0);
      expect(f.rest).toBe((f.track - w) / 2);
      expect(xs[0]!.r).toBeCloseTo(-xs[all - 1]!.r);
      expect(xs[0]!.y).toBeCloseTo(xs[all - 1]!.y);
      if (all > 2) expect(xs[0]!.y).toBeGreaterThan(xs[Math.floor(all / 2)]!.y);
    }
  }
  // Wide enough: no strip to scroll.
  expect(fanOf(6, 1400, 152).track).toBe(1400);
  expect(fanOf(6, 390, 120).track).toBeGreaterThan(390);
});

/** The steps from s till target is in front. */
const steps = (s: Lift, target: string | null) => {
  const out: Lift[] = [];
  for (let n: Lift | null = liftStep(s, target); n && out.length < 9; n = liftStep(n, target)) (out.push(n), (s = n));
  return out;
};

test("a card comes to the front out of the hand, over the rest only once up; and goes back the same way", () => {
  // Up under the rest, then down in front over them.
  expect(steps(LIFT_REST, "b")).toEqual([{ front: null, up: "b", top: false }, { front: "b", up: null, top: false }]);
  // Up over the rest, then down into its place under them.
  expect(steps({ front: "a", up: null, top: false }, null)).toEqual([{ front: null, up: "a", top: true }, LIFT_REST]);
  // One for another: the one in front up over all, then down under the rest as the next comes up, then it down in front.
  expect(steps({ front: "a", up: null, top: false }, "b")).toEqual([{ front: null, up: "a", top: true }, { front: null, up: "b", top: false }, { front: "b", up: null, top: false }]);
  // Changed while one is up: it goes back down, the wanted one coming up.
  expect(liftStep({ front: null, up: "b", top: false }, "c")).toEqual({ front: null, up: "c", top: false });
  expect(liftStep({ front: "b", up: null, top: false }, "b")).toBeNull();
  expect(liftStep(LIFT_REST, null)).toBeNull();
});
