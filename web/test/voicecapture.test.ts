// The capturing side's gains (src/voice/capture.worklet.js), run outside a browser.
import { beforeAll, expect, test } from "vitest";

const RATE = 48000;
type Port = { onmessage: ((e: { data: unknown }) => void) | null; postMessage: (m: { pcm: Float32Array }) => void };
let Capture: new () => { port: Port; process: (i: Float32Array[][]) => boolean };

beforeAll(async () => {
  const g = globalThis as Record<string, unknown>;
  g.sampleRate = RATE;
  g.currentFrame = 0;
  g.AudioWorkletProcessor = class {
    port: Port = { onmessage: null, postMessage: () => {} };
  };
  g.registerProcessor = (_: string, c: typeof Capture) => (Capture = c);
  // @ts-expect-error plain JS, no types
  await import("../src/voice/capture.worklet.js");
});

/** What comes out for seconds of a steady level each, in order. */
function through(c: InstanceType<typeof Capture>, parts: [number, number][], between?: (i: number) => void) {
  const out: number[] = [];
  c.port.postMessage = (m) => out.push(...m.pcm);
  parts.forEach(([level, seconds], i) => {
    between?.(i);
    for (let q = 0; q < (seconds * RATE) / 128; q++) c.process([[new Float32Array(128).fill(level)]]);
  });
  return out;
}
const steepest = (xs: number[]) => xs.reduce((m, x, i) => Math.max(m, Math.abs(x - (xs[i - 1] ?? x))), 0);

test("hushed, the sound goes down to nothing and comes back without a step", () => {
  const c = new Capture();
  const out = through(c, [[0.5, 0.2], [0.5, 0.2], [0.5, 0.2]], (i) => i && c.port.onmessage!({ data: { hush: i === 1 } }));
  expect(steepest(out)).toBeLessThan(0.01);
  expect(out[Math.round(0.35 * RATE)]).toBe(0);
  expect(out.at(-1)).toBe(0.5);
});
