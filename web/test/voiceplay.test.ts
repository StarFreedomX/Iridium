// The playing side's queue (src/voice/play.worklet.js), run outside a browser: the audio thread's
// names stood in for.
import { beforeAll, expect, test } from "vitest";

const RATE = 48000;
type Port = { onmessage: ((e: { data: unknown }) => void) | null; postMessage: (m: unknown) => void };
let Play: new () => { port: Port; process: (i: unknown, o: Float32Array[][]) => boolean; speakers: Map<number, { n: number }>; late: number; sped: number };

beforeAll(async () => {
  const g = globalThis as Record<string, unknown>;
  g.sampleRate = RATE;
  g.AudioWorkletProcessor = class {
    port: Port = { onmessage: null, postMessage: () => {} };
  };
  g.registerProcessor = (_: string, c: typeof Play) => (Play = c);
  // @ts-expect-error plain JS, no types
  await import("../src/voice/play.worklet.js");
});

/** n samples at full level: any step in what is played is the queue's doing. */
const ones = (n: number) => new Float32Array(n).fill(1);
function run(p: InstanceType<typeof Play>, quanta: number) {
  const all: number[] = [];
  for (let i = 0; i < quanta; i++) {
    const out = new Float32Array(128);
    p.process([], [[out]]);
    all.push(...out);
  }
  return all;
}
const push = (p: InstanceType<typeof Play>, pcm: Float32Array, target = 1920, max = 9600) => p.port.onmessage!({ data: { id: 1, pcm, target, max } });
const steepest = (xs: number[]) => xs.reduce((m, x, i) => Math.max(m, Math.abs(x - (xs[i - 1] ?? 0))), 0);

test("words start once enough of them wait, and begin and end without a step", () => {
  const p = new Play();
  push(p, ones(1920), 3840);
  expect(Math.max(...run(p, 10))).toBeLessThan(0.001); // one frame of two: waiting
  push(p, ones(1920), 3840);
  const heard = run(p, 40);
  expect(Math.max(...heard)).toBeGreaterThan(0.95);
  expect(heard.filter((x) => x > 0.001).length).toBe(3840); // all of it
  expect(steepest(heard)).toBeLessThan(0.01);
});

test("what is mixed is bent under full level, never over it", () => {
  const p = new Play();
  for (const id of [1, 2, 3]) for (let i = 0; i < 2; i++) p.port.onmessage!({ data: { id, pcm: ones(1920).fill(0.6), target: 1920, max: 9600 } });
  const heard = run(p, 40);
  expect(Math.max(...heard)).toBeLessThanOrEqual(1);
  expect(Math.max(...heard)).toBeGreaterThan(0.9);
});

/** A voice, seconds of it: a period of 137 Hz (350.4 samples, not a whole number of them) and its
 *  harmonics, as a vowel held. */
function vowel(seconds: number) {
  const x = new Float32Array(Math.round(seconds * RATE));
  const parts = [0.3, 0.2, 0.12, 0.08, 0.05];
  for (let i = 0; i < x.length; i++) parts.forEach((a, h) => (x[i] += a * Math.sin((2 * Math.PI * 137 * (h + 1) * i) / RATE + h)));
  return x;
}
/** All of x pushed at once in frames of 40 ms, as a stalled link gives them: target 200 ms. */
function burst(p: InstanceType<typeof Play>, x: Float32Array) {
  const told: { late: number; sped: number }[] = [];
  p.port.postMessage = (m) => void told.push(m as { late: number; sped: number });
  for (let i = 0; i < x.length; i += 1920) push(p, x.slice(i, i + 1920), 9600, 9600 + 3 * RATE);
  return told;
}
/** The lag (from-to samples) at which xs is most like itself. */
function period(xs: number[], from: number, to: number) {
  let best = 0;
  let at = 0;
  for (let lag = from; lag <= to; lag++) {
    let r = 0;
    for (let i = 0; i + lag < xs.length; i++) r += xs[i]! * xs[i + lag]!;
    if (r > best) [best, at] = [r, lag];
  }
  return at;
}

test("seconds behind, nothing is dropped: speech plays faster, its pitch kept, with no step of its own", () => {
  const p = new Play();
  const x = vowel(2);
  const told = burst(p, x);
  const first = run(p, 375); // a second
  const rate = (x.length - p.speakers.get(1)!.n) / first.length;
  expect(rate).toBeGreaterThan(1.15);
  expect(rate).toBeLessThan(1.3);
  // Back near target (30 ms over it), the speed-up stops: what is left plays as it is.
  const heard = [...first];
  const left = () => p.speakers.get(1)!.n;
  while (left() > 9600 + 1440) heard.push(...run(p, 1));
  for (let n = left(); n >= 128; n = left()) {
    heard.push(...run(p, 1));
    expect(n - left()).toBe(128);
  }
  heard.push(...run(p, 2));
  expect(told.reduce((a, m) => a + m.late, p.late)).toBe(0);
  expect(told.reduce((a, m) => a + m.sped, (p.sped / RATE) * 1000)).toBeGreaterThan(200);
  // The same voice, not a higher one: its period is as long as it was.
  expect(Math.abs(period(first.slice(RATE / 10, RATE / 2), 200, 500) - 350)).toBeLessThanOrEqual(3);
  expect(steepest(heard)).toBeLessThan(steepest([...x]) * 1.1 + 0.002);
});

test("noise has no period to cut: it is not sped up", () => {
  const p = new Play();
  // The same noise each time.
  let seed = 1;
  const x = new Float32Array(2 * RATE).map(() => (((seed = (seed * 48271) % 0x7fffffff) / 0x7fffffff) * 2 - 1) * 0.35);
  burst(p, x);
  const heard = run(p, 375);
  expect(x.length - p.speakers.get(1)!.n).toBe(heard.length);
  expect(p.sped).toBe(0);
});

test("only past seconds behind the oldest go, down to target", () => {
  const p = new Play();
  const told = burst(p, vowel(4));
  run(p, 10);
  expect(p.speakers.get(1)!.n).toBeLessThan(9600 + 1920);
  expect(told.reduce((a, m) => a + m.late, p.late)).toBeGreaterThan(80);
});
