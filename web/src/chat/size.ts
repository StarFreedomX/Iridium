// The page's one 大小 (kumo, 2026-12-07: one control, not a name's and the words' apart, which
// let names, faces and words drift out of step and never came back to the page's own). Three
// layers, each a CSS variable (styles.css): --s-body the message words and the composer's;
// --s-chat the rest of the conversation (names, faces, times, work lines, cards, the composer's
// keys, its spacing); --s-ui all else (sidebar, top bar, pages, menus, dialogs). One level picks
// all three from LEVELS, staggered so each step grows one layer first; the root's data-size says
// which (styles.css holds the same table). Level 0 is the page's own, all 1. Kept on this browser;
// folds and the rows' kept heights are measured again at a new level (longwords.tsx, lazyrows.tsx).
import { useSyncExternalStore } from "react";
import { keep, kept } from "../ui";

/** One level: each layer's scale. */
export type Sizes = { level: number; body: number; chat: number; ui: number };

// Body in fifteenths (15px words on 13..20px), the others in sixteenths (4px spacing on halves
// and quarters of a pixel). As styles.css's [data-size] rules.
const TABLE: [level: number, body: number, chat: number, ui: number][] = [
  [-3, 13 / 15, 14 / 16, 15 / 16],
  [-2, 13 / 15, 15 / 16, 1],
  [-1, 14 / 15, 1, 1],
  [0, 1, 1, 1],
  [1, 16 / 15, 1, 1],
  [2, 17 / 15, 1, 1],
  [3, 17 / 15, 17 / 16, 1],
  [4, 17 / 15, 17 / 16, 17 / 16],
  [5, 18 / 15, 17 / 16, 17 / 16],
  [6, 19 / 15, 18 / 16, 17 / 16],
  [7, 19 / 15, 18 / 16, 18 / 16],
  [8, 20 / 15, 19 / 16, 18 / 16],
];
export const LEVELS: readonly Sizes[] = TABLE.map(([level, body, chat, ui]) => ({ level, body, chat, ui }));
export const MIN_LEVEL = LEVELS[0]!.level;
export const MAX_LEVEL = LEVELS.at(-1)!.level;

const KEY = "ui-size";
// The two sizes set apart before (0.2.113): let go, back to the page's own.
for (const k of ["chat-size-px:sender", "chat-size-px:body"]) if (kept(k) !== null) keep(k, null);

const at = (n: number) => LEVELS.find((s) => s.level === n);
let sizes = at(Number(kept(KEY) ?? 0)) ?? at(0)!;
const listeners = new Set<() => void>();
const subscribe = (fn: () => void) => (listeners.add(fn), () => void listeners.delete(fn));

/** The level on the root (styles.css [data-size]): at start (main.tsx) and at each change. */
export function applyChatSizes() {
  const root = document.documentElement;
  if (sizes.level) root.dataset.size = String(sizes.level);
  else delete root.dataset.size;
}

/** Chooses level n and keeps it (level 0: nothing kept); one out of the table is not taken. */
export function setChatLevel(n: number) {
  const next = at(n);
  if (!next || next === sizes) return;
  sizes = next;
  keep(KEY, n ? String(n) : null);
  applyChatSizes();
  for (const fn of listeners) fn();
}

/** The level's scales, one object a level (what measured heights are kept against). */
export const useChatSizes = () => useSyncExternalStore(subscribe, () => sizes);
/** The words' line, px: 23 at level 0 (styles.css .chat-body-text, rounded alike). */
export const chatBodyLine = (s: Sizes) => Math.round(23 * s.body);
/** A sender's face, px: 28 at level 0. */
export const useChatFace = () => Math.round(28 * useChatSizes().chat);
/** An agent's logo in a face that size: 16 in 28. */
export const chatLogoSize = (face: number) => Math.round(face * 0.57);
/** n px at a layer's scale, rounded: what JS sizes (a face, a logo) in step with the classes
 *  around it. The conversation's at "chat", the sidebar's and the bars' at "ui". */
export function usePx(layer: "chat" | "ui") {
  const k = useChatSizes()[layer];
  return (n: number) => Math.round(n * k);
}
