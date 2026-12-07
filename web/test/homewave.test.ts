import { describe, expect, it } from "vitest";
import type { Session } from "../src/api/types.gen";
import { walkersOf, waveHue } from "../src/home/home";

describe("home line", () => {
  it("turns through soft hues, never green", () => {
    for (let t = 0; t < 23 * 10; t += 0.25) {
      for (const h of [waveHue(t), waveHue(t) + 28]) {
        const m = ((h % 360) + 360) % 360;
        expect(m < 100 || m > 190).toBe(true);
      }
    }
  });
  it("holds a hue, then moves on", () => {
    expect(Math.abs(waveHue(10) - waveHue(5))).toBeLessThan(5);
    expect(Math.abs(waveHue(23) - waveHue(0))).toBeGreaterThan(20);
  });
});

describe("walkers", () => {
  const s = (id: string, agent: string) => ({ id, agent }) as unknown as Session;
  it("puts own faces first, one of each picture, one logo a kind", () => {
    const list = [s("a", "claude"), s("b", "claude"), s("c", "codex"), s("d", "claude"), s("e", "codex")];
    const faces = { a: "v1", b: "v1", c: "", d: "v2" };
    const me = { app: "ir_web", login: "kumo", avatar: "/me?v=v9" } as never;
    const logins = [{ app: "ir_web", id: "kumo", avatar: "/l/kumo?v=v9" }, { app: "ir_web", id: "x", avatar: "/l/x?v=v1" }, { app: "ir_web", id: "y" }] as never;
    const w = walkersOf(list, faces, [], me, logins, 0.5);
    expect(w[0]!.key).toBe("me");
    expect(new Set(w.map((x) => x.pic)).size).toBe(w.length);
    expect(w.filter((x) => x.custom).map((x) => x.pic).sort()).toEqual(["p:v1", "p:v2", "p:v9"]);
    expect(w.filter((x) => !x.custom).map((x) => x.key).sort()).toEqual(["logo:codex"]);
    expect(w.findIndex((x) => !x.custom)).toBe(3);
  });
});
