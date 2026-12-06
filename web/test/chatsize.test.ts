// The sizes (chat/size.ts): the words and the conversation, each set on its own; at their own size
// all 1 (a 28px face, 23px lines) and nothing kept; set, kept a layer a key and put on the root;
// out of range not taken; the single level kept before mapped once to the two, then let go.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { beforeEach, expect, test, vi } from "vitest";

const load = () => import("../src/chat/size");
const root = (l: string) => document.documentElement.style.getPropertyValue(`--s-${l}`);

beforeEach(() => {
  vi.resetModules();
  localStorage.clear();
  document.documentElement.removeAttribute("style");
});

test("at their own size: all 1, a 28px face, a 16px logo, 23px lines; nothing on the root", async () => {
  const { RANGE, chatBodyLine, chatLogoSize, applyChatSizes } = await load();
  expect(RANGE.body).toMatchObject({ base: 15, min: 13, max: 20 });
  expect(RANGE.chat).toMatchObject({ base: 16, min: 14, max: 19 });
  expect(chatBodyLine({ body: 1, chat: 1, ui: 1 })).toBe(23);
  expect(chatLogoSize(28)).toBe(16);
  applyChatSizes();
  expect(root("body")).toBe("");
  expect(root("chat")).toBe("");
});

test("each layer on its own: kept, on the root; back at its own, nothing kept; out of range not taken", async () => {
  const { setLayer, applyChatSizes } = await load();
  applyChatSizes();
  setLayer("body", 17);
  expect(localStorage.getItem("ui-size:body")).toBe("17");
  expect(Number(root("body"))).toBeCloseTo(17 / 15);
  expect(root("chat")).toBe("");
  setLayer("chat", 18);
  expect(localStorage.getItem("ui-size:chat")).toBe("18");
  expect(Number(root("chat"))).toBeCloseTo(18 / 16);
  setLayer("chat", 20);
  setLayer("body", 12);
  setLayer("body", 15.5);
  expect(localStorage.getItem("ui-size:chat")).toBe("18");
  expect(localStorage.getItem("ui-size:body")).toBe("17");
  setLayer("body", 15);
  expect(localStorage.getItem("ui-size:body")).toBeNull();
  expect(root("body")).toBe("");
});

test("kept steps come back; one out of range is the layer's own", async () => {
  localStorage.setItem("ui-size:body", "19");
  localStorage.setItem("ui-size:chat", "40");
  const { applyChatSizes } = await load();
  applyChatSizes();
  expect(Number(root("body"))).toBeCloseTo(19 / 15);
  expect(root("chat")).toBe("");
});

test("the single level kept before: its words' and conversation's steps, once; the older px sizes let go", async () => {
  localStorage.setItem("ui-size", "6");
  localStorage.setItem("chat-size-px:sender", "40");
  localStorage.setItem("chat-size-px:body", "9");
  await load();
  expect(localStorage.getItem("ui-size")).toBeNull();
  expect(localStorage.getItem("ui-size:body")).toBe("19");
  expect(localStorage.getItem("ui-size:chat")).toBe("18");
  expect(localStorage.getItem("ui-size:ui")).toBeNull();
  expect(localStorage.getItem("chat-size-px:sender")).toBeNull();
  expect(localStorage.getItem("chat-size-px:body")).toBeNull();
  vi.resetModules();
  localStorage.clear();
  localStorage.setItem("ui-size", "2");
  await load();
  expect(localStorage.getItem("ui-size:body")).toBe("17");
  expect(localStorage.getItem("ui-size:chat")).toBeNull();
});

test("styles.css: the layers 1 by default, no staged table", () => {
  const css = readFileSync(join(import.meta.dirname, "../src/styles.css"), "utf8");
  expect(css).toMatch(/--s-body: 1;\s*--s-chat: 1;\s*--s-ui: 1;/);
  expect(css).not.toContain("data-size");
});
