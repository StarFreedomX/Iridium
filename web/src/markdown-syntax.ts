// The merging of a Markdown reader's syntax extensions (micromark-util-combine-extensions), each
// list merged once (vite.config.ts puts this in its place). micromark merges its own with GFM's, the
// CJK fixes' and the math's anew at each text it reads, some hundred lists of a few hundred
// constructs: for the block being written, read again at each of its steps on the screen, that was
// two fifths of all that reading allocated. What is merged is only read after.
import { combineExtensions as merge, combineHtmlExtensions } from "../node_modules/micromark-util-combine-extensions/index.js";

type Merged = ReturnType<typeof merge>;
type Extensions = Parameters<typeof merge>[0];
/** The lists merged, a step for each extension of one. */
type Step = { next: WeakMap<object, Step>; merged?: Merged };
const step = (): Step => ({ next: new WeakMap() });
const first = step();

export function combineExtensions(extensions: Extensions): Merged {
  let at = first;
  for (const x of extensions) {
    let to = at.next.get(x);
    if (!to) at.next.set(x, (to = step()));
    at = to;
  }
  return (at.merged ??= merge(extensions));
}
export { combineHtmlExtensions };
