// The Markdown reader's extensions merged once for each list (src/markdown-syntax.ts): as merged anew.
import { gfm } from "micromark-extension-gfm";
import { combineExtensions as anew } from "micromark-util-combine-extensions";
import { expect, test } from "vitest";
import { combineExtensions } from "../src/markdown-syntax";

test("the same list: the same merged; another, another; each as merged anew", () => {
  const a = gfm(), b = { disable: { null: ["codeIndented"] } };
  const ab = combineExtensions([a, b]);
  expect(combineExtensions([a, b])).toBe(ab);
  expect(combineExtensions([b, a])).not.toBe(ab);
  expect(combineExtensions([a])).not.toBe(ab);
  for (const list of [[a, b], [b, a], [a], []]) expect(combineExtensions(list)).toEqual(anew(list));
});
