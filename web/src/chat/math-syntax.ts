// LaTeX math in an agent's words (docs/channels.md "公式"), read by the Markdown parser itself, so code
// spans and blocks, escapes (\$ a dollar), lists and quotes are its own: a micromark syntax and the
// mdast nodes it makes (an irMath, drawn as a <code data-math> that markdown.tsx takes).
//
// What is math, and nothing else, as prices and shell are common in what agents write:
// - $…$: a non-space right inside both dollars, no digit, letter, _, {, ( or $ right after the
//   closing one (pandoc's rule, and $PATH:$HOME, ${a}/${b}, $(a)$(b) kept out); not right after a
//   letter or digit (US$5); no other bare $ inside; no CJK outside \text{} (花了$5，省了$);
// - $$…$$ and \(…\) anywhere in a paragraph, $$…$$ drawn in display style;
// - a block: $$ or \[ at a line's start and its closing $$ or \] at a line's end, no blank line
//   and no other $$, \[ or \] between (a block may start on the line after a paragraph's).
// Each must close: an unclosed one is the words as written (and a half-written one while it
// streams, as markdown.tsx turns off Streamdown's closing of $$).
import type { CompileContext, Extension as FromMarkdown, Token } from "mdast-util-from-markdown";
import type { Code, Construct, Effects, Extension, State, TokenizeContext } from "micromark-util-types";
import type {} from "remark-parse"; // its Data: micromarkExtensions, fromMarkdownExtensions
import type { Processor } from "unified";

declare module "micromark-util-types" {
  interface TokenTypeMap {
    irMathText: "irMathText";
    irMathFlow: "irMathFlow";
    irMathMarker: "irMathMarker";
    irMathData: "irMathData";
    irMathEol: "irMathEol";
  }
}

/** How a piece of math is drawn: in a line, in a line in display style ($$…$$ among words), a
 *  block of its own. */
export type MathMode = "inline" | "display" | "block";

/** The longest math read, UTF-16 units: $…$ is short, the rest may be long. */
const SHORT = 2_000;
const LONG = 16_000;

const DOLLAR = 36, BACKSLASH = 92, LPAREN = 40, RPAREN = 41, LBRACKET = 91, RBRACKET = 93, LBRACE = 123, UNDERSCORE = 95;
const eol = (c: Code) => c !== null && c < -2;
const space = (c: Code) => c === -2 || c === -1 || c === 32;
const blank = (c: Code) => c === null || eol(c) || space(c);
const wordy = (c: Code) => c !== null && ((c >= 48 && c <= 57) || (c >= 65 && c <= 90) || (c >= 97 && c <= 122) || c === UNDERSCORE);
const char = (c: number) => (c === -2 ? "\t" : c === -1 ? " " : String.fromCharCode(c));

/** CJK letters, which TeX's math has only inside text (\text{长度}). */
const CJK = /[぀-ヿ㐀-䶿一-鿿가-힣！-｠]/;
const TEXTS = /\\(?:text\w*|mbox|mathrm|operatorname\*?)\s*\{[^{}]*\}/g;
const cjkOutsideText = (tex: string) => CJK.test(tex.replace(TEXTS, ""));

/** Data of the math, its tokens opened as letters come and closed before a marker or a line's end. */
function dataOf(effects: Effects) {
  let open = false;
  return {
    add(code: number) {
      if (!open) effects.enter("irMathData"), (open = true);
      effects.consume(code);
    },
    stop() {
      if (open) effects.exit("irMathData"), (open = false);
    },
  };
}

/** $…$ and $$…$$ among words. */
const dollarText: Construct = {
  name: "irMathDollar",
  tokenize(this: TokenizeContext, effects, ok, nok) {
    const self = this;
    const data = dataOf(effects);
    let size = 0;
    let tex = "";
    let last: Code = null;
    return start;

    function start(code: Code): State | undefined {
      // The second of a run, or straight after a letter or digit: no opening.
      if (self.previous === DOLLAR || wordy(self.previous)) return nok(code);
      effects.enter("irMathText");
      effects.enter("irMathMarker");
      return opening(code);
    }
    function opening(code: Code): State | undefined {
      if (code === DOLLAR && size < 3) {
        effects.consume(code);
        size++;
        return opening;
      }
      if (size > 2 || code === null || (size === 1 && blank(code))) return nok(code);
      effects.exit("irMathMarker");
      return inside(code);
    }
    function inside(code: Code): State | undefined {
      if (code === null || tex.length > (size === 1 ? SHORT : LONG)) return nok(code);
      if (eol(code)) {
        data.stop();
        effects.enter("irMathEol");
        effects.consume(code);
        effects.exit("irMathEol");
        tex += "\n";
        last = code;
        return inside;
      }
      if (code === DOLLAR) {
        // A bare $ inside $…$ that cannot close it: not math (TeX has no bare $ in math).
        if (size === 1 && blank(last)) return nok(code);
        data.stop();
        effects.enter("irMathMarker");
        effects.consume(code);
        return size === 1 ? closedOne : closingTwo;
      }
      data.add(code);
      tex += char(code);
      last = code;
      return code === BACKSLASH ? escaped : inside;
    }
    // A backslash's letter is the math's: \$ and \\ do not close it.
    function escaped(code: Code): State | undefined {
      if (code === null || eol(code)) return inside(code);
      data.add(code);
      tex += char(code);
      last = code;
      return inside;
    }
    function closedOne(code: Code): State | undefined {
      if (wordy(code) || code === DOLLAR || code === LBRACE || code === LPAREN || cjkOutsideText(tex)) return nok(code);
      effects.exit("irMathMarker");
      effects.exit("irMathText");
      return ok(code);
    }
    function closingTwo(code: Code): State | undefined {
      if (code !== DOLLAR) return nok(code);
      effects.consume(code);
      return closedTwo;
    }
    function closedTwo(code: Code): State | undefined {
      if (code === DOLLAR || !tex.trim()) return nok(code);
      effects.exit("irMathMarker");
      effects.exit("irMathText");
      return ok(code);
    }
  },
};

/** A two-letter marker (\) or \]), then the end of its line when atLineEnd: a closing. */
function closer(first: number, second: number, atLineEnd: boolean, third?: number): Construct {
  return {
    partial: true,
    tokenize(effects, ok, nok) {
      return (code) => {
        if (code !== first) return nok(code);
        effects.enter("irMathMarker");
        effects.consume(code);
        return two;
      };
      function two(code: Code): State | undefined {
        if (code !== second) return nok(code);
        effects.consume(code);
        effects.exit("irMathMarker");
        return atLineEnd ? after : ok;
      }
      function after(code: Code): State | undefined {
        if (code === third) return nok(code);
        if (space(code)) {
          effects.enter("whitespace");
          return trailing(code);
        }
        return code === null || eol(code) ? ok(code) : nok(code);
      }
      function trailing(code: Code): State | undefined {
        if (space(code)) {
          effects.consume(code);
          return trailing;
        }
        effects.exit("whitespace");
        return code === null || eol(code) ? ok(code) : nok(code);
      }
    },
  };
}

const closeParen = closer(BACKSLASH, RPAREN, false);
const closeBracketLine = closer(BACKSLASH, RBRACKET, true);
const closeDollarsLine = closer(DOLLAR, DOLLAR, true, DOLLAR);

/** \(…\) among words. */
const parenText: Construct = {
  name: "irMathParen",
  add: "before", // before the character escape that would read \( as (
  tokenize(effects, ok, nok) {
    const data = dataOf(effects);
    let tex = "";
    return start;

    function start(code: Code): State | undefined {
      effects.enter("irMathText");
      effects.enter("irMathMarker");
      effects.consume(code);
      return open;
    }
    function open(code: Code): State | undefined {
      if (code !== LPAREN) return nok(code);
      effects.consume(code);
      effects.exit("irMathMarker");
      return inside;
    }
    function inside(code: Code): State | undefined {
      if (code === null || tex.length > LONG) return nok(code);
      if (eol(code)) {
        data.stop();
        effects.enter("irMathEol");
        effects.consume(code);
        effects.exit("irMathEol");
        tex += "\n";
        return inside;
      }
      if (code === BACKSLASH) return effects.check(closeParen, close, escape)(code);
      data.add(code);
      tex += char(code);
      return inside;
    }
    function escape(code: Code): State | undefined {
      data.add(code!);
      tex += "\\";
      return escaped;
    }
    function escaped(code: Code): State | undefined {
      if (code === null || eol(code)) return inside(code);
      data.add(code);
      tex += char(code);
      return inside;
    }
    function close(code: Code): State | undefined {
      if (!tex.trim()) return nok(code);
      data.stop();
      return effects.attempt(closeParen, done, nok)(code);
    }
    function done(code: Code): State | undefined {
      effects.exit("irMathText");
      return ok(code);
    }
  },
};

/** The next line, if it is not a lazy one (a quote's line without its >). */
const nextLine: Construct = {
  partial: true,
  tokenize(this: TokenizeContext, effects, ok, nok) {
    const self = this;
    return (code) => {
      if (code === null) return nok(code);
      effects.enter("irMathEol");
      effects.consume(code);
      effects.exit("irMathEol");
      return (code: Code) => (self.parser.lazy[self.now().line] ? nok(code) : ok(code));
    };
  },
};

/** A block: $$ or \[ at a line's start, to $$ or \] at a line's end. */
function flowMath(dollars: boolean): Construct {
  const close = dollars ? closeDollarsLine : closeBracketLine;
  return {
    name: dollars ? "irMathDollarFlow" : "irMathBracketFlow",
    concrete: true,
    tokenize(this: TokenizeContext, effects, ok, nok) {
      const self = this;
      const data = dataOf(effects);
      let tex = "";
      let filled = false; // whether this line has more than spaces
      let first = true;
      return start;

      function start(code: Code): State | undefined {
        effects.enter("irMathFlow");
        effects.enter("irMathMarker");
        effects.consume(code);
        return second;
      }
      function second(code: Code): State | undefined {
        if (code !== (dollars ? DOLLAR : LBRACKET)) return nok(code);
        effects.consume(code);
        return third;
      }
      function third(code: Code): State | undefined {
        if (dollars && code === DOLLAR) return nok(code);
        effects.exit("irMathMarker");
        return line(code);
      }
      function line(code: Code): State | undefined {
        if (code === null || tex.length > LONG) return nok(code);
        if (eol(code)) {
          data.stop();
          // No blank line in math (TeX would not have it either).
          if (!first && !filled) return nok(code);
          // Interrupting a paragraph: told by the first line, its end to come.
          if (self.interrupt) return ok(code);
          return effects.attempt(nextLine, lineStart, nok)(code);
        }
        if (code === DOLLAR) return dollars ? effects.check(close, closing, nok)(code) : add(code);
        if (code === BACKSLASH) return dollars ? escape(code) : effects.check(close, closing, escape)(code);
        return add(code);
      }
      function add(code: number): State | undefined {
        data.add(code);
        tex += char(code);
        if (!space(code)) filled = true;
        return line;
      }
      function escape(code: Code): State | undefined {
        add(code!);
        return escaped;
      }
      function escaped(code: Code): State | undefined {
        if (code === null || eol(code)) return line(code);
        // \[ or \] that is no closing: not a block (\[1\] and \[2\] are brackets).
        if (!dollars && (code === LBRACKET || code === RBRACKET)) return nok(code);
        return add(code);
      }
      function lineStart(code: Code): State | undefined {
        tex += "\n";
        first = false;
        filled = false;
        return line(code);
      }
      function closing(code: Code): State | undefined {
        if (!tex.trim()) return nok(code);
        data.stop();
        return effects.attempt(close, done, nok)(code);
      }
      function done(code: Code): State | undefined {
        effects.exit("irMathFlow");
        return ok(code);
      }
    },
  };
}

/** The syntax: blocks at $ and \, math among words at $ and \. */
export const mathSyntax: Extension = {
  flow: { [DOLLAR]: flowMath(true), [BACKSLASH]: flowMath(false) },
  text: { [DOLLAR]: dollarText, [BACKSLASH]: parenText },
};

type MathNode = {
  type: "irMath";
  mode: MathMode;
  value: string;
  data: { hName: "code"; hProperties: Record<string, string>; hChildren: { type: "text"; value: string }[] };
};

function enterMath(this: CompileContext, token: Token) {
  const node: MathNode = { type: "irMath", mode: token.type === "irMathFlow" ? "block" : "inline", value: "", data: { hName: "code", hProperties: {}, hChildren: [] } };
  this.enter(node as never, token);
}
function exitMath(this: CompileContext, token: Token) {
  const node = this.stack[this.stack.length - 1] as unknown as MathNode;
  const source = this.sliceSerialize(token);
  this.exit(token);
  const tex = node.value.trim();
  if (node.mode === "inline" && source.startsWith("$$")) node.mode = "display";
  node.value = tex;
  // The source as written, delimiters and all: what shows till the renderer comes, or if the
  // math cannot be drawn.
  node.data.hProperties = { dataMath: node.mode, dataTex: tex };
  node.data.hChildren = [{ type: "text", value: source.trim() }];
}
function addData(this: CompileContext, token: Token) {
  (this.stack[this.stack.length - 1] as unknown as MathNode).value += this.sliceSerialize(token);
}
function addEol(this: CompileContext) {
  (this.stack[this.stack.length - 1] as unknown as MathNode).value += "\n";
}

export const mathFromMarkdown: FromMarkdown = {
  enter: { irMathText: enterMath, irMathFlow: enterMath },
  exit: { irMathText: exitMath, irMathFlow: exitMath, irMathData: addData, irMathEol: addEol },
};

/** The remark plugin. */
export function remarkMath(this: Processor) {
  const data = this.data();
  (data.micromarkExtensions ??= []).push(mathSyntax);
  (data.fromMarkdownExtensions ??= []).push(mathFromMarkdown);
}
