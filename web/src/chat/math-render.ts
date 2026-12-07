// The math renderer, a chunk of its own (mathload.ts): Temml, LaTeX to MathML, which the browser
// draws in a math face of our own, Noto Sans Math (OpenType MATH: big operators, stretchy
// brackets, script placement; sans as the words are; many systems, Android's among them, have
// none), fetched with the renderer and loaded, with Temml's small face for primes and script
// letters, before the renderer is told ready: the first formula is drawn in it, nothing moves
// after. Its colour is the words', its size theirs (chat/size.ts). docs/channels.md "公式".
import mathFace from "@fontsource/noto-sans-math/files/noto-sans-math-latin-400-normal.woff2?url";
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

/** The family math.css draws math in. */
const FAMILY = "Iridium Math";

/** Resolves once the math faces are loaded (ours, Temml's own for primes and \mathscr), or after
 *  a while: a face that fails leaves the system's. */
export async function ready() {
  const fonts = typeof document !== "undefined" ? document.fonts : undefined;
  if (!fonts?.load || typeof FontFace === "undefined") return;
  const face = new FontFace(FAMILY, `url(${mathFace}) format("woff2")`);
  fonts.add(face);
  await Promise.race([Promise.all([face.load(), fonts.load("16px Temml", "\u2032")]).catch(() => {}), new Promise((r) => setTimeout(r, 4_000))]);
}
