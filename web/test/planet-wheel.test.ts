// The planets' wheel under a hand (internal/webapp/web/planet-engine.js), drawn on a card that only keeps what it is told.
import { expect, test } from "vitest";
import { planet as engine } from "../../internal/webapp/web/planet-engine.js";
import { PLANETS, centred } from "../../internal/webapp/web/planet.js";

type Engine = { tell(m: object): void; frame(now: number, wall: number): void };

/** The engine, and where the balls of each frame stood, across. */
function made() {
  let at = 0, balls: number[] = [];
  const gl = new Proxy({}, {
    get: (_, k) => {
      if (k === "getUniformLocation") return (_p: unknown, n: string) => n;
      if (k === "uniform3f") return (n: string, x: number) => void (n === "at" && (at = x));
      // The ball's own, once each.
      if (k === "uniform4f") return (n: string) => void (n === "rot" && balls.push(at));
      if (typeof k === "string" && k === k.toUpperCase()) return 1;
      return () => ({});
    },
  });
  const p = (engine as (c: object) => Engine)({ getContext: () => gl }), { places, move } = centred(950, 720);
  let t = 1000;
  p.tell({ size: [950, 720, 1], places, move: { rx: move.rx, ry: move.ry }, name: "venus", since: 1e9, anew: true });
  const run = (n: number) => Array.from({ length: n }, () => ((balls = []), p.frame((t += 16), 1e9 + t / 1000), balls));
  return { p, run, mid: places.venus.cx, half: move.rx };
}

test("let go in a quick draw over many, one is always there, and it comes to stand in the middle", () => {
  for (const [from, to] of [["venus", 6], ["neptune", 1]] as const) {
    const { p, run, mid, half } = made();
    if (from !== "venus") (p.tell({ name: from, since: 1e9 }), run(200));
    for (let i = 1; i <= 4; i++) (p.tell({ scrub: { at: PLANETS.indexOf(from) + ((to - PLANETS.indexOf(from)) * i) / 4 } }), run(1));
    p.tell({ settle: { to, v: to > 1 ? 40 : -40 } });
    const all = run(200);
    for (const f of all) expect(Math.min(...f.map((x) => Math.abs(x - mid)))).toBeLessThan(half * 0.72);
    expect(all.at(-1)).toEqual([mid]);
  }
});
