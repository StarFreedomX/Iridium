// Math in an agent's words (docs/channels.md "公式"): read by math-syntax.ts, drawn by math-render.ts
// (Temml, fetched by mathload.ts). Till the renderer has come, the math shows as written; math it
// cannot draw shows as written in code's look, with no error of its own. Copied words, from a
// selection or 选择文字, have each math as its source (data-tex: copytext.ts).
import { useSyncExternalStore } from "react";
import type { MathMode } from "./math-syntax";
import { mathNow, onMath, wantMath } from "./mathload";

/** tex drawn as mode; source: it as written, delimiters and all. */
export function MathTex({ tex, mode, source }: { tex: string; mode: MathMode; source: string }) {
  const r = useSyncExternalStore(onMath, mathNow, mathNow);
  if (!r) {
    wantMath();
    return mode === "block" ? <div className="whitespace-pre-wrap">{source}</div> : <>{source}</>;
  }
  const html = r.render(tex, mode);
  if (html === null)
    return mode === "block" ? (
      <pre className="overflow-x-auto shadow-[inset_1px_0_0_var(--edge)] px-3 py-2.5 whitespace-pre" data-math-bad="">
        <code>{source}</code>
      </pre>
    ) : (
      <code data-math-bad="">{source}</code>
    );
  return mode === "block" ? (
    <div className="ir-math-block" data-tex={source} dangerouslySetInnerHTML={{ __html: html }} />
  ) : (
    <span className="ir-math" data-tex={source} dangerouslySetInnerHTML={{ __html: html }} />
  );
}
