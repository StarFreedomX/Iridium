// Markdown's core as the page draws it (Streamdown, with the CJK fixes): the look (prose-ir,
// styles.css), tables, the code block's frame and copy key, links only to http(s). The chat's
// Markdown (chat/markdown.tsx) is this with its heavy parts on top: math, diagrams, code in its
// language's colours, file links, @names and message numbers.
import { cjk } from "@streamdown/cjk";
import { Check, Copy } from "lucide-react";
import { isValidElement, useState, type ComponentProps, type CSSProperties, type ReactNode } from "react";
import { defaultComponents, defaultRemarkPlugins, type ExtraProps, type StreamdownProps } from "streamdown";
import type { Root } from "hast";
import type { Plugin } from "unified";

/** The copy key's words: copy, and copied. */
export type CodeWords = { copy: string; copied: string };
/** Copies a code block's words, then says so. */
export type CopyCode = (text: string, done: () => void) => void;

/** A table cell's least width, em of its type (kumo, 2026-12-01: on a phone a column squeezed to
 *  one letter a line): as wide as its words, a CJK letter 1em and another 0.75em (a wide fallback face too), up to CELL_MIN,
 *  so a short cell is never broken and a long one wraps no narrower; the table scrolls across
 *  where they do not fit. Its padding (styles.css) added. */
const CELL_MIN = 9;
const CJK = /[ᄀ-ᇿ⺀-꓏가-힣豈-﫿︰-﹏＀-｠￠-￦]/;
export function cellMin(text: string): string {
  let w = 0;
  for (const c of text) if ((w += CJK.test(c) ? 1 : 0.75) >= CELL_MIN) break;
  return `calc(${Math.min(w, CELL_MIN).toFixed(2)}em + 20px)`;
}

/** How many digits an ordered list's last number has: its numbers' room (styles.css). */
function digitsOf({ start = 1, node }: ComponentProps<"ol"> & ExtraProps): number {
  const items = node?.children.filter((c) => c.type === "element" && c.tagName === "li").length ?? 1;
  return String(start + items - 1).length;
}

/** The words of a node's children. */
export function textOf(n: ReactNode): string {
  if (typeof n === "string" || typeof n === "number") return String(n);
  if (Array.isArray(n)) return n.map(textOf).join("");
  if (isValidElement<{ children?: ReactNode }>(n)) return textOf(n.props.children);
  return "";
}

/** A code block's text and language, as Streamdown gives its code. */
export function codeOf({ className, children }: ComponentProps<"code">): { code: string; lang?: string } {
  return { code: String(children ?? "").replace(/\n$/, ""), lang: /language-(\S+)/.exec(className ?? "")?.[1] };
}

/** A code block as words: in the frame, the key clear of them. */
export function CodeText({ children }: { children: ReactNode }) {
  return (
    <pre className="overflow-x-auto py-2.5 pr-10 pl-3 whitespace-pre">
      <code>{children}</code>
    </pre>
  );
}

/** A code block's frame: a line at its left, a copy key at its top right (the language its tip);
 *  copy says done once the words are copied. */
export function CodeFrame({ code, lang, words, copy, children }: { code: string; lang?: string; words: CodeWords; copy: CopyCode; children: ReactNode }) {
  const [copied, setCopied] = useState(false);
  return (
    <div className="group/code relative my-1 shadow-[inset_1px_0_0_var(--edge)]">
      <button
        type="button"
        aria-label={copied ? words.copied : words.copy}
        title={lang}
        onClick={() => copy(code, () => (setCopied(true), setTimeout(() => setCopied(false), 1500)))}
        className="g-press absolute top-1 right-1 z-10 grid size-7 place-items-center rounded-sm text-ink-3 opacity-0 transition-opacity group-hover/code:opacity-100 hover:g-picked hover:text-ink focus-visible:opacity-100 pointer-coarse:opacity-100"
      >
        {copied ? <Check size={14} /> : <Copy size={14} />}
      </button>
      {/* Its words clear of the key: a one-line block was written under it (the user, 2026-11-08).
          The language is the key's tip, not a label over the words. */}
      {children}
    </div>
  );
}

type Code = (p: ComponentProps<"code"> & ExtraProps) => ReactNode;

/** As the last of a processor's plugins: what a text whole was read as is kept, and given again as it
 *  is drawn again. A channel opened draws each of its messages anew, and reading them was a quarter
 *  of all that allocated. Up to READ letters, the one drawn longest ago going first. What is drawn from it
 *  is changed by Streamdown once (its links, what is not allowed taken out), the same every time. */
const READ = 200_000;
export const readOnce: Plugin<[], Root> = function () {
  const kept = new Map<string, Root>(), parse = this.parser!;
  let long = 0;
  this.parser = (text, file) => (kept.has(text) ? { type: "root", children: [] } : parse(text, file));
  return (tree, file) => {
    const text = String(file), was = kept.get(text);
    kept.delete(text);
    kept.set(text, was ?? tree);
    if (!was) long += text.length;
    for (const k of kept.keys()) {
      if (long <= READ || k === text) break;
      kept.delete(k);
      long -= k.length;
    }
    return was ?? tree;
  };
};
/** A list of plugins the same each time: a text drawn by it is not drawn anew (Streamdown's memo). */
export const WHOLE: Pick<StreamdownProps, "mode" | "rehypePlugins"> = { mode: "static", rehypePlugins: [readOnce] };

/** Streamdown's options for the page's look; code: how a code block (data-block) and inline code
 *  are drawn. */
export function markdownBase(code: Code): Partial<StreamdownProps> {
  return {
    plugins: { cjk },
    controls: false,
    components: {
      code,
      ol: (p) => <defaultComponents.ol {...p} style={{ ...p.style, "--digits": digitsOf(p) } as CSSProperties} />,
      th: (p) => <defaultComponents.th {...p} style={{ ...p.style, minWidth: cellMin(textOf(p.children)) }} />,
      td: (p) => <defaultComponents.td {...p} style={{ ...p.style, minWidth: cellMin(textOf(p.children)) }} />,
    },
    lineNumbers: false,
    linkSafety: { enabled: false },
    className: "prose-ir min-w-0",
    remarkPlugins: Object.values(defaultRemarkPlugins),
    // A $$ still being written stays words, not math.
    remend: { katex: false },
    rehypePlugins: [],
    tableMaxHeight: 0,
    allowElement: (e) => e.tagName !== "a" || /^https?:/i.test(String(e.properties.href ?? "")),
    unwrapDisallowed: true,
  };
}
