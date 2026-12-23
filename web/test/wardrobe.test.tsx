// Regression tests for home-page walker face capture:
// Avatar-URL walkers load directly (ignoring Face cache and in-flight reopen), withhold placeholders
// on failure, retry on stream/node reopen, and keep no-avatar logos/avatars (including Antigravity).
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { Face } from "../src/chat/channel/face";
import type { Walker } from "../src/home/balls";
import { Wardrobe } from "../src/home/stage";
import { pictureOf } from "../src/home/worn";
import { setCarried } from "../src/store";
import { notifyNodeOpened } from "../src/stream";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

type FakeImg = { width: number; height: number; naturalWidth: number; naturalHeight: number; crossOrigin: string | null; onload: (() => void) | null; onerror: (() => void) | null; src: string; fireLoad: () => void; fireError: () => void };

let host: HTMLDivElement;
let root: Root;
let imgs: FakeImg[];
let drawn: unknown[];

beforeEach(() => {
  imgs = [];
  drawn = [];
  let lastImg: unknown = null;
  class FakeImage {
    width = 0; height = 0; naturalWidth = 0; naturalHeight = 0;
    crossOrigin: string | null = null;
    onload: (() => void) | null = null;
    onerror: (() => void) | null = null;
    src = "";
    constructor(w = 0, h = 0) { this.width = w; this.height = h; imgs.push(this); }
    decode() { return Promise.resolve(); }
    fireLoad() { this.naturalWidth = 128; this.naturalHeight = 128; this.onload?.(); }
    fireError() { this.onerror?.(); }
  }
  vi.stubGlobal("Image", FakeImage);
  vi.stubGlobal("createImageBitmap", async () => ({ tag: String((lastImg as FakeImg | null)?.src ?? "dom"), width: 256, height: 256, close() {} }));
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockImplementation(() => ({
    fillStyle: "", font: "", textAlign: "center", textBaseline: "middle",
    fillRect: () => {}, fillText: () => {},
    drawImage: (img: unknown) => { lastImg = img; drawn.push(img); },
    getImageData: () => ({ data: new Uint8ClampedArray(4) }),
  }) as unknown as CanvasRenderingContext2D);
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  setCarried("faces", {});
});

afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const flush = () => act(async () => { await Promise.resolve(); await Promise.resolve(); });

test("avatar-URL walkers ignore Face cache and in-flight reopen, retry after failure, and keep no-avatar walkers", async () => {
  const onPic = vi.fn();
  const faceHost = document.createElement("div");
  document.body.append(faceHost);
  const faceRoot = createRoot(faceHost);
  try {
    setCarried("faces", { s1: "old1" });
    await act(async () => faceRoot.render(<Face id="s1" agent="codex" size={22} />));
    const faceImg = faceHost.querySelector("img")!;
    Object.defineProperty(faceImg, "naturalWidth", { value: 128, configurable: true });
    Object.defineProperty(faceImg, "naturalHeight", { value: 128, configurable: true });
    await act(async () => faceImg.dispatchEvent(new Event("load")));
    await flush();

    setCarried("faces", { s1: "new2" });
    const walkers: Walker[] = [
      { key: "p:new2", pic: "p:new2", custom: true, session: "s1", agent: "codex" },
      { key: "logo:codex", pic: "logo:codex", custom: false, agent: "codex" },
      { key: "u:p1", pic: "u:p1", custom: true, person: true, name: "Rin", pattern: "waves" },
      { key: "u:p2", pic: "u:p2", custom: true, person: true, name: "Ken" },
    ];
    await act(async () => root.render(<Wardrobe walkers={walkers} onPic={onPic} />));
    await flush();

    const byKey = () => new Map(onPic.mock.calls.map((c) => [(c[0] as Walker).key, c]));
    const net = () => imgs.filter((im) => !im.src.startsWith("data:"));
    expect(byKey().has("p:new2")).toBe(false);
    expect(net()).toHaveLength(1);
    expect(net()[0].crossOrigin).toBeNull();
    expect(net()[0].src).toContain("v=new2");
    expect(byKey().get("logo:codex")?.[2]).toBe(true);
    expect(byKey().get("u:p1")?.[2]).toBe(false);
    expect(byKey().get("u:p2")?.[2]).toBe(false);

    // Reopen while still loading does not cancel or resend.
    await act(async () => notifyNodeOpened("peer"));
    expect(net()).toHaveLength(1);

    // Failure withholds placeholder; reopen then retries immediately.
    await act(async () => net()[0].fireError());
    await flush();
    expect(byKey().has("p:new2")).toBe(false);
    await act(async () => notifyNodeOpened("peer"));
    expect(net()).toHaveLength(2);
    await act(async () => net()[1].fireLoad());
    await flush();
    expect((byKey().get("p:new2")?.[1] as { tag: string }).tag).toContain("v=new2");
    expect(byKey().get("p:new2")?.[2]).toBe(false);

    // Reopen after success does not re-fetch.
    await act(async () => notifyNodeOpened("peer"));
    expect(net()).toHaveLength(2);
  } finally {
    await act(async () => faceRoot.unmount());
    faceHost.remove();
  }
});

test("no-avatar Antigravity icon waits for image decode before capturing", async () => {
  const onPic = vi.fn();
  let resolveDecode!: () => void;
  let ready = false;
  const origDecode = HTMLImageElement.prototype.decode;
  const origComplete = Object.getOwnPropertyDescriptor(HTMLImageElement.prototype, "complete");
  HTMLImageElement.prototype.decode = () => new Promise<void>((res) => { resolveDecode = res; });
  Object.defineProperty(HTMLImageElement.prototype, "complete", { configurable: true, get: () => ready });
  try {
    await act(async () => root.render(<Wardrobe walkers={[{ key: "logo:agy", pic: "logo:agy", custom: false, agent: "agy" }]} onPic={onPic} />));
    const img = host.querySelector("img")!;
    expect(img.src.startsWith("data:image/svg+xml")).toBe(true);
    expect(await pictureOf(host, true)).toBeNull();
    expect(onPic).not.toHaveBeenCalled();

    ready = true;
    await act(async () => resolveDecode());
    await flush();
    expect(onPic).toHaveBeenCalledTimes(1);
    expect(onPic.mock.calls[0][2]).toBe(true);
    expect(drawn.at(-1)).toBe(img);
  } finally {
    HTMLImageElement.prototype.decode = origDecode;
    if (origComplete) Object.defineProperty(HTMLImageElement.prototype, "complete", origComplete);
  }
});
