import { describe, expect, test } from "vitest";
import { dwell } from "../../internal/webapp/web/planet.js";
import { ACC, ROOM, SIZE, STEP, drag, find, grab, letGo, makeWorld, release, step, unwear, walls, wear, type Ball, type Scene, type Who, type World } from "../src/home/balls";
import { lineOf } from "../src/home/line";
import { STICK_MS, TAP, TIER, TIERS, WHOLE, charge, strength } from "../src/home/stage-engine";

function mulberry32(seed: number) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const POOL: Who[] = Array.from({ length: 8 }, (_, i) => ({ key: `u:${i}`, pic: `u:${i}`, custom: true, person: i < 4 }));

function hilly(pool = POOL, w = 1000): Scene {
  const y = (x: number) => 170 - 32 * Math.sin((x / w) * Math.PI * 2.2) - 14 * Math.cos((x / w) * Math.PI * 4.1);
  return { pool, y, a: w * 0.11, b: w * 0.89, w, sky: -260, peaks: [w * 0.23, w * 0.68], valleys: [w * 0.455] };
}
const go = (wd: World, sc: Scene, s: number, each?: () => void) => {
  for (let i = 0; i < s / STEP; i++) (step(wd, sc), each?.());
};
/** Nothing out of its bounds, nothing further in a step than it may go. */
const sound = (wd: World, sc: Scene) => {
  const [lo, hi] = walls(sc.w);
  for (const b of wd.balls) {
    expect(Number.isFinite(b.x + b.y + b.q + b.rot)).toBe(true);
    if (!b.way) expect(b.x >= lo - 1e-6 && b.x <= hi + 1e-6).toBe(true);
    expect(b.y).toBeLessThanOrEqual(sc.y(b.x) + 1e-6);
  }
};

describe("the faces on the home page's line", () => {
  test("one thrown bounces off the walls and is walking again in a few seconds", () => {
    const wd = makeWorld(mulberry32(7)), sc = hilly(POOL.slice(0, 3), 900);
    go(wd, sc, 1);
    const b = wd.balls[1]!;
    expect(grab(wd, b.w.key, b.x, b.y - 10)).toBe(true);
    drag(wd, b.w.key, b.x + 60, b.y - 120, 0, sc);
    go(wd, sc, 0.2);
    release(wd, b.w.key, 1900, -900);
    let left = false, right = false, t = 0;
    const [lo, hi] = walls(sc.w);
    while (b.mode === "air" && t < 8) {
      (step(wd, sc), (t += STEP), sound(wd, sc));
      if (b.x <= lo + 1) left = true;
      if (b.x >= hi - 1) right = true;
    }
    expect(right).toBe(true);
    expect(left).toBe(true);
    expect(b.mode).toBe("line");
    expect(t).toBeLessThan(5);
  });

  test("a wave charges in 1/3 time per tier up to triple charge, growing stronger and reaching further; a tap makes none", () => {
    expect(strength(TAP / 2)).toBe(0);
    expect(charge(TAP / 2)).toBe(0);
    expect(TIER).toBeCloseTo(0.6, 5);
    expect(charge(TAP + TIER)).toBeCloseTo(1, 5);
    expect(charge(TAP + 2 * TIER)).toBeCloseTo(2, 5);
    expect(charge(WHOLE)).toBe(TIERS);
    expect(charge(WHOLE + 2)).toBe(TIERS);
    expect(strength(TAP + TIER)).toBeCloseTo(1, 5);
    expect(strength(TAP + 2 * TIER)).toBeCloseTo(2, 5);
    expect(strength(WHOLE)).toBe(TIERS);
    expect(strength(WHOLE + 2)).toBe(TIERS);
    const lift = (s: number) => {
      const wd = makeWorld(mulberry32(19)), sc = { ...hilly(POOL, 1400), calm: true };
      go(wd, sc, 1);
      const from = wd.balls[2]!, top = new Map<string, number>();
      letGo(wd, from.x + 14, from.y - 40, strength(s));
      go(wd, sc, 2.8, () => {
        sound(wd, sc);
        for (const b of wd.balls) if (b.mode === "air" && !b.hop) top.set(b.w.key, Math.max(top.get(b.w.key) ?? 0, sc.y(b.x) - b.y));
      });
      return { high: Math.max(0, ...top.values()), many: top.size };
    };
    const tier1 = lift(TAP + TIER), tier2 = lift(TAP + 2 * TIER), tier3 = lift(WHOLE);
    expect(tier1.high).toBeGreaterThan(20);
    expect(tier2.high).toBeGreaterThan(tier1.high * 1.25);
    expect(tier3.high).toBeGreaterThan(tier2.high * 1.2);
    expect(tier3.many).toBeGreaterThanOrEqual(tier1.many);
  });

  test("holding a face still over the planet sticks in 1.5 s (half of the previous 3 s)", () => {
    expect(STICK_MS).toBe(1500);
    const d = dwell(16);
    expect(d.at(100, 100, 0, true)).toBe(0);
    expect(d.at(104, 102, 750, true)).toBeCloseTo(0.5, 5);
    expect(d.at(106, 101, 1500, true)).toBe(1);
  });

  test("a crowd walks on smoothly: never jumps, never stuck in each other, no turning to and fro", () => {
    const wd = makeWorld(mulberry32(42)), sc = hilly();
    step(wd, sc);
    // All in one heap.
    wd.balls.forEach((b, i) => Object.assign(b, { x: 460 + (i - 3.5) * 8, dir: i % 2 ? -1 : 1, v: i % 2 ? -30 : 30 }));
    const turns = new Map<string, number>(), was = new Map<string, Pick<Ball, "mode" | "v" | "dir">>();
    let together = 0, n = 0, fights = 0;
    go(wd, sc, 60, () => {
      sound(wd, sc);
      if (wd.fight) fights++;
      for (const b of wd.balls) {
        const o = was.get(b.w.key);
        if (b.mode !== "gone" && b.op > 0.05) expect(Math.hypot(b.x - b.px, b.y - b.py)).toBeLessThan(20);
        if (o && o.dir !== b.dir) turns.set(b.w.key, (turns.get(b.w.key) ?? 0) + 1);
        // At its pace, eased (a nudge by one in the air apart).
        if (o?.mode === "line" && b.mode === "line" && wd.t - b.hitAt > 0.1) expect(Math.abs(b.v - o.v)).toBeLessThanOrEqual(ACC * STEP + 1e-6);
        was.set(b.w.key, { mode: b.mode, v: b.v, dir: b.dir });
      }
      if (wd.t > 6) {
        const on = wd.balls.filter((b) => b.mode === "line").sort((p, q) => p.x - q.x);
        for (let i = 1; i < on.length; i++) (n++, on[i]!.x - on[i - 1]!.x < SIZE * 0.8 && together++);
      }
    });
    expect(fights).toBeGreaterThan(0);
    expect(together / n).toBeLessThan(0.03);
    for (const k of turns.values()) expect(k).toBeLessThanOrEqual(30);
  });

  test("one taken off the line by the planet is not let on again till it is given back", () => {
    const wd = makeWorld(mulberry32(3)), sc = hilly(POOL.slice(0, 4));
    go(wd, sc, 1);
    const key = wd.balls[0]!.w.key, who = wd.balls[0]!.w;
    grab(wd, key, 200, 100);
    wear(wd, key);
    go(wd, sc, 20);
    expect(find(wd, key)).toBeUndefined();
    unwear(wd, who, 600, -60, false, sc);
    expect(find(wd, key)?.mode).toBe("air");
    go(wd, sc, 4);
    const b = find(wd, key)!;
    expect(b.mode === "line" || b.hop).toBe(true);
  });

  test("the ground rising carries those on it, and moves none of them across", () => {
    const wd = makeWorld(mulberry32(5)), low = hilly(POOL.slice(0, 3)), sc = { ...low, calm: true };
    go(wd, sc, 1);
    let up = 0;
    const y = (x: number) => low.y(x) - up, x0 = wd.balls.map((b) => b.x);
    for (let i = 0; i < 0.3 / STEP; i++) ((up += 40 * (STEP / 0.3)), step(wd, { ...sc, y }, () => -40 / 0.3));
    for (const b of wd.balls) expect(b.y).toBeLessThanOrEqual(y(b.x) + 1e-6);
    wd.balls.forEach((b, i) => expect(Math.abs(b.x - x0[i]!)).toBeLessThan(ROOM));
  });

  test("the line goes through its days and never past one", () => {
    const l = lineOf([3, 0, 0, 9, 4, 4, 7], 9, { w: 1000, h: 214, top: 40 });
    for (const [x, y] of l.at) expect(l.y(x)).toBeCloseTo(y, 4);
    for (let x = 0; x <= 1000; x += 3) expect(l.y(x) >= 40 - 1e-6 && l.y(x) <= 214 - 26 + 1e-6).toBe(true);
    expect(l.peaks).toHaveLength(1);
  });
});
