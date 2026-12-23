import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { QueryClientProvider } from "@tanstack/react-query";
import { queryClient } from "../src/api/client";
import { ServerHead } from "../src/serverrail";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let host: HTMLElement;
let root: ReturnType<typeof createRoot>;
const said: string[] = [];
const down = vi.fn();
const tell = (detail: unknown) => act(() => void dispatchEvent(new CustomEvent("ir-app", { detail })));
const one = (url: string, more = {}) => ({ url, host: url, current: false, joined: false, status: "", shell: false, roots: [], ...more });
const fold = () => host.querySelector<HTMLButtonElement>("[data-servers-fold]")!;
const row = () => host.querySelector<HTMLElement>("[data-server-rail]")!;

beforeEach(() => {
  // An iPhone's browser: no app fits it, its key opens the download page.
  vi.spyOn(navigator, "userAgent", "get").mockReturnValue("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Mobile");
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  act(() => root.render(<QueryClientProvider client={queryClient}><ServerHead onDownload={down} /></QueryClientProvider>));
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.restoreAllMocks();
  delete (window as { _wails?: unknown })._wails;
});

test("folded at first; the web page's row holds this Iridium and the app's download", () => {
  expect(fold().getAttribute("aria-expanded")).toBe("false");
  expect(row().parentElement!.hasAttribute("inert")).toBe(true);
  act(() => fold().click());
  expect(fold().getAttribute("aria-expanded")).toBe("true");
  expect(row().parentElement!.hasAttribute("inert")).toBe(false);
  expect(row().querySelectorAll("[aria-current]").length).toBe(1);
  expect(row().querySelector("a")!.href).toContain("github.com");
  const keys = [...row().querySelectorAll("button")];
  expect(keys.map((k) => k.textContent)).toEqual(["APP"]);
  act(() => keys[0]!.click());
  expect(down).toHaveBeenCalledOnce();
  act(() => fold().click());
});

test("the phone app's row: its servers, switched to by the app; what waits elsewhere told while folded", () => {
  (window as { _wails?: unknown })._wails = { invoke: (m: string) => void said.push(m) };
  const servers = [one("https://a", { current: true }), one("https://b", { asks: 2 }), one("https://c")];
  tell({ app: "ir-app", version: "", name: "", update: "", os: "android", servers });
  expect(fold().textContent).toBe("2");
  act(() => row().querySelector<HTMLButtonElement>('[aria-label="https://b"]')!.click());
  expect(said).toContain("ir:switch:https://b");
  expect(row().textContent).not.toContain("APP");
  // A computer's app has its own rail: this Iridium alone, no download.
  tell({ app: "ir-app", version: "", name: "", update: "", os: "darwin", servers });
  expect(row().querySelectorAll("button, a").length).toBe(0);
});
