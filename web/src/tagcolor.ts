import type { Color } from "./api/types.gen";

const presets = ["red", "orange", "yellow", "green", "blue", "purple"] as const;

export const COLORS: readonly Color[] = presets;
export const isPreset = (c: Color): c is (typeof presets)[number] => COLORS.includes(c);
export const isColor = (c?: string): c is Color => !!c && (isPreset(c) || /^#[0-9a-f]{6}$/i.test(c));
export const colorVar = (c: Color) => (isPreset(c) ? `var(--tag-${c})` : c);

export type RGB = [number, number, number];

export const toHex = (rgb: RGB) => "#" + rgb.map((c) => Math.round(c).toString(16).padStart(2, "0")).join("");
export const toRGB = (hex: string): RGB => [parseInt(hex.slice(1, 3), 16), parseInt(hex.slice(3, 5), 16), parseInt(hex.slice(5, 7), 16)];

/** Pasted HEX (with or without #) or integer CSS rgb(). */
export function parseHex(raw: string): string | undefined {
  const s = raw.trim().toLowerCase();
  const hex = s.replace(/^#/, "");
  if (/^[0-9a-f]{3}$/.test(hex)) return "#" + hex.replace(/./g, "$&$&");
  if (/^[0-9a-f]{6}$/.test(hex)) return "#" + hex;
  const rgb = /^rgb\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*\)$/.exec(s);
  if (!rgb) return;
  const bytes: RGB = [Number(rgb[1]), Number(rgb[2]), Number(rgb[3])];
  if (bytes.every((v) => v <= 255)) return toHex(bytes);
}

/** Choose the higher contrast of near black and white in linear sRGB. */
export function checkInk(hex: string) {
  const [r, g, b] = toRGB(hex).map((v) => (v <= 10 ? v / 3294.6 : ((v / 255 + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.18 ? "#090909" : "#fff";
}

/** What stands on colour c (a check, a key's glyph): dark on the light presets and light HEX, else white. */
export const inkOn = (c: Color) => (c.startsWith("#") ? checkInk(c) : c === "yellow" || c === "orange" ? "#111" : "white");

/** sRGB (0–255) to OKLab's lightness and its a, b. */
export function oklab(r8: number, g8: number, b8: number): [number, number, number] {
  const lin = (c: number) => ((c /= 255) <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
  const r = lin(r8),
    g = lin(g8),
    b = lin(b8);
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ];
}

// Compare the canonical tag colours used by internal/colorseq, independent of the page theme.
const tagLab = (l: number, c: number, h: number): [number, number, number] => [l, c * Math.cos((h * Math.PI) / 180), c * Math.sin((h * Math.PI) / 180)];
const presetLab = {
  red: tagLab(0.63, 0.2, 25),
  orange: tagLab(0.7, 0.17, 55),
  yellow: tagLab(0.8, 0.15, 90),
  green: tagLab(0.66, 0.16, 150),
  blue: tagLab(0.62, 0.16, 250),
  purple: tagLab(0.6, 0.17, 305),
};
export const MIN_COLOR_GAP = 0.06;
function colorOKLab(value: string) {
  if (isPreset(value)) return presetLab[value];
  const hex = parseHex(value);
  return hex ? oklab(...toRGB(hex)) : undefined;
}
export function colorConflicts(color: Color, used: readonly Color[]) {
  const a = colorOKLab(color);
  return (
    !!a &&
    used.some((c) => {
      const b = colorOKLab(c);
      return !!b && Math.hypot(a[0] - b[0], a[1] - b[1], a[2] - b[2]) < MIN_COLOR_GAP;
    })
  );
}
