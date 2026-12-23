// A window drawn larger or smaller: a canvas given a size is empty, and in the page it is told its size after the
// frame's own drawing, so each engine draws again at once, not at the next frame.
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { run as planet } from "../../internal/webapp/web/planet-engine.js";
import { centred } from "../../internal/webapp/web/planet.js";
import { run as stage } from "../src/home/stage-engine";

type Run = (canvas: HTMLCanvasElement, say: () => void) => (m: object) => void;

/** A canvas that only knows whether anything was drawn on it since it was emptied. */
function made() {
  let full = false;
  const gl = new Proxy({}, {
    get: (_, k) => {
      if (typeof k === "string" && k.startsWith("draw")) return () => void (full = true);
      return typeof k === "string" && k === k.toUpperCase() ? 1 : () => ({});
    },
  });
  const empty = { get: () => 1, set: () => void (full = false) };
  const canvas = Object.defineProperties({ getContext: () => gl, addEventListener: () => {} }, { width: empty, height: empty });
  return { canvas: canvas as unknown as HTMLCanvasElement, full: () => full };
}

// No frame comes: what is there was drawn as it was told.
beforeEach(() => {
  vi.stubGlobal("requestAnimationFrame", () => 1);
  vi.stubGlobal("cancelAnimationFrame", () => {});
  vi.stubGlobal("OffscreenCanvas", class {
    getContext = () => ({ clearRect() {}, fillRect() {}, getImageData: () => ({ data: [0, 0, 0, 255] }) });
  });
});
afterEach(() => vi.unstubAllGlobals());

test("the planet is there as its canvas changes size", () => {
  const c = made(), tell = (planet as Run)(c.canvas, () => {}), at = (w: number, h: number) => {
    const { places, move } = centred(w, h);
    return { size: [w, h, 2], places, move };
  };
  tell({ ...at(900, 700), name: "jupiter", since: 1, anew: true, on: true });
  for (const w of [910, 920, 900]) (tell(at(w, 700)), expect(c.full()).toBe(true));
});

test("the home's line is there as its canvas changes size", () => {
  const c = made(), tell = (stage as unknown as Run)(c.canvas, () => {});
  tell({ size: [900, 700, 2] });
  tell({ box: { x: 90, y: 400, w: 700, h: 200, top: 10 }, days: [1, 3, 2] });
  for (const w of [910, 920, 900]) (tell({ size: [w, 700, 2] }), expect(c.full()).toBe(true));
});
