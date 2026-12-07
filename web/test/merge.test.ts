// How long words fold (src/chat/channel/folds.ts): by hand only.
import { expect, test } from "vitest";
import { FOLD_AT, FOLD_SHOW, linesOf } from "../src/chat/channel/folds";

test("lines", () => {
  expect(linesOf("a\nb\n\n")).toBe(2);
  expect(FOLD_AT).toBeGreaterThan(FOLD_SHOW);
});
