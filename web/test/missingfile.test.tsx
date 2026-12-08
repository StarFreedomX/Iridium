// A message's file that is not there (gone, its reference no longer known after a restart, kumo
// 2026-12-08): a small card with its name and why, not an empty box the picture's size; an HTML
// page's preview the same in its place, not the frame's error.
import { Tooltip } from "@base-ui/react/tooltip";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import type { FileRef } from "../src/api/types.gen";
import { Files } from "../src/chat/files";
import { HTMLPreview } from "../src/chat/html-preview";
import { t } from "../src/i18n";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let status = 422;
let asked: string[] = [];
let fetched: typeof fetch;
let host: HTMLDivElement;
let root: ReturnType<typeof createRoot>;
beforeEach(() => {
  asked = [];
  fetched = globalThis.fetch;
  globalThis.fetch = (async (u: RequestInfo | URL) => (asked.push(String(u)), new Response('{"code":"no_such_file"}', { status }))) as typeof fetch;
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
  globalThis.fetch = fetched;
});

const pic: FileRef = { ref: "jb45kj2wibaoan2a", name: "shot.png", path: "/w/shot.png", size: 90, mime: "image/png", kind: "image", thumb: true, mtime: 1, w: 480, h: 300 };
const settle = async () => {
  for (let i = 0; i < 5; i++) await act(async () => void (await new Promise((r) => setTimeout(r, 0))));
};

test("a picture not there: its name and why, no box its size", async () => {
  act(() =>
    root.render(
      <Tooltip.Provider>
        <Files session="ch1" files={[pic]} />
      </Tooltip.Provider>,
    ),
  );
  const img = host.querySelector("img")!;
  expect(img).toBeTruthy();
  act(() => void img.dispatchEvent(new Event("error")));
  await settle();
  expect(asked.some((u) => u.includes("/files/jb45kj2wibaoan2a"))).toBe(true);
  expect(host.querySelector("img")).toBeNull();
  expect(host.textContent).toContain("shot.png");
  expect(host.textContent).toContain(t("msg.fileGone"));
  expect(host.innerHTML).not.toContain("width: 480");
});

test("its Iridium not connected: said so", async () => {
  status = 409;
  try {
    act(() =>
      root.render(
        <Tooltip.Provider>
          <Files session="otae/ch1" files={[{ ...pic, ref: "otae/abcdefghij" }]} />
        </Tooltip.Provider>,
      ),
    );
    act(() => void host.querySelector("img")!.dispatchEvent(new Event("error")));
    await settle();
    expect(host.textContent).toContain(t("status.offline"));
  } finally {
    status = 422;
  }
});

test("an HTML page not there: no frame", async () => {
  act(() => root.render(<HTMLPreview url="/v1/internal/sessions/ch1/files/abcdefghij?v=1" name="page.html" />));
  await settle();
  expect(asked).toEqual(["/v1/internal/sessions/ch1/files/abcdefghij/info"]);
  expect(host.querySelector("iframe")).toBeNull();
  expect(host.textContent).toContain(t("msg.fileGone"));
});

test("an HTML page there: its frame", async () => {
  status = 200;
  try {
    act(() => root.render(<HTMLPreview url="/v1/internal/sessions/ch1/files/abcdefghij?v=1" name="page.html" />));
    await settle();
    expect(host.querySelector("iframe")?.getAttribute("src")).toBe("/v1/internal/sessions/ch1/files/abcdefghij?v=1&preview=html");
  } finally {
    status = 422;
  }
});
