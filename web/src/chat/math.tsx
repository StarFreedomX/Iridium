// Math in an agent's words (docs/channels.md "公式"): read by math-syntax.ts, drawn by math-render.ts
// (Temml, fetched by mathload.ts). Till the renderer has come, the math shows as written; math it
// cannot draw shows as written in code's look, with no error of its own. Copied words, from a
// selection or 选择文字, have each math as its source (data-tex).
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

const mathOf = (n: Node) => (n instanceof Element ? n : n.parentElement)?.closest<HTMLElement>("[data-tex]") ?? null;

/** Widens r over the math it starts or ends in: a part of one is all of it. */
export function widenToMath(r: Range) {
  const a = mathOf(r.startContainer);
  const b = mathOf(r.endContainer);
  if (a) r.setStartBefore(a);
  if (b) r.setEndAfter(b);
}

/** The math elements r holds some of. */
function mathIn(r: Range): HTMLElement[] {
  const root = r.commonAncestorContainer;
  const scope = root instanceof Element ? root : root.parentElement;
  if (!scope) return [];
  const own = mathOf(scope);
  return own ? [own] : [...scope.querySelectorAll<HTMLElement>("[data-tex]")].filter((m) => r.intersectsNode(m));
}

/** read() with each math r holds showing its source instead, back as it was right after, in the
 *  same turn (nothing is drawn between). The elements stay where they are, so no range moves. */
export function withTex<T>(r: Range, read: () => T): T {
  widenToMath(r);
  const maths = mathIn(r);
  if (!maths.length) return read();
  const put = maths.map((m) => {
    const hidden = [...m.children] as HTMLElement[];
    for (const c of hidden) c.style.display = "none";
    const s = document.createElement("span");
    s.style.whiteSpace = "pre-wrap";
    s.textContent = m.dataset.tex ?? "";
    m.append(s);
    return () => {
      s.remove();
      for (const c of hidden) c.style.removeProperty("display");
    };
  });
  try {
    return read();
  } finally {
    for (const undo of put) undo();
  }
}

/** The browser's own copy of a selection holding math: its words with the math's source. After
 *  the page's other copies (on the document), which come first. */
function onCopy(e: ClipboardEvent) {
  if (e.defaultPrevented || !e.clipboardData) return;
  const sel = getSelection();
  if (!sel || sel.isCollapsed || !sel.rangeCount) return;
  const r = sel.getRangeAt(0);
  if (!mathOf(r.startContainer) && !mathOf(r.endContainer) && !mathIn(r).length) return;
  e.clipboardData.setData("text/plain", withTex(r, () => sel.toString()));
  e.preventDefault();
}
if (typeof window !== "undefined") window.addEventListener("copy", onCopy);
