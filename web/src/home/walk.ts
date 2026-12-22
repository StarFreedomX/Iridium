// The faces walking the home page's line, as a small toy (kumo, 2026-12-08, 2026-12-22: 精致、保证原子性
// 顺序性、不卡顿、不闪跳、不抽搐、不出错；少竞争、高弹性四壁回弹、轻点发波震飞近处并向四处分散). Pure: no DOM,
// a clock of its own; climbers.tsx draws it.
//
// Each walker does one thing at a time, its act. An act runs to its end and hands over to the one
// it names, or is cut short by one of a higher rank alone (RANK): held > thrown > stomped, respawn
// > knocked > leap, guard > land > hop, vault > walk, in, out. Every act starts from where the
// walker is drawn, so nothing jumps; the one change of place not walked or flown is a respawn's,
// made while the walker is not seen at all.
//
// A frame, in order (tick): the director (who comes, who goes; a fight's start, its blow, its
// end), active shockwaves sweeping outward, then each walker's act moves it, the only writer of its
// place; then those on their way that still came into each other are set off as bodies (bumps), for
// their acts to move next frame.
//
// On the line nothing halts (kumo, 2026-12-08: 正常的动作是顺滑的，往前走或者缓慢移动都不停): a
// walker's pace (v) is only ever eased toward the pace its act asks, at most ACC px/s², so it slows,
// speeds up and turns round smoothly, and never stops dead but when it is stomped.
import type { Agent } from "../api/types.gen";

/** One who may walk: a face (an agent's session, or a picture), the picture it is (pic: two with
 *  the same are one), and whether it is its own (custom) or an agent's logo. */
export type Walker = { key: string; pic: string; custom: boolean; person?: boolean; session?: string; agent?: Agent; avatar?: string; name?: string; pattern?: string };

/** A face's size (px). */
export const SIZE = 22;
/** The least air between two faces (px). */
export const GAP_PX = 8;
const ROOM = SIZE + GAP_PX;
/** The crouch before a leap (ms). */
const CROUCH = 170;
/** Gravity in the air (px/s²); the fastest a throw or a held face goes (px/s). */
export const G = 1360, FAST = 4200, KNOCK_MAX = 1850;
/** Elastic restitution off the four walls (left/right, top sky, bottom curve) and between balls. */
export const WALL_BOUNCE = 0.88, SKY_BOUNCE = 0.86, LINE_BOUNCE = 0.82, LINE_SLIDE = 0.95, BALL_BOUNCE = 0.84;
const AIR_DRAG_X = 0.065, AIR_DRAG_Y = 0.025;
/** Shockwave reach for blasting nearby balls airborne vs scattering farther ones outward (px). */
export const BLAST_NEAR = 240;
const WAVE_CORE = 95, WAVE_SPEED = 1450, WAVE_MS = 650;
/** The most a pace on the line changes (px/s²): a stop from a walk in about 0.3 s. */
export const ACC = 150;
/** A walk's pace (px/s, times a walker's own speed). */
const PACE = 38;
/** The least pace a walker goes at on its way (px/s), slowed as it may be; slower (SLOWEST) in a
 *  hop or on guard. Only turning round passes through none. */
const LEAST = 12, SLOWEST = 8;
/** A crowd never ping-pongs (kumo, 2026-12-08, 2026-12-22): one turned round from another does
 *  not turn so again for TURN_GAP, one that hopped over another does not hop again for HOP_GAP, one
 *  knocked off its feet is not knocked again for KNOCK_GAP (ms). */
const TURN_GAP = 2200, HOP_GAP = 1600, KNOCK_GAP = 650;

/** How a fight's target meets the leap: not at all (stomped), crouched (the leap bounces off),
 *  a step aside (the leap lands on the ground), a hop up to meet it (the leaper is knocked back). */
export type Guard = "none" | "brace" | "dodge" | "counter";
type Sample = { t: number; x: number; y: number };
export type Act =
  | { k: "walk" }
  | { k: "in"; entering?: boolean }
  | { k: "out" }
  /** At a peak: a hop going on slowly, slow till until. */
  | { k: "hop"; t0: number; ms: number; h: number; until: number }
  /** A soft squash on landing (hard 0…1), then on its way. */
  | { k: "land"; t0: number; hard: number }
  /** At another's head (follow: where it is now; else at x1), h above the straight way. */
  | { k: "leap"; t0: number; ms: number; x0: number; y0?: number; x1: number; h: number; foe: string; follow: boolean }
  /** Met by a leap arriving L ms after t0, going on slowly; a dodge's step aside (dx) on top of
   *  that, off of it made so far. */
  | { k: "guard"; how: Guard; t0: number; L: number; dx: number; off: number }
  /** Stomped: squashed, a tumble off with a turn, gone in a few sparks, then back elsewhere. */
  | { k: "stomped"; t0: number; x0: number; y0?: number; dir: 1 | -1 }
  /** Back: a soft drop from above onto the line. */
  | { k: "respawn"; t0: number }
  /** In a hand: following the pointer (the foot at the pointer and off), samples for the throw. */
  | { k: "held"; t0: number; offX: number; offY: number; tx: number; ty: number; samples: Sample[]; up?: number }
  /** Over one in its way (kumo, 2026-12-08: 一定要跳过对面的人): an arc h high over its head, from
   *  x0 on at its pace v0 and on to D past it, T s long, landing at its pace; then `then`. */
  | { k: "vault"; t0: number; T: number; x0: number; v0: number; D: number; h: number; then: "walk" | "in" | "out" }
  /** Hit by one flying (or pushed by one held, or scattered by a tap wave): off with the blow,
   *  then bounced and down to the line as one thrown. */
  | { k: "knocked"; t0: number }
  /** In the air: gravity, bounced elastically by the four walls, the line and the others. */
  | { k: "thrown"; t0?: number };
export type Kind = Act["k"];

/** Who may cut whom short: a higher rank alone. */
export const RANK: Record<Kind, number> = { walk: 0, in: 0, out: 0, hop: 1, vault: 1, land: 2, leap: 3, guard: 3, knocked: 4, stomped: 5, respawn: 5, thrown: 6, held: 7 };
/** Whether an act of kind next may cut one of kind now short. */
export const cuts = (now: Kind, next: Kind) => RANK[next] > RANK[now];
/** On the line (their height is the line's, less a spring and their own lift). */
export const GROUND = new Set<Kind>(["walk", "in", "out", "hop", "land", "guard"]);
/** In the way of one walking (hopped over), and eased apart when too close. */
const SOLID = new Set<Kind>(["walk", "in", "out", "hop", "land", "guard"]);
/** In the air, not by its own hop. */
const AIR = new Set<Kind>(["knocked", "thrown", "held"]);
/** Those bumped apart on the line (not one on guard: a fight's script). */
const BUMP = new Set<Kind>(["walk", "in", "out", "hop", "land"]);
/** A body the ones flying or held run into (kumo, 2026-12-08: 扔下去一定会撞到他): all but those in
 *  a fight's script (a leap ends on a head as a stomp) and one stomped; one dropping back in is
 *  run into, not moved. */
const BODY = new Set<Kind>([...GROUND, "vault", "knocked", "thrown", "held", "respawn"]);
/** A face's radius (px): two closer than SIZE between their middles overlap. */
const R = SIZE / 2;

export type State = {
  w: Walker;
  /** The foot's middle: x along the box, y down (the line's y at x when standing). */
  x: number;
  y: number;
  /** Its velocity (px/s): a throw's, else measured from the last frame. */
  vx: number;
  vy: number;
  /** On the line: its pace along it (px/s, + to the right), eased, never stepped. */
  v: number;
  dir: 1 | -1;
  /** When it last turned back from one in its way (ms): not again within TURN_GAP. */
  turned: number;
  /** When it last hopped over one (ms): not again within HOP_GAP. */
  vaulted: number;
  /** When it was last knocked off its feet by another (ms): not again within KNOCK_GAP. */
  knockedAt: number;
  /** Pressed aside by one come down on it (px/s, + right), fading: taken as a push. */
  shove: number;
  speed: number;
  act: Act;
  /** Height above the line, springing back to it (the ground moving under it, a lift let go). */
  up: number;
  upV: number;
  /** A valley's small bounce while walking. */
  bob?: { t0: number; ms: number; h: number };
  lastTurn: number;
  with?: string;
  /** Drawn first at (fading in), or -Infinity walking in. */
  born: number;
  /** A blow taken at (an elastic squash-and-stretch on top). */
  hit: number;
  /** As drawn: scale (from the foot), turn (deg), opacity, sparks (0…1, or -1 none). */
  sx: number;
  sy: number;
  rot: number;
  op: number;
  spark: number;
};

export type Fight = { a: string; b: string; how: Guard; t0: number };
export type WavePulse = { x: number; y: number; t0: number; hit: Set<string> };
/** fights: one going on at most (less contention); waves: expanding tap ripples that scatter all
 *  balls outward and blast nearby ones airborne. */
export type World = { t: number; ws: State[]; fights: Fight[]; waves: WavePulse[]; fightAt: number; goAt: number; comeAt: number; seen: Map<string, number>; away: Set<string>; rnd: () => number };
/** What the page gives each frame: who may walk, the line (g, and as it was the frame before),
 *  where they walk (a…b), the box's width, the highest a foot goes (sky, px; may be < 0, above
 *  the box), the line's turns; calm: no fights (less motion asked). */
export type Scene = { pool: Walker[]; g: (x: number) => number; before?: (x: number) => number; a: number; b: number; w: number; sky: number; peaks: number[]; valleys: number[]; calm?: boolean };

const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, v));
const c01 = (k: number) => clamp(k, 0, 1);
const sine = (k: number) => 0.5 - 0.5 * Math.cos(Math.PI * k);
const out3 = (k: number) => 1 - (1 - k) ** 3;
const io3 = (k: number) => (k < 0.5 ? 4 * k ** 3 : 1 - (-2 * k + 2) ** 3 / 2);
const span = (r: readonly [number, number], rnd: () => number) => r[0] + rnd() * (r[1] - r[0]);
/** A soft eased arc's progress: mostly even, a little slower at its ends. */
const glide = (p: number) => 0.7 * p + 0.3 * sine(p);

/** A hop's height at ms into it, of long ms and h high: up eased out, down eased in and out, then
 *  a small lift and settle. */
export function hopAt(ms: number, long: number, h: number): number {
  const p = ms / long;
  if (!(p > 0 && p < 1)) return 0;
  if (p < 0.42) return h * out3(p / 0.42);
  if (p < 0.82) return h * (1 - io3((p - 0.42) / 0.4));
  return h * 0.12 * Math.sin((Math.PI * (p - 0.82)) / 0.18);
}

/** A point held on or above the line: never under the ground (y grows downward). */
export const clampAbove = (x: number, y: number, g: (x: number) => number) => Math.min(y, g(x));
/** The pane's real left and right walls a face flies between (px, touching the edges). */
export const walls = (w: number) => [R + 2, Math.max(R + 2, w - R - 2)] as const;
/** Where a foot may be held or fly: inside the walls, under the sky, on or above the line. */
export function inBounds(x: number, y: number, sc: Pick<Scene, "g" | "w" | "sky">): [number, number] {
  const [lo, hi] = walls(sc.w);
  const nx = clamp(x, lo, Math.max(lo, hi));
  return [nx, clampAbove(nx, Math.max(y, sc.sky), sc.g)];
}

/** Before whom one is preferred: a person, a face of its own, a logo. */
export const pref = (w: Walker) => (w.person ? 0 : w.custom ? 1 : 2);
/** How long one walks before one of them may go (s), how long till the next comes in after (s);
 *  sooner when a face of its own waits while a logo walks. Calmer intervals between fights (s). */
const STAY = [24, 40] as const, GAP = [3, 7] as const, BETTER = [4, 7] as const;
const FIRST = [5, 9] as const, FIGHTS = [11, 19] as const, AGAIN = [5, 9] as const;

/** away: those worn by a planet (worn.ts), not on the line till they are brought back. */
export function makeWorld(rnd: () => number = Math.random, away: Iterable<string> = []): World {
  return { t: 0, ws: [], fights: [], waves: [], fightAt: span(FIRST, rnd) * 1000, goAt: span(STAY, rnd) * 1000, comeAt: 0, seen: new Map(), away: new Set(away), rnd };
}

function make(w: Walker, x: number, y: number, dir: 1 | -1, act: Act, rnd: () => number, born: number): State {
  const speed = 0.65 + rnd() * 0.45;
  const v = dir * speed * (act.k === "in" ? 42 : PACE);
  const op = Number.isFinite(born) || (act.k === "in" && act.entering) ? 0 : 1;
  return { w, x, y, vx: v, vy: 0, v, dir, turned: -1e9, vaulted: -1e9, knockedAt: -1e9, shove: 0, speed, act, up: 0, upV: 0, lastTurn: -1e9, born, hit: -1e9, sx: 1, sy: 1, rot: 0, op, spark: -1 };
}

/** Hands a walker to its next act (an act's own end, or a defined turn). One on the line keeps its
 *  height above the line as a spring that settles, so the change of act moves nothing. */
export function set(s: State, act: Act, g: (x: number) => number) {
  s.bob = undefined;
  // Down on the line from the air: on at the pace it came down with, held to a brisk glide that eases back.
  if (GROUND.has(act.k) && !GROUND.has(s.act.k)) s.v = s.act.k === "vault" ? s.vx : clamp(s.vx, -85, 85);
  s.act = act;
  if (GROUND.has(act.k)) s.up = Math.max(0, g(s.x) - s.y);
  else ((s.up = 0), (s.upV = 0));
}
/** Cuts a walker's act short for one of a higher rank; false (nothing done) if it may not. */
export function cut(s: State, act: Act, g: (x: number) => number): boolean {
  if (!cuts(s.act.k, act.k)) return false;
  set(s, act, g);
  return true;
}

/** Whether a walker may be taken in hand now: seen, not already held, not going in sparks. */
export function grabbable(s: State, t: number): boolean {
  if (s.act.k === "held" || s.op < 0.5) return false;
  if (s.act.k === "stomped") return t - s.act.t0 < 720;
  return true;
}

const find = (wd: World, key: string) => wd.ws.find((s) => s.w.key === key);

/** Takes a walker in hand: px, py the pointer in the box, now the pointer's time (ms). */
export function grab(wd: World, key: string, px: number, py: number, now: number, sc: Scene): boolean {
  const s = find(wd, key);
  if (!s || !grabbable(s, wd.t)) return false;
  if (!cut(s, { k: "held", t0: wd.t, offX: s.x - px, offY: s.y - py, tx: s.x, ty: s.y, samples: [] }, sc.g)) return false;
  drag(wd, key, px, py, now, sc);
  return true;
}
/** The pointer moved: the held walker's goal, kept inside the bounds (never under the line). */
export function drag(wd: World, key: string, px: number, py: number, now: number, sc: Scene) {
  const s = find(wd, key);
  if (s?.act.k !== "held") return;
  const h = s.act;
  [h.tx, h.ty] = inBounds(px + h.offX, py + h.offY - 8 - (h.up ?? 0), sc);
  h.samples.push({ t: now, x: px, y: py });
  while (h.samples.length > 2 && now - h.samples[0]!.t > 130) h.samples.shift();
}
/** The held one, and how high over the hand it is drawn (a finger hides it). */
export function heldOne(wd: World, key: string, up: number, sc: Scene): State | undefined {
  const s = find(wd, key);
  if (s?.act.k !== "held") return;
  const h = s.act, p = h.samples.at(-1);
  if (p && (h.up ?? 0) !== up) ((h.up = up), ([h.tx, h.ty] = inBounds(p.x + h.offX, p.y + h.offY - 8 - up, sc)));
  return s;
}
/** Off the line: a planet wears it. */
export function wear(wd: World, key: string) {
  wd.away.add(key);
  wd.ws = wd.ws.filter((s) => s.w.key !== key);
}
/** Back from the planet, its middle at (x, y) in the box: in hand, or dropped. */
export function unwear(wd: World, w: Walker, x: number, y: number, held: boolean, sc: Scene) {
  if (!wd.away.delete(w.key) || find(wd, w.key)) return;
  const [bx, by] = inBounds(x, y + R, sc);
  const s = make(w, bx, by, x < sc.w / 2 ? 1 : -1, held ? { k: "held", t0: wd.t, offX: 0, offY: R + 8, tx: bx, ty: by, samples: [{ t: 0, x, y }] } : { k: "thrown", t0: wd.t }, wd.rnd, -Infinity);
  s.op = 1;
  s.vx = s.vy = 0;
  wd.ws.push(s);
}

/** Let go at now: thrown with the pointer's peak recent flick velocity (none if it had stopped). */
export function release(wd: World, key: string, now: number, sc: Scene) {
  const s = find(wd, key);
  if (s?.act.k !== "held") return;
  const ss = s.act.samples.filter((p) => now - p.t <= 110);
  let vx = 0, vy = 0, best = 0;
  const l = ss.at(-1);
  if (l && now - l.t < 85) {
    for (const p of ss) {
      const spanMs = l.t - p.t;
      if (spanMs < 10) continue;
      const cx = ((l.x - p.x) / spanMs) * 1000, cy = ((l.y - p.y) / spanMs) * 1000;
      const sp = Math.hypot(cx, cy);
      if (sp > best) ((best = sp), (vx = cx), (vy = cy));
    }
  }
  if (best > 0) {
    const gain = best > 280 ? 1.32 : 1.12;
    vx *= gain;
    vy *= gain;
  }
  const v = Math.hypot(vx, vy);
  if (v > FAST) ((vx *= FAST / v), (vy *= FAST / v));
  set(s, { k: "thrown", t0: wd.t }, sc.g);
  s.vx = vx;
  s.vy = vy;
}

/** Emits a gentle shockwave from (px, py) in the box: nearby balls are blasted airborne right away,
 *  and as the wave front sweeps outward every ball across the line scatters away from it. */
export function shock(wd: World, px: number, py: number, sc: Scene) {
  wd.waves.push({ x: px, y: py, t0: wd.t, hit: new Set() });
  if (wd.waves.length > 6) wd.waves.shift();
  applyWaves(wd, sc);
}

function applyWaves(wd: World, sc: Scene) {
  if (!wd.waves.length) return;
  const order = [...wd.ws].sort((p, q) => p.x - q.x);
  wd.waves = wd.waves.filter((wv) => {
    const age = wd.t - wv.t0;
    const reach = age >= WAVE_MS ? Infinity : WAVE_CORE + (age / 1000) * WAVE_SPEED;
    order.forEach((s, idx) => {
      if (wv.hit.has(s.w.key)) return;
      if (s.act.k === "held" || s.op < 0.2) return;
      if (s.act.k === "stomped" && wd.t - s.act.t0 >= 720) return;
      const bx = s.x, by = s.y - R;
      const dx = bx - wv.x, dy = by - wv.y, dist = Math.hypot(dx, dy);
      if (dist > reach) return;
      wv.hit.add(s.w.key);
      const side: 1 | -1 = Math.abs(dx) >= 6 ? (dx >= 0 ? 1 : -1) : (((idx % 2 === 0 ? 1 : -1) * (bx >= sc.w / 2 ? 1 : -1)) as 1 | -1);
      s.hit = wd.t;
      s.with = undefined;
      if (dist < BLAST_NEAR) {
        // Close to the tap: blasted high and fast into the sky, ricocheting off the walls.
        const near = 1 - dist / BLAST_NEAR;
        const power = 580 + 1120 * near ** 0.75;
        let rx = dist > 4 ? dx / dist : side * 0.52;
        let ry = dist > 4 ? dy / dist : -0.854;
        if (ry > -0.38) ry = -Math.max(0.48, 0.35 + Math.abs(ry) * 0.55);
        if (Math.abs(rx) < 0.34) rx = side * 0.34;
        const len = Math.hypot(rx, ry) || 1;
        const ux = rx / len, uy = ry / len;
        const wasAir = AIR.has(s.act.k);
        const cvx = wasAir ? s.vx * 0.35 : 0, cvy = wasAir ? Math.min(0, s.vy * 0.35) : 0;
        s.dir = side;
        s.turned = wd.t;
        if (s.act.k === "thrown") {
          s.act.t0 = wd.t;
        } else {
          set(s, { k: "thrown", t0: wd.t }, sc.g);
        }
        let vx = cvx + ux * power, vy = cvy + uy * power;
        const sp = Math.hypot(vx, vy);
        if (sp > FAST) ((vx *= FAST / sp), (vy *= FAST / sp));
        s.vx = vx;
        s.vy = vy;
        return;
      }
      // Farther out: every ball scatters outward away from the wave front.
      const far = clamp(1 - (dist - BLAST_NEAR) / 800, 0.28, 1);
      if (s.act.k === "out") {
        if (s.dir === side) s.v = side * Math.max(Math.abs(s.v), 65 * s.speed);
        s.upV = Math.max(s.upV, 130 * far);
        return;
      }
      if (AIR.has(s.act.k)) {
        s.vx = clamp(s.vx + side * (220 + 240 * far), -FAST, FAST);
        s.vy = clamp(s.vy - (140 + 150 * far), -FAST, FAST);
        s.dir = side;
        return;
      }
      s.dir = side;
      s.turned = wd.t;
      if (cut(s, { k: "knocked", t0: wd.t }, sc.g)) {
        s.knockedAt = wd.t;
        s.vx = side * (180 + 290 * far);
        s.vy = -(170 + 230 * far);
      }
    });
    return age < WAVE_MS;
  });
}

/** Advances the world by dt seconds in uniform substeps (1 step for normal >=50fps frames, avoiding
 *  alternating 1-step/2-step cadence micro-stutters and near-zero remainder steps). */
export function tick(wd: World, sc: Scene, dt: number) {
  const clamped = Math.min(0.05, Math.max(0, dt));
  if (clamped <= 1e-6) return;
  const steps = Math.max(1, Math.ceil(clamped / 0.02));
  const h = clamped / steps;
  for (let i = 0; i < steps; i++) {
    wd.t += h * 1000;
    stepOnce(wd, i === 0 ? sc : { ...sc, before: undefined }, h);
  }
}

function stepOnce(wd: World, sc: Scene, dt: number) {
  direct(wd, sc);
  applyWaves(wd, sc);
  const push = pushes(wd);
  for (const s of wd.ws) {
    move(wd, s, sc, dt, push.get(s) ?? 0);
    s.shove = Math.abs(s.shove) < 2 ? 0 : s.shove * Math.exp(-dt / 0.25);
  }
  bumps(wd, sc);
  // Gone past the edge: off the line.
  const wide = sc.w;
  wd.ws = wd.ws.filter((s) => {
    const gone = s.act.k === "out" && (s.x < -SIZE * 1.5 || s.x > wide + SIZE * 1.5);
    if (gone) wd.seen.set(s.w.key, wd.t);
    return !gone;
  });
  for (const s of wd.ws) wd.seen.set(s.w.key, wd.t);
}

/** Who comes and goes; fights. */
function direct(wd: World, sc: Scene) {
  const { t, rnd } = wd, { a, b, g } = sc, all = wd.away.size ? sc.pool.filter((w) => !wd.away.has(w.key)) : sc.pool;
  const now = wd.ws;
  const on = new Set(now.flatMap((s) => [s.w.key, s.w.pic]));
  const inPool = new Set(all.map((w) => w.key));
  // Who is no longer to be had walks off, once on its feet.
  for (const s of now)
    if (!inPool.has(s.w.key) && ["walk", "hop", "land", "in"].includes(s.act.k)) {
      s.dir = s.x < (a + b) / 2 ? -1 : 1;
      s.with = undefined;
      set(s, { k: "out" }, g);
    }
  const customs = all.filter((w) => w.custom).length, people = all.filter((w) => w.person).length;
  const want = Math.min(all.length, 8, Math.max(people, 3, Math.min(6, customs)));
  const staying = now.filter((s) => s.act.k !== "out");
  const waiting = all.filter((w) => !on.has(w.key) && !on.has(w.pic));
  const away = (w: Walker) => wd.seen.get(w.key) ?? -1;
  const next = [...waiting].sort((p, q) => pref(p) - pref(q) || away(p) - away(q));
  const best = next[0] ? pref(next[0]) : 3;
  if (staying.some((s) => pref(s.w) > best)) wd.goAt = Math.min(wd.goAt, t + span(BETTER, rnd) * 1000);
  const moving = now.some((s) => s.act.k === "in" || s.act.k === "out");
  if (staying.length < want && t >= wd.comeAt) {
    if (t < 2500 && !now.length) {
      // The page just opened: the first ones are there at once, spread along the line, fading in.
      const first = next.slice(0, want);
      first.forEach((o, i) => {
        const x = a + ((b - a) * (i + 0.5)) / first.length;
        now.push(make(o, x, g(x), rnd() < 0.5 ? 1 : -1, { k: "walk" }, rnd, t));
      });
    } else if (next[0]) {
      const left = rnd() < 0.5, x = left ? -SIZE : sc.w + SIZE;
      now.push(make(next[0], x, g(x), left ? 1 : -1, { k: "in", entering: true }, rnd, -Infinity));
      wd.comeAt = t + 1500;
    }
  } else if (!moving && (staying.length > want || t >= wd.goAt)) {
    // One goes: one too many, or another waits to take its place, as preferred or more so; the
    // least preferred first, on its feet. A person is never sent off.
    const free = staying.filter((s) => !s.w.person && s.act.k === "walk");
    const worst = Math.max(-1, ...free.map((s) => pref(s.w)));
    const can = worst >= 1 && (staying.length > want || best <= worst) ? free.filter((s) => pref(s.w) === worst) : [];
    const who = can[Math.floor(rnd() * can.length)];
    if (who) {
      who.dir = who.x < (a + b) / 2 ? -1 : 1;
      who.with = undefined;
      set(who, { k: "out" }, g);
      wd.comeAt = t + span(GAP, rnd) * 1000;
    }
    wd.goAt = t + span(STAY, rnd) * 1000;
  }
  fights(wd, sc);
}

/** Fights: each one's blow and end; at most one at a time so the line stays uncrowded and smooth. */
function fights(wd: World, sc: Scene) {
  const { t } = wd;
  for (const f of [...wd.fights]) fight(wd, sc, f);
  if (sc.calm || t < wd.fightAt || wd.fights.length >= 1) return;
  if (!start(wd, sc)) return void (wd.fightAt = t + 1500);
  wd.fightAt = Infinity;
}

/** One fight's frame: called off if either was taken away; its blow when the leap arrives. */
function fight(wd: World, sc: Scene, f: Fight) {
  const { t, rnd } = wd, { g } = sc;
  const A = find(wd, f.a), B = find(wd, f.b);
  const over = (down = false) => {
    wd.fights = wd.fights.filter((x) => x !== f);
    wd.fightAt = Math.min(wd.fightAt, down ? Math.max(t + 2500, f.t0 + span(FIGHTS, rnd) * 1000) : t + span(AGAIN, rnd) * 1000);
  };
  if (A?.act.k !== "leap") return over();
  if (B?.act.k !== "guard") {
    cut(A, { k: "thrown", t0: t }, g);
    return over();
  }
  const L = A.act;
  if (t - L.t0 - CROUCH < L.ms) return;
  // The blow.
  const away = (A.x <= B.x ? -1 : 1) as 1 | -1;
  const back = (dx: number, h: number) => {
    const room = (x: number) => x >= sc.a && x <= sc.b && wd.ws.every((o) => o === A || o === B || !SOLID.has(o.act.k) || Math.abs(o.x - x) >= ROOM + 4);
    const tries = [away * dx, away * dx * 1.5, away * dx * 2, ...(f.how === "none" ? [] : [-away * dx, -away * dx * 1.5])].map((d) => A.x + d);
    const x1 = tries.find(room) ?? clamp(A.x + away * dx, sc.a, sc.b);
    const vy = -Math.sqrt(2 * G * h), T = (-vy + Math.sqrt(vy * vy + 2 * G * Math.max(0, g(x1) - A.y))) / G;
    cut(A, { k: "knocked", t0: t }, g);
    A.vx = (x1 - A.x) / T;
    A.vy = vy;
  };
  if (f.how === "none") {
    cut(B, { k: "stomped", t0: t, x0: B.x, dir: (-away) as 1 | -1 }, g);
    back(SIZE * 1.5, 32);
  } else if (f.how === "brace") {
    B.hit = t;
    back(SIZE * 1.8, 44);
  } else if (f.how === "counter") {
    A.hit = t;
    back(SIZE * 2.2, 56);
  } else {
    cut(A, { k: "thrown", t0: t }, g);
  }
  return over(f.how === "none");
}

/** Starts a fight between two on their way not in one, near enough; false if there are none. */
function start(wd: World, sc: Scene): boolean {
  const { t, rnd } = wd, { g } = sc;
  const ok = (s: State) => s.act.k === "walk" && s.up < 0.5 && s.op > 0.9 && t - s.born > 1200 && s.x > sc.a + SIZE && s.x < sc.b - SIZE;
  const can = wd.ws.filter(ok);
  const pairs: [State, State][] = [];
  for (const p of can) for (const q of can) if (p !== q && Math.abs(p.x - q.x) >= SIZE * 1.9 && Math.abs(p.x - q.x) <= 165) pairs.push([p, q]);
  const pair = pairs[Math.floor(rnd() * pairs.length)];
  if (!pair) return false;
  const [A, B] = pair;
  const toward = (B.x > A.x ? 1 : -1) as 1 | -1;
  const r = rnd();
  let how: Guard = r < 0.42 ? "none" : r < 0.64 ? "brace" : r < 0.84 ? "dodge" : "counter";
  let dx = 0;
  if (how === "dodge") {
    dx = toward * SIZE * 1.5;
    const x1 = B.x + dx;
    if (x1 < sc.a || x1 > sc.b || wd.ws.some((o) => o !== A && o !== B && Math.abs(o.x - x1) < ROOM)) ((how = "brace"), (dx = 0));
  }
  const d = Math.abs(B.x - A.x), ms = 560 + d * 1.7;
  const top = Math.min(A.y, B.y - SIZE);
  const h = Math.max(20, Math.min(48 + rnd() * 20, top - (sc.sky + 4)));
  A.with = B.with = undefined;
  set(A, { k: "leap", t0: t, ms, x0: A.x, x1: B.x, h, foe: B.w.key, follow: how !== "dodge" }, g);
  set(B, { k: "guard", how, t0: t, L: CROUCH + ms, dx, off: 0 }, g);
  wd.fights.push({ a: A.w.key, b: B.w.key, how, t0: t });
  return true;
}

/** One hopping over that still came into another: it falls on as one knocked, never left inside it.
 *  Two on the line that touch coming together: a lively elastic bump apart, turning cleanly away. */
function bumps(wd: World, sc: Scene) {
  const on = wd.ws.filter((s) => (SOLID.has(s.act.k) || s.act.k === "vault") && s.op > 0.3);
  for (const p of on)
    for (const q of on) {
      if (p === q || p.w.key > q.w.key || (!SOLID.has(p.act.k) && p.act.k !== "vault") || (!SOLID.has(q.act.k) && q.act.k !== "vault")) continue;
      const c = contact(p, q);
      if (!c || c[2] < 0.5) continue;
      if (BUMP.has(p.act.k) && BUMP.has(q.act.k)) {
        const w = Math.sign(q.x - p.x) || 1, closing = (p.v - q.v) * w > 0;
        if (!closing) continue;
        for (const [s, side] of [[p, -w], [q, w]] as const) {
          s.hit = wd.t;
          s.v = side * Math.max(LEAST + 10, Math.abs(s.v) * 0.65);
          if (s.act.k !== "in" && s.act.k !== "out") ((s.dir = side as 1 | -1), (s.turned = wd.t), (s.with = undefined));
        }
        continue;
      }
      for (const [s, o, way] of [[p, q, -1], [q, p, 1]] as const) {
        const side = (Math.sign(o.x - s.x) || way) * -1;
        if (s.act.k !== "vault") continue;
        if (GROUND.has(o.act.k)) o.shove = -side * 75;
        s.vx = s.act.v0 + side * 55;
        s.vy = -85;
        s.hit = wd.t;
        const vx = s.vx, vy = s.vy;
        if (cut(s, { k: "knocked", t0: wd.t }, sc.g)) ((s.vx = vx), (s.vy = vy));
      }
    }
}

/** Each walker on the line too close to its neighbour: a gentle spacing pace (px/s), softened when
 *  walking the same way so followers glide into single file instead of fighting or ping-ponging. */
function pushes(wd: World): Map<State, number> {
  const order = wd.ws.filter((s) => SOLID.has(s.act.k)).sort((p, q) => p.x - q.x);
  const m = new Map<State, number>();
  for (const s of order) if (s.shove) m.set(s, s.shove);
  for (let k = 0; k + 1 < order.length; k++) {
    const l = order[k]!, r = order[k + 1]!, short = ROOM - (r.x - l.x);
    if (short <= 0) continue;
    const sameWay = l.dir === r.dir;
    const p = Math.min(36, short * (sameWay ? 1.35 : 1.9));
    m.set(l, (m.get(l) ?? 0) - p);
    m.set(r, (m.get(r) ?? 0) + p);
  }
  return m;
}

/** One walker's frame: its act moves it (the one writer of x, y), and sets how it looks. */
function move(wd: World, s: State, sc: Scene, dt: number, push: number) {
  const { t } = wd, { g, a, b } = sc;
  const x0 = s.x, y0 = s.y;
  let sx = 1, sy = 1, rot = 0, op = 1, spark = -1;
  const act = s.act;
  // On the line: the ground moved under it: carried up or springing softly down with lively bounce.
  if (GROUND.has(act.k)) {
    const moved = sc.before ? g(s.x) - sc.before(s.x) : 0;
    s.up += moved;
    if (s.up < 0) ((s.upV = Math.max(s.upV, Math.min(165, (-moved / Math.max(dt, 0.008)) * 0.45))), (s.up = 0));
    if (s.up > 0 || s.upV !== 0) {
      s.upV += (-64 * s.up - 8 * s.upV) * dt;
      s.up += s.upV * dt;
      if (s.up < 0) ((s.up = 0), (s.upV = s.upV < -20 ? -s.upV * 0.55 : 0));
      if (s.up < 0.2 && Math.abs(s.upV) < 3.5) ((s.up = 0), (s.upV = 0));
    }
  }
  const stand = (lift = 0) => void (s.y = g(s.x) - s.up - lift);
  // Along the line at a pace eased toward the one asked (and away from one too close).
  const cruise = (want: number, least = 0, turns = true) => {
    let w = want + push;
    // Only turn from strong opposing push after full TURN_GAP (fixes 600ms oscillation).
    if (least && turns && push * s.dir < -least * 1.4 && t - s.turned > TURN_GAP) {
      const blocked = nearAhead(wd, s, ROOM + 6);
      if (!blocked || blocked.dir !== s.dir) ((s.turned = t), (s.dir = (s.dir * -1) as 1 | -1), (s.with = undefined), (w = want * -1 + push));
    }
    if (least && w * s.dir < least) w = s.dir * SLOWEST;
    s.v += clamp(w - s.v, -ACC * dt, ACC * dt);
    s.x += s.v * dt;
  };
  const keepIn = () => {
    if (s.x < a && s.dir < 0) s.dir = 1;
    if (s.x > b && s.dir > 0) s.dir = -1;
  };
  const slow = () => s.dir * PACE * s.speed * 0.5;
  switch (act.k) {
    case "walk": {
      const lift = s.bob ? hopAt(t - s.bob.t0, s.bob.ms, s.bob.h) : 0;
      if (s.bob && t - s.bob.t0 > s.bob.ms) s.bob = undefined;
      keepIn();
      const want = walk(wd, s, sc, dt);
      if (s.act.k === "vault") {
        vaultAt(s, s.act, t, g);
        break;
      }
      cruise(want, LEAST);
      stand(s.act.k === "walk" ? lift : 0);
      break;
    }
    case "hop":
      keepIn();
      cruise(slow(), SLOWEST);
      stand(hopAt(t - act.t0, act.ms, act.h));
      if (t >= act.until) set(s, { k: "walk" }, g);
      break;
    case "in":
    case "out":
      if (over(wd, s, sc, dt, false) && s.act.k === "vault") {
        vaultAt(s, s.act, t, g);
        break;
      }
      {
        const o = nearAhead(wd, s, ROOM + 32);
        const its = o ? o.v * s.dir : 0;
        cruise(s.dir * (o && its > 0 ? Math.min(42 * s.speed, Math.max(SLOWEST, its + (Math.abs(o.x - s.x) - ROOM) * 1.2)) : 42 * s.speed), SLOWEST, false);
      }
      stand();
      if (act.k === "in" && s.x >= a && s.x <= b) set(s, { k: "walk" }, g);
      break;
    case "land": {
      if (s.x < a) s.dir = 1;
      else if (s.x > b) s.dir = -1;
      else {
        const d = (Math.abs(s.v) > 5 ? Math.sign(s.v) : s.dir) as 1 | -1;
        const near = (dd: number) => wd.ws.some((o) => o !== s && (SOLID.has(o.act.k) || o.act.k === "respawn") && (o.x - s.x) * dd > 0 && Math.abs(o.x - s.x) < ROOM + 8);
        s.dir = near(d) && !near(-d) ? (-d as 1 | -1) : d;
      }
      cruise(s.dir * PACE * s.speed);
      stand();
      const p = (t - act.t0) / 280;
      // Elastic landing squash followed by a subtle rebound stretch.
      const osc = Math.exp(-c01(p) * 2.6) * Math.sin(c01(p) * Math.PI * 1.85);
      sy = 1 - 0.3 * act.hard * osc;
      sx = 1 + 0.2 * act.hard * osc;
      if (p >= 1) set(s, { k: s.x < a || s.x > b ? "in" : "walk" }, g);
      break;
    }
    case "leap": {
      const q = t - act.t0;
      if (q < CROUCH) {
        s.x += s.v * dt;
        stand();
        sy = 0.8;
        sx = 1.12;
        break;
      }
      if (act.y0 === undefined) ((act.y0 = s.y), (act.x0 = s.x));
      const foe = act.follow ? find(wd, act.foe) : undefined;
      const p = c01((q - CROUCH) / act.ms), e = glide(p);
      const x1 = foe ? foe.x : act.x1;
      const y1 = foe ? foe.y - SIZE * foe.sy : g(act.x1) - SIZE;
      s.x = act.x0 + (x1 - act.x0) * e;
      s.y = clampAbove(s.x, act.y0 + (y1 - act.y0) * e - 4 * act.h * e * (1 - e), g);
      sy = 1 + 0.08 * (1 - p);
      sx = 1 - 0.06 * (1 - p);
      break;
    }
    case "guard": {
      const q = t - act.t0, L = act.L;
      let lift = 0, end = L + 600;
      keepIn();
      cruise(act.how === "none" ? s.dir * PACE * s.speed * 0.7 : slow(), SLOWEST);
      if (act.how === "brace") {
        const c = c01((q - (L - 300)) / 200) * (1 - c01((q - (L + 80)) / 200));
        sy = 1 - 0.2 * c;
        sx = 1 + 0.12 * c;
        end = L + 320;
      } else if (act.how === "dodge") {
        const p = c01((q - (L - 440)) / 400), off = act.dx * sine(p);
        s.x += off - act.off;
        act.off = off;
        lift = 6 * Math.sin(Math.PI * p);
        end = L + 300;
      } else if (act.how === "counter") {
        lift = hopAt(q - (L - 0.42 * 480), 480, 18);
        end = L + 0.58 * 480 + 40;
      }
      stand(lift);
      if (q > end) set(s, { k: "walk" }, g);
      break;
    }
    case "stomped": {
      const q = t - act.t0;
      if (q < 160) {
        s.x = act.x0;
        stand();
        sy = 0.45;
        sx = 1.4;
      } else if (q < 720) {
        if (act.y0 === undefined) act.y0 = s.y;
        const [lo, hi] = walls(sc.w);
        const x1 = clamp(act.x0 + act.dir * 34, lo, hi), p = (q - 160) / 560;
        s.x = act.x0 + (x1 - act.x0) * out3(p);
        s.y = clampAbove(s.x, act.y0 + (g(x1) - act.y0) * p - 4 * 26 * p * (1 - p), g);
        rot = act.dir * 360 * io3(p);
      } else if (q < 1160) {
        s.y = g(s.x);
        const p = (q - 720) / 440;
        sx = sy = 1 - 0.75 * p;
        op = 1 - out3(p);
        spark = p;
      } else if (q < 1900) {
        s.y = g(s.x);
        op = 0;
        s.op = 0;
      } else {
        s.x = spot(wd, s, sc);
        s.y = g(s.x) - 84;
        s.op = 0;
        s.sx = s.sy = 0.7;
        s.rot = 0;
        set(s, { k: "respawn", t0: t }, g);
        op = 0;
      }
      break;
    }
    case "respawn": {
      const q = t - act.t0, p = c01(q / 700);
      const under = wd.ws.find((o) => o !== s && (SOLID.has(o.act.k) || o.act.k === "respawn") && Math.abs(o.x - s.x) < ROOM + 4);
      if (under) s.x = clamp(s.x + (s.x >= under.x ? 1 : -1) * 140 * dt, a, b);
      s.y = g(s.x) - 84 * (1 - p * p);
      op = c01(q / 280);
      sx = sy = 0.7 + 0.3 * out3(c01(q / 450));
      if (p >= 1) ((s.y = g(s.x)), set(s, { k: "land", t0: t, hard: 0.55 }, g), (s.v = 0));
      break;
    }
    case "held": {
      const k = 1 - Math.exp(-dt / 0.05);
      let dx = (act.tx - s.x) * k, dy = (act.ty - s.y) * k;
      const d = Math.hypot(dx, dy), most = FAST * dt;
      if (d > most) ((dx *= most / d), (dy *= most / d));
      s.x += dx;
      s.y = clampAbove(s.x, Math.max(s.y + dy, Math.min(s.y, sc.sky)), g);
      sx = sy = 1.14;
      rot = clamp(-s.vx * 0.012, -14, 14);
      for (const o of wd.ws) {
        if (o === s || !BODY.has(o.act.k) || o.op < 0.3) continue;
        const c = contact(s, o);
        if (!c) continue;
        const [nx, ny] = c, ov = vel(o), rel = Math.max(0, s.vx * nx + s.vy * ny);
        knock(wd, o, ov[0] + nx * (rel * 1.1 + 120), ov[1] + ny * (rel * 1.1 + 120), nx, sc);
      }
      break;
    }
    case "vault": {
      const p = vaultAt(s, act, t, g);
      sy = 1 + 0.07 * Math.cos(Math.PI * p);
      sx = 2 - sy;
      if (p >= 1) ((s.vx = act.v0), set(s, { k: act.then }, g));
      break;
    }
    case "knocked":
    case "thrown":
      fly(wd, s, sc, dt);
      rot = clamp(s.vx * 0.009, -15, 15);
      break;
  }
  if (s.act.k !== "thrown" && s.act.k !== "knocked") ((s.vx = (s.x - x0) / dt), (s.vy = (s.y - y0) / dt));
  // Edge fade only while entering from offscreen or retiring offscreen, so balls bouncing off the
  // left/right pane walls stay crisp and fully visible right at the edges.
  if (sc.w > 0 && ((s.act.k === "in" && s.act.entering) || s.act.k === "out")) {
    const edge = c01(s.x / (sc.w * 0.09)) * c01((sc.w - s.x) / (sc.w * 0.09));
    op *= edge;
    if (s.act.k === "in" && s.x >= sc.w * 0.1 && s.x <= sc.w * 0.9) s.act.entering = false;
  }
  const ke = 1 - Math.exp(-dt / 0.05), ko = 1 - Math.exp(-dt / 0.07);
  for (; rot - s.rot > 180; ) s.rot += 360;
  for (; rot - s.rot < -180; ) s.rot -= 360;
  s.sx += (sx - s.sx) * ke;
  s.sy += (sy - s.sy) * ke;
  s.rot += (rot - s.rot) * ke;
  if (t - s.born < 600) op *= (t - s.born) / 600;
  s.op = op === 0 && s.op < 0.02 ? 0 : s.op + (op - s.op) * ko;
  s.spark = spark;
}

/** Where two faces touch: the way from s's middle to o's, if they overlap (else undefined). */
function contact(s: State, o: State): [number, number, number] | undefined {
  const dx = o.x - s.x, dy = o.y - R - (s.y - R), d = Math.hypot(dx, dy);
  if (d >= SIZE) return undefined;
  return d < 1e-6 ? [s.dir, 0, SIZE] : [dx / d, dy / d, SIZE - d];
}
/** A walker's velocity as a body (px/s): on the line its pace, else as it moves. */
const vel = (o: State): [number, number] => (GROUND.has(o.act.k) ? [o.v, 0] : [o.vx, o.vy]);
/** Sends o off at (vx, vy) (px/s, held to KNOCK_MAX): one flying goes on so; one on its feet is
 *  knocked off with an elastic hop, sideways and upward so it arcs and rebounds briskly. */
function knock(wd: World, o: State, vx: number, vy: number, nx: number, sc: Scene) {
  const v = Math.hypot(vx, vy);
  if (v > KNOCK_MAX) ((vx *= KNOCK_MAX / v), (vy *= KNOCK_MAX / v));
  o.hit = wd.t;
  if (o.act.k === "thrown" || o.act.k === "knocked") return void ((o.vx = vx), (o.vy = vy));
  const hard = Math.hypot(vx - vel(o)[0], vy);
  if (!cut(o, { k: "knocked", t0: wd.t }, sc.g)) return;
  o.knockedAt = wd.t;
  const side = nx > 0.05 ? 1 : nx < -0.05 ? -1 : o.dir;
  o.vx = side * Math.max(Math.abs(vx), 75) * (Math.sign(vx) === side || !vx ? 1 : -1);
  if (Math.sign(o.vx) !== side) o.vx = side * 75;
  o.vy = Math.min(vy, 0) - 85 - 0.35 * hard;
}

/** In the air (thrown, knocked): gravity, high-elasticity rebounds off the four boundaries (left
 *  wall, right wall, top sky, sloped curve floor) and off other balls. Fast throws ricochet back
 *  and forth across the pane for several full rounds before settling smoothly back onto the line. */
function fly(wd: World, s: State, sc: Scene, dt: number) {
  const { g } = sc, [lo, hi] = walls(sc.w);
  const most = s.act.k === "knocked" ? KNOCK_MAX : FAST;
  const t0 = (s.act.k === "thrown" || s.act.k === "knocked" ? s.act.t0 : undefined) ?? wd.t;
  const age = Math.max(0, (wd.t - t0) / 1000);
  // Full superball bounce during flight; softly damped only after 6.5 s so no corner bounces forever.
  const settle = age > 6.5 ? Math.max(0.42, 1 - (age - 6.5) * 0.16) : 1;
  const eWall = WALL_BOUNCE * settle, eSky = SKY_BOUNCE * settle, eLine = LINE_BOUNCE * settle;
  const cap = () => {
    const sp = Math.hypot(s.vx, s.vy);
    if (sp > most) ((s.vx *= most / sp), (s.vy *= most / sp));
  };
  cap();
  let left = false, right = false;
  const n = Math.max(1, Math.ceil((Math.hypot(s.vx, s.vy) * dt) / 5)), h = dt / n;
  for (let i = 0; i < n; i++) {
    s.vy += G * h;
    s.vx *= Math.exp(-AIR_DRAG_X * h);
    s.vy *= Math.exp(-AIR_DRAG_Y * h);
    s.x += s.vx * h;
    s.y += s.vy * h;
    // Left and right walls: crisp mirror reflection + slight upward arc lift on fast slams.
    if (s.x < lo) {
      s.x = Math.min(hi, lo + (lo - s.x) * eWall);
      if (s.vx < 0) {
        if (-s.vx > 90) s.hit = wd.t;
        s.vx = -s.vx * eWall;
        if (Math.abs(s.vx) > 480 && s.vy > -130) s.vy -= Math.min(230, Math.abs(s.vx) * 0.12);
      }
    }
    if (s.x > hi) {
      s.x = Math.max(lo, hi - (s.x - hi) * eWall);
      if (s.vx > 0) {
        if (s.vx > 90) s.hit = wd.t;
        s.vx = -s.vx * eWall;
        if (Math.abs(s.vx) > 480 && s.vy > -130) s.vy -= Math.min(230, Math.abs(s.vx) * 0.12);
      }
    }
    // Top wall (sky): elastic downward rebound.
    if (s.y < sc.sky) {
      s.y = sc.sky + (sc.sky - s.y) * eSky;
      if (s.vy < 0) {
        if (-s.vy > 90) s.hit = wd.t;
        s.vy = -s.vy * eSky;
      }
    }
    cap();
    for (const o of wd.ws) {
      if (o === s || !BODY.has(o.act.k) || o.op < 0.3) continue;
      const c = contact(s, o);
      if (!c) continue;
      const [nx, ny, pen] = c;
      s.x = clamp(s.x - nx * pen, lo, hi);
      s.y = clampAbove(s.x, Math.max(sc.sky, s.y - ny * pen), g);
      const still = contact(s, o);
      if (still) s.x = clamp(s.x - (nx >= 0 ? 1 : -1) * still[2], lo, hi);
      const ov = vel(o), rel = (s.vx - ov[0]) * nx + (s.vy - ov[1]) * ny;
      const feet = GROUND.has(o.act.k);
      if (feet && (ny > 0.3 || rel <= 0)) o.shove = (nx > 0.02 ? 1 : nx < -0.02 ? -1 : o.dir) * 80;
      if (feet && nx > 0.1) right = true;
      if (feet && nx < -0.1) left = true;
      if (rel <= 0) continue;
      const e = (ny > 0.55 && rel < 180 ? 0.25 : BALL_BOUNCE) * settle;
      const fresh = wd.t - o.knockedAt > KNOCK_GAP;
      if (o.act.k !== "held" && rel > 110 && (!feet || (fresh && (s.act.k === "thrown" || rel > 360)))) {
        const j = ((1 + e) * rel) / 2;
        s.vx -= j * nx;
        s.vy -= j * ny;
        s.hit = wd.t;
        knock(wd, o, ov[0] + j * nx, ov[1] + j * ny, nx, sc);
      } else {
        s.vx -= (1 + e) * rel * nx;
        s.vy -= (1 + e) * rel * ny;
        s.hit = wd.t;
        o.hit = wd.t;
      }
      if (feet && ny > 0.5 && rel < 220) {
        const side = nx > 0.02 ? -1 : nx < -0.02 ? 1 : wd.rnd() < 0.5 ? -1 : 1;
        s.vx = ov[0] + side * Math.max(Math.abs(s.vx - ov[0]) * (Math.sign(s.vx - ov[0]) === side ? 1 : 0), 125);
      }
      cap();
    }
    // Bottom boundary (the sloped curve g(x)): reflect off its surface normal, skipping upward on
    // fast horizontal flings so side throws ricochet across the room for multiple rounds.
    const gy = g(s.x);
    if (s.y >= gy || (s.y >= gy - 1.2 && s.vy > -35 && Math.hypot(s.vx, s.vy) < 160)) {
      s.y = gy;
      const xL = Math.max(0, s.x - 3), xR = Math.min(Math.max(6, sc.w), s.x + 3);
      const slope = xR > xL ? (g(xR) - g(xL)) / (xR - xL) : 0;
      const len = Math.hypot(1, slope);
      const tx = 1 / len, ty = slope / len;
      const nx = slope / len, ny = -1 / len;
      const vn = -(s.vx * nx + s.vy * ny);
      const vt = s.vx * tx + s.vy * ty;
      const fastSkim = Math.abs(vt) > 220;
      if (vn > 135 || fastSkim) {
        const bounceN = Math.max(vn > 0 ? vn * eLine : 0, fastSkim ? Math.min(460, Math.abs(vt) * 0.28) * settle : 0);
        const slideT = vt * LINE_SLIDE;
        s.vx = slideT * tx + bounceN * nx;
        s.vy = slideT * ty + bounceN * ny;
        if (s.vy > -75 && (vn > 135 || Math.abs(vt) > 250)) s.vy = -75;
        if (vn > 110 || bounceN > 140) s.hit = wd.t;
        cap();
      } else {
        set(s, { k: "land", t0: wd.t, hard: c01(0.25 + Math.max(0, vn) / 360) }, g);
        const way = Math.sign(s.v), o = way ? nearAhead(wd, s, ROOM + 40, way as 1 | -1, true) : undefined;
        if (o) s.v = way * Math.min(Math.abs(s.v), Math.sqrt(2 * ACC * Math.max(0, Math.abs(o.x - s.x) - SIZE - 3)));
        return;
      }
    }
  }
  if (left && right && s.vy > -100) {
    const crowd = (d: number) => wd.ws.filter((o) => o !== s && SOLID.has(o.act.k) && (o.x - s.x) * d > 0 && Math.abs(o.x - s.x) < 90).length;
    const side = crowd(1) < crowd(-1) ? 1 : crowd(-1) < crowd(1) ? -1 : s.vx >= 0 ? 1 : -1;
    s.vx = side * 165;
    s.vy = -310;
  }
}

/** Where a vault has it at t: on at its pace, over and past in a smooth harmonic arc (0…1). */
function vaultAt(s: State, act: Extract<Act, { k: "vault" }>, t: number, g: (x: number) => number): number {
  const tau = (t - act.t0) / 1000, p = c01(tau / act.T);
  s.x = act.x0 + act.v0 * p * act.T + (act.D - act.v0 * act.T) * sine(p) + act.v0 * Math.max(0, tau - act.T);
  s.y = clampAbove(s.x, g(s.x) - act.h * Math.sin(Math.PI * p), g);
  return p;
}

/** One on its way meets one in its way: over it, if there is room past it on the line. */
function over(wd: World, s: State, sc: Scene, dt: number, walking: boolean, o?: State): boolean {
  const ahead = o ?? nearAhead(wd, s, ROOM + 10);
  if (!ahead || s.v * s.dir < 5 || wd.t - s.vaulted < HOP_GAP) return false;
  if (wd.ws.some((q) => q !== s && (q.act.k === "vault" ? Math.abs(q.x - s.x) < 76 : AIR.has(q.act.k) && Math.abs(q.x - s.x) < 52))) return false;
  if ((s.v - ahead.v) * s.dir < 3 || ahead.v * s.dir >= LEAST || ahead.dir === s.dir) return false;
  let T = 0.58, L = 0;
  for (let round = 0; round < 2; round++) {
    L = ahead.x + ahead.v * T + s.dir * (ROOM + 4);
    for (let k = 0; k < 3; k++) {
      const p = wd.ws.find((q) => q !== s && q !== ahead && SOLID.has(q.act.k) && Math.min(...at(q, T).map((x) => Math.abs(x - L))) < ROOM);
      if (!p) break;
      L = p.x + p.v * T + s.dir * (ROOM + 4);
    }
    T = clamp(0.38 + Math.abs(L - s.x) / 240, 0.48, 0.92);
  }
  const clear = wd.ws.every((q) => {
    if (q === s) return true;
    if (q === ahead) return Math.abs(q.x + q.v * T - L) >= ROOM - 2;
    if (SOLID.has(q.act.k)) return at(q, T).every((x) => Math.abs(x - L) >= ROOM - 2);
    if (q.act.k === "vault") return Math.abs(q.act.x0 + q.act.D - L) >= ROOM + 4 && Math.abs(q.x - L) >= ROOM;
    if (AIR.has(q.act.k)) return Math.abs(q.x - L) >= 56 && Math.abs(q.x + q.vx * Math.min(T, 0.4) - L) >= ROOM + 4;
    if (BODY.has(q.act.k)) return Math.abs(q.x + q.vx * Math.min(T, 0.4) - L) >= ROOM + 4;
    return true;
  });
  if ((L - s.x) * s.dir <= 0 || !clear) return false;
  if (walking && (L < sc.a || L > sc.b)) return false;
  const then = s.act.k === "in" || s.act.k === "out" ? s.act.k : "walk";
  set(s, { k: "vault", t0: wd.t - dt * 1000, T, x0: s.x, v0: s.v, D: L - s.x, h: SIZE + 16, then }, sc.g);
  s.with = undefined;
  s.vaulted = wd.t;
  return true;
}
/** Where one on the line may be T s from now: on at its pace, or gone its way (it may be turning). */
const at = (q: State, T: number) => [q.x + q.v * T, q.x + q.dir * Math.max(q.v * q.dir, PACE * q.speed * 0.6) * T, q.x];
/** The nearest on the line ahead of s within reach (px). */
const nearAhead = (wd: World, s: State, reach: number, dir = s.dir, falling = false) =>
  wd.ws.filter((o) => o !== s && (SOLID.has(o.act.k) || (falling && o.act.k === "respawn")) && (o.x - s.x) * dir > 0 && Math.abs(o.x - s.x) < reach).sort((p, q) => Math.abs(p.x - s.x) - Math.abs(q.x - s.x))[0];

/** Walking along the line: slower uphill, quicker down; a brief hop at a peak, a bounce in a valley;
 *  smoothly following same-way neighbours or hopping over oncoming ones without crowding. */
function walk(wd: World, s: State, sc: Scene, dt: number): number {
  const { t, rnd } = wd, { g, a, b } = sc;
  const mate = s.with !== undefined ? wd.ws.find((o) => o.w.key === s.with && o.act.k === "walk") : undefined;
  if (s.with !== undefined && (!mate || mate.x - mate.dir * ROOM < a || mate.x - mate.dir * ROOM > b || rnd() < 0.14 * dt)) s.with = undefined;
  else if (mate) s.dir = mate.dir;
  const slope = (g(s.x + s.dir * 4) - g(s.x)) / 4;
  let pace = PACE * s.speed * clamp(1 + slope * 1.5, 0.4, 1.75);
  if (s.with !== undefined && mate && Math.abs(mate.x - s.x) > ROOM + 30) pace = Math.max(pace, Math.abs(mate.v) + 10);
  const comes = wd.ws.find((o) => o.act.k === "respawn" && (o.x - s.x) * s.dir > 0 && Math.abs(o.x - s.x) < ROOM + 30);
  if (comes && (t - s.turned > TURN_GAP || Math.abs(comes.x - s.x) < ROOM + 4)) ((s.turned = t), (s.dir = (s.dir * -1) as 1 | -1), (s.with = undefined));
  const ahead = nearAhead(wd, s, ROOM + 34);
  if (ahead) {
    const its = ahead.v * s.dir, gap = Math.abs(ahead.x - s.x);
    if (ahead === mate || its > LEAST || ahead.dir === s.dir) pace = Math.min(pace, Math.max(SLOWEST, its + (gap - ROOM) * 1.1));
    const own = Math.max(0, s.v * s.dir), oncoming = Math.max(0, -ahead.v * s.dir);
    const must = SIZE + 4 + (own * own) / (2 * ACC) + (oncoming * own) / ACC;
    if (ahead !== mate && ahead.dir !== s.dir && gap < Math.max(ROOM + 8, must + 4) && (s.v - ahead.v) * s.dir >= 3 && !over(wd, s, sc, dt, true, ahead)) {
      const boxed = s.dir > 0 ? s.x <= a : s.x >= b;
      if (!boxed && (t - s.turned > TURN_GAP || gap < must)) ((s.turned = t), (s.dir = (s.dir * -1) as 1 | -1), (s.with = undefined));
      else pace = Math.min(pace, LEAST);
    }
    if (s.act.k === "vault") return s.v;
  }
  const nx = s.x + s.v * dt;
  const near = (xs: number[]) => xs.find((p) => (s.x - p) * (nx - p) <= 0);
  const peak = near(sc.peaks), valley = near(sc.valleys);
  if (peak !== undefined && t - s.lastTurn > 2200 && s.x > a && s.x < b) {
    s.lastTurn = t;
    const trailed = nearAhead(wd, s, ROOM + 36, (-s.dir) as 1 | -1);
    if (!trailed && rnd() < 0.22) ((s.dir = (s.dir * -1) as 1 | -1), (s.turned = t));
    set(s, { k: "hop", t0: t, ms: 720, h: 12, until: t + 760 + rnd() * 360 }, g);
  } else if (valley !== undefined && t - s.lastTurn > 1500) ((s.lastTurn = t), (s.bob = { t0: t, ms: 560, h: 5 }));
  if (rnd() < 0.05 * dt) {
    const o = wd.ws.find((o) => o !== s && o.act.k === "walk" && o.with !== s.w.key && Math.abs(o.x - s.x) < 110);
    if (o) s.with = o.w.key;
  }
  return s.dir * pace;
}

/** Where one comes back: a place on the line with room, else anywhere on it. */
function spot(wd: World, s: State, sc: Scene): number {
  const free: number[] = [];
  for (let x = sc.a + SIZE / 2; x <= sc.b - SIZE / 2; x += 4) if (wd.ws.every((o) => o === s || Math.abs(o.x - x) >= ROOM + 40)) free.push(x);
  return free.length ? free[Math.floor(wd.rnd() * free.length)]! : sc.a + wd.rnd() * (sc.b - sc.a);
}

/** Whether the pointer (x, y in the box) is within a face's reach (its circle and 8 px), or a
 *  face is in a hand or in the air: the line's readout of a day is not shown then. */
export function nearFace(ws: State[], x?: number, y?: number): boolean {
  if (ws.some((s) => s.act.k === "held" || s.act.k === "thrown" || s.act.k === "knocked")) return true;
  if (x === undefined || y === undefined) return false;
  return ws.some((s) => s.op > 0.3 && Math.hypot(s.x - x, s.y - R - y) < R + 8);
}

/** How a walker is drawn: its box's place (the foot's middle), elastic squash-and-stretch from the
 *  foot, turn, opacity, sparks, layer, whether it can be taken in hand. */
export type Look = { x: number; y: number; sx: number; sy: number; rot: number; op: number; spark: number; z: number; grab: boolean };
export function look(s: State, _w: number, t: number): Look {
  const dtHit = t - s.hit;
  const p = dtHit / 300;
  const hit = p > 0 && p < 1 ? 1 - 0.24 * Math.exp(-p * 3) * Math.sin(p * Math.PI * 2.1) : 1;
  const k = s.act.k;
  return { x: s.x, y: s.y, sx: s.sx * (2 - hit), sy: s.sy * hit, rot: s.rot, op: s.op, spark: s.spark, z: k === "held" ? 3 : GROUND.has(k) ? 1 : 2, grab: grabbable(s, t) && s.op > 0.5 };
}
