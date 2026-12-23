// Words typed out (chat/typed.ts): evenly, on one clock, some 30 steps a second, whole in the end.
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
// Each millisecond drawn, as a browser draws between two frames.
const run = (ms: number) => { for (let i = 0; i < ms; i++) act(() => void vi.advanceTimersByTime(1)); };

test("what came is let out a little at a time, not at every frame, and all of it", () => {
  drawn.a = [];
  show(<Words id="a" text="begun " />);
  expect(drawn.a).toEqual(["begun "]);
  const words = "begun " + "words that came all at once, a line of them ".repeat(3);
  show(<Words id="a" text={words} />);
  run(300);
  const steps = drawn.a.length - 1;
  // Told every 120ms, let out in as long: a frame's worth each would be some eight.
  expect(steps).toBeGreaterThanOrEqual(3);
  expect(steps).toBeLessThanOrEqual(5);
  expect(drawn.a.every((x, i) => !i || x.startsWith(drawn.a![i - 1]!))).toBe(true);
  run(2000);
  expect(drawn.a.at(-1)).toBe(words);
});

test("two messages written at once step together", () => {
  drawn.b = [];
  drawn.c = [];
  let frames = 0;
  const raf = window.requestAnimationFrame;
  const spy = vi.spyOn(window, "requestAnimationFrame").mockImplementation((f) => raf((t) => (frames++, f(t))));
  const at = (more: string) => <><Words id="b" text={"b" + more} /><Words id="c" text={"c" + more} /></>;
  show(at(""));
  show(at("x".repeat(200)));
  run(300);
  const steps = Math.max(drawn.b.length, drawn.c.length) - 1;
  expect(steps).toBeGreaterThanOrEqual(3);
  expect(frames).toBeLessThanOrEqual(steps + 1);
  spy.mockRestore();
});

test("an emoji is never shown by half; written over, it goes on from there", () => {
  drawn.d = [];
  show(<Words id="d" text="" />);
  show(<Words id="d" text={"😀".repeat(40)} />);
  run(2000);
  for (const x of drawn.d) expect(x.length % 2).toBe(0);
  show(<Words id="d" text="other" live={false} />);
  run(500);
  expect(drawn.d.at(-1)).toBe("other");
});
