// The desktop app shows this page in place of another (otae-c #88).
import { afterEach, expect, test, vi } from "vitest";
import "../src/irapp";

afterEach(() => (vi.useRealTimers(), delete (window as unknown as { _wails?: unknown })._wails));

// Told the app's look while hidden it took nothing (otae-c #156, #450: 设置 › 语言 changed, the
// Iridium pages kept theirs): shown again it asks the app, and takes what it is now.
test("shown again in the app: asks the app's look and takes it", () => {
  const invoke = vi.fn();
  (window as unknown as { _wails: unknown })._wails = { invoke };
  window.dispatchEvent(new Event("wails:runtime-config-ready"));
  document.dispatchEvent(new Event("visibilitychange"));
  expect(invoke).toHaveBeenCalledWith("ir:look");
  const width = vi.fn();
  addEventListener("ir-side-width", width);
  window.dispatchEvent(new CustomEvent("ir-app", { detail: { look: { theme: "dark", fun: false, lang: "zh", sidebarW: 280 } } }));
  expect(document.documentElement.lang).toBe("zh-CN");
  expect(width).toHaveBeenCalled();
  window.dispatchEvent(new CustomEvent("ir-app", { detail: { look: { lang: "en" } } }));
  expect(document.documentElement.lang).toBe("en");
});

// Sent to a row of its own from another's page (side.ts goto): it says it is drawn once that chat
// has come (read ahead as the row there was rested on), not before and then filled in (otae-c #558);
// what never comes is not waited for for ever.
test("coming in: drawn once what it is to show has come", async () => {
  vi.useFakeTimers();
  const invoke = vi.fn();
  (window as unknown as { _wails: unknown })._wails = { invoke };
  window.dispatchEvent(new Event("wails:runtime-config-ready"));
  const { settleAfter } = await import("../src/irapp");
  const said = () => invoke.mock.calls.some(([x]) => x === "ir:settled");
  const comeIn = () => {
    invoke.mockClear();
    window.dispatchEvent(new CustomEvent("ir-app", { detail: { settle: true } }));
  };
  /** How long it is till it says so. */
  const drawn = async () => {
    const from = Date.now();
    for (let i = 0; i < 1000 && !said(); i++) await vi.advanceTimersToNextTimerAsync();
    expect(said()).toBe(true);
    return Date.now() - from;
  };
  comeIn();
  const quick = await drawn();

  let came!: () => void;
  settleAfter(new Promise<void>((r) => (came = r)));
  comeIn();
  // As long as it takes with nothing to wait for.
  await vi.advanceTimersByTimeAsync(quick);
  expect(said()).toBe(false);
  came();
  await drawn();

  settleAfter(new Promise(() => {}));
  comeIn();
  await drawn();
});
