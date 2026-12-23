// Each login's colour on the usage page (the user, 2026-11-12): never grey, black or white, its hue
// taken from its avatar's main colour, and kept apart from the others' so no two read alike.
// A hue is OKLCH's (degrees); every colour is drawn at one lightness and chroma, so the chart's
// parts weigh the same whatever the avatar.
import { useEffect, useMemo, useState } from "react";
import { AGY_DATA_URI } from "./logos";
import { keptPicAny } from "./piccache";
import { colorVar } from "./tagcolor";

/** A hue as the chart's colour: as light and as strong as the series' (styles.css). */
export const hueColor = (h: number) => `oklch(0.66 0.16 ${Math.round(h)})`;

/** Hues apart by at least this much read as two colours; fewer when there are many. */
const GAP = 40;

/** What is read off a picture, by its address: kept on this device (the last 64: the avatars change,
 *  the old ones are not asked again), so a chart or a card opens in its colours rather than
 *  recolouring as the pictures load. none: not readable (another site's without CORS, a broken one). */
function keeper<T>(name: string, read: (px: Uint8ClampedArray) => T, none: T) {
  let found: Map<string, T> | null = null;
  const asking = new Map<string, Promise<T>>();
  const known = () => {
    if (found) return found;
    found = new Map();
    try {
      for (const [k, v] of Object.entries(JSON.parse(localStorage.getItem(name) ?? "{}") as Record<string, T>)) found.set(k, v);
    } catch {
      // none kept, or not readable: read again
    }
    return found;
  };
  const keep = (src: string, v: T) => {
    known().set(src, v);
    try {
      localStorage.setItem(name, JSON.stringify(Object.fromEntries([...known()].slice(-64))));
    } catch {
      // full or off: read again next time
    }
    return v;
  };
  /** Its pixels read small off a canvas. */
  const pixels = (img: CanvasImageSource) => {
    const c = document.createElement("canvas");
    c.width = c.height = 32;
    const g = c.getContext("2d", { willReadFrequently: true });
    if (!g) return none;
    g.drawImage(img, 0, 0, 32, 32);
    return read(g.getImageData(0, 0, 32, 32).data);
  };
  const ask = (src: string): Promise<T> => {
    if (known().has(src)) return Promise.resolve(known().get(src)!);
    let p = asking.get(src);
    if (p) return p;
    p = (async () => {
      let v = none;
      try {
        const img = new Image();
        if (new URL(src, location.href).origin !== location.origin) img.crossOrigin = "anonymous";
        img.src = src;
        await img.decode();
        v = pixels(img);
      } catch {
        // not readable: none
      }
      asking.delete(src);
      return keep(src, v);
    })();
    asking.set(src, p);
    return p;
  };
  /** At once where it is kept, or the picture is in memory (piccache.tsx: drawn somewhere already). */
  const now = (src: string): T | Promise<T> => {
    if (known().has(src)) return known().get(src)!;
    const b = keptPicAny(src, 56);
    if (!b) return ask(src);
    try {
      return keep(src, pixels(b));
    } catch {
      return ask(src);
    }
  };
  return { known, ask, now };
}

/** sRGB (0–255) to OKLab's lightness and its a, b. */
function oklab(r8: number, g8: number, b8: number): [number, number, number] {
  const lin = (c: number) => ((c /= 255) <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
  const r = lin(r8), g = lin(g8), b = lin(b8);
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s, 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s, 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s];
}

const hueAt = (a: number, b: number) => ((Math.atan2(b, a) * 180) / Math.PI + 360) % 360;

/** The hue the votes (hue, weight) are most for, counted in 10° bins: the strongest bin with its
 *  neighbours wins, and the mean of its hues is the answer, with how strong it is. not: none within
 *  45° of that one. */
function peak(votes: [number, number][], not?: number): [hue: number, strength: number] | null {
  const BINS = 36;
  const bins = new Float64Array(BINS);
  for (const [h, w] of votes) bins[Math.floor(h / (360 / BINS)) % BINS]! += w;
  let best = -1;
  let top = 0;
  for (let i = 0; i < BINS; i++) {
    if (not !== undefined && apart((i + 0.5) * (360 / BINS), not) < 45) continue;
    const v = bins[(i + BINS - 1) % BINS]! + 2 * bins[i]! + bins[(i + 1) % BINS]!;
    if (v > top) (top = v), (best = i);
  }
  if (best < 0) return null;
  const at = (best + 0.5) * (360 / BINS);
  let x = 0, y = 0;
  for (const [h, w] of votes) {
    if (apart(h, at) > 20) continue;
    x += w * Math.cos((h * Math.PI) / 180);
    y += w * Math.sin((h * Math.PI) / 180);
  }
  return [hueAt(x, y), top];
}

/** The hue most of an image's coloured pixels have: each pixel with colour enough (not grey, not
 *  near black or white) votes for its hue in 10° bins, weighed by how strong its colour is; the
 *  strongest bin with its neighbours wins, and its pixels' mean hue is the answer. null: under 4%
 *  of the image has colour (a grey or black-and-white avatar). Exported for its test. */
export function mainHue(px: Uint8ClampedArray): number | null {
  const votes: [number, number][] = [];
  let n = 0;
  for (let i = 0; i < px.length; i += 4) {
    if (px[i + 3]! < 128) continue;
    n++;
    const [L, a, b] = oklab(px[i]!, px[i + 1]!, px[i + 2]!);
    const c = Math.hypot(a, b);
    if (c < 0.05 || L < 0.25 || L > 0.96) continue;
    // Strong colours count most, and a mid light one more than a dim one.
    votes.push([hueAt(a, b), c * (1 - Math.abs(L - 0.65))]);
  }
  return n && votes.length >= n * 0.04 ? (peak(votes)?.[0] ?? null) : null;
}

/** A face's two hues, for a banner (glow.tsx): the one most of it has, skin hardly counted (else
 *  every drawn person is orange), and the next one apart from it, if there is enough of it; else 28°
 *  on. null: it has no colour. Exported for its test. */
export function twoHues(px: Uint8ClampedArray): Two | null {
  const votes: [number, number][] = [];
  let n = 0;
  for (let i = 0; i < px.length; i += 4) {
    if (px[i + 3]! < 128) continue;
    n++;
    const [L, a, b] = oklab(px[i]!, px[i + 1]!, px[i + 2]!);
    const c = Math.hypot(a, b);
    if (c < 0.03 || L < 0.22 || L > 0.97) continue;
    const h = hueAt(a, b);
    const skin = h > 20 && h < 85 && L > 0.6 && c < 0.13;
    votes.push([h, c * (1 - Math.abs(L - 0.65)) * (skin ? 0.1 : 1)]);
  }
  const one = n && votes.length >= n * 0.04 ? peak(votes) : null;
  if (!one) return null;
  const two = peak(votes, one[0]);
  return two && two[1] > one[1] * 0.12 ? [Math.round(one[0]), Math.round(two[0])] : beside(one[0]);
}

export type Two = [hue: number, next: number];
/** A hue with the one 28° on (通用渐变). */
export const beside = (h: number): Two => [Math.round(h), Math.round(h + 28) % 360];

/** Ambient outer-ring hue for a circular avatar (NodeChip, kumo, 2026-12-22): samples only inside
 *  the inscribed circle, lowers the chroma floor so pastel backgrounds count, and weights outer-ring
 *  pixels that touch the pill surface more strongly than the centre. null: monochrome/greyscale.
 *  Exported for its test. */
export function ringHue(px: Uint8ClampedArray, size = 32): number | null {
  const votes: [number, number][] = [];
  const half = size / 2;
  let n = 0;
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const i = (y * size + x) * 4;
      if (i + 3 >= px.length || px[i + 3]! < 128) continue;
      const dist = Math.hypot((x + 0.5 - half) / half, (y + 0.5 - half) / half);
      if (dist > 0.96) continue;
      n++;
      const [L, a, b] = oklab(px[i]!, px[i + 1]!, px[i + 2]!);
      const c = Math.hypot(a, b);
      if (c < 0.025 || L < 0.18 || L > 0.975) continue;
      const lWeight = L > 0.72 ? 0.92 : 0.7 + 0.3 * Math.min(1, L / 0.65);
      votes.push([hueAt(a, b), c ** 1.15 * lWeight * (dist > 0.55 ? 2.1 : 0.55)]);
    }
  }
  return n && votes.length >= n * 0.04 ? (peak(votes)?.[0] ?? null) : null;
}

/** An avatar's hue (null: it has no colour of its own), its outer ring's, and its card's two. */
const main = keeper("usage.hues", mainHue, null);
const ring = keeper("nodechip.hues", (px) => ringHue(px), null);
const card = keeper<Two | null>("card.hues", twoHues, null);

/** A remote node pill's OKLCH hue: its avatar's outer-ring colour when it has one (null for a
 *  monochrome avatar, staying neutral), or seedHue(id) when it has no custom avatar (matching
 *  PeerFace). */
export function useNodeHue(id: string, face?: string): number | null {
  const [, setRead] = useState(0);
  useEffect(() => {
    if (!face || ring.known().has(face)) return;
    let live = true;
    void ring.ask(face).then(() => live && setRead((n) => n + 1));
    return () => {
      live = false;
    };
  }, [face]);
  if (!face) return seedHue(id);
  return ring.known().get(face) ?? null;
}

/** The hue of #rrggbb; null: a grey, or not one. */
export const hexHue = (hex: string): number | null => (/^#[0-9a-f]{6}$/i.test(hex) ? mainHue(new Uint8ClampedArray([1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)).concat(255))) : null);

/** The two hues of the face drawn in el (a card's banner, glow.tsx): its picture's, else its mark's
 *  or pattern's first colour; null: it has none. At once where they are kept or the picture is in
 *  memory, so a card opens in its colours; else a promise. */
export function huesOfFace(el: HTMLElement): Two | null | Promise<Two | null> {
  const src = [...el.querySelectorAll("img")].at(-1)?.getAttribute("src");
  if (src) return src === AGY_DATA_URI ? beside(BRAND.agy!) : card.now(src);
  for (const p of el.querySelectorAll('svg [fill^="#"]')) {
    const hex = p.getAttribute("fill")!;
    const h = hexHue(hex);
    if (h !== null) return beside(h);
  }
  return null;
}

/** Two hues' distance round the circle, 0 to 180. */
export const apart = (a: number, b: number) => {
  const d = Math.abs(a - b) % 360;
  return d > 180 ? 360 - d : d;
};

const fnv = (s: string) => {
  let h = 0x811c9dc5;
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 0x01000193);
  return h >>> 0;
};

/** The hue (OKLCH degrees) a string hashes to, the same on every device: a face of none of its
 *  own drawn in it (a node's, ui.tsx PeerFace). */
export const seedHue = (seed: string) => fnv(seed) % 360;

/** Each one's hue, as near its own (its avatar's, else one its ID hashes to) as the others let it:
 *  those with an avatar's colour take theirs first, by ID, so the same logins come out the same on
 *  every device; one too near a hue taken moves to the nearest one far enough from all, or, with
 *  too many for that, the one furthest from all. Exported for its test. */
export function spread(want: { id: string; hue: number | null }[], most = GAP): Map<string, number> {
  const gap = Math.min(most, (360 / Math.max(1, want.length)) * 0.8);
  const order = [...want].sort((a, b) => Number(a.hue === null) - Number(b.hue === null) || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
  const taken: number[] = [];
  const out = new Map<string, number>();
  for (const w of order) {
    const own = w.hue ?? fnv(w.id) % 360;
    const near = (h: number) => (taken.length ? Math.min(...taken.map((t) => apart(h, t))) : 360);
    let h = own;
    if (near(own) < gap) {
      // Out from its own hue both ways, 5° at a time.
      let far = own;
      h = NaN;
      for (let d = 5; d <= 180 && Number.isNaN(h); d += 5) {
        for (const c of [own + d, own - d]) {
          const x = (c + 360) % 360;
          if (near(x) >= gap) {
            h = x;
            break;
          }
          if (near(x) > near(far)) far = x;
        }
      }
      if (Number.isNaN(h)) h = far;
    }
    taken.push(h);
    out.set(w.id, h);
  }
  return out;
}

/** The logins' colours (id → its avatar's address, if it has one): at first from what is kept, and
 *  again as each avatar's colour is read. */
export function useHues(who: [id: string, avatar: string | undefined][]): Map<string, string> {
  const hues = useHueNumbers(who);
  return useMemo(() => new Map([...hues].map(([id, h]) => [id, hueColor(h)])), [hues]);
}

/** The agents' own colours (OKLCH hues of their marks, logos.ts): Claude's orange, OpenAI's green
 *  for Codex (its mark is drawn in ink), DeepSeek's blue for dsh, pi's coral, Antigravity's blue.
 *  A role or a kind whose face is its agent's mark is drawn in it (kumo, 2026-12-08: a Claude role
 *  was a pale cyan). */
export const BRAND: Record<string, number> = { claude: 39, codex: 170, dsh: 270, pi: 29, agy: 258, opencode: 215 };

/** Brand tints for borderless γ chips (selection-redesign-v2). */
export const KIND_HUES: Record<string, string> = {
  claude: "#D97757",
  codex: "#5d6b7a",
  pi: "#4D9ABF",
  dsh: "#4f6cd6",
  agy: "#3186FF",
  opencode: "#0e7490",
};

/** A card's colour: its own (Role.color) if it has one, else its hue's (the hand's band, roleboard.tsx). */
export const cardTint = (hue: number, own?: string) => own ? colorVar(own) : `oklch(0.62 0.14 ${Math.round(hue)})`;

/** Cards' hues are only nudged apart (two alike by less than this), never moved off their own
 *  colour far (kumo, 2026-12-08). */
export const CARD_GAP = 14;

/** useHues's hues themselves (OKLCH degrees), for one that draws its own shades of them (a role's
 *  card, chat/channel/hand.tsx). Each its avatar's hue once read, else its own (own: an agent's
 *  mark's, BRAND), else one its id hashes to; gap: how far apart (GAP; a card's, CARD_GAP). */
export function useHueNumbers(who: [id: string, avatar: string | undefined, own?: number][], gap = GAP): Map<string, number> {
  const key = who.map(([id, a, own]) => `${id}\u0001${a ?? ""}\u0001${own ?? ""}`).join("\u0000");
  const [, setRead] = useState(0);
  useEffect(() => {
    let live = true;
    for (const [, a] of who) if (a && !main.known().has(a)) void main.ask(a).then(() => live && setRead((n) => n + 1));
    return () => {
      live = false;
    };
  }, [key]);
  const k = main.known();
  const sig = who.map(([, a]) => (a && k.has(a) ? String(k.get(a)) : "?")).join(",");
  return useMemo(() => spread(who.map(([id, a, own]) => ({ id, hue: (a ? k.get(a) : null) ?? own ?? null })), gap), [key, sig, gap]);
}
