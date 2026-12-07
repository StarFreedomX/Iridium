// LaTeX math in an agent's words (chat/math-syntax.ts, math-render.ts, math.tsx): what is read as
// math and what is not (prices, shell, code, escapes), math drawn as MathML in its message, math
// that cannot be drawn shown as written in code's look, and copied words with the math's source.
import { act } from "react";
import { createRoot } from "react-dom/client";
import remarkParse from "remark-parse";
import { defaultRemarkPlugins } from "streamdown";
import { unified } from "unified";
import { afterEach, describe, expect, test } from "vitest";
import { remarkMath, type MathMode } from "../src/chat/math-syntax";
import { loadMath, mathNow, mayHaveMath } from "../src/chat/mathload";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

type MdNode = { type: string; mode?: MathMode; value?: string; children?: MdNode[] };
const parser = unified().use(remarkParse).use(Object.values(defaultRemarkPlugins)).use(remarkMath);

/** The math in md, [mode, tex] each, in order. */
function mathIn(md: string): [MathMode, string][] {
  const out: [MathMode, string][] = [];
  const walk = (n: MdNode) => {
    if (n.type === "irMath") out.push([n.mode!, n.value!]);
    n.children?.forEach(walk);
  };
  walk(parser.runSync(parser.parse(md)) as MdNode);
  return out;
}
/** The words of md as the parser has them (math left out). */
function wordsOf(md: string): string {
  const walk = (n: MdNode): string => (n.type === "irMath" ? "" : (n.value ?? "") + (n.children ?? []).map(walk).join(""));
  return walk(parser.runSync(parser.parse(md)) as MdNode);
}

describe("read as math", () => {
  test.each([
    ["$\\text{TREE}(3)$", "\\text{TREE}(3)"],
    ["$G_{64}$", "G_{64}"],
    ["$g_1 = 3 \\uparrow\\uparrow\\uparrow\\uparrow 3$", "g_1 = 3 \\uparrow\\uparrow\\uparrow\\uparrow 3"],
    ["$\\text{tree}(1)=2,\\; \\text{tree}(2)=5$", "\\text{tree}(1)=2,\\; \\text{tree}(2)=5"],
    ["$f_\\alpha(n)$", "f_\\alpha(n)"],
    ["$2^{2^{\\cdot^{\\cdot^{2}}}}$", "2^{2^{\\cdot^{\\cdot^{2}}}}"],
    ["$x$", "x"],
    ["$a_1 b_1 * c_2$", "a_1 b_1 * c_2"],
    ["$a\\$b$", "a\\$b"],
    ["$\\{x\\}$", "\\{x\\}"],
    ["\\(x+1\\)", "x+1"],
    ["\\(\\frac{a}{b}\\)", "\\frac{a}{b}"],
  ])("%s, in a line", (md, tex) => {
    expect(mathIn(`So ${md}, then.`)).toEqual([["inline", tex]]);
  });

  test("among CJK words, and more than one in a line", () => {
    expect(mathIn("设$x$为整数，且$y_1$也是")).toEqual([["inline", "x"], ["inline", "y_1"]]);
    expect(mathIn("$a$ and $b$")).toEqual([["inline", "a"], ["inline", "b"]]);
    expect(mathIn("$x$, $y$.")).toEqual([["inline", "x"], ["inline", "y"]]);
    expect(mathIn("长度 $\\text{长度} = 5$ 米")).toEqual([["inline", "\\text{长度} = 5"]]);
  });

  test("$$…$$ among words is in display style; on its own lines a block", () => {
    expect(mathIn("so $$\\sum_i i$$ holds")).toEqual([["display", "\\sum_i i"]]);
    expect(mathIn("$$\nx^2 + 1\n$$")).toEqual([["block", "x^2 + 1"]]);
    expect(mathIn("$$ E = mc^2 $$")).toEqual([["block", "E = mc^2"]]);
    expect(mathIn("$$\\begin{aligned}\na &= b \\\\\n- c &= d\n\\end{aligned}$$")).toEqual([["block", "\\begin{aligned}\na &= b \\\\\n- c &= d\n\\end{aligned}"]]);
    expect(mathIn("\\[\n\\int_0^1 x\\,dx\n\\]")).toEqual([["block", "\\int_0^1 x\\,dx"]]);
    expect(mathIn("\\[ a^2 \\]")).toEqual([["block", "a^2"]]);
  });

  test("a block right after a paragraph's line, in a list, in a quote", () => {
    const md = "The sum:\n$$\n\\sum_{i=1}^n i\n$$\nand after.";
    expect(mathIn(md)).toEqual([["block", "\\sum_{i=1}^n i"]]);
    expect(wordsOf(md)).toContain("The sum:");
    expect(wordsOf(md)).toContain("and after.");
    expect(mathIn("- $x$\n- item\n\n  $$\n  y\n  $$")).toEqual([["inline", "x"], ["block", "y"]]);
    expect(mathIn("> $$\n> y = 1\n> $$")).toEqual([["block", "y = 1"]]);
  });

  test("\\\\[2pt] in a block is TeX's, two $$ in a line are two in display style", () => {
    expect(mathIn("\\[\na \\\\[2pt] b\n\\]")).toEqual([["block", "a \\\\[2pt] b"]]);
    expect(mathIn("$$a$$ b $$c$$")).toEqual([["display", "a"], ["display", "c"]]);
  });

  test("a line of a block starting as a list would is still the math's", () => {
    expect(mathIn("$$\na\n- b\n# c\n$$")).toEqual([["block", "a\n- b\n# c"]]);
  });
});

describe("not math", () => {
  test.each([
    "$5 and $10",
    "It costs $5, or $10 with tax.",
    "$3.50/$4.00",
    "$5,$6",
    "between $3-$5 a day",
    "US$5 or US$6",
    "花了$5，省了$",
    "set $HOME first",
    "echo $PATH",
    "$PATH:$HOME",
    "${var}",
    "${a}/${b}",
    "$(a)$(b)",
    "cp $SRC $DST",
    "$ x$",
    "$x $",
    "$x$1",
    "$x$y",
    "$a $b",
    "$$$x$$$",
    "$$ $$",
    "\\$x\\$",
    "\\[1\\] and \\[2\\]",
    "`$x$` and `\\(y\\)`",
    "```\n$x$\n$$\ny\n$$\n```",
    "    $x$ indented code",
    "$$\nnever closed",
    "$$\nx\n\ny\n$$",
    "\\(",
    "\\(\\)",
  ])("%s", (md) => {
    expect(mathIn(md)).toEqual([]);
  });

  test("an escaped dollar is a dollar", () => {
    expect(wordsOf("\\$x\\$")).toBe("$x$");
    expect(wordsOf("pay \\$5")).toBe("pay $5");
  });

  test("an unclosed $$ leaves the words as written", () => {
    expect(wordsOf("$$\nnever closed")).toBe("$$\nnever closed");
  });
});

test("the renderer is fetched ahead for words that may hold math", () => {
  expect(mayHaveMath("so $G_{64}$")).toBe(true);
  expect(mayHaveMath("$$\nx\n$$")).toBe(true);
  expect(mayHaveMath("\\(x\\)")).toBe(true);
  expect(mayHaveMath("$5 and $10")).toBe(false);
  expect(mayHaveMath("echo $PATH:$HOME")).toBe(false);
  expect(mayHaveMath("${a}/${b}")).toBe(false);
  expect(mayHaveMath("plain words")).toBe(false);
});

describe("drawn", () => {
  const roots: ReturnType<typeof createRoot>[] = [];
  afterEach(() => {
    for (const r of roots.splice(0)) act(() => r.unmount());
    document.body.innerHTML = "";
  });
  async function draw(text: string) {
    const { Markdown } = await import("../src/chat/markdown");
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    roots.push(root);
    await act(async () => root.render(<Markdown text={text} />));
    return host;
  }

  test("as written till the renderer comes, then as MathML with its source kept", async () => {
    expect(mathNow()).toBeUndefined();
    const host = await draw("So $G_{64}$.\n\n$$\n\\sum_i i\n$$");
    expect(host.querySelector("math")).toBeNull();
    expect(host.textContent).toContain("$G_{64}$");
    await act(async () => void (await loadMath()));
    const inline = host.querySelector<HTMLElement>(".ir-math")!;
    expect(inline.dataset.tex).toBe("$G_{64}$");
    expect(inline.querySelector("math msub")).not.toBeNull();
    expect(inline.querySelector('annotation[encoding="application/x-tex"]')!.textContent).toBe("G_{64}");
    const block = host.querySelector<HTMLElement>(".ir-math-block")!;
    expect(block.querySelector("math")!.getAttribute("display")).toBe("block");
    expect(block.dataset.tex).toBe("$$\n\\sum_i i\n$$");
  });

  test("a $$ still being written stays words", async () => {
    await loadMath();
    const { Draft } = await import("../src/chat/markdown");
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    roots.push(root);
    await act(async () => root.render(<Draft text={"Thus:\n\n$$\nx = \\frac{1}{2"} live />));
    expect(host.querySelector("math, code")).toBeNull();
    expect(host.textContent).toContain("$$");
    await act(async () => root.render(<Draft text={"Thus:\n\n$$\nx = \\frac{1}{2}\n$$"} live={false} />));
    expect(host.querySelector(".ir-math-block math")).not.toBeNull();
  });

  test("the samples agents write are drawn", async () => {
    const r = await loadMath();
    for (const tex of ["\\text{TREE}(3)", "G_{64}", "g_1 = 3 \\uparrow\\uparrow\\uparrow\\uparrow 3", "\\text{tree}(1)=2,\\; \\text{tree}(2)=5", "f_\\alpha(n)", "2^{2^{\\cdot^{\\cdot^{2}}}}"])
      expect(r.render(tex, "inline"), tex).toMatch(/^<math/);
  });

  test("math that cannot be drawn is its source in code's look, no error shown", async () => {
    const r = await loadMath();
    for (const bad of ["\\frac{1}{2", "\\notacommand x", "\\href{javascript:alert(1)}{x}", "x^"]) expect(r.render(bad, "inline"), bad).toBeNull();
    const host = await draw("Bad $\\frac{1}{2$ here.\n\n$$\n\\begin{matrix} a \n$$");
    const code = host.querySelector("code[data-math-bad]")!;
    expect(code.textContent).toBe("$\\frac{1}{2$");
    expect(host.querySelector("pre[data-math-bad] code")!.textContent).toBe("$$\n\\begin{matrix} a \n$$");
    expect(host.querySelector("math")).toBeNull();
    expect(host.innerHTML).not.toMatch(/error|color/i);
  });

  test("copied words have the math's source, the math back after", async () => {
    await loadMath();
    const { withTex } = await import("../src/chat/math");
    const host = await draw("Let $G_{64}$ be big.");
    const p = host.querySelector("p")!;
    const before = p.innerHTML;
    const r = document.createRange();
    r.selectNodeContents(p);
    // What the browser's copy would read: the shown words, what is hidden left out.
    const shown = (n: Node): string =>
      n.nodeType === 3 ? n.textContent! : n instanceof Element && (n as HTMLElement).style?.display === "none" ? "" : [...n.childNodes].map(shown).join("");
    expect(withTex(r, () => shown(p))).toBe("Let $G_{64}$ be big.");
    expect(p.innerHTML).toBe(before);
    // A selection starting inside the math takes all of it.
    const inner = document.createRange();
    inner.setStart(p.querySelector("mn")!.firstChild!, 1);
    inner.setEnd(p.lastChild!, 3);
    withTex(inner, () => "");
    expect(inner.startContainer).toBe(p);
  });
});
