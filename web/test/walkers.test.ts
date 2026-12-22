import { describe, expect, test } from "vitest";
import { ACC, BLAST_NEAR, GROUND, SIZE, drag, grab, look, makeWorld, release, shock, tick, walls, type Scene, type Walker } from "../src/home/walk";

function mulberry32(seed: number) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const POOL: Walker[] = Array.from({ length: 8 }, (_, i) => ({
  key: `u:${i}`,
  pic: `u:${i}`,
  custom: true,
  person: i < 4,
  name: `W${i}`,
}));

function hillyScene(pool = POOL, w = 1000): Scene {
  const g = (x: number) => 170 - 32 * Math.sin((x / w) * Math.PI * 2.2) - 14 * Math.cos((x / w) * Math.PI * 4.1);
  return {
    pool,
    g,
    a: 110,
    b: 890,
    w,
    sky: -260,
    peaks: [230, 680],
    valleys: [455],
  };
}

describe("home walkers physics", () => {
  test("fast mouse fling rebounds multiple rounds across the four boundaries and settles", () => {
    const rnd = mulberry32(7);
    const wd = makeWorld(rnd);
    const sc = hillyScene(POOL.slice(0, 3), 900);
    // Let initial 600 ms fade-in complete before grabbing.
    for (let f = 0; f < 55; f++) tick(wd, sc, 1 / 60);
    const target = wd.ws[1]!;
    expect(grab(wd, target.w.key, target.x, target.y - 10, 100, sc)).toBe(true);
    // Quick horizontal-upward mouse flick (~320 px in 36 ms).
    drag(wd, target.w.key, target.x + 90, target.y - 32, 112, sc);
    drag(wd, target.w.key, target.x + 210, target.y - 68, 124, sc);
    drag(wd, target.w.key, target.x + 330, target.y - 96, 136, sc);
    release(wd, target.w.key, 140, sc);

    expect(target.act.k).toBe("thrown");
    const [lo, hi] = walls(sc.w);
    let wallReversals = 0;
    let touchedLeft = false, touchedRight = false, touchedSky = false;
    let prevSign = Math.sign(target.vx);

    for (let f = 0; f < 60 * 12; f++) {
      tick(wd, sc, 1 / 60);
      expect(target.y).toBeLessThanOrEqual(sc.g(target.x) + 1e-5);
      expect(target.x).toBeGreaterThanOrEqual(lo - 1e-5);
      expect(target.x).toBeLessThanOrEqual(hi + 1e-5);
      if (target.x <= lo + 24) {
        touchedLeft = true;
        // Stays crisp and opaque right at the wall rather than fading out.
        expect(look(target, sc.w, wd.t).op).toBeGreaterThan(0.9);
      }
      if (target.x >= hi - 24) {
        touchedRight = true;
        expect(look(target, sc.w, wd.t).op).toBeGreaterThan(0.9);
      }
      if (target.y <= sc.sky + 30) touchedSky = true;
      if (!GROUND.has(target.act.k)) {
        const sign = Math.sign(target.vx);
        if (sign !== 0 && prevSign !== 0 && sign !== prevSign) wallReversals++;
        if (sign !== 0) prevSign = sign;
      } else {
        break;
      }
    }

    expect(touchedLeft && touchedRight).toBe(true);
    expect(touchedSky).toBe(true);
    expect(wallReversals).toBeGreaterThanOrEqual(4);
    expect(GROUND.has(target.act.k)).toBe(true);
  });

  test("tap shockwave blasts nearby balls airborne and scatters all distant balls outward", () => {
    const rnd = mulberry32(19);
    const wd = makeWorld(rnd);
    const sc = { ...hillyScene(POOL, 1200), calm: true };
    for (let f = 0; f < 55; f++) tick(wd, sc, 1 / 60);
    expect(wd.ws.length).toBe(6);

    // Place a tap near the middle-left walker.
    const anchor = wd.ws[2]!;
    const tapX = anchor.x + 12, tapY = anchor.y - 6;
    const initialDist = new Map(wd.ws.map((s) => [s.w.key, Math.hypot(s.x - tapX, s.y - SIZE / 2 - tapY)]));

    shock(wd, tapX, tapY, sc);
    // Close ball is blasted high & fast on frame 0.
    expect(anchor.act.k).toBe("thrown");
    expect(Math.hypot(anchor.vx, anchor.vy)).toBeGreaterThan(600);
    expect(anchor.vy).toBeLessThan(-250);

    // Advance through the wave front sweep so distant balls across the line receive the wave.
    const launchedOutward = new Set<string>();
    for (let f = 0; f < 45; f++) {
      tick(wd, sc, 1 / 60);
      for (const s of wd.ws) {
        const dx = s.x - tapX;
        if (Math.abs(dx) > 10 && s.vx * dx > 0 && s.y < sc.g(s.x) - 1) launchedOutward.add(s.w.key);
      }
    }

    for (const s of wd.ws) {
      const d0 = initialDist.get(s.w.key)!;
      if (d0 >= BLAST_NEAR) {
        expect(launchedOutward.has(s.w.key)).toBe(true);
      }
    }
  });

  test("crowd walks smoothly with at most one concurrent fight and no direction ping-pong", () => {
    const rnd = mulberry32(42);
    const wd = makeWorld(rnd);
    const sc = hillyScene(POOL, 1000);
    tick(wd, sc, 1 / 60);
    // Bunch all 8 walkers into a tight cluster to stress crowd contention.
    wd.ws.forEach((s, i) => {
      s.x = 460 + (i - 3.5) * 8;
      s.y = sc.g(s.x);
      s.dir = i % 2 ? -1 : 1;
      s.v = s.dir * 30;
    });

    const turns = new Map<string, number>();
    let prevDir = new Map(wd.ws.map((s) => [s.w.key, s.dir]));
    let maxFights = 0;
    let worstStep = 0;
    const prevV = new Map<string, { v: number; ground: boolean }>();

    for (let f = 0; f < 60 * 25; f++) {
      tick(wd, sc, 1 / 60);
      maxFights = Math.max(maxFights, wd.fights.length);
      expect(wd.fights.length).toBeLessThanOrEqual(1);
      for (const s of wd.ws) {
        expect(Number.isFinite(s.x) && Number.isFinite(s.y)).toBe(true);
        expect(s.y).toBeLessThanOrEqual(sc.g(s.x) + 1e-5);
        const lastD = prevDir.get(s.w.key);
        if (lastD !== undefined && lastD !== s.dir) turns.set(s.w.key, (turns.get(s.w.key) ?? 0) + 1);
        prevDir.set(s.w.key, s.dir);

        const onGround = s.act.k === "walk" || s.act.k === "hop";
        const pv = prevV.get(s.w.key);
        if (pv && pv.ground && onGround && wd.t - s.hit > 320) {
          worstStep = Math.max(worstStep, Math.abs(s.v - pv.v));
        }
        prevV.set(s.w.key, { v: s.v, ground: onGround });
      }
    }

    expect(maxFights).toBe(1);
    expect(worstStep).toBeLessThanOrEqual(ACC * (1 / 50) + 0.05);
    // After dispersing, no walker oscillates back and forth excessively.
    for (const count of turns.values()) expect(count).toBeLessThanOrEqual(14);
  });
});
