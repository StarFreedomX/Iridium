// The math renderer, a chunk of its own (mathload.ts): Temml, LaTeX to MathML, which the browser
// draws itself in the system's math face (no fonts fetched but Temml's small one for primes and
// script letters, loaded before the renderer is told ready, so nothing moves as it comes). Its
// colour is the words', its size theirs (chat/size.ts). docs/channels.md "公式".
import temml from "temml";
import "temml/dist/Temml-Local.css";
import "./math.css";
import type { MathMode } from "./math-syntax";

/** The longest math drawn; longer stays as written. */
const MAX = 16_000;
const KEEP = 1_000;
const drawn = new Map<string, string | null>();

/** The MathML of tex, or null where it cannot be drawn (it shows as written then). Kept by mode
 *  and source, at most KEEP, the oldest go first. */
export function render(tex: string, mode: MathMode): string | null {
  const key = mode + "\0" + tex;
  const had = drawn.get(key);
  if (had !== undefined) return had;
  let out: string | null = null;
  if (tex.length <= MAX) {
    try {
      out = temml.renderToString(mode === "display" ? `\\displaystyle ${tex}` : tex, {
        displayMode: mode === "block",
        annotate: true,
        throwOnError: true,
        trust: false,
        macros: {}, // its own each time: \gdef in one message is not another's
        maxSize: [20, 20],
        maxExpand: 200,
      });
    } catch {
      out = null;
    }
  }
  drawn.set(key, out);
  if (drawn.size > KEEP) drawn.delete(drawn.keys().next().value!);
  return out;
}

/** Resolves once Temml's own face (primes, \mathscr) is loaded, or after a while. */
export async function ready() {
  const fonts = typeof document !== "undefined" ? document.fonts : undefined;
  if (!fonts?.load) return;
  await Promise.race([fonts.load("16px Temml", "′").catch(() => {}), new Promise((r) => setTimeout(r, 1_500))]);
}
