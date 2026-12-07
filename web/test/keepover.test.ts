// What the page keeps of itself over a load for a new build (keepover.ts; kumo, 2026-12-07): saved
// at once, drawn in place as it comes back. Fields by data-keep (words, caret, scroll, focus),
// boxes by data-keep-scroll, state by key; your messages that did not go (channel/log.ts).
import { act, createElement } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import type { Sent } from "../src/chats";
import { applyField, collect, putBack, readSaved, type Saved } from "../src/keepover";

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

describe("saved", () => {
  test("each kept field's words, caret and selection, the focused one marked; boxes scrolled; state by key", () => {
    const a = field("textarea", "composer:c1", "hello world");
    const b = field("input", "jump", "abc");
    (field("input", "secret", "x") as HTMLInputElement).type = "password";
    const plain = document.createElement("input");
    plain.value = "not kept";
    document.body.append(plain);
    a.setSelectionRange(2, 5);
    b.focus();
    b.setSelectionRange(1, 1);
    const list = document.createElement("div");
    list.dataset.keepScroll = "sidebar";
    list.scrollTop = 120;
    document.body.append(list);
    const s = collect(document, document.activeElement, [["quote:c1", () => ({ n: 3 })], ["none", () => null], ["bad", () => { throw new Error("x"); }]], 1000);
    expect(s.fields["composer:c1"]).toMatchObject({ v: "hello world", s: 2, e: 5 });
    expect(s.fields["composer:c1"]!.focus).toBeUndefined();
    expect(s.fields.jump).toMatchObject({ v: "abc", s: 1, e: 1, focus: true });
    expect(Object.keys(s.fields).sort()).toEqual(["composer:c1", "jump"]);
    expect(s.scrolls).toEqual({ sidebar: 120 });
    expect(s.state).toEqual({ "quote:c1": { n: 3 } });
    expect(s.at).toBe(1000);
  });

  test("read once, and only for the load just after", () => {
    const s: Saved = { at: 1000, state: { a: 1 }, fields: {}, scrolls: {} };
    sessionStorage.setItem("ir:over", JSON.stringify(s));
    expect(readSaved(sessionStorage, 2000)?.state).toEqual({ a: 1 });
    expect(readSaved(sessionStorage, 2000)).toBeNull();
    sessionStorage.setItem("ir:over", JSON.stringify(s));
    expect(readSaved(sessionStorage, 1000 + 61_000)).toBeNull();
    sessionStorage.setItem("ir:over", "{");
    expect(readSaved(sessionStorage, 2000)).toBeNull();
  });
});

describe("put back", () => {
  test("caret, selection and focus; at most at the end of other words", () => {
    const a = field("textarea", "k", "hello world");
    applyField(a, { v: "hello world", s: 6, e: 11, top: 0, focus: true });
    expect([a.selectionStart, a.selectionEnd]).toEqual([6, 11]);
    expect(document.activeElement).toBe(a);
    const b = field("input", "j", "hi");
    applyField(b, { v: "hello", s: 4, e: 5, top: 0 });
    expect([b.selectionStart, b.selectionEnd]).toEqual([2, 2]);
    expect(document.activeElement).toBe(a);
  });

  test("each field and box once, as it is in the page; what is not yet waits", () => {
    const saved: Saved = { at: 0, state: {}, fields: { k: { v: "abc", s: 1, e: 2, top: 0, focus: true }, later: { v: "", s: 0, e: 0, top: 0 } }, scrolls: { sidebar: 50 } };
    const a = field("input", "k", "abc");
    expect(putBack(document, saved)).toBe(true);
    expect([a.selectionStart, a.selectionEnd]).toEqual([1, 2]);
    expect(document.activeElement).toBe(a);
    a.setSelectionRange(3, 3);
    putBack(document, saved);
    expect(a.selectionStart).toBe(3);
    field("input", "later", "");
    const list = document.createElement("div");
    list.dataset.keepScroll = "sidebar";
    document.body.append(list);
    expect(putBack(document, saved)).toBe(false);
    expect(list.scrollTop).toBe(50);
  });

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

  test("back in their chat's log as it is made", async () => {
    sessionStorage.setItem("ir:over", JSON.stringify({ at: Date.now(), state: { unsent: { c1: [{ key: "x", text: "hi", files: [], from: 4, place: 4.5, failed: "" }] } }, fields: {}, scrolls: {} }));
    const { channelLog, anyUnsentChannel } = await import("../src/chat/channel/log");
    expect(channelLog("c1").log.sent.map((x) => [x.key, x.place, x.failed])).toEqual([["x", 4.5, ""]]);
    expect(channelLog("c2").log.sent).toEqual([]);
    expect(anyUnsentChannel()).toBe(true);
  });
});
