import { describe, expect, it } from "vitest";
import { apart, mainHue, ringHue, spread, twoHues } from "../src/hues";

/** n pixels of one colour, then m of another. */
const px = (...parts: [r: number, g: number, b: number, n: number][]) => {
  const out: number[] = [];
  for (const [r, g, b, n] of parts) for (let i = 0; i < n; i++) out.push(r, g, b, 255);
  return new Uint8ClampedArray(out);
};

describe("mainHue", () => {
  it("is the hue most of the coloured pixels have", () => {
    // Mostly grey, a good part orange, a little blue: orange (OKLCH hue about 45–60°).
    const h = mainHue(px([128, 128, 128, 600], [235, 104, 52, 300], [42, 120, 214, 100]))!;
    expect(h).toBeGreaterThan(30);
    expect(h).toBeLessThan(70);
  });
  it("is none for a grey, black and white image", () => {
    expect(mainHue(px([20, 20, 20, 300], [250, 250, 250, 300], [128, 128, 128, 400]))).toBeNull();
  });
});

describe("twoHues", () => {
  it("is a person's clothes and hair, not the skin most of the picture is", () => {
    // Much skin, a blue coat, a little red.
    const [a, b] = twoHues(px([245, 205, 180, 600], [42, 120, 214, 300], [214, 50, 50, 100]))!;
    expect(apart(a, 255)).toBeLessThan(15);
    expect(apart(b, 27)).toBeLessThan(15);
  });
  it("is one hue and the one beside it where there is but one", () => {
    const [a, b] = twoHues(px([42, 120, 214, 900], [255, 255, 255, 100]))!;
    expect(apart(a, b)).toBe(28);
  });
});

/** 32x32 RGBA grid built from a pixel callback. */
const grid = (at: (x: number, y: number, dist: number) => [number, number, number, number], size = 32) => {
  const out = new Uint8ClampedArray(size * size * 4);
  const half = size / 2;
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const dist = Math.hypot((x + 0.5 - half) / half, (y + 0.5 - half) / half);
      const [r, g, b, a] = at(x, y, dist);
      const i = (y * size + x) * 4;
      out[i] = r;
      out[i + 1] = g;
      out[i + 2] = b;
      out[i + 3] = a;
    }
  }
  return out;
};

describe("ringHue", () => {
  it("favours a pastel sky-blue outer ring over a darker warm centre", () => {
    // Pastel sky-blue outer ring (OKLab c≈0.04, L≈0.92, h≈233°) around a brown centre (h≈45°).
    const h = ringHue(grid((_x, _y, d) => (d > 0.55 ? [200, 234, 252, 255] : [128, 92, 74, 255])))!;
    expect(h).toBeGreaterThan(215);
    expect(h).toBeLessThan(250);
  });

  it("ignores vivid pixels clipped outside the circular avatar", () => {
    // Bright red in the four square corners (dist > 0.96), soft green inside the circle.
    const h = ringHue(grid((_x, _y, d) => (d > 0.96 ? [255, 0, 0, 255] : [130, 215, 165, 255])))!;
    expect(h).toBeGreaterThan(135);
    expect(h).toBeLessThan(175);
  });

  it("returns null for a monochrome circular avatar", () => {
    expect(ringHue(grid((_x, _y, d) => (d > 0.5 ? [230, 230, 230, 255] : [45, 45, 45, 255])))).toBeNull();
  });
});

describe("spread", () => {
  it("moves one too near another away, near its own", () => {
    const out = spread([
      { id: "a", hue: 30 },
      { id: "b", hue: 40 },
    ]);
    expect(out.get("a")).toBe(30);
    expect(apart(out.get("b")!, 30)).toBeGreaterThanOrEqual(40);
    expect(apart(out.get("b")!, 40)).toBeLessThanOrEqual(35);
  });
});
