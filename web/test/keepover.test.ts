// What the page keeps of itself over a load for a new build (keepover.ts; kumo, 2026-12-07): saved
// at once, drawn in place as it comes back. Fields by data-keep (words, caret, scroll, focus),
// boxes by data-keep-scroll, state by key; your messages that did not go (channel/log.ts).
import { act, createElement } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import type { Sent } from "../src/chats";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

beforeEach(() => {
  document.body.innerHTML = "";
  sessionStorage.clear();
});
afterEach(() => {
  document.body.innerHTML = "";
  vi.resetModules();
});

const field = (tag: "input" | "textarea", key: string, value: string) => {
  const el = document.createElement(tag);
  el.dataset.keep = key;
  el.value = value;
  document.body.append(el);
  return el;
};

describe("put back", () => {

  test("a whole load: saved, read as the page starts, drawn back as the fields come, state by useOver", async () => {
    const box = field("textarea", "composer:c1", "draft words");
    box.focus();
    box.setSelectionRange(3, 7);
    const mod = await import("../src/keepover");
    const stop = mod.keepOver("jumping", () => true);
    expect(await mod.saveOver()).toBe(true);
    stop();
    document.body.innerHTML = "";
    vi.resetModules();

    const again = await import("../src/keepover");
    expect(sessionStorage.getItem("ir:over")).toBeNull();
    expect(again.focusOver()).toBe("composer:c1");
    again.watchOver();
    const seen: boolean[] = [];
    function App() {
      const [jumping] = again.useOver("jumping", false);
      seen.push(jumping);
      return createElement("textarea", { "data-keep": "composer:c1", defaultValue: "draft words" });
    }
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    await act(async () => root.render(createElement(App)));
    await act(async () => {});
    const el = host.querySelector("textarea")!;
    expect(seen[0]).toBe(true);
    expect([el.selectionStart, el.selectionEnd]).toEqual([3, 7]);
    expect(document.activeElement).toBe(el);
    expect(again.focusOver()).toBeUndefined();
    // Drawn, it is taken: a later one starts as its own.
    expect(again.hasOver("jumping")).toBe(false);
    act(() => root.unmount());
  });
});

describe("messages that did not go", () => {
  test("the failed and those still going, by chat, without this page's picture copies", async () => {
    const { unsentOf } = await import("../src/chat/channel/log");
    const s = (x: Partial<Sent>): Sent => ({ key: x.key ?? "k", text: "hi", files: [], from: 0, ...x });
    const logs: [string, { log: { sent: Sent[] } }][] = [
      ["c1", { log: { sent: [s({ key: "failed", failed: "boom", files: [{ ref: "r", name: "a.png", type: "image/png", url: "blob:x" }] }), s({ key: "answered", at: 5, seq: 9 }), s({ key: "going" }), s({ key: "leaving", failed: "", leaving: true })] } }],
      ["c2", { log: { sent: [s({ key: "answered", at: 5 })] } }],
    ];
    const all = unsentOf(logs)!;
    expect(Object.keys(all)).toEqual(["c1"]);
    expect(all.c1!.map((x) => [x.key, x.failed])).toEqual([
      ["failed", "boom"],
      ["going", ""],
    ]);
    expect(all.c1![0]!.files[0]).toEqual({ ref: "r", name: "a.png", type: "image/png" });
    expect(unsentOf([["c2", { log: { sent: [] } }]])).toBeUndefined();
  });

});
