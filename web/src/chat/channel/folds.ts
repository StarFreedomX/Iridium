// How long words fold: nothing in a channel folds of itself (kumo, 2026-12-07: 去掉自动折叠), a
// message's menu folds it (foldstate.ts); folded, its first lines show (longwords.tsx).

/** Words fold when they draw more than FOLD_AT lines (kumo, 2026-12-01: 6 lines of text folded
 *  two sentences); folded, the first FOLD_SHOW show. linesOf: the lines of their text, taken for
 *  the lines drawn where nothing is laid out. */
export const FOLD_AT = 8;
export const FOLD_SHOW = 3;
export const linesOf = (text: string) => text.replace(/\s+$/, "").split("\n").length;
