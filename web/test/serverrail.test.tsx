import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { QueryClientProvider } from "@tanstack/react-query";
import { queryClient } from "../src/api/client";
import { t } from "../src/i18n";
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

test("the phone app's row: its servers, switched to by the app; what waits elsewhere told while folded", async () => {
  (window as { _wails?: unknown })._wails = { invoke: (m: string) => void said.push(m) };
  const servers = [one("https://a", { current: true }), one("https://b", { asks: 2 }), one("https://c")];
  tell({ app: "ir-app", version: "", name: "", update: "", os: "android", servers });
  expect(fold().textContent).toBe("2");
  act(() => row().querySelector<HTMLButtonElement>('[aria-label="https://b"]')!.click());
  expect(said).toContain("ir:switch:https://b");
  expect(row().textContent).not.toContain("APP");
  // The rail's keys in one menu, the update's only once there is one.
  const more = () => row().querySelector<HTMLButtonElement>("[aria-haspopup=menu]")!;
  const items = () => [...document.querySelectorAll<HTMLElement>("[role=menuitem]")];
  const press = async (n: number) => {
    await act(async () => more().click());
    const names = items().map((i) => i.textContent);
    await act(async () => items()[n]!.click());
    return names;
  };
  expect(await press(0)).toEqual([t("rail.add"), t("rail.hub"), t("rail.settings")]);
  expect(said.at(-1)).toBe("ir:add");
  await press(1);
  expect(said.at(-1)).toBe("ir:hub");
  await press(2);
  expect(said.at(-1)).toBe("ir:console");
  tell({ app: "ir-app", version: "", name: "", update: "v9.9.9", os: "android", servers, todo: 12 });
  expect(more().textContent).toBe("9+");
  expect(await press(1)).toEqual([t("rail.add"), t("rail.update", { v: "v9.9.9" }), `${t("rail.hub")}9+`, t("rail.settings")]);
  expect(said.at(-1)).toBe("ir:update:restart");
  // Unfolded, the rail stands beside the page: this Iridium alone.
  tell({ chrome: { keys: "", inset: 0, rail: true } });
  expect(row().querySelectorAll("button, a").length).toBe(0);
  tell({ chrome: { keys: "", inset: 0 } });
  expect(more()).not.toBeNull();
  // A computer's app has its own rail: this Iridium alone, no download.
  tell({ app: "ir-app", version: "", name: "", update: "", os: "darwin", servers });
  expect(row().querySelectorAll("button, a").length).toBe(0);
});
