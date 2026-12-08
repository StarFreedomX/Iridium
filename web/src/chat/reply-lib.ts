// Answering a message without its menu (kumo, 2026-12-03), pure for tests: a double click on the
// empty place beside its words (on them, a word is chosen as ever; kumo, 2026-12-08: a mouse's
// alone, not moved between its clicks, nowhere in the words' own blocks, and only when it chose no
// words), and, in the phone's layout, a swipe to the left (it follows the finger, the 引用 mark shown at its right; past FIRE, let go,
// it springs back and is quoted, the composer's keyboard up). A finger moving up or down scrolls as
// ever: which way it goes is decided after SLOP px.

/** What a double click there is no answer on: keys, links, fields, pictures, code. */
export const NOT_BESIDE = 'button, a, input, textarea, select, img, video, audio, pre, table, [role="button"], [contenteditable], [data-nopick]';

/** What is the words' own, a double click in it no answer even off a letter: a text's flow (an
 *  agent's Markdown, a bubble's words and the bubble), code, math, a fold's head. */
const WORDS = '.prose-ir, .chat-body-text, [data-words], [data-bubble-bg], code, kbd, samp, math, [data-tex], label, summary, [role="link"]';

/** Whether el, up to within (the message's box), is in its words: in what WORDS names, or in a
 *  block or line holding letters of its own (beside a short line, past its end, is still it). */
export function inWords(el: Element, within: Element | null): boolean {
  for (let x: Element | null = el; x && x !== within; x = x.parentElement) {
    if (x.matches(WORDS)) return true;
    for (const n of x.childNodes) if (n.nodeType === Node.TEXT_NODE && /\S/.test(n.textContent ?? "")) return true;
  }
  return false;
}

/** How far a mouse may move between a double click's presses, px: further, no answer. */
export const STILL = 4;

/** Whether a double click quotes: quick quote on (quickquote.ts), a mouse's (a finger's double tap
 *  is the page's zoom or its words), on blank (not a key, link, code, not in the words), not moved
 *  from its first press, and no words chosen by it. */
export function doubleQuotes(o: { on: boolean; mouse: boolean; blank: boolean; moved: number; chose: boolean }): boolean {
  return o.on && o.mouse && o.blank && o.moved <= STILL && !o.chose;
}

type Box = { left: number; right: number; top: number; bottom: number };

/** Whether a double click at (x, y) is beside the words, not on them: not on a key (onKey), nor
 *  within slop px of a box of its words. */
export function besideWords(onKey: boolean, words: readonly Box[], x: number, y: number, slop = 2): boolean {
  return !onKey && !words.some((b) => x >= b.left - slop && x <= b.right + slop && y >= b.top - slop && y <= b.bottom + slop);
}

/** How far a finger goes before which way is decided, px. */
export const SLOP = 8;
/** How far left a message is swiped to be quoted, px. */
export const FIRE = 56;
/** How far it goes at most, px. */
export const MAX = 96;

/** Which way a finger moved (dx, dy from where it went down): none yet within slop; "swipe": left,
 *  more across than up or down; "other": anything else (a scroll, a swipe right), not ours. */
export function swipeWay(dx: number, dy: number, slop = SLOP): "swipe" | "other" | null {
  if (Math.hypot(dx, dy) < slop) return null;
  return dx < 0 && Math.abs(dx) > Math.abs(dy) * 1.2 ? "swipe" : "other";
}

/** Where the message is (px, 0 or less) with the finger dx across: with it up to FIRE, then at
 *  less than half its pace, at most MAX; never right. */
export function swipeShift(dx: number): number {
  const d = Math.max(0, -dx);
  return -Math.min(MAX, d <= FIRE ? d : FIRE + (d - FIRE) * 0.4);
}

/** Whether a swipe let go dx across quotes the message. */
export const swipeFires = (dx: number) => -dx >= FIRE;
