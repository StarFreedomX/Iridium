// A face whose picture did not come (face.tsx): asked for again a while after, and as the stream
// opens again; one under no version of its own (a session Iridium does not host) is not (otae-c,
// 2026-12-06: the agents' faces stayed their logos till the page was loaded anew).
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { askedAgain, Face } from "../src/chat/channel/face";
import { setCarried } from "../src/store";
import { opened } from "../src/stream";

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
  vi.useRealTimers();
});

const picture = () => host.querySelector<HTMLImageElement>('img[src*="/avatar"]');
const fail = async () => act(async () => void picture()!.dispatchEvent(new Event("error")));

test("its own version: the logo once it failed, the picture asked again after a while and as the stream opens", async () => {
  setCarried("faces", { s1: "v3" });
  await act(async () => root.render(<Face id="s1" agent="claude" size={20} />));
  const first = picture();
  expect(first?.getAttribute("src")).toContain("v=v3");

  await fail();
  expect(picture()).toBeNull();
  await act(async () => void vi.advanceTimersByTime(2_000));
  expect(picture()).not.toBeNull();
  expect(picture()).not.toBe(first); // a new request, not the one that failed

  await fail();
  expect(picture()).toBeNull();
  await act(async () => opened.forEach((f) => f()));
  expect(picture()).not.toBeNull();
});

test("under no version of its own: the logo stays", async () => {
  setCarried("faces", {});
  await act(async () => root.render(<Face id="s2" agent="claude" size={20} />));
  expect(picture()?.getAttribute("src")).toMatch(/v=n\d+$/);
  await fail();
  await act(async () => opened.forEach((f) => f()));
  await act(async () => void vi.advanceTimersByTime(120_000));
  expect(picture()).toBeNull();
  expect(askedAgain("/v1/internal/channels/s2/avatar?v=n4")).toBe(false);
  expect(askedAgain("/v1/internal/channels/s2/avatar?of=channel&v=abc")).toBe(true);
});
