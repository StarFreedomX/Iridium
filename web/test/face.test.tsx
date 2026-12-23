// A face's picture (face.tsx): the one shown stays till a newer one is here, its kind's logo only
// where it has none; one that would not load is asked for again, and once more as its node is back.
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { Face } from "../src/chat/channel/face";
import { setCarried } from "../src/store";
import { notifyNodeOpened } from "../src/stream";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let host: HTMLDivElement;
let root: Root;

beforeEach(() => {
  vi.useFakeTimers();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
  await act(async () => {
    vi.runOnlyPendingTimers();
  });
  vi.useRealTimers();
});

test("the picture shown stays while a newer one fails and is asked for again, then gives way to it", async () => {
  const id = "face-flicker-1";
  const v1 = "/v1/internal/nodes/peer/avatar?v=1";
  const v2 = "/v1/internal/nodes/peer/avatar?v=2";

  await act(async () => root.render(<Face id={id} agent="claude" size={56} src={v1} />));
  const img1 = host.querySelector<HTMLImageElement>(`img[src="${v1}"]`);
  expect(img1).not.toBeNull();
  // First load completes.
  await act(async () => {
    img1!.dispatchEvent(new Event("load"));
  });
  expect(host.querySelector("svg")).toBeNull();

  // Peer restarts and version changes to v2, which fails with onError.
  await act(async () => root.render(<Face id={id} agent="claude" size={56} src={v2} />));
  const shown = (src: string) => host.querySelector<HTMLImageElement>(`img[src="${src}"]`);
  expect(shown(v1)).not.toBeNull();
  await act(async () => {
    shown(v2)!.dispatchEvent(new Event("error"));
  });
  expect(host.querySelector("svg")).toBeNull();
  expect(shown(v1)).not.toBeNull();
  expect(shown(v2)).toBeNull();

  // Asked for again.
  await act(async () => void vi.runOnlyPendingTimers());
  expect(host.querySelector("svg")).toBeNull();
  expect(shown(v1)).not.toBeNull();

  await act(async () => {
    shown(v2)!.dispatchEvent(new Event("load"));
  });
  expect(host.querySelector("svg")).toBeNull();
  expect(shown(v1)).toBeNull();
  expect(shown(v2)).not.toBeNull();
});

test("a face drawn anew while a newer picture fails still has the last one shown", async () => {
  const id = "face-flicker-remount";
  const v1 = "/v1/internal/nodes/peer/avatar?v=r1";
  const v2 = "/v1/internal/nodes/peer/avatar?v=r2";

  await act(async () => root.render(<Face id={id} agent="claude" size={36} src={v1} />));
  await act(async () => {
    host.querySelector<HTMLImageElement>(`img[src="${v1}"]`)!.dispatchEvent(new Event("load"));
  });

  // Unmount and remount with a failing newer URL (e.g. sidebar fold/unfold during peer restart).
  await act(async () => root.render(null));
  await act(async () => root.render(<Face id={id} agent="claude" size={36} src={v2} />));
  await act(async () => {
    host.querySelector<HTMLImageElement>(`img[src="${v2}"]`)!.dispatchEvent(new Event("error"));
  });
  expect(host.querySelector("svg")).toBeNull();
  expect(host.querySelector(`img[src="${v1}"]`)).not.toBeNull();
});

test("a picture taken away gives way to the logo", async () => {
  const id = "face-flicker-cleared";
  setCarried("faces", { [id]: "v1" });
  await act(async () => root.render(<Face id={id} agent="claude" size={36} />));
  const img = host.querySelector<HTMLImageElement>("img");
  expect(img).not.toBeNull();
  await act(async () => {
    img!.dispatchEvent(new Event("load"));
  });
  expect(host.querySelector("svg")).toBeNull();

  // Explicit removal: faces[id] === "" -> immediately shows <Logo>.
  await act(async () => {
    setCarried("faces", { [id]: "" });
  });
  expect(host.querySelector("img")).toBeNull();
  expect(host.querySelector("svg")).not.toBeNull();
});

test("A face given up on while its node was away is asked for again as the node is back, and again after a failure", async () => {
  const src = "/v1/internal/channels/far-1/avatar?v=0123456789ab";
  const img = () => host.querySelector<HTMLImageElement>(`img[src="${src}"]`);
  const fail = () => act(async () => void img()!.dispatchEvent(new Event("error")));
  await act(async () => root.render(<Face id="far-1" agent="claude" size={56} src={src} />));
  await fail();
  const later = () => act(async () => void vi.runOnlyPendingTimers());
  for (await later(); img(); await later()) await fail();
  expect(host.querySelector("svg")).not.toBeNull();

  // Back online, its sessions a moment later: the first asking fails too.
  await act(async () => notifyNodeOpened("otae"));
  await fail();
  await later();
  await act(async () => void img()!.dispatchEvent(new Event("load")));
  expect(img()).not.toBeNull();
  expect(host.querySelector("svg")).toBeNull();
});
