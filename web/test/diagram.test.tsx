// A Mermaid diagram (chat/diagram.tsx): its picture at its size from the viewBox, so nothing moves
// as it decodes; drawn once, a diagram drawn again is the picture from its first frame; drawn in
// the page's theme, again when it changes.
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test, vi } from "vitest";

const render = vi.fn(async (_id: string, source: string) => ({
  svg: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320.4 120"><text>${source.length}</text></svg>`,
}));
const initialize = vi.fn();
vi.mock("mermaid", () => ({ default: { initialize, render } }));

const { Diagram } = await import("../src/chat/diagram");

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const roots: ReturnType<typeof createRoot>[] = [];
function draw(source: string) {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  act(() => root.render(<Diagram source={source} fallback={<pre>source</pre>} />));
  return host;
}
const flush = () => act(async () => void (await new Promise((r) => setTimeout(r, 0))));
afterEach(() => {
  for (const r of roots.splice(0)) act(() => r.unmount());
  document.body.innerHTML = "";
});

test("a diagram's picture has its size, and is whole when drawn again", async () => {
  document.documentElement.dataset.theme = "light";
  const first = draw("graph TD; A-->B");
  expect(first.querySelector("pre")).not.toBeNull();
  await flush();
  await flush();
  const img = first.querySelector("img")!;
  expect(img.getAttribute("width")).toBe("321");
  expect(img.getAttribute("height")).toBe("120");
  expect(initialize).toHaveBeenLastCalledWith(expect.objectContaining({ theme: "neutral", securityLevel: "strict" }));
  // Drawn again: the picture on its first frame, not drawn twice.
  const again = draw("graph TD; A-->B");
  expect(again.querySelector("img")).not.toBeNull();
  expect(again.querySelector("pre")).toBeNull();
  expect(render).toHaveBeenCalledTimes(1);
});

test("the theme changed: drawn again in it, the old picture shown till then", async () => {
  document.documentElement.dataset.theme = "light";
  const host = draw("graph LR; X-->Y");
  await flush();
  await flush();
  expect(host.querySelector("img")).not.toBeNull();
  await act(async () => {
    document.documentElement.dataset.theme = "dark";
    await Promise.resolve();
  });
  expect(host.querySelector("img")).not.toBeNull();
  await flush();
  await flush();
  expect(initialize).toHaveBeenLastCalledWith(expect.objectContaining({ theme: "dark" }));
  expect(host.querySelector("img")).not.toBeNull();
});
