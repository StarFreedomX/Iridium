import { isInHand } from "./inhand";
import { onTint, tintNow } from "./tint";
/** The line's soft hues (oklch), ping-ponging across teal, blue, lavender, rose, peach
 *  so no step passes through green (kumo, 2026-12-07: 不要绿). */
const HUES = [200, 238, 285, 335, 410];
const ROUND = [...HUES, ...HUES.slice(1, -1).reverse()];
/** Each hue held this long (s), drifting a little, then over to the next in MOVE (s). */
const HOLD = 16, MOVE = 7;
export const WAVE_CYCLE_SEC = (HOLD + MOVE) * ROUND.length;

/** The line's hue at time t (s): held a while, drifting slowly (a tenth of the way), then going
 *  over a little quicker to the next, eased in and out. Hues past 360 are turned round by oklch. */
export function waveHue(t: number): number {
  const all = HOLD + MOVE, n = Math.floor(t / all), u = t / all - n, i = ((n % ROUND.length) + ROUND.length) % ROUND.length;
  const a = ROUND[i]!, b = ROUND[(i + 1) % ROUND.length]!;
  const k = Math.max(0, Math.min(1, (u * all - HOLD) / MOVE)), e = k * k * (3 - 2 * k);
  return a + (b - a) * (0.1 * u + 0.9 * e);
}

/** Wall-clock phase (offset 0) so every web surface stays locked to the desktop rail's waveHue(now). */
export const liveWaveHue = (nowMs = Date.now(), offsetSec = 0): number => waveHue(nowMs / 1000 + offsetSec);

// Keep the same phase across surfaces, but never invalidate inherited styles
// across the entire document. Desktop chats have no wave surface or timer.
const surfaces = new Set<HTMLElement | SVGElement>();
let timer: ReturnType<typeof setInterval> | undefined;
let offTint: (() => void) | undefined;

// A degree and a half a step, less than an eye can tell: each works the styles out again of all that is in a
// surface (a slow phone's whole home page, nine times a second: kumo, 2026-12-22 卡).
const stepped = () => (Math.round(liveWaveHue() / 1.5) * 1.5).toFixed(1);
let lastHue = "";

function paint() {
  const hue = stepped();
  if (hue === lastHue || isInHand()) return;
  lastHue = hue;
  for (const surface of surfaces) surface.style.setProperty("--wave-h", hue);
}

function visibility() {
  clearInterval(timer);
  if (document.hidden || !surfaces.size || tintNow() !== "wave") return;
  paint();
  timer = setInterval(paint, 300);
}

/** Attach the wave to the smallest container shared by its colored elements (a page is not one: each
 *  step works out the style of all that is in it again). */
export function waveTint(surface: HTMLElement | SVGElement | null) {
  if (!surface) return;
  surfaces.add(surface);
  surface.style.setProperty("--wave-h", stepped());
  if (surfaces.size === 1) {
    document.addEventListener("visibilitychange", visibility);
    offTint = onTint(visibility);
    visibility();
  }
  return () => {
    surfaces.delete(surface);
    if (!surfaces.size) {
      document.removeEventListener("visibilitychange", visibility);
      offTint?.();
      clearInterval(timer);
    }
  };
}

/** One coloured mark in a large page (a [data-tint-surface], its hue still): the wave on it alone. No
 *  colour transition on it: each step would start one, and the page be drawn every frame. */
export const waveLeaf = { ref: waveTint, "data-tint-surface": "" };
