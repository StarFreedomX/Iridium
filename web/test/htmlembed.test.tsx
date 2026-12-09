// An HTML file embedded in a message (chat/html-preview.tsx): as tall as its document tells
// ({type: "ir-embed-height", h} from the reporter the server adds), only when its own frame tells
// it; kept by URL, so drawn again it is at that height from its first frame, faded in once loaded.
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test } from "vitest";
import { EMBED_MIN, embedHeight, HTMLPreview, rememberedHeight } from "../src/chat/html-preview";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const roots: ReturnType<typeof createRoot>[] = [];
function draw(url: string, embed = true) {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  act(() => root.render(<HTMLPreview url={url} name="diagram" embed={embed} />));
  const frame = host.querySelector("iframe")!;
  // happy-dom loads no frame: each its own window, a stand-in.
  const own = new MessageChannel().port1 as unknown as Window;
  Object.defineProperty(frame, "contentWindow", { get: () => own });
  return { host, frame, unmount: () => act(() => root.unmount()) };
}
const tell = (source: MessageEventSource | null, data: unknown) =>
  act(() => void window.dispatchEvent(new MessageEvent("message", { data, source })));
afterEach(() => {
  for (const r of roots.splice(0)) act(() => r.unmount());
  document.body.innerHTML = "";
});

test("a height counts only from the frame's own window, in the reporter's shape", () => {
  const { frame } = draw("/v1/s/a/files/ir%3Aone?v=1");
  const own = frame.contentWindow!;
  const msg = (data: unknown, source: MessageEventSource | null = own) => new MessageEvent("message", { data, source });
  expect(embedHeight(msg({ type: "ir-embed-height", h: 480.2 }), frame)).toBe(481);
  expect(embedHeight(msg({ type: "ir-embed-height", h: 10 }), frame)).toBe(EMBED_MIN);
  expect(embedHeight(msg({ type: "ir-embed-height", h: 480 }, window), frame)).toBeUndefined();
  expect(embedHeight(msg({ type: "ir-embed-height", h: 480 }, null), frame)).toBeUndefined();
  expect(embedHeight(msg({ type: "other", h: 480 }), frame)).toBeUndefined();
  expect(embedHeight(msg({ type: "ir-embed-height", h: "480" }), frame)).toBeUndefined();
  expect(embedHeight(msg({ type: "ir-embed-height", h: Number.NaN }), frame)).toBeUndefined();
  expect(embedHeight(msg("ir-embed-height"), frame)).toBeUndefined();
  expect(embedHeight(msg({ type: "ir-embed-height", h: 480 }), null)).toBeUndefined();
});

test("the frame takes its document's height; another frame's word is not its", () => {
  const a = draw("/v1/s/a/files/ir%3Aa?v=1");
  const b = draw("/v1/s/a/files/ir%3Ab?v=1");
  expect(a.frame.getAttribute("src")).toBe("/v1/s/a/files/ir%3Aa?v=1&preview=html&embed=");
  expect(a.frame.style.height).toBe("240px");
  expect(a.frame.dataset.shown).toBeUndefined();
  tell(b.frame.contentWindow, { type: "ir-embed-height", h: 900 });
  tell(window, { type: "ir-embed-height", h: 700 });
  expect(a.frame.style.height).toBe("240px");
  expect(b.frame.style.height).toBe("900px");
  tell(a.frame.contentWindow, { type: "ir-embed-height", h: 333 });
  expect(a.frame.style.height).toBe("333px");
  expect(a.frame.dataset.shown).toBe("true");
  expect(rememberedHeight("/v1/s/a/files/ir%3Aa?v=1")).toBe(333);
});

test("drawn again, it is at its height from the first frame, hidden until it loads", () => {
  const url = "/v1/s/a/files/ir%3Aagain?v=2";
  const first = draw(url);
  tell(first.frame.contentWindow, { type: "ir-embed-height", h: 512 });
  first.unmount();
  const again = draw(url);
  expect(again.frame.style.height).toBe("512px");
  expect(again.frame.dataset.shown).toBeUndefined();
  expect(again.frame.className).toContain("opacity-0");
  // The file changed (its version): a height of its own.
  expect(draw("/v1/s/a/files/ir%3Aagain?v=3").frame.style.height).toBe("240px");
});

test("not embedded (the preview window): the fixed frame, no reporter asked for", () => {
  const { frame } = draw("/v1/s/a/files/ir%3Awin?v=1", false);
  expect(frame.getAttribute("src")).toBe("/v1/s/a/files/ir%3Awin?v=1&preview=html");
  expect(frame.className).toContain("h-[min(68dvh,42rem)]");
});
