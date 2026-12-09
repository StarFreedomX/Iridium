// The playing side's queue (src/voice/play.worklet.js), run outside a browser: the audio thread's
// names stood in for.
import { beforeAll, expect, test } from "vitest";

const RATE = 48000;
type Port = { onmessage: ((e: { data: unknown }) => void) | null; postMessage: (m: unknown) => void };
let Play: new () => { port: Port; process: (i: unknown, o: Float32Array[][]) => boolean };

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
