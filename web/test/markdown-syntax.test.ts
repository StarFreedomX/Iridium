// The Markdown reader's extensions merged once for each list (src/markdown-syntax.ts): as merged anew.
import { gfm } from "micromark-extension-gfm";
import { combineExtensions as anew } from "micromark-util-combine-extensions";
import { expect, test } from "vitest";
import { combineExtensions } from "../src/markdown-syntax";

test("each list merged as micromark merges it, the first time and again, in whatever order they come", () => {
  const a = gfm(), b = { disable: { null: ["codeIndented"] } };
  for (const list of [[a, b], [b, a], [a], [], [a, b], [b, a], [a]]) expect(combineExtensions(list)).toEqual(anew(list));
});
