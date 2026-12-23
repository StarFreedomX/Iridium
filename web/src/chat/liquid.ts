// The effort slider's fill, one jelly from the track's start to the knob (kumo, 2026-12-23): how it
// and the knob move, drawn by chat/liquidpaint.ts. A swing goes through it as a lump and comes back; run into
// an end it throws blobs off, which bounce and are drawn in again; moved, the knob blows bubbles, wildly
// when fast; the highest levels hiccup. At rest it is plain. All of it one step of springs, and none of it worked out while it is at rest.
import { tintNow } from "../tint";
import { liveWaveHue } from "../wavehue";
import { BLOBS, BUBBLES, givePainter, inks, lch, NODES, ROOM, takePainter, type Lch } from "./liquidpaint";

/** A step of it (s), and what falls falls by (px/s²). */
const STEP = 1 / 240, GRAVITY = 900;
/** The knob's spring to its stop, and what stills it. */
const PULL = 360, DRAG = 11.5;
/** How fast a lump goes along the jelly (px/s), how hard the jelly springs back, how soon it is still. */
const SPEED = 330, STIFF = 170, CALM = 3.4;
/** How far its edges go out and in, and both of them one way (px). */
const OUT = 12, IN = 2.5, ASIDE = 7;

type Blob = { x: number; y: number; vx: number; vy: number; r: number; wide: number; wideV: number; hits: number; lain: number };
type Bubble = { x: number; y: number; vx: number; vy: number; r: number; age: number; left: number; popped: number; free: boolean };

const rand = (a: number, b: number) => a + Math.random() * (b - a);
const within = (v: number, most: number) => most * Math.tanh(v / most);

export type Flowing = {
  /** The knob is to go to `to` (0..1 of its way), or is held at `held`, past an end as the finger goes past it. */
  aim(to: number, held: number | null): void;
  /** Pressed at px along the track. */
  poke(px: number): void;
  stop(): void;
};

export function flowIn(tube: HTMLElement, start: number, stops: number, still: boolean): Flowing {
  const p = takePainter();
  if (p) tube.prepend(p.canvas);
  let to = start, held: number | null = null, level = start;
  let time = (performance.now() / 1000) % 600, flow = time * 10;
  let width = 0, half = 0, way = 0;
  let then = 0, frame = 0, later: ReturnType<typeof setTimeout> | undefined;
  let looked = -Infinity, plain: [Lch, Lch] = [[0, 0, 0], [0, 0, 0]], flat = false;

  // The knob: its place and speed (px), its length, height and tilt, and how fast they change; the
  // highest speed of this swing, its way, the stop it was over last.
  let x = 0, v = 0, long = 1, longV = 0, y = 0, tilt = 0, peak = 0, dir = 1, over = Math.round(start * (stops - 1));
  // The jelly at each place: how much fatter it is, and how far aside, each with its speed.
  const u = new Float32Array(NODES), uV = new Float32Array(NODES), side = new Float32Array(NODES), sideV = new Float32Array(NODES);
  const surface = new Float32Array(NODES * 4), blobAt = new Float32Array(BLOBS * 4), bubbleAt = new Float32Array(BUBBLES * 4);
  let blobs: Blob[] = [], bubbles: Bubble[] = [], due = 0, rest = false, hiccup = rand(1.5, 3), lump = 0;

  const node = (px: number) => Math.min(NODES - 1, Math.max(0, (px / width) * (NODES - 1)));
  /** f pushed about px by `by` (px/s), some px round. */
  const kick = (f: Float32Array, px: number, by: number, round: number) => {
    const dx = width / (NODES - 1), till = Math.ceil(node(px + round * 2));
    for (let i = Math.floor(node(px - round * 2)); i <= till; i++) f[i]! += by * Math.exp(-(((i * dx - px) / round) ** 2));
  };
  const fat = (i: number) => within(u[i]!, u[i]! > 0 ? OUT : IN);
  const topAt = (px: number) => half + fat(Math.round(node(px))) + within(side[Math.round(node(px))]!, ASIDE);
  /** A blob thrown off the jelly at px, no higher than the canvas. */
  const throwOff = (px: number, vx: number, vy: number, r: number) => {
    const from = topAt(px) - r * 0.4;
    if (blobs.length < BLOBS) blobs.push({ x: px, y: from, vx, vy: Math.min(vy, Math.sqrt(2 * GRAVITY * Math.max(0, half + ROOM.top - r * 1.3 - from))), r, wide: 0.8, wideV: 0, hits: 0, lain: 0 });
  };
  /** n bubbles blown by the knob, some into the jelly behind it, the most up out of it. */
  const blow = (n: number, most = 4.6) => {
    for (; n > 0 && bubbles.length < BUBBLES; n--) {
      const deep = Math.random() < 0.3, turn = rand(0.3, 2.84), cos = Math.cos(turn), sin = Math.sin(turn), r = 1.1 + (most - 1.1) * Math.random() ** 2.2;
      bubbles.push({
        ...(deep ? { x: x + half - dir * rand(6, 20), y: rand(-0.6, 0.2) * half, vx: -v * 0.05, vy: rand(5, 25) } : { x: x + half + cos * half * 0.8, y: y + sin * half * 0.8, vx: cos * 70 - v * 0.05, vy: sin * rand(50, 190) }),
        r, age: 0, left: rand(0.25, 0.95), popped: 0, free: false,
      });
    }
  };
  /** The knob brought up short from s px/s, by an end or not: what went with it goes on. */
  const slam = (s: number, wall: boolean) => {
    const hard = Math.min(1, s / 2200), end = x + half;
    longV -= (wall ? 17 : 5) * hard;
    kick(uV, end - 14, (wall ? 380 : 210) * hard, 20);
    kick(sideV, end - 26, (wall ? 300 : 130) * hard, 30);
    blow(Math.round((wall ? 16 : 8) * hard));
    for (let n = Math.round((wall ? 3.4 : 1.6) * (hard - 0.22)), i = 0; i < n; i++) {
      const far = (i + rand(0.2, 0.8)) / n;
      throwOff(end - dir * (1 - far) * 16, (wall ? -dir : dir) * (30 + 150 * far) * (0.5 + hard), rand(200, 270) * (0.6 + 0.4 * hard), 5.4 - 2.4 * far + rand(-0.3, 0.3));
    }
  };
  /** f one step on: a lump runs along it, springs back and stills; what heaps up in one place is gone from the rest. */
  const wave = (f: Float32Array, fv: Float32Array, last: number, dt: number) => {
    const pull = ((SPEED * (NODES - 1)) / width) ** 2;
    let all = 0;
    for (let i = 0; i <= last; i++) all += fv[i]! + f[i]! * 9;
    all *= (0.8 * Math.min(1, dt * 60)) / (last + 1);
    for (let i = 0; i <= last; i++) {
      const a = Math.max(0, i - 1), b = Math.min(last, i + 1);
      fv[i]! += (pull * (f[a]! - 2 * f[i]! + f[b]!) - STIFF * f[i]! - CALM * fv[i]! + 26 * (fv[a]! - 2 * fv[i]! + fv[b]!)) * dt - all;
    }
    for (let i = 0; i <= last; i++) f[i]! += fv[i]! * dt;
    f.fill(f[last]!, last + 1);
    fv.fill(fv[last]!, last + 1);
  };

  const step = (dt: number) => {
    const hand = held === null ? null : Math.min(way, Math.max(0, held * way)), past = held === null ? 0 : held * way - hand!;
    if (hand !== null) {
      v += ((hand - x) / dt - v) * 0.12;
      x += (hand - x) * 0.5;
    } else {
      v += (PULL * (to * way - x) - DRAG * v) * dt;
      x += v * dt;
      if (x < 0 || x > way) {
        x = x < 0 ? 0 : way;
        if (Math.abs(v) > 60) slam(Math.abs(v), true);
        ((v *= -0.5), (peak = 0));
      }
    }
    const s = Math.abs(v), end = x + half;
    if (s > peak) ((peak = s), (dir = Math.sign(v)));
    else if (peak > 260 && s < peak * 0.3) (slam(peak * 0.8, false), (peak = s));
    // Over a stop: a bump.
    const now = Math.round((x / way) * (stops - 1));
    if (now !== over) ((over = now), kick(uV, end - 10, 80, 10), (longV += 1.6));
    // What the knob goes through heaps up at it; drawn out the jelly is thinner, pressed together the fatter.
    kick(uV, end - 16, Math.min(s, 2600) * 0.75 * dt, 18);
    const thin = within(v, 2200) * 0.05 * dt;
    for (let i = 0; i < NODES; i++) u[i]! -= (thin * i) / NODES;
    // Pushed past an end it is squashed there.
    if (past) kick(uV, end - 14, Math.min(60, Math.abs(past)) * 7 * dt, 18);
    longV += (560 * (1 + Math.min(0.32, s / 3600) - Math.min(0.3, Math.abs(past) / 160) - long) - 7 * longV) * dt;
    long = Math.min(1.42, Math.max(0.7, long + longV * dt));
    // A hiccup: the lump sent off from the tail comes to the knob.
    if (lump > 0 && (lump -= dt) <= 0) {
      ((longV -= 9), kick(uV, end - 8, 170, 14), kick(sideV, end - 10, 120, 18));
      // One big one, small ones after it.
      if (bubbles.length < BUBBLES) bubbles.push({ x: end + 2, y: half * 0.8, vx: rand(-14, -4), vy: 60, r: 3.6 + 2.6 * level, age: 0, left: rand(0.7, 0.9), popped: 0, free: false });
      blow(level > 0.9 ? 5 : 2, 2.6);
    }

    const last = Math.min(NODES - 1, Math.ceil(node(end)));
    wave(u, uV, last, dt);
    wave(side, sideV, last, dt);
    const at = Math.round(node(end)), was = Math.max(0, at - 5);
    y = within(side[at]!, ASIDE) * 0.8;
    tilt = Math.atan(((side[at]! - side[was]!) / 5 / width) * (NODES - 1)) * 0.7;

    for (const b of blobs) {
      const jelly = b.x < end + half * 0.6;
      ((b.wideV += (620 * ((b.lain ? 1.12 : 1 - Math.min(0.2, Math.abs(b.vy) / 1300)) - b.wide) - 9 * b.wideV) * dt), (b.wide = Math.min(1.6, Math.max(0.7, b.wide + b.wideV * dt))));
      if (b.lain) {
        // It lies: in the jelly it sinks, on the bare track it is drawn back to it.
        b.lain += dt;
        if (jelly) b.y -= 70 * dt;
        else ((b.y = -half + b.r / b.wide), (b.vx += ((b.lain > 0.16 ? -1300 : 0) - 1.5 * b.vx) * dt), (b.x += b.vx * dt));
        if (jelly && b.y < topAt(b.x) - b.r * 0.7) (kick(uV, Math.min(b.x, end - 6), b.r * 24, b.r + 8), (longV += b.x > end - half ? b.r * 0.8 : 0), (b.r = 0));
        continue;
      }
      ((b.vy -= GRAVITY * dt), (b.x += b.vx * dt), (b.y += b.vy * dt));
      if (b.x < 4 || b.x > width - 4) ((b.x = b.x < 4 ? 4 : width - 4), (b.vx *= -0.6));
      const ground = (jelly ? topAt(b.x) : -half) + b.r * 0.9;
      if (b.vy > 0 || b.y > ground) continue;
      // It bounces, less each time, and dents what it lands on.
      b.wideV -= b.vy * 0.045;
      if (jelly) kick(uV, b.x, b.vy * 0.55, b.r + 7);
      if (++b.hits < 3 && b.vy < -70) ((b.vy *= -0.6), (b.vx *= 0.8), (b.y = ground));
      else ((b.vy = 0), (b.vx *= jelly ? 0.2 : 0.5), (b.lain = dt));
    }
    blobs = blobs.filter((b) => b.r > 0);
  };

  /** The bubbles a frame on: blown while the knob goes, the faster the more; they rise, out through the surface, and pop. */
  const bubble = (dt: number) => {
    const s = Math.abs(v), end = x + half;
    due += ((held === null ? 0 : 5) + Math.min(1, s / 1400) * 150) * dt;
    blow(Math.floor(due));
    due %= 1;
    for (const b of bubbles) {
      b.age += dt;
      if (b.popped) ((b.popped += dt / 0.14), (b.vy *= 1 - 12 * dt));
      const top = b.x > 0 && b.x < end ? topAt(b.x) : -Infinity, rise = b.free ? 26 + b.r * 7 : 34;
      // Over the surface: free, and what is left of its time runs.
      if (!b.free && b.y > top) ((b.free = true), top > 0 && kick(uV, b.x, b.r * 5, b.r + 3));
      if (b.free) b.left -= dt;
      ((b.vx -= b.vx * 3.4 * dt), (b.vy += (rise - b.vy) * 4.2 * dt));
      ((b.x += (b.vx + Math.sin(b.age * 7 + b.r * 9) * 9) * dt), (b.y += b.vy * dt));
      if (!b.popped && (b.left < 0 || b.y + b.r * 1.5 > half + ROOM.top - 6 || Math.abs(b.x - width / 2) + b.r * 1.5 > width / 2 + ROOM.side - 1)) b.popped = 0.01;
    }
    bubbles = bubbles.filter((b) => b.popped < 1);
  };

  const colours = (now: number) => {
    if (tintNow() === "wave") {
      const h = liveWaveHue();
      return inks([0.76, 0.08, h], [0.82, 0.065, h + 28], level);
    }
    // One colour, or black and white: the theme's, which may be turned over under it.
    if (now - looked > 500) {
      looked = now;
      const s = getComputedStyle(tube);
      plain = [lch(s.color), lch(s.borderTopColor)];
    }
    return inks(plain[0], plain[1], level);
  };
  const draw = (now: number) => {
    if (!width) return;
    const ink = colours(now);
    if (!p?.ready() || p.lost()) {
      // Its shader not worked out yet, or no WebGL2: the colours alone, the knob a plain one (motion.css).
      if (p?.lost()) p.canvas.remove();
      ((flat = true), (tube.dataset.flat = ""));
      tube.style.background = `linear-gradient(90deg, ${[0, 3, 6].map((k) => `oklch(${ink[k]} ${ink[k + 1]} ${ink[k + 2]}rad)`).join(", ")})`;
      return;
    }
    if (flat) ((flat = false), delete tube.dataset.flat, (tube.style.background = ""));
    const dx = width / (NODES - 1);
    for (let i = 0; i < NODES; i++) {
      const l = Math.max(0, i - 1), r = Math.min(NODES - 1, i + 1), of = (f: Float32Array) => (f[l]! + 4 * f[i]! + f[r]!) / 6;
      const h = of(u), up = within(h, h > 0 ? OUT : IN), aside = within(of(side), ASIDE), k = i * 4;
      ((surface[k] = half + up + aside), (surface[k + 1] = half + up - aside));
    }
    for (let i = 0; i < NODES; i++) {
      const l = Math.max(0, i - 1), r = Math.min(NODES - 1, i + 1), k = i * 4;
      for (const e of [0, 1]) surface[k + 2 + e] = (surface[r * 4 + e]! - surface[l * 4 + e]!) / ((r - l) * dx);
    }
    blobAt.fill(0);
    blobs.forEach((d, i) => blobAt.set([d.x, d.y, d.r, d.wide], i * 4));
    bubbles.forEach((b, i) => bubbleAt.set([b.x, b.y, b.r * Math.min(1, b.age / 0.07), Math.min(1, b.popped) + (b.free ? 2 : 0)], i * 4));
    p.paint({ width, height: half * 2, stops, flow, time, level, knob: [x + half, y, long, tilt], inks: ink, surface, blobs: blobAt, bubbles: bubbleAt, many: bubbles.length });
  };
  const tick = (now: number) => {
    // Nothing to move: motion.css has the fill and the knob go to their place.
    if (!p || p.lost()) return void ((rest = true), (level = to), draw(now));
    const dt = Math.min(1 / 24, Math.max(0, now - then) / 1000);
    then = now;
    level += (to - level) * (1 - Math.exp(-dt * 7));
    flow += (8 + 14 * level) * dt;
    time += (0.6 + 0.5 * level) * dt;
    if (width) {
      if (level > 0.7 && held === null && !lump && (hiccup -= dt) < 0) {
        ((rest = false), (hiccup = level > 0.9 ? rand(2.8, 4.4) : rand(5, 8)), (lump = (x + half) / SPEED));
        kick(uV, 14, 420 + 330 * level, 17);
      }
      if (!rest) {
        for (let n = Math.max(1, Math.round(dt / STEP)), i = 0; i < n; i++) step(dt / n);
        bubble(dt);
        let most = Math.abs(x - to * way) * 5 + Math.abs(v) / 4 + Math.abs(longV) * 8 + Math.abs(long - 1) * 40;
        for (let i = 0; i < NODES; i++) most = Math.max(most, (Math.abs(u[i]!) + Math.abs(side[i]!)) * 3 + (Math.abs(uV[i]!) + Math.abs(sideV[i]!)) / 12);
        lump = Math.max(0, lump);
        rest = held === null && !blobs.length && !bubbles.length && !lump && most < 0.6;
        if (rest) ([u, uV, side, sideV].forEach((f) => f.fill(0)), (x = to * way), (long = 1), (v = longV = y = tilt = peak = 0));
      }
    }
    draw(now);
    // At rest only the colours drift, slower than an eye can tell from every frame.
    if (rest) later = setTimeout(() => (frame = requestAnimationFrame(tick)), 34);
    else frame = requestAnimationFrame(tick);
  };
  /** Moved: from the next frame on. */
  const go = () => {
    if (still) {
      ((rest = true), (x = to * way), (level = to));
      draw(performance.now());
      if (p && !p.ready() && !p.lost()) later = setTimeout(go, 50);
      return;
    }
    if (frame && !rest) return;
    cancelAnimationFrame(frame);
    clearTimeout(later);
    ((rest = false), (then = performance.now() - 8), (frame = requestAnimationFrame(tick)));
  };
  const ro = new ResizeObserver(() => {
    const was = way;
    ((width = tube.clientWidth), (half = tube.clientHeight / 2), (way = Math.max(1, width - half * 2)));
    x = was ? (x * way) / was : to * way;
    draw(performance.now());
  });
  ro.observe(tube);
  go();
  return {
    aim(t, h) {
      if (t === to && h === held) return;
      ((to = t), (held = h));
      go();
    },
    poke(px) {
      ((longV += 6), px < x + half && kick(uV, px, -150, 9), kick(uV, x + half - 8, 90, 14));
      go();
    },
    stop() {
      cancelAnimationFrame(frame);
      clearTimeout(later);
      ro.disconnect();
      if (p) givePainter(p);
    },
  };
}
