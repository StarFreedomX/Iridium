// How fast the planets come by (internal/webapp/web/planet-engine.js, wheel): under a quick hand, thrown, or a dot
// pressed again and again, never faster than one press turns them (kumo, 2026-12-24).
import { afterEach, expect, test, vi } from "vitest";
import { PLANETS, placed } from "../../internal/webapp/web/planet.js";
import { run } from "../../internal/webapp/web/planet-engine.js";

afterEach(() => vi.unstubAllGlobals());

/** The engine on a graphics card that draws nothing: where each ball drawn stands, a frame at a time. */
function engine() {
  let step: ((now: number) => void) | null = null, now = 0, balls: { x: number; y: number }[] = [];
  vi.stubGlobal("requestAnimationFrame", (f: (now: number) => void) => ((step = f), 1));
  vi.stubGlobal("cancelAnimationFrame", () => {});
  const at: Record<string, unknown> = {
    getUniformLocation: (_: unknown, name: string) => name,
    uniform3f: (name: string, x: number, y: number) => name === "at" && balls.push({ x, y }),
  };
  const gl = new Proxy(at, { get: (t, k: string) => t[k] ?? (/^[A-Z0-9_]+$/.test(k) ? 1 : () => ({})) });
  const tell = run({ width: 0, height: 0, getContext: () => gl, addEventListener() {} } as unknown as HTMLCanvasElement, () => {})!;
  const places = Object.fromEntries(PLANETS.map((n) => [n, placed(n, 0, 0, 50)]));
  tell({ size: [400, 400, 1], places, move: { rx: 100, ry: 100 }, name: "mercury", since: 0, on: true, anew: true });
  // A ball x off its place is asin(-x / 100) of a quarter turn on.
  const frame = () => {
    balls = [];
    now += 1000 / 60;
    step?.(now);
    return [...new Set(balls.map((b) => Math.round((Math.asin(-b.x / 100) / (Math.PI / 2)) * 1e4) / 1e4))].sort((a, b) => a - b);
  };
  /** Frames till it stands still: the fastest it went, planets a second, and how long it took. */
  const rest = (before?: (i: number) => void) => {
    let was = frame(), most = 0, i = 0;
    for (let calm = 0; calm < 12 && i < 900; i++) {
      before?.(i);
      const is = frame(), by = Math.min(...is.flatMap((a) => was.map((b) => Math.abs(a - b))));
      most = Math.max(most, by * 60);
      calm = by < 1e-4 ? calm + 1 : 0;
      was = is;
    }
    return { most, took: (i - 12) / 60, at: was };
  };
  return { tell, rest };
}

test("a quick hand over all eight: they come by one after another, no faster than a press", () => {
  const e = engine();
  e.rest();
  e.tell({ name: "venus", since: 0 });
  const press = e.rest();
  const drawn = e.rest((i) => i < 12 && e.tell({ scrub: { at: 1 + i / 2 } }));
  expect(press.most).toBeGreaterThan(1.5);
  expect(drawn.most).toBeLessThan(press.most * 1.2);
  expect(drawn.took).toBeGreaterThan(2);
});

test("let go, the one stopped at is the next to come, not all those between", () => {
  const e = engine();
  e.rest();
  const { most, took, at } = e.rest((i) => (i < 12 ? e.tell({ scrub: { at: i * 0.6 } }) : i === 12 && e.tell({ settle: { to: 7 } })));
  expect(most).toBeLessThan(2.3);
  expect(took).toBeLessThan(2.4);
  expect(at).toEqual([0]);
});

test("pressed again and again, it goes no faster and is soon there", () => {
  const e = engine();
  e.rest();
  const { most, took, at } = e.rest((i) => i < 30 && i % 5 === 0 && e.tell({ name: PLANETS[1 + i / 5], since: 0 }));
  expect(most).toBeLessThan(2.3);
  expect(took).toBeLessThan(2.6);
  expect(at).toEqual([0]);
});
