// Words typed out (chat/typed.ts): from where they were, never by half a character, whole in the end.
import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { useTyped } from "../src/chat/typed";

beforeEach(() => {
  (globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "requestAnimationFrame", "cancelAnimationFrame", "performance"] });
  root = createRoot(document.createElement("div"));
});
let root: Root;
const show = (x: ReactNode) => act(() => root.render(x));
afterEach(() => (act(() => root.unmount()), vi.useRealTimers()));

const drawn: Record<string, string[]> = {};
function Words({ id, text, live = true }: { id: string; text: string; live?: boolean }) {
  const shown = useTyped(text, live);
  if (drawn[id]?.at(-1) !== shown) (drawn[id] ??= []).push(shown);
  return <p data-id={id}>{shown}</p>;
}
/** Drawn on until id's words are all there. */
const whole = (id: string, words: string) => {
  for (let i = 0; i < 10_000 && drawn[id]!.at(-1) !== words; i++) act(() => void vi.advanceTimersToNextTimer());
  expect(drawn[id]!.at(-1)).toBe(words);
};

test("what came is let out after what was there, and all of it", () => {
  drawn.a = [];
  show(<Words id="a" text="begun " />);
  expect(drawn.a).toEqual(["begun "]);
  const words = "begun " + "words that came all at once, a line of them ".repeat(3);
  show(<Words id="a" text={words} />);
  whole("a", words);
  expect(drawn.a.some((x) => x !== "begun " && x !== words)).toBe(true);
  expect(drawn.a.every((x, i) => !i || x.startsWith(drawn.a![i - 1]!))).toBe(true);
});

test("an emoji is never shown by half; written over, it goes on from there", () => {
  drawn.d = [];
  show(<Words id="d" text="" />);
  show(<Words id="d" text={"😀".repeat(40)} />);
  whole("d", "😀".repeat(40));
  for (const x of drawn.d) expect(x.length % 2).toBe(0);
  show(<Words id="d" text="other" live={false} />);
  whole("d", "other");
});
