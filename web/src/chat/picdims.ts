// Remembered natural dimensions of chat images whose server metadata lacked width/height
// (e.g. unparsed formats, legacy caches, or tool result images before dimensions were recorded).
// Stored synchronously in memory and persisted as a small LRU in localStorage so revisiting or
// reloading a channel reserves the exact aspect ratio from frame 0 without layout shifts.
const KEY = "ir:picdims1";
const MAX = 512;

type Dims = { w: number; h: number };
let cache: Map<string, Dims> | null = null;
let saveTimer: ReturnType<typeof setTimeout> | undefined;

function norm(url: string): string {
  if (!url || url.startsWith("blob:") || url.startsWith("data:")) return "";
  try {
    const u = new URL(url, typeof location !== "undefined" ? location.origin : "http://localhost");
    u.searchParams.delete("try");
    return u.pathname + u.search;
  } catch {
    return url;
  }
}

function load(): Map<string, Dims> {
  if (cache) return cache;
  cache = new Map();
  if (typeof localStorage === "undefined") return cache;
  try {
    const raw = JSON.parse(localStorage.getItem(KEY) ?? "[]") as unknown;
    if (Array.isArray(raw)) {
      for (const item of raw) {
        if (Array.isArray(item) && typeof item[0] === "string" && typeof item[1] === "number" && typeof item[2] === "number" && item[1] > 0 && item[2] > 0) {
          cache.set(item[0], { w: item[1], h: item[2] });
        }
      }
    }
  } catch {
    // Corrupted or unavailable storage: start fresh.
  }
  return cache;
}

function flush() {
  saveTimer = undefined;
  if (!cache || typeof localStorage === "undefined") return;
  try {
    const list = [...cache.entries()].slice(-MAX).map(([k, d]) => [k, d.w, d.h]);
    localStorage.setItem(KEY, JSON.stringify(list));
  } catch {
    // Full or private storage: keep in-memory cache only.
  }
}

function scheduleFlush() {
  if (saveTimer !== undefined) return;
  saveTimer = setTimeout(flush, 600);
}

/** Synchronously returns cached natural dimensions for an image URL, if previously measured. */
export function knownPicDims(url: string): Dims | undefined {
  const k = norm(url);
  if (!k) return undefined;
  const m = load();
  const hit = m.get(k);
  if (hit) {
    // Touch LRU order.
    m.delete(k);
    m.set(k, hit);
  }
  return hit;
}

/** Records natural dimensions measured on image load so future renders reserve exact height. */
export function rememberPicDims(url: string, w: number, h: number): void {
  if (!(w > 0 && h > 0 && Number.isFinite(w) && Number.isFinite(h))) return;
  const k = norm(url);
  if (!k) return;
  const m = load();
  const prev = m.get(k);
  const nw = Math.round(w);
  const nh = Math.round(h);
  if (prev && prev.w === nw && prev.h === nh) return;
  m.delete(k);
  m.set(k, { w: nw, h: nh });
  while (m.size > MAX) m.delete(m.keys().next().value!);
  scheduleFlush();
}

/** Resets in-memory cache (for tests). */
export function resetPicDims(): void {
  if (saveTimer !== undefined) clearTimeout(saveTimer);
  saveTimer = undefined;
  cache = null;
}

if (typeof window !== "undefined") {
  window.addEventListener("pagehide", flush);
}

/** Display dimensions and crop mode for an inline image preview. Normal aspect ratios keep their
 *  exact proportion up to maxW × maxH without upscaling; extreme tall/wide strips clamp to a
 *  readable box and crop the extreme ends (top for tall strips, centered for wide strips). */
export function pictureBox(w?: number, h?: number, maxW = 340, maxH = 420, minW = 140, minH = 84): { w: number; h: number; crop: "none" | "top" | "center" } | undefined {
  if (!w || !h || w <= 0 || h <= 0) return undefined;
  const k = Math.min(1, maxW / w, maxH / h);
  const fitW = Math.max(1, Math.round(w * k));
  const fitH = Math.max(1, Math.round(h * k));
  if (h / w > 2.8) {
    return { w: Math.min(maxW, Math.max(minW, fitW)), h: Math.min(maxH, Math.max(fitH, Math.min(h, maxH))), crop: "top" };
  }
  if (w / h > 3.2) {
    return { w: Math.min(maxW, Math.max(fitW, Math.min(w, maxW))), h: Math.min(maxH, Math.max(minH, fitH)), crop: "center" };
  }
  return { w: fitW, h: fitH, crop: "none" };
}

/** The sharpest screen the page has been on: moved to a coarser one, no picture is asked for anew. */
let sharp = 1;
const SIDES = [512, 768, 1024, 2048];

/** The longest side to ask for of a picture w × h drawn in a box of bw × bh CSS px (cover: it fills
 *  the box, else it fits in it) at dpr; undefined: the original. A screen's shot drawn from its
 *  original is some 17 MB in memory once decoded, and stays there as long as it is on the page. */
export function sideFor(w: number, h: number, bw: number, bh: number, cover: boolean, dpr = (sharp = Math.max(sharp, devicePixelRatio || 1))): number | undefined {
  const long = Math.max(w, h);
  const need = long * dpr * (cover ? Math.max(bw / w, bh / h) : Math.min(bw / w, bh / h));
  return SIDES.find((n) => n >= need && n < long);
}

/** The side of a message's picture's thumbnail, w × h its original; 1024 at most, and where its size
 *  is not told. */
export function thumbSide(w?: number, h?: number, dpr?: number): number {
  const box = pictureBox(w, h);
  return Math.min(1024, (box && sideFor(w!, h!, box.w, box.h, true, dpr)) ?? 1024);
}
