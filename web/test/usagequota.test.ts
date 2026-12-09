import { describe, expect, test } from "vitest";
import type { Usage, UsageRow } from "../src/api/types.gen";
import { OTHER, shares } from "../src/usagequota";

const H = 3_600_000;
const now = new Date("2026-12-08T12:30:00").getTime();
const row = (day: string, terminal: string, n: number, model = "claude-opus", agent: UsageRow["agent"] = "claude"): UsageRow => ({ day, terminal, agent, model, turns: 1, input: n, output: 0, cacheRead: 0, cacheWrite: 0 });
const hours: Usage = {
  days: ["2026-12-08T11", "2026-12-08T12"],
  rows: [row("2026-12-08T12", "kumo", 300), row("2026-12-08T11", "phone", 100), row("2026-12-08T05", "kumo", 9999), row("2026-12-08T12", "", 100), row("2026-12-08T12", "kumo", 500, "gpt-5", "codex")],
  terminals: {},
};
const known = (id: string) => id === "kumo" || id === "phone";

describe("shares", () => {
  test("the span's tokens by source, in the list's order, 其他 last, adding up to the percent", () => {
    const got = shares("claude", { group: "session", percent: 50, resetsAt: now + 2 * H }, hours, known, ["phone", "kumo"], now);
    expect(got.map(([id]) => id)).toEqual(["phone", "kumo", OTHER]);
    expect(got.map(([, p]) => p)).toEqual([10, 30, 10]);
  });
});
