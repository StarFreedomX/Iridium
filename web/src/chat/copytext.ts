// The words of a selection in a conversation, as copied (kumo, 2026-12-08: a selection across code,
// math, a mention, a link, a file, a work line or a quote sometimes copied nothing). Read from the
// page itself, not from the browser's serializer, whatever is in the way: each element gives its
// plain words (math its source, data-tex; what may not be chosen, a work line marked data-copy
// aside, nothing; what is hidden, folded or for the eyes alone, nothing), blocks on lines of their
// own, a paragraph apart by an empty line, a table's cells by tabs. The window's copy of a selection
// in a conversation puts these on the clipboard (text/plain, and the part itself as text/html, math
// as its source); 选择文字 (picktext.tsx) copies its range the same way.

/** What has no words to copy, ever. */
const NEVER = 'svg, script, style, template, noscript, input, textarea, select, img, video, audio, canvas, iframe, [aria-hidden="true"], [inert], [hidden], .sr-only';
/** Where a selection is copied this way: a conversation, a message, an agent's words. */
const SCOPE = '[role="log"], [data-said], .prose-ir';

const BLOCK = new Set(["block", "flex", "grid", "list-item", "table", "flow-root", "table-caption", "table-row-group", "table-header-group", "table-footer-group"]);
/** What a part of the HTML copied leaves out. */
const DROP = 'svg, script, style, template, noscript, [aria-hidden="true"], [inert], [hidden], .sr-only';

type Opts = {
  /** What gives no words besides (选择文字: a sender's name, keys, what may not be chosen there). */
  skip?: string;
};

const styleOf = (el: Element) => (typeof getComputedStyle === "function" ? getComputedStyle(el) : null);
/** How el is laid out (a cell is one where no style says: tests' page). */
const displayOf = (el: Element, s: CSSStyleDeclaration | null) => s?.display || (el.tagName === "TD" || el.tagName === "TH" ? "table-cell" : "inline");
const unselectable = (el: Element, s: CSSStyleDeclaration | null) => {
  const st = s as (CSSStyleDeclaration & { webkitUserSelect?: string }) | null;
  return st?.userSelect === "none" || st?.webkitUserSelect === "none" || el.classList.contains("select-none");
};
const keepsSpaces = (el: Element | null, s: CSSStyleDeclaration | null) => {
  const ws = s?.whiteSpace ?? "";
  return /^(pre|pre-wrap|break-spaces|pre-line)$/.test(ws) || !!el?.closest("pre, textarea");
};

/** The plain words of r: as the browser would copy them, each part's own way (above). */
export function plainText(r: Range, o: Opts = {}): string {
  if (r.collapsed) return "";
  // Bits of words and breaks between them (a break: how many newlines at least).
  const out: (string | number)[] = [];
  const brk = (n: number) => {
    const last = out.at(-1);
    if (typeof last === "number") out[out.length - 1] = Math.max(last, n);
    else out.push(n);
  };
  const said = (s: string) => s && out.push(s);
  const tail = () => {
    for (let i = out.length - 1; i >= 0; i--) {
      const x = out[i]!;
      if (typeof x === "number") return "\n";
      if (x) return x.at(-1)!;
    }
    return "\n";
  };
  const text = (n: Text, keep: boolean) => {
    let s = n.data;
    const end = n === r.endContainer ? r.endOffset : s.length;
    const start = n === r.startContainer ? r.startOffset : 0;
    s = s.slice(start, end);
    if (!s) return;
    if (keep) return said(s.replace(/\r\n?/g, "\n"));
    s = s.replace(/[\t\n\r ]+/g, " ");
    // A space at a line's start, or after one, is none.
    if (s.startsWith(" ") && /[\s]/.test(tail())) s = s.slice(1);
    said(s);
  };
  // inRow: an item of a row (a flex's, a grid's), laid out as a block but beside the others.
  const walk = (node: Node, inCopy: boolean, inRow = false) => {
    if (node.nodeType === Node.TEXT_NODE) {
      if (!r.intersectsNode(node)) return;
      const el = node.parentElement;
      return text(node as Text, keepsSpaces(el, el && styleOf(el)));
    }
    if (!(node instanceof Element) || !r.intersectsNode(node)) return;
    if (node.matches(NEVER) || (o.skip && node.matches(o.skip))) return;
    const s = styleOf(node);
    // Not seen: none, hidden, or wholly clear (a time shown only under the pointer).
    if (s?.display === "none" || s?.visibility === "hidden" || s?.opacity === "0") return;
    const copies = inCopy || node.hasAttribute("data-copy");
    if (!copies && unselectable(node, s)) return;
    if (node.tagName === "BR") return said("\n");
    const d = displayOf(node, s);
    const block = !inRow && BLOCK.has(d);
    const para = node.tagName === "P" || /^H[1-6]$/.test(node.tagName) || node.tagName === "BLOCKQUOTE" || node.tagName === "PRE" || node.tagName === "TABLE";
    if (block) brk(para ? 2 : 1);
    else if (d === "table-row") brk(1);
    else if (d === "table-cell" && node.previousElementSibling && r.intersectsNode(node.previousElementSibling)) said("\t");
    // Math, its source, whole (a part of one is all of it).
    const tex = node.getAttribute("data-tex");
    if (tex !== null) said(tex);
    else {
      // Laid out in a row (a flex's, a grid's items): apart by a space, as they are seen.
      const row = /^(inline-)?(flex|grid)$/.test(d) && !(s?.flexDirection ?? "").startsWith("column");
      let any = false;
      for (const c of node.childNodes) {
        if (row && any && c instanceof Element && r.intersectsNode(c) && !/\s$/.test(tail())) said(" ");
        const was = out.length;
        walk(c, copies, row);
        if (out.length !== was) any = true;
      }
    }
    if (block) brk(para ? 2 : 1);
    else if (d === "table-row") brk(1);
  };
  // From the element the range is in; in math, the math's.
  const common = r.commonAncestorContainer;
  const at = common instanceof Element ? common : common.parentElement;
  const root = at?.closest("[data-tex]") ?? common;
  walk(root, !!at?.closest("[data-copy]"));
  // Breaks as newlines, none at either end; spaces at a line's end dropped.
  let s = "";
  for (let i = 0; i < out.length; i++) {
    const x = out[i]!;
    if (typeof x === "string") s += x;
    else if (s && i < out.length - 1) s = s.replace(/[ \t]+$/, "") + "\n".repeat(x);
  }
  return s.replace(/^\n+|\s+$/g, "");
}

/** The part of the page r holds as HTML, with what gives no words left out and math as its source. */
export function htmlOf(r: Range, o: Opts = {}): string {
  const box = document.createElement("div");
  box.append(r.cloneContents());
  for (const el of box.querySelectorAll("[data-tex]")) el.replaceWith(el.getAttribute("data-tex") ?? "");
  for (const el of box.querySelectorAll(DROP + (o.skip ? `, ${o.skip}` : ""))) el.remove();
  return box.innerHTML;
}

/** Whether the selection is one copied this way: in a conversation, not in a field. */
function ours(sel: Selection | null): Range | null {
  if (!sel || sel.isCollapsed || !sel.rangeCount) return null;
  if (document.activeElement?.closest("input, textarea, [contenteditable]:not([contenteditable=false])")) return null;
  const r = sel.getRangeAt(0);
  const c = r.commonAncestorContainer;
  const el = c instanceof Element ? c : c.parentElement;
  return el?.closest(SCOPE) ? r : null;
}

/** The window's copy of a selection in a conversation: its words read as above; with none
 *  read, the browser's own. After the page's other copies (on the document: a forward's). */
export function onCopy(e: ClipboardEvent) {
  if (e.defaultPrevented || !e.clipboardData) return;
  const r = ours(getSelection());
  if (!r) return;
  const text = plainText(r);
  if (!text) return;
  e.clipboardData.setData("text/plain", text);
  e.clipboardData.setData("text/html", htmlOf(r));
  e.preventDefault();
}

if (typeof window !== "undefined") window.addEventListener("copy", onCopy);
