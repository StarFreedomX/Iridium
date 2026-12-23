// A face's picture drawn from memory (piccache.tsx, a canvas) till the picture itself has come: gone
// once it has, or as soon as it is lost (a phone takes a page's canvases back in the background),
// so that no face stays blank.
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { Face } from "../src/chat/channel/face";
import { keepPicBitmap } from "../src/piccache";
import { Avatar } from "../src/ui";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let host: HTMLDivElement;
let root: Root;

function makeBitmap(size: number): ImageBitmap & { width: number; height: number } {
  const b = {
    width: size,
    height: size,
    close() {
      b.width = 0;
      b.height = 0;
    },
  };
  return b as unknown as ImageBitmap & { width: number; height: number };
}

function stubLoadedImg(img: HTMLImageElement) {
  Object.defineProperty(img, "naturalWidth", { value: 128, configurable: true });
  Object.defineProperty(img, "naturalHeight", { value: 128, configurable: true });
}

beforeEach(() => {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

/** Picture src kept from having been drawn at size before. */
async function kept(src: string, size: number) {
  const b = makeBitmap(size);
  vi.stubGlobal("createImageBitmap", async () => b);
  const img = document.createElement("img");
  stubLoadedImg(img);
  keepPicBitmap(img, src, size);
  await Promise.resolve();
  return b;
}
const fromMemory = () => !!host.querySelector("canvas");
const itself = (src: string) => host.querySelector<HTMLImageElement>(`img[src="${src}"]`);

test("drawn from memory till the picture itself has loaded", async () => {
  const src = "/v1/internal/apps/home/logins/kumo/avatar?v=bb22cc33dd44";
  await kept(src, 18);
  await act(async () => root.render(<Avatar src={src} name="kumo" size={18} />));
  expect(fromMemory()).toBe(true);
  stubLoadedImg(itself(src)!);
  await act(async () => void itself(src)!.dispatchEvent(new Event("load")));
  expect(fromMemory()).toBe(false);
  expect(itself(src)).not.toBeNull();
});

test("the one in memory lost: the picture itself at once", async () => {
  // Closed since (let go of for newer ones).
  const closed = "/v1/internal/channels/closed-bmp/avatar?v=ff6600771188";
  (await kept(closed, 20)).close();
  await act(async () => root.render(<Avatar src={closed} name="peer" size={20} />));
  expect(fromMemory()).toBe(false);
  expect(itself(closed)).not.toBeNull();

  // Taken back while it is drawn.
  const taken = "/v1/internal/apps/home/logins/peer/avatar?v=cc33dd44ee55";
  await kept(taken, 20);
  await act(async () => root.render(<Avatar src={taken} name="peer" size={20} />));
  await act(async () => void host.querySelector("canvas")!.dispatchEvent(new Event("contextlost", { cancelable: true })));
  expect(fromMemory()).toBe(false);
  expect(itself(taken)).not.toBeNull();

  // Not to be drawn any more: a face whose new picture has not come keeps showing the one before.
  const v1 = "/v1/internal/nodes/peer/avatar?v=dd44ee55ff66";
  const v2 = "/v1/internal/nodes/peer/avatar?v=ee55ff660077";
  await kept(v1, 36);
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({
    clearRect() {},
    drawImage() {
      throw new DOMException("detached", "InvalidStateError");
    },
    isContextLost: () => false,
  } as unknown as CanvasRenderingContext2D);
  await act(async () => root.render(<Face id="face-ctx-loss" agent="claude" size={36} src={v2} />));
  expect(fromMemory()).toBe(false);
});
