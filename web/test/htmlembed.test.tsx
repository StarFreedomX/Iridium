// An HTML file embedded in a message (chat/html-preview.tsx): as tall as its document tells
// ({type: "ir-embed-height", h} from the reporter the server adds), only when its own frame tells
// it; kept by URL, so drawn again it is at that height from its first frame, faded in once loaded.
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test } from "vitest";
import { EMBED_MIN, embedHeight, HTMLPreview } from "../src/chat/html-preview";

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
