// The home page's walkers as a state machine (home/walk.ts): one act at a time, cut short only by
// a higher rank, along defined turns; never under the line, never a jump while seen.
import { describe, expect, it } from "vitest";
import { ACC, GROUND, RANK, SIZE, clampAbove, cuts, drag, grab, inBounds, makeWorld, release, tick, walls, type Kind, type Scene, type Walker, type World } from "../src/home/walk";

const seeded = (n: number) => () => {
  n = (n + 0x6d2b79f5) | 0;
  let t = Math.imul(n ^ (n >>> 15), 1 | n);
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
};
const people = (n: number): Walker[] => Array.from({ length: n }, (_, i) => ({ key: `p${i}`, pic: `p${i}`, custom: true, person: true, name: `p${i}` }));
// A hilly line that rises and falls slowly as time goes (the usage changing under the faces).
const line = (k: number) => (x: number) => 150 - 50 * Math.sin(x / 70) * (0.7 + 0.3 * Math.sin(k)) - 0.02 * x;
const scene = (pool: Walker[], k = 0, over: Partial<Scene> = {}): Scene => ({ pool, g: line(k), a: 80, b: 720, w: 800, sky: -140, peaks: [], valleys: [], ...over });
const DT = 1 / 60;
const run = (wd: World, sc: Scene, s: number) => {
  for (let i = 0; i < s * 60; i++) tick(wd, sc, DT);
};

/** The turns an act may take: its own end, or a cut by a higher rank. */
const TURNS: Record<Kind, Kind[]> = {
  walk: ["hop", "out", "leap", "guard", "held"],
  in: ["walk", "out", "held"],
  out: ["held"],
  hop: ["walk", "out", "held"],
  land: ["walk", "in", "out", "held"],
  leap: ["arc", "thrown", "held"],
  guard: ["walk", "stomped", "held"],
  arc: ["land", "held"],
  stomped: ["respawn", "held"],
  respawn: ["land", "held"],
  held: ["thrown"],
  thrown: ["land", "held"],
};

describe("walkers' ranks", () => {
  it("cuts short only for a higher rank: held > thrown > stomped > leap > land > hop > walk", () => {
    const order: Kind[] = ["walk", "hop", "land", "leap", "stomped", "thrown", "held"];
    for (let i = 0; i < order.length; i++)
      for (let j = 0; j < order.length; j++) expect(cuts(order[i]!, order[j]!)).toBe(j > i);
    expect(RANK.respawn).toBe(RANK.stomped);
    expect(cuts("held", "held")).toBe(false);
  });
});

describe("the ground", () => {
  it("holds a point on or above the line, and inside the walls and under the sky", () => {
    const g = line(0), rnd = seeded(3);
    for (let i = 0; i < 2000; i++) {
      const x = rnd() * 1000 - 100, y = rnd() * 800 - 400;
      expect(clampAbove(x, y, g)).toBeLessThanOrEqual(g(x));
      if (y <= g(x)) expect(clampAbove(x, y, g)).toBe(y);
      const [nx, ny] = inBounds(x, y, { g, w: 800, sky: -140 });
      const [lo, hi] = walls(800);
      expect(nx).toBeGreaterThanOrEqual(lo);
      expect(nx).toBeLessThanOrEqual(hi);
      expect(ny).toBeLessThanOrEqual(g(nx));
      expect(ny).toBeGreaterThanOrEqual(Math.min(-140, g(nx)));
    }
  });

  it("never lets a held face under the line, nor a thrown one; a throw goes up and lands back", () => {
    const wd = makeWorld(seeded(7)), sc = scene(people(3));
    wd.fightAt = Infinity;
    run(wd, sc, 3);
    const s = wd.ws[0]!;
    let now = 0;
    expect(grab(wd, s.w.key, s.x, s.y - SIZE / 2, now, sc)).toBe(true);
    expect(s.act.k).toBe("held");
    // Dragged far under the line, and along it.
    for (let i = 0; i < 90; i++) {
      now += 16;
      drag(wd, s.w.key, 200 + i * 4, 600, now, sc);
      tick(wd, sc, DT);
      expect(s.y).toBeLessThanOrEqual(sc.g(s.x) + 1e-9);
    }
    // Up into the sky, then let go moving up fast.
    for (let i = 0; i < 30; i++) {
      now += 16;
      drag(wd, s.w.key, 520, 100 - i * 8, now, sc);
      tick(wd, sc, DT);
      expect(s.y).toBeGreaterThanOrEqual(sc.sky - 1e-9);
    }
    release(wd, s.w.key, now, sc);
    expect(s.act.k).toBe("thrown");
    expect(s.vy).toBeLessThan(0);
    let top = s.y, landed = false;
    for (let i = 0; i < 300; i++) {
      tick(wd, sc, DT);
      top = Math.min(top, s.y);
      expect(s.y).toBeLessThanOrEqual(sc.g(s.x) + 1e-9);
      if (s.act.k === "land") landed = true;
    }
    expect(top).toBeLessThan(sc.g(s.x) - 60);
    expect(landed).toBe(true);
    expect(["walk", "hop", "in"]).toContain(s.act.k);
    expect(s.y).toBeCloseTo(sc.g(s.x), 0);
  });

  it("does not push one held or in the air off its way", () => {
    const wd = makeWorld(seeded(11)), sc = scene(people(3));
    wd.fightAt = Infinity;
    run(wd, sc, 3);
    const [p, q] = wd.ws;
    // q held right over p.
    expect(grab(wd, q!.w.key, q!.x, q!.y, 0, sc)).toBe(true);
    const px = p!.x;
    for (let i = 0; i < 60; i++) {
      drag(wd, q!.w.key, px, sc.g(px) - 40, i * 16, sc);
      tick(wd, sc, DT);
    }
    const x = q!.x, tx = (q!.act as { tx: number }).tx;
    expect(Math.abs(x - tx)).toBeLessThan(1);
  });
});

describe("a fight", () => {
  it("is over when the leaper is taken in hand; the other's guard runs out, and it walks on", () => {
    const wd = makeWorld(seeded(5)), sc = scene(people(3), 0, { a: 250, b: 520 });
    run(wd, sc, 3);
    wd.fightAt = wd.t;
    for (let i = 0; i < 600 && !wd.fight; i++) tick(wd, sc, DT);
    const f = wd.fight!;
    expect(f).toBeDefined();
    run(wd, sc, 0.4);
    const A = wd.ws.find((s) => s.w.key === f.a)!, B = wd.ws.find((s) => s.w.key === f.b)!;
    expect(A.act.k).toBe("leap");
    expect(B.act.k).toBe("guard");
    expect(grab(wd, A.w.key, A.x, A.y, 0, sc)).toBe(true);
    tick(wd, sc, DT);
    expect(wd.fight).toBeUndefined();
    run(wd, sc, 2);
    expect(["walk", "hop"]).toContain(B.act.k);
  });
});

describe("a long run", () => {
  it("keeps every walker on or above the line, its turns defined, no jump while seen, one fight at a time", () => {
    const rnd = seeded(42), wd = makeWorld(seeded(9));
    const all = [...people(4), { key: "r1", pic: "r1", custom: true }, { key: "logo:codex", pic: "logo:codex", custom: false }, { key: "logo:claude", pic: "logo:claude", custom: false }] as Walker[];
    let pool = all;
    let k = 0, before: ((x: number) => number) | undefined;
    const seen = new Set<string>(), hows = new Set<string>();
    const last = new Map<string, { x: number; y: number; op: number; k: Kind }>();
    let held: string | undefined, now = 0, stomps = 0, backs = 0;
    // On the line: each one's pace as seen (px/s) the frame before and the acts it came by; how
    // many frames on end it has been all but still.
    const pace = new Map<string, { v: number; ks: Kind[]; still: number }>();
    let worstStep = 0, worstGuardStep = 0, longestStill = 0;
    for (let f = 0; f < 60 * 240; f++) {
      // Fights much oftener than on the page.
      if (!wd.fight && wd.fightAt > wd.t + 1500) wd.fightAt = wd.t + 1500;
      if (f === 60 * 90) pool = all.slice(0, 5);
      if (f === 60 * 150) pool = all;
      k += 0.004;
      const sc = { ...scene(pool, k), before };
      // Now and then a face taken, dragged about (under the line too) and thrown.
      now += 1000 / 60;
      if (!held && rnd() < 0.004) {
        const s = wd.ws[Math.floor(rnd() * wd.ws.length)];
        if (s && grab(wd, s.w.key, s.x, s.y - 10, now, sc)) held = s.w.key;
      } else if (held) {
        drag(wd, held, 100 + 600 * rnd(), -200 + 600 * rnd(), now, sc);
        if (rnd() < 0.03) ((held = release(wd, held, now, sc) as undefined), (held = undefined));
      }
      tick(wd, sc, DT);
      before = sc.g;
      if (wd.fight) {
        expect(wd.fight.a).not.toBe(wd.fight.b);
        hows.add(wd.fight.how);
      }
      for (const s of wd.ws) {
        const key = s.w.key;
        expect(s.y).toBeLessThanOrEqual(sc.g(s.x) + 1e-6);
        expect(Number.isFinite(s.x) && Number.isFinite(s.y)).toBe(true);
        const p = last.get(key);
        if (p) {
          if (p.k !== s.act.k) {
            seen.add(`${p.k}>${s.act.k}`);
            // Within one frame an act may end at once (a fall from the line itself lands).
            const via = TURNS[p.k].some((m) => m === s.act.k || TURNS[m].includes(s.act.k));
            expect(via, `${p.k} > ${s.act.k}`).toBe(true);
            if (s.act.k === "stomped") stomps++;
            if (s.act.k === "respawn") backs++;
          }
          // Seen (before or after): it moved no faster than the fastest throw, and a little.
          if (p.op > 0.02 || s.op > 0.02) {
            expect(Math.abs(s.x - p.x)).toBeLessThanOrEqual(2600 * DT + 3);
            expect(Math.abs(s.y - p.y)).toBeLessThanOrEqual(2600 * DT + 3);
          }
        }
        if (p) {
          const v = (s.x - p.x) / DT, q = pace.get(key), ks = [...(q?.ks ?? []), s.act.k].slice(-3);
          const ground = ks.length === 3 && ks.every((x) => GROUND.has(x));
          if (q && ground) {
            const step = Math.abs(v - q.v);
            if (ks.includes("guard")) worstGuardStep = Math.max(worstGuardStep, step);
            else worstStep = Math.max(worstStep, step);
          }
          // A landing may settle a moment (and eases back into its walk); nothing else stops.
          const still = ground && !ks.includes("land") && Math.abs(v) < 3 ? (q?.still ?? 0) + 1 : 0;
          longestStill = Math.max(longestStill, still);
          pace.set(key, { v, ks, still });
        }
        last.set(key, { x: s.x, y: s.y, op: s.op, k: s.act.k });
      }
      expect(new Set(wd.ws.map((s) => s.w.pic)).size).toBe(wd.ws.length);
      expect(wd.ws.length).toBeLessThanOrEqual(8);
    }
    // Its pace on the line eased, never stepped (a dodge's step aside on top of it is quicker but
    // eased too), and never still for more than the frames a turn round passes through 0 in.
    expect(worstStep).toBeLessThanOrEqual(ACC * DT + 0.01);
    expect(worstGuardStep).toBeLessThan(25);
    expect(longestStill).toBeLessThanOrEqual(4);
    expect([...hows].sort()).toEqual(["brace", "counter", "dodge", "none"]);
    expect(stomps).toBeGreaterThan(0);
    expect(backs).toBeGreaterThan(0);
    expect(seen.has("held>thrown") && seen.has("thrown>land")).toBe(true);
  });
});
