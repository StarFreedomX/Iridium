import { describe, expect, it } from "vitest";
import type { Session } from "../src/api/types.gen";
import { hopAt } from "../src/home/climbers";
import { monotone, pagesOf, walkersOf, waveHue } from "../src/home/home";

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
  it("puts the people online first, then own faces, one of each picture, one logo a kind", () => {
    const list = [s("a", "claude"), s("b", "claude"), s("c", "codex"), s("d", "claude"), s("e", "codex")];
    const faces = { a: "v1", b: "v1", c: "", d: "v2" };
    // kumo and x online; x's picture is a's too; y has none (its letter, its pattern).
    const online = [
      { id: "ir_web/kumo", name: "kumo", avatar: "/_ir/avatar/kumo?v=v9" },
      { id: "ir_web/x", name: "x", avatar: "/_ir/avatar/x?v=v1" },
      { id: "ir_web/y", name: "y" },
      { id: "qq/z", name: "z" },
    ];
    const w = walkersOf(list, faces, [], online, 0.5);
    expect(w.slice(0, 4).map((x) => x.key)).toEqual(["p:v9", "p:v1", "u:ir_web/y", "u:qq/z"]);
    expect(w.slice(0, 4).every((x) => x.person)).toBe(true);
    expect(w[2]!.pattern).toBe("y");
    expect(w[3]!.pattern).toBeUndefined();
    expect(w.every((x) => x.key === x.pic)).toBe(true);
    expect(new Set(w.map((x) => x.pic)).size).toBe(w.length);
    expect(w.slice(4).map((x) => x.key)).toEqual(["p:v2", "logo:codex"]);
  });
  it("names at most 8 people", () => {
    const online = Array.from({ length: 12 }, (_, i) => ({ id: `ir_web/p${i}`, name: `p${i}` }));
    expect(walkersOf([], {}, [], online, 0.3).length).toBe(8);
  });
  it("has one walker for the same picture reached two ways", () => {
    const list = [s("a", "claude"), s("b", "codex")];
    // a's face is its role's (copied, the same version); b's its model's, which a login has too.
    const faces = { a: "3f2a", b: "77c0" };
    const roles = [{ id: "r1", avatar: "/v1/internal/roles/r1/avatar?v=3f2a" }] as never;
    const online = [{ id: "qq/u1", name: "u1", avatar: "/v1/internal/apps/qq/logins/u1/avatar?v=77c0" }];
    for (const seed of [0.1, 0.5, 0.9]) {
      const w = walkersOf(list, faces, roles, online, seed);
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

describe("the line's curve", () => {
  it("never goes past its days, a day of none its floor", () => {
    const pts = [[0, 190], [100, 20], [200, 190], [300, 190], [400, 60], [500, 189], [600, 30], [700, 30]] as const;
    const m = monotone(pts);
    const bz = (a: number, b: number, c: number, d: number, u: number) => (1 - u) ** 3 * a + 3 * (1 - u) ** 2 * u * b + 3 * (1 - u) * u * u * c + u ** 3 * d;
    for (let i = 0; i < pts.length - 1; i++) {
      const [x1, y1] = pts[i]!, [x2, y2] = pts[i + 1]!, h = (x2 - x1) / 3;
      const lo = Math.min(y1, y2) - 1e-9, hi = Math.max(y1, y2) + 1e-9;
      for (let u = 0; u <= 1; u += 0.02) {
        const yy = bz(y1, y1 + m[i]! * h, y2 - m[i + 1]! * h, y2, u);
        expect(yy).toBeGreaterThanOrEqual(lo);
        expect(yy).toBeLessThanOrEqual(hi);
      }
    }
  });
});

describe("the phone bar's pages", () => {
  it("keeps the version on page one at its end, the quota groups first before it, the rest after", () => {
    // quota A..E (40 each), 文件, 终端, game (30 each), version (50, last); room 230.
    const w = [40, 40, 40, 40, 40, 30, 30, 30, 50];
    expect(pagesOf(w, 8, 230)).toEqual([[0, 1, 2, 3, 8], [4, 5, 6, 7]]);
    expect(pagesOf(w, 8, 150)).toEqual([[0, 1, 8], [2, 3, 4, 5], [6, 7]]);
    expect(pagesOf([40, 30], -1, 100)).toEqual([[0, 1]]);
  });
});
