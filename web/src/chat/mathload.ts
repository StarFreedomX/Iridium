// The math renderer (math-render.ts: Temml and its style), a chunk of its own fetched only once math
// is seen: in a message as it comes (channel/lib.ts msgOf), before its row is drawn, or in words
// drawn (math.tsx). This browser keeps that it has seen math, and then fetches it as the page
// starts, so a conversation with math is drawn with it from its first frame. Till it comes, the
// math shows as written (docs/channels.md "公式").
import { keep, kept } from "../ui";

type Renderer = typeof import("./math-render");

let renderer: Renderer | undefined;
let loading: Promise<Renderer> | undefined;
const listeners = new Set<() => void>();
const SEEN = "math-seen";

/** Text that may hold math, roughly as math-syntax.ts reads it (code not told apart): enough to
 *  fetch the renderer ahead, which is all it does. */
const MAYBE = /\$\$\s*[^\s$][^$]*\$\$|\\\(\s*\S[\s\S]*?\\\)|\\\[\s*\S[\s\S]*?\\\]|(?<![\w$\\])\$[^\s$](?:[^$\n]*[^\s$\\])?\$(?![\w${(])/;
export const mayHaveMath = (text: string) => (text.includes("$") || text.includes("\\")) && MAYBE.test(text);

/** Fetches the renderer, once (again after a failure). */
export function loadMath(): Promise<Renderer> {
  return (loading ??= import("./math-render").then(
    async (r) => {
      await r.ready();
      renderer = r;
      keep(SEEN, "1");
      for (const fn of listeners) fn();
      return r;
    },
    (e: unknown) => {
      loading = undefined;
      throw e;
    },
  ));
}

/** Fetches the renderer now: math is to be drawn. */
export function wantMath() {
  if (!loading) void loadMath().catch(() => {});
}

/** Fetches the renderer if text may hold math. */
export function seeMath(text: string) {
  if (!loading && mayHaveMath(text)) wantMath();
}

/** The renderer, once it has come. */
export const mathNow = () => renderer;
export function onMath(fn: () => void) {
  listeners.add(fn);
  return () => void listeners.delete(fn);
}

if (typeof window !== "undefined" && kept(SEEN)) wantMath();
