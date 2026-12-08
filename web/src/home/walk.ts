// The faces walking the home page's line, as a small toy (kumo, 2026-12-08: 精致、保证原子性顺序性、
// 不卡顿、不闪跳、不抽搐、不出错). Pure: no DOM, a clock of its own; climbers.tsx draws it.
//
// Each walker does one thing at a time, its act. An act runs to its end and hands over to the one
// it names, or is cut short by one of a higher rank alone (RANK): held > thrown > stomped, respawn
// > leap, guard, arc > land > hop, rest > walk, in, out. Every act starts from where the walker is
// drawn, so nothing jumps; the one change of place not walked or flown is a respawn's, made while
// the walker is not seen at all.
//
// A frame, in order (tick): the director (who comes, who goes; a fight's start, its blow, its
// end), then each walker's act moves it, the only writer of its place. Those standing too close
// are eased apart, an input the standing acts take; one in the air or held is never pushed.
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
export const GAP_PX = 6;
const ROOM = SIZE + GAP_PX;
/** The crouch before a leap (ms). */
const CROUCH = 170;
/** Gravity in the air (px/s²); the fastest a throw or a held face goes (px/s). */
const G = 1500, FAST = 2600;
/** The most a pace on the line changes (px/s²): a stop from a walk in about 0.3 s. */
export const ACC = 150;
/** A walk's pace (px/s, times a walker's own speed). */
const PACE = 38;
/** The least pace a walker goes at on its way (px/s), slowed as it may be; slower (SLOWEST) in a
 *  hop or on guard. Only turning round passes through none. */
const LEAST = 12, SLOWEST = 8;

/** How a fight's target meets the leap: not at all (stomped), crouched (the leap bounces off),
 *  a step aside (the leap lands on the ground), a hop up to meet it (the leaper is knocked back). */
export type Guard = "none" | "brace" | "dodge" | "counter";
type Sample = { t: number; x: number; y: number };
export type Act =
  | { k: "walk" }
  | { k: "in" }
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
  /** A short arc from where it is to the ground at x1, then a landing. */
  | { k: "arc"; t0: number; ms: number; x0: number; y0: number; x1: number; h: number }
  /** Stomped: squashed, a tumble off with a turn, gone in a few sparks, then back elsewhere. */
  | { k: "stomped"; t0: number; x0: number; y0?: number; dir: 1 | -1 }
  /** Back: a soft drop from above onto the line. */
  | { k: "respawn"; t0: number }
  /** In a hand: following the pointer (the foot at the pointer and off), samples for the throw. */
  | { k: "held"; t0: number; offX: number; offY: number; tx: number; ty: number; samples: Sample[] }
  /** In the air: gravity, bounced by the walls, the sky and the line. */
  | { k: "thrown" };
export type Kind = Act["k"];

/** Who may cut whom short: a higher rank alone. */
export const RANK: Record<Kind, number> = { walk: 0, in: 0, out: 0, hop: 1, land: 2, leap: 3, guard: 3, arc: 3, stomped: 4, respawn: 4, thrown: 5, held: 6 };
/** Whether an act of kind next may cut one of kind now short. */
export const cuts = (now: Kind, next: Kind) => RANK[next] > RANK[now];
/** On the line (their height is the line's, less a spring and their own lift). */
export const GROUND = new Set<Kind>(["walk", "in", "out", "hop", "land", "guard"]);
/** In the way of one walking, and eased apart when too close (one going off passes by). */
const SOLID = new Set<Kind>(["walk", "in", "hop", "land", "guard"]);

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
  /** When it last turned back from one in its way (ms). */
  turned: number;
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
  /** A blow taken at (a small squash on top). */
  hit: number;
  /** As drawn: scale (from the foot), turn (deg), opacity, sparks (0…1, or -1 none). */
  sx: number;
  sy: number;
  rot: number;
  op: number;
  spark: number;
};

export type Fight = { a: string; b: string; how: Guard; t0: number };
export type World = { t: number; ws: State[]; fight?: Fight; fightAt: number; goAt: number; comeAt: number; seen: Map<string, number>; rnd: () => number };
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
/** The walls a face flies between (px). */
export const walls = (w: number) => [Math.max(SIZE, w * 0.05), Math.min(w - SIZE, w * 0.95)] as const;
/** Where a foot may be held or fly: inside the walls, under the sky, on or above the line. */
export function inBounds(x: number, y: number, sc: Pick<Scene, "g" | "w" | "sky">): [number, number] {
  const [lo, hi] = walls(sc.w);
  const nx = clamp(x, lo, Math.max(lo, hi));
  return [nx, clampAbove(nx, Math.max(y, sc.sky), sc.g)];
}

/** Before whom one is preferred: a person, a face of its own, a logo. */
export const pref = (w: Walker) => (w.person ? 0 : w.custom ? 1 : 2);
/** How long one walks before one of them may go (s), how long till the next comes in after (s);
 *  sooner when a face of its own waits while a logo walks. Between two fights (s). */
const STAY = [24, 40] as const, GAP = [3, 7] as const, BETTER = [4, 7] as const;
/** The first fight after the line is drawn, and between two (s; kumo, 2026-12-08: 时间有点长了). */
const FIRST = [3, 6] as const, FIGHTS = [6, 12] as const;

export function makeWorld(rnd: () => number = Math.random): World {
  return { t: 0, ws: [], fightAt: span(FIRST, rnd) * 1000, goAt: span(STAY, rnd) * 1000, comeAt: 0, seen: new Map(), rnd };
}

function make(w: Walker, x: number, y: number, dir: 1 | -1, act: Act, rnd: () => number, born: number): State {
  const speed = 0.6 + rnd() * 0.5;
  // Already on its way.
  const v = dir * speed * (act.k === "in" ? 42 : PACE);
  return { w, x, y, vx: v, vy: 0, v, dir, turned: -1e9, speed, act, up: 0, upV: 0, lastTurn: -1e9, born, hit: -1e9, sx: 1, sy: 1, rot: 0, op: 1, spark: -1 };
}

/** Hands a walker to its next act (an act's own end, or a defined turn). One on the line keeps its
 *  height above the line as a spring that settles, so the change of act moves nothing. */
export function set(s: State, act: Act, g: (x: number) => number) {
  s.bob = undefined;
  // Down on the line from the air: on at the pace it came down with, held to a walk's.
  if (GROUND.has(act.k) && !GROUND.has(s.act.k)) s.v = clamp(s.vx, -60, 60);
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
  // Lifted a little off where it was pressed.
  [h.tx, h.ty] = inBounds(px + h.offX, py + h.offY - 8, sc);
  h.samples.push({ t: now, x: px, y: py });
  while (h.samples.length > 2 && now - h.samples[0]!.t > 120) h.samples.shift();
}
/** Let go at now: thrown with the pointer's late velocity (none if it had stopped). */
export function release(wd: World, key: string, now: number, sc: Scene) {
  const s = find(wd, key);
  if (s?.act.k !== "held") return;
  const ss = s.act.samples.filter((p) => now - p.t <= 100);
  let vx = 0, vy = 0;
  const f = ss[0], l = ss.at(-1);
  if (f && l && l.t - f.t >= 12 && now - l.t < 70) ((vx = ((l.x - f.x) / (l.t - f.t)) * 1000), (vy = ((l.y - f.y) / (l.t - f.t)) * 1000));
  const v = Math.hypot(vx, vy);
  if (v > FAST) ((vx *= FAST / v), (vy *= FAST / v));
  set(s, { k: "thrown" }, sc.g);
  s.vx = vx;
  s.vy = vy;
}

/** Advances the world by dt seconds (clamped; in steps of at most 1/60 s). */
export function tick(wd: World, sc: Scene, dt: number) {
  let left = Math.min(0.05, Math.max(0, dt));
  let first = true;
  while (left > 1e-6) {
    const h = Math.min(left, 1 / 60);
    left -= h;
    wd.t += h * 1000;
    stepOnce(wd, first ? sc : { ...sc, before: undefined }, h);
    first = false;
  }
}

function stepOnce(wd: World, sc: Scene, dt: number) {
  direct(wd, sc);
  const push = pushes(wd);
  for (const s of wd.ws) move(wd, s, sc, dt, push.get(s) ?? 0);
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
  const { t, rnd } = wd, { a, b, g, pool: all } = sc;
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
      now.push(make(next[0], x, g(x), left ? 1 : -1, { k: "in" }, rnd, -Infinity));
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

/** A fight's start, its blow and its end. One at a time; each walker in one at most. */
function fights(wd: World, sc: Scene) {
  const { t, rnd } = wd, { g } = sc;
  const f = wd.fight;
  if (f) {
    const A = find(wd, f.a), B = find(wd, f.b);
    // The next one counted from this one's start, a moment after its end at the soonest.
    const over = () => ((wd.fight = undefined), (wd.fightAt = Math.max(t + 1500, f.t0 + span(FIGHTS, rnd) * 1000)));
    if (A?.act.k !== "leap") {
      // The leaper was taken away (held, thrown): the target's guard runs out as it would (a step
      // aside not cut halfway), then it walks on.
      return over();
    }
    if (B?.act.k !== "guard") {
      // The target was taken away: the leaper falls from where it is, as it was going.
      cut(A, { k: "thrown" }, g);
      return over();
    }
    const L = A.act;
    if (t - L.t0 - CROUCH < L.ms) return;
    // The blow.
    const away = (A.x <= B.x ? -1 : 1) as 1 | -1; // from B back toward where A came from
    // Bounced back down to a place on the line with room: back where it came from, a little
    // further, or (not after a stomp, where the stomped one goes) past the other.
    const back = (dx: number, h: number, ms: number) => {
      const room = (x: number) => x >= sc.a && x <= sc.b && wd.ws.every((o) => o === A || o === B || !SOLID.has(o.act.k) || Math.abs(o.x - x) >= ROOM);
      const tries = [away * dx, away * dx * 1.5, away * dx * 2, ...(f.how === "none" ? [] : [-away * dx, -away * dx * 1.5])].map((d) => A.x + d);
      set(A, { k: "arc", t0: t, ms, x0: A.x, y0: A.y, x1: tries.find(room) ?? clamp(A.x + away * dx, sc.a, sc.b), h }, g);
    };
    if (f.how === "none") {
      cut(B, { k: "stomped", t0: t, x0: B.x, dir: (-away) as 1 | -1 }, g);
      back(SIZE * 1.35, 24, 470);
    } else if (f.how === "brace") {
      B.hit = t;
      back(SIZE * 1.6, 34, 560);
    } else if (f.how === "counter") {
      A.hit = t;
      back(SIZE * 2, 42, 640);
    } else {
      // Stepped aside: nothing under the foot; on down to the line.
      cut(A, { k: "thrown" }, g);
    }
    return over();
  }
  if (sc.calm || t < wd.fightAt) return;
  // Who may start one: on its feet, seen, well inside the line.
  const ok = (s: State) => s.act.k === "walk" && s.up < 0.5 && s.op > 0.9 && t - s.born > 1000 && s.x > sc.a + SIZE && s.x < sc.b - SIZE;
  const can = wd.ws.filter(ok);
  const pairs: [State, State][] = [];
  for (const p of can) for (const q of can) if (p !== q && Math.abs(p.x - q.x) >= SIZE * 1.8 && Math.abs(p.x - q.x) <= 170) pairs.push([p, q]);
  const pair = pairs[Math.floor(rnd() * pairs.length)];
  if (!pair) return void (wd.fightAt = t + 1000);
  const [A, B] = pair;
  const toward = (B.x > A.x ? 1 : -1) as 1 | -1;
  const r = rnd();
  let how: Guard = r < 0.45 ? "none" : r < 0.65 ? "brace" : r < 0.85 ? "dodge" : "counter";
  let dx = 0;
  if (how === "dodge") {
    // Aside, away from the leap, where there is room.
    dx = toward * SIZE * 1.5;
    const x1 = B.x + dx;
    if (x1 < sc.a || x1 > sc.b || wd.ws.some((o) => o !== A && o !== B && Math.abs(o.x - x1) < ROOM)) ((how = "brace"), (dx = 0));
  }
  const d = Math.abs(B.x - A.x), ms = 560 + d * 1.7;
  // High, but under the sky.
  const top = Math.min(A.y, B.y - SIZE);
  const h = Math.max(20, Math.min(48 + rnd() * 20, top - (sc.sky + 4)));
  // The leaper keeps its way till it goes up; the other goes on its own way.
  A.with = B.with = undefined;
  set(A, { k: "leap", t0: t, ms, x0: A.x, x1: B.x, h, foe: B.w.key, follow: how !== "dodge" }, g);
  set(B, { k: "guard", how, t0: t, L: CROUCH + ms, dx, off: 0 }, g);
  wd.fight = { a: A.w.key, b: B.w.key, how, t0: t };
}

/** Each walker on the line too close to the one beside it: a pace away from it (px/s), more the
 *  closer, which its act eases into as any other. */
function pushes(wd: World): Map<State, number> {
  const order = wd.ws.filter((s) => SOLID.has(s.act.k)).sort((p, q) => p.x - q.x);
  const m = new Map<State, number>();
  for (let k = 0; k + 1 < order.length; k++) {
    const l = order[k]!, r = order[k + 1]!, short = ROOM - (r.x - l.x);
    if (short <= 0) continue;
    const p = Math.min(50, short * 3);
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
  // On the line: the ground moved under it (kumo, 2026-12-08): rising, it carries the face up with
  // a little lift; dropping away, the face comes down onto it with a small soft bounce. A spring.
  if (GROUND.has(act.k)) {
    const moved = sc.before ? g(s.x) - sc.before(s.x) : 0; // + is down
    s.up += moved;
    if (s.up < 0) ((s.upV = Math.max(s.upV, Math.min(150, (-moved / Math.max(dt, 0.008)) * 0.4))), (s.up = 0));
    if (s.up > 0 || s.upV !== 0) {
      s.upV += (-60 * s.up - 9 * s.upV) * dt;
      s.up += s.upV * dt;
      if (s.up < 0) ((s.up = 0), (s.upV = s.upV < -25 ? -s.upV * 0.35 : 0));
      if (s.up < 0.2 && Math.abs(s.upV) < 4) ((s.up = 0), (s.upV = 0));
    }
  }
  const stand = (lift = 0) => void (s.y = g(s.x) - s.up - lift);
  // Along the line at a pace eased toward the one asked (and away from one too close).
  const cruise = (want: number, least = 0) => {
    let w = want + push;
    // Pushed or slowed, never below its least on its way: it turns round instead.
    if (least && w * s.dir < least) w = s.dir * least;
    s.v += clamp(w - s.v, -ACC * dt, ACC * dt);
    s.x += s.v * dt;
  };
  // Inside the line's span: turned back at its ends (the pace eases round).
  const keepIn = () => {
    if (s.x < a && s.dir < 0) s.dir = 1;
    if (s.x > b && s.dir > 0) s.dir = -1;
  };
  const slow = () => s.dir * PACE * s.speed * 0.35;
  switch (act.k) {
    case "walk": {
      const lift = s.bob ? hopAt(t - s.bob.t0, s.bob.ms, s.bob.h) : 0;
      if (s.bob && t - s.bob.t0 > s.bob.ms) s.bob = undefined;
      keepIn();
      cruise(walk(wd, s, sc, dt), LEAST);
      // walk() may have handed it on (a peak's hop); that starts where it is.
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
      // Coming in or going: on at an even pace, past the line's faded end.
      cruise(s.dir * 42 * s.speed - push);
      stand();
      if (act.k === "in" && s.x >= a && s.x <= b) set(s, { k: "walk" }, g);
      break;
    case "land": {
      // Settling, and already easing back into its walk.
      if (s.x < a) s.dir = 1;
      else if (s.x > b) s.dir = -1;
      else if (Math.abs(s.v) > 5) s.dir = s.v > 0 ? 1 : -1;
      cruise(s.dir * PACE * s.speed);
      stand();
      const p = (t - act.t0) / 260, bump = Math.sin(Math.PI * c01(p));
      sy = 1 - 0.26 * act.hard * bump;
      sx = 1 + 0.16 * act.hard * bump;
      if (p >= 1) set(s, { k: s.x < a || s.x > b ? "in" : "walk" }, g);
      break;
    }
    case "leap": {
      const q = t - act.t0;
      if (q < CROUCH) {
        // Gathering itself, its way kept.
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
      // Stretched going up, round coming down.
      sy = 1 + 0.08 * (1 - p);
      sx = 1 - 0.06 * (1 - p);
      break;
    }
    case "guard": {
      const q = t - act.t0, L = act.L;
      let lift = 0, end = L + 600;
      // Going on, slower, its guard on the way (kumo, 2026-12-08: never a halt).
      keepIn();
      cruise(act.how === "none" ? s.dir * PACE * s.speed * 0.7 : slow(), SLOWEST);
      if (act.how === "brace") {
        // A crouch braced for it, let go after the blow.
        const c = c01((q - (L - 300)) / 200) * (1 - c01((q - (L + 80)) / 200));
        sy = 1 - 0.2 * c;
        sx = 1 + 0.12 * c;
        end = L + 320;
      } else if (act.how === "dodge") {
        // A step aside on top of its going, eased in and out.
        const p = c01((q - (L - 440)) / 400), off = act.dx * sine(p);
        s.x += off - act.off;
        act.off = off;
        lift = 6 * Math.sin(Math.PI * p);
        end = L + 300;
      } else if (act.how === "counter") {
        // Up to meet it: the hop's top at the blow.
        lift = hopAt(q - (L - 0.42 * 480), 480, 18);
        end = L + 0.58 * 480 + 40;
      }
      stand(lift);
      if (q > end) set(s, { k: "walk" }, g);
      break;
    }
    case "arc": {
      const p = c01((t - act.t0) / act.ms), e = glide(p);
      s.x = act.x0 + (act.x1 - act.x0) * e;
      s.y = clampAbove(s.x, act.y0 + (g(act.x1) - act.y0) * e - 4 * act.h * e * (1 - e), g);
      if (p >= 1) ((s.x = act.x1), (s.y = g(act.x1)), set(s, { k: "land", t0: t, hard: 0.7 }, g));
      break;
    }
    case "stomped": {
      const q = t - act.t0;
      if (q < 160) {
        // Squashed flat.
        s.x = act.x0;
        stand();
        sy = 0.45;
        sx = 1.4;
      } else if (q < 720) {
        // Off with a turn, a small arc.
        if (act.y0 === undefined) act.y0 = s.y;
        const [lo, hi] = walls(sc.w);
        const x1 = clamp(act.x0 + act.dir * 34, lo, hi), p = (q - 160) / 560;
        s.x = act.x0 + (x1 - act.x0) * out3(p);
        s.y = clampAbove(s.x, act.y0 + (g(x1) - act.y0) * p - 4 * 26 * p * (1 - p), g);
        rot = act.dir * 360 * io3(p);
      } else if (q < 1160) {
        // Gone in a few sparks.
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
        // Back, unseen till then: where there is room, from above.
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
      s.y = g(s.x) - 84 * (1 - p * p);
      op = c01(q / 280);
      sx = sy = 0.7 + 0.3 * out3(c01(q / 450));
      if (p >= 1) ((s.y = g(s.x)), set(s, { k: "land", t0: t, hard: 0.55 }, g));
      break;
    }
    case "held": {
      // After the pointer, a little behind; never faster than FAST, never under the line.
      const k = 1 - Math.exp(-dt / 0.055);
      let dx = (act.tx - s.x) * k, dy = (act.ty - s.y) * k;
      const d = Math.hypot(dx, dy), most = FAST * dt;
      if (d > most) ((dx *= most / d), (dy *= most / d));
      // The goal is inside the bounds; on the way, never under the line.
      s.x += dx;
      s.y = clampAbove(s.x, Math.max(s.y + dy, Math.min(s.y, sc.sky)), g);
      sx = sy = 1.14;
      rot = clamp(-s.vx * 0.012, -12, 12);
      break;
    }
    case "thrown": {
      s.vy += G * dt;
      s.vx *= 1 - 0.25 * dt;
      s.x += s.vx * dt;
      s.y += s.vy * dt;
      const [lo, hi] = walls(sc.w);
      // Off the walls and the sky: turned back, not put back (nothing jumps).
      if (s.x < lo && s.vx < 0) s.vx = -s.vx * 0.45;
      if (s.x > hi && s.vx > 0) s.vx = -s.vx * 0.45;
      if (s.y < sc.sky && s.vy < 0) s.vy = -s.vy * 0.3;
      const gy = g(s.x);
      if (s.y >= gy) {
        s.y = gy;
        // Down on the line: a small bounce if it came fast, else a landing.
        if (s.vy > 260) ((s.vy = -s.vy * 0.34), (s.vx *= 0.7));
        else set(s, { k: "land", t0: t, hard: c01(0.3 + s.vy / 400) }, g);
      }
      rot = clamp(s.vx * 0.008, -10, 10);
      break;
    }
  }
  if (s.act.k !== "thrown") ((s.vx = (s.x - x0) / dt), (s.vy = (s.y - y0) / dt));
  // How it looks: eased toward what the act asks, so a cut act never snaps it.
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

/** Walking along the line: the pace it would go at (px/s): slower uphill, quicker down; a hop at
 *  a peak, a bounce in a valley; never into another: behind one going its way at that one's pace,
 *  else turned round; now and then keeping with another. */
function walk(wd: World, s: State, sc: Scene, dt: number): number {
  const { t, rnd } = wd, { g, a, b } = sc;
  // Keeping with another: its way, a step behind it (as one ahead is, below), caught up with if
  // far; given up when a step behind it is off the line.
  const mate = s.with !== undefined ? wd.ws.find((o) => o.w.key === s.with && o.act.k === "walk") : undefined;
  if (s.with !== undefined && (!mate || mate.x - mate.dir * ROOM < a || mate.x - mate.dir * ROOM > b || rnd() < 0.12 * dt)) s.with = undefined;
  else if (mate) s.dir = mate.dir;
  const slope = (g(s.x + s.dir * 4) - g(s.x)) / 4; // + is down on the page
  let pace = PACE * s.speed * clamp(1 + slope * 1.6, 0.35, 1.8);
  if (s.with !== undefined && mate && Math.abs(mate.x - s.x) > ROOM + 30) pace = Math.max(pace, Math.abs(mate.v) + 10);
  // Never into another (kumo, 2026-12-08): one close ahead going its way is followed at its pace,
  // a little slower the closer; from one standing or coming it turns round (not out past the
  // line's end: there it goes on slowly, and the other turns).
  const ahead = wd.ws
    .filter((o) => o !== s && SOLID.has(o.act.k) && (o.x - s.x) * s.dir > 0 && Math.abs(o.x - s.x) < ROOM + 30)
    .sort((p, q) => Math.abs(p.x - s.x) - Math.abs(q.x - s.x))[0];
  if (ahead) {
    const its = (GROUND.has(ahead.act.k) ? ahead.v : ahead.vx) * s.dir;
    const boxed = s.dir > 0 ? s.x <= a : s.x >= b;
    if (its > LEAST) pace = Math.min(pace, its + Math.max(0, Math.abs(ahead.x - s.x) - ROOM) * 1.2);
    else if (!boxed && t - s.turned > 900) ((s.turned = t), (s.dir = (s.dir * -1) as 1 | -1), (s.with = undefined));
  }
  const nx = s.x + s.v * dt;
  const near = (xs: number[]) => xs.find((p) => (s.x - p) * (nx - p) <= 0);
  const peak = near(sc.peaks), valley = near(sc.valleys);
  if (peak !== undefined && t - s.lastTurn > 1500 && s.x > a && s.x < b) {
    s.lastTurn = t;
    if (rnd() < 0.4) s.dir = (s.dir * -1) as 1 | -1;
    set(s, { k: "hop", t0: t, ms: 850, h: 12, until: t + 1000 + rnd() * 800 }, g);
  } else if (valley !== undefined && t - s.lastTurn > 1200) ((s.lastTurn = t), (s.bob = { t0: t, ms: 600, h: 4 }));
  // Now and then it falls in with one near it.
  if (rnd() < 0.09 * dt) {
    const o = wd.ws.find((o) => o !== s && o.act.k === "walk" && o.with !== s.w.key && Math.abs(o.x - s.x) < 120);
    if (o) s.with = o.w.key;
  }
  return s.dir * pace;
}

/** Where one comes back: a place on the line with room, else anywhere on it. */
function spot(wd: World, s: State, sc: Scene): number {
  const free: number[] = [];
  for (let x = sc.a + SIZE / 2; x <= sc.b - SIZE / 2; x += 4) if (wd.ws.every((o) => o === s || Math.abs(o.x - x) >= ROOM + 4)) free.push(x);
  return free.length ? free[Math.floor(wd.rnd() * free.length)]! : sc.a + wd.rnd() * (sc.b - sc.a);
}

/** How a walker is drawn: its box's place (the foot's middle), scale from the foot, turn,
 *  opacity (faded as it passes the line's ends, as the line is), sparks, layer, whether it can
 *  be taken in hand. */
export type Look = { x: number; y: number; sx: number; sy: number; rot: number; op: number; spark: number; z: number; grab: boolean };
export function look(s: State, w: number, t: number): Look {
  const edge = w > 0 ? c01(s.x / (w * 0.09)) * c01((w - s.x) / (w * 0.09)) : 1;
  const hit = t - s.hit < 240 ? 1 - 0.2 * Math.sin((Math.PI * (t - s.hit)) / 240) : 1;
  const k = s.act.k;
  return { x: s.x, y: s.y, sx: s.sx * (2 - hit), sy: s.sy * hit, rot: s.rot, op: s.op * edge, spark: s.spark, z: k === "held" ? 3 : GROUND.has(k) ? 1 : 2, grab: grabbable(s, t) && s.op * edge > 0.5 };
}
