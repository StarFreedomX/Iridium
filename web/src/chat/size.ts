// The page's sizes (kumo, 2026-12-07): two layers, each set on its own in the settings (one control
// moving all layers was tried and let go; one for the rest of the page too, as the browser's own
// zoom does that). Each a CSS variable on the root (styles.css): --s-body the message words and
// the composer's; --s-chat the rest of the conversation (names, faces, times, work lines, cards,
// the composer's keys, its spacing); --s-ui, all else, stays 1. A layer is a step: the words' in px
// (15 their own, 13 to 20), the conversation's in sixteenths (16 its own, 14 to 19). Kept on this
// browser a layer a key, nothing at its own;
// folds and the rows' kept heights are measured again at any change (longwords.tsx, lazyrows.tsx).
import { useSyncExternalStore } from "react";
import { keep, kept, usePhone } from "../ui";

export type Layer = "body" | "chat";
/** Each layer's steps: its own (base), the least, the most; the scale is step / unit. */
export const RANGE: Record<Layer, { base: number; min: number; max: number; unit: number }> = {
  body: { base: 15, min: 13, max: 20, unit: 15 },
  chat: { base: 16, min: 14, max: 19, unit: 16 },
};
export const LAYERS = Object.keys(RANGE) as Layer[];
/** The steps chosen, a layer each. */
export type Steps = Record<Layer, number>;
/** The scales, a layer each, and the rest of the page's (1): what the page is drawn at. */
export type Sizes = Record<Layer | "ui", number>;

const key = (l: Layer) => `ui-size:${l}`;
const valid = (l: Layer, n: number) => Number.isInteger(n) && n >= RANGE[l].min && n <= RANGE[l].max;

// The two px sizes of 0.2.113, the words' and the sender's name (11.5 its own), taken once as the
// nearest steps (13 and 13: 13 px, ×1.13), then let go.
const OLD_PX: Record<Layer, [string, (px: number) => number]> = {
  body: ["chat-size-px:body", (px) => Math.round(px)],
  chat: ["chat-size-px:sender", (px) => Math.round((px / 11.5) * 16)],
};
for (const l of LAYERS) {
  const [k, step] = OLD_PX[l];
  const px = Number(kept(k));
  if (kept(k) === null) continue;
  const n = Math.min(RANGE[l].max, Math.max(RANGE[l].min, step(px)));
  if (Number.isFinite(px) && px > 0 && kept(key(l)) === null && n !== RANGE[l].base) keep(key(l), String(n));
  keep(k, null);
}

const read = (l: Layer) => {
  const n = Number(kept(key(l)) ?? RANGE[l].base);
  return valid(l, n) ? n : RANGE[l].base;
};
let steps: Steps = { body: read("body"), chat: read("chat") };
const scalesOf = (s: Steps): Sizes => ({ body: s.body / RANGE.body.unit, chat: s.chat / RANGE.chat.unit, ui: 1 });
let sizes = scalesOf(steps);
const listeners = new Set<() => void>();
const subscribe = (fn: () => void) => (listeners.add(fn), () => void listeners.delete(fn));

/** The scales on the root (styles.css --s-body, --s-chat; none at a layer's own): at start (main.tsx) and at
 *  each change. */
export function applyChatSizes() {
  const root = document.documentElement.style;
  for (const l of LAYERS) {
    if (steps[l] === RANGE[l].base) root.removeProperty(`--s-${l}`);
    else root.setProperty(`--s-${l}`, String(sizes[l]));
  }
}

/** Sets a layer's step and keeps it (its own: nothing kept); one out of its range is not taken. */
export function setLayer(l: Layer, n: number) {
  if (!valid(l, n) || steps[l] === n) return;
  steps = { ...steps, [l]: n };
  sizes = scalesOf(steps);
  keep(key(l), n === RANGE[l].base ? null : String(n));
  applyChatSizes();
  for (const fn of listeners) fn();
}

/** The steps chosen. */
export const useSteps = () => useSyncExternalStore(subscribe, () => steps);
/** The scales, a new object at each change (what measured heights are kept against). */
export const useChatSizes = () => useSyncExternalStore(subscribe, () => sizes);
/** The words' line, px: 23 at their own size (styles.css --body-line, rounded alike). */
export const chatBodyLine = (s: Sizes) => Math.round(23 * s.body);
/** The conversation's column at its widest, px, where a face is on its name's line and the words
 *  under both (styles.css, the `talk` container). */
export const NARROW = 760;
/** A sender's face, px: 28 at the conversation's own size; 24 on a phone, where it is on the name's
 *  line (styles.css .msg-row). */
export const useChatFace = () => Math.round((usePhone() ? 24 : 28) * useChatSizes().chat);
/** An agent's logo in a face that size: 16 in 28. */
export const chatLogoSize = (face: number) => Math.round(face * 0.57);
/** n px at a layer's scale, rounded: what JS sizes (a face, a logo) in step with the classes
 *  around it. The conversation's at "chat", the sidebar's and the bars' at "ui". */
export function usePx(layer: "chat" | "ui") {
  const k = useChatSizes()[layer];
  return (n: number) => Math.round(n * k);
}
