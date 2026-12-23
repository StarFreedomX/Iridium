// finished.ts: the promise as the browser's own, made from the animation's events.
import { expect, test } from "vitest";
import { finishedOf } from "../src/finished";

const animation = (playState: AnimationPlayState) => Object.assign(new EventTarget(), { playState }) as unknown as Animation;

test("resolves with the animation as it finishes, at once when it has", async () => {
  const a = animation("running");
  const p = finishedOf(a);
  a.dispatchEvent(new Event("finish"));
  expect(await p).toBe(a);
  const over = animation("finished");
  expect(await finishedOf(over)).toBe(over);
});

test("rejects as it is cancelled; unheard, that is no error", async () => {
  const a = animation("running");
  finishedOf(a);
  const p = finishedOf(a);
  a.dispatchEvent(new Event("cancel"));
  await expect(p).rejects.toMatchObject({ name: "AbortError" });
});
