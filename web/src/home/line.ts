// The home page's line: the last seven days as one smooth curve the box's width, the days under its middle
// (at most 720 px), running on flat past both ends. Pure: the page places its days and its planet by it,
// the stage's worker (stage-engine.ts) draws it and lets the balls walk on it.

/** The slopes of a monotone cubic through pts (x growing): each the weighted mean of the slopes
 *  either side, none where the line turns, held to three times the lesser (Fritsch–Carlson). */
export function monotone(pts: readonly (readonly [number, number])[]): number[] {
  const n = pts.length;
  if (n < 2) return pts.map(() => 0);
  const h = (i: number) => pts[i + 1]![0] - pts[i]![0];
  const s = (i: number) => (h(i) ? (pts[i + 1]![1] - pts[i]![1]) / h(i) : 0);
  const out = pts.map((_, i) => {
    if (i === 0 || i === n - 1) return 0;
    const s0 = s(i - 1), s1 = s(i), h0 = h(i - 1), h1 = h(i);
    if (s0 * s1 <= 0) return 0;
    const p = (s0 * h1 + s1 * h0) / (h0 + h1);
    return Math.sign(s0) * Math.min(Math.abs(s0), Math.abs(s1), 0.5 * Math.abs(p)) * 2;
  });
  // The ends: as d3's, half way from the slope next to them to the chord's.
  out[0] = h(0) ? (3 * s(0) - out[1]!) / 2 : 0;
  out[n - 1] = h(n - 2) ? (3 * s(n - 2) - out[n - 2]!) / 2 : 0;
  // Held so the ends turn no further than their chords.
  if (out[0]! * s(0) < 0) out[0] = 0;
  if (out[n - 1]! * s(n - 2) < 0) out[n - 1] = 0;
  return out;
}

/** Its box: w by h, the line between top and h - FOOT. */
export type Box = { w: number; h: number; top: number };
/** Room under a day of none: the stroke, today's dot and its glow whole (kumo, 2026-12-08). */
export const FOOT = 26;
/** Where the days are, across: from x0 on, span wide. */
export const across = (w: number) => {
  const span = Math.min(720, w * 0.8);
  return { x0: (w - span) / 2, span };
};

export type Line = {
  /** The days' points; the x of its peaks and valleys. */
  at: [number, number][];
  peaks: number[];
  valleys: number[];
  /** Its height at x (y down), and how it leans there. */
  y: (x: number) => number;
  /** The line as an SVG path. */
  path: () => string;
};

/** The line of days (their numbers; most: the scale's top). */
export function lineOf(days: readonly number[], most: number, { w, h, top }: Box): Line {
  const { x0, span } = across(w), n = days.length, y = (v: number) => h - FOOT - (v / Math.max(1, most)) * (h - top - FOOT);
  const at = days.map((v, i): [number, number] => [x0 + (i * span) / Math.max(1, n - 1), y(v)]);
  const pts: [number, number][] = n ? [[0, y(days[0]! * 0.6)], ...at, [w, at[n - 1]![1]]] : [[0, h], [w, h]];
  const m = monotone(pts), mid = (i: number, up: number) => (days[i]! - days[i - 1]!) * up > 0 && (days[i]! - days[i + 1]!) * up > 0;
  const turns = (up: number) => at.filter((_, i) => i > 0 && i < n - 1 && mid(i, up)).map((p) => p[0]);
  return {
    at,
    peaks: turns(1),
    valleys: turns(-1),
    y: (x) => {
      let i = 0;
      while (i < pts.length - 2 && x > pts[i + 1]![0]) i++;
      const a = pts[i]!, b = pts[i + 1]!, l = Math.max(1, b[0] - a[0]), u = Math.min(1, Math.max(0, (x - a[0]) / l)), v = 1 - u;
      return v * v * (1 + 2 * u) * a[1] + u * v * v * l * m[i]! + u * u * (3 - 2 * u) * b[1] - u * u * v * l * m[i + 1]!;
    },
    path: () => pts.slice(1).reduce((d, b, i) => {
      const a = pts[i]!, l = (b[0] - a[0]) / 3;
      return `${d} C${a[0] + l},${a[1] + m[i]! * l} ${b[0] - l},${b[1] - m[i + 1]! * l} ${b[0]},${b[1]}`;
    }, `M${pts[0]![0]},${pts[0]![1]}`),
  };
}
