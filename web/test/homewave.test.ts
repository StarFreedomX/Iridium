import { describe, expect, it } from "vitest";
import type { Session } from "../src/api/types.gen";
import { hopAt } from "../src/home/climbers";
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
    expect(w[0]!.key).toBe("p:v9");
    expect(w.every((x) => x.key === x.pic)).toBe(true);
    expect(new Set(w.map((x) => x.pic)).size).toBe(w.length);
    expect(w.filter((x) => x.custom).map((x) => x.pic).sort()).toEqual(["p:v1", "p:v2", "p:v9"]);
    expect(w.filter((x) => !x.custom).map((x) => x.key).sort()).toEqual(["logo:codex"]);
    expect(w.findIndex((x) => !x.custom)).toBe(3);
  });
  it("has one walker for the same picture reached two ways", () => {
    const list = [s("a", "claude"), s("b", "codex")];
    // a's face is its role's (copied, the same version); b's its model's, which a login has too.
    const faces = { a: "3f2a", b: "77c0" };
    const roles = [{ id: "r1", avatar: "/v1/internal/roles/r1/avatar?v=3f2a" }] as never;
    const logins = [{ app: "qq", id: "u1", avatar: "/v1/internal/apps/qq/logins/u1/avatar?v=77c0" }] as never;
    for (const seed of [0.1, 0.5, 0.9]) {
      const w = walkersOf(list, faces, roles, undefined, logins, seed);
      expect(w.map((x) => x.key).sort()).toEqual(["p:3f2a", "p:77c0"]);
    }
  });
});

describe("hop", () => {
  it("rises, settles, and is down at its ends", () => {
    expect(hopAt(0, 850, 12)).toBe(0);
    expect(hopAt(850, 850, 12)).toBe(0);
    expect(hopAt(-5, 0, 0)).toBe(0);
    expect(hopAt(850 * 0.42, 850, 12)).toBeCloseTo(12);
    let prev = -1;
    for (let ms = 0; ms <= 850 * 0.42; ms += 10) {
      expect(hopAt(ms, 850, 12)).toBeGreaterThanOrEqual(prev);
      prev = hopAt(ms, 850, 12);
    }
    for (let ms = 0; ms <= 850; ms += 5) expect(hopAt(ms, 850, 12)).toBeLessThanOrEqual(12.0001);
  });
});
