import type { RGB } from "./types";

const BAYER4 = [
  -7.5, 0.5, -5.5, 2.5,
  4.5, -3.5, 6.5, -1.5,
  -4.5, 3.5, -6.5, 1.5,
  7.5, -0.5, 5.5, -2.5,
];

export const clamp = (v: number, lo: number, hi: number): number => (v < lo ? lo : v > hi ? hi : v);

export const rgba = (c: RGB, a: number): string =>
  `rgba(${c[0]},${c[1]},${c[2]},${clamp(a, 0, 1).toFixed(3)})`;

export function mulberry(seed: number): () => number {
  let a = seed >>> 0;
  return () => {
    a |= 0;
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** Prefixes all SVG <defs> IDs and url(#...)/href="#..." references so multiple mounted composers never collide. */
export function scopeSvgIds(raw: string, scope: string): string {
  const ids = new Set<string>();
  raw.replace(/\bid="([^"]+)"/g, (_, id: string) => {
    ids.add(id);
    return "";
  });
  if (!ids.size) return raw;
  let out = raw;
  for (const id of ids) {
    const next = `${scope}-${id}`;
    out = out
      .replaceAll(`id="${id}"`, `id="${next}"`)
      .replaceAll(`url(#${id})`, `url(#${next})`)
      .replaceAll(`href="#${id}"`, `href="#${next}"`);
  }
  return out;
}

/** Applies subtle 1-LSB ordered Bayer 4x4 dither to translucent pixels so tall composer gradients never band. */
export function ditherAlphaBand(ctx: CanvasRenderingContext2D, startX: number, cw: number, ch: number): void {
  const x0 = Math.max(0, startX);
  const rw = cw - x0;
  if (rw <= 0 || ch <= 0) return;
  try {
    const img = ctx.getImageData(x0, 0, rw, ch);
    const data = img.data;
    for (let y = 0; y < ch; y++) {
      const row = (y & 3) * 4;
      const off = y * rw;
      for (let x = 0; x < rw; x++) {
        const idx = (off + x) * 4 + 3;
        const a = data[idx]!;
        if (a > 0 && a < 254) {
          const d = (BAYER4[row + (x & 3)]! / 16) * 2.2;
          data[idx] = clamp(Math.round(a + d), 0, 255);
        }
      }
    }
    ctx.putImageData(img, x0, 0);
  } catch {
    // Headless / synthetic canvas stubs without pixel buffer support.
  }
}

export function isDarkTheme(): boolean {
  return document.documentElement.getAttribute("data-theme") === "dark";
}

export function isMotionPaused(host: HTMLElement): boolean {
  if (document.hidden) return true;
  if (document.documentElement.hasAttribute("data-still") || host.closest("[data-still]")) return true;
  return typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

export const smoothstep = (t: number): number => {
  const c = clamp(t, 0, 1);
  return c * c * (3 - 2 * c);
};

let measureCtx: CanvasRenderingContext2D | null = null;

/** Locates the composer's editable draft field, skipping hidden attachment file inputs. */
export function findDraftInput(host: HTMLElement): HTMLTextAreaElement | HTMLInputElement | null {
  return host.querySelector<HTMLTextAreaElement | HTMLInputElement>('textarea, input:not([type="file"])');
}

/** Returns the right edge (px from host left) of the widest typed line in the composer draft,
 *  or the placeholder width when `includePlaceholder` is true and the draft is empty, or 0. */
export function measureDraftRight(host: HTMLElement, includePlaceholder = false): number {
  const input = findDraftInput(host);
  if (!input) return 0;
  const val = input.value;
  const text = val && val.trim() ? val : includePlaceholder ? input.placeholder : "";
  if (!text) return 0;
  if (!measureCtx) measureCtx = document.createElement("canvas").getContext("2d");
  if (!measureCtx) return 0;
  const style = getComputedStyle(input);
  measureCtx.font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
  const hostRect = host.getBoundingClientRect();
  const inRect = input.getBoundingClientRect();
  const baseLeft = Math.max(0, inRect.left - hostRect.left) + (parseFloat(style.paddingLeft) || 0);
  let maxW = 0;
  for (const line of text.split("\n")) {
    const lw = measureCtx.measureText(line).width;
    if (lw > maxW) maxW = lw;
  }
  return baseLeft + maxW;
}
