// 大小 (chat/size.ts): one level, three layers from one table; level 0 the page's own; kept on
// this browser (nothing at 0), the old px sizes let go; the root's data-size and styles.css's
// table agree with LEVELS.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { beforeEach, expect, test, vi } from "vitest";

const load = () => import("../src/chat/size");

beforeEach(() => {
  vi.resetModules();
  localStorage.clear();
  delete document.documentElement.dataset.size;
});

test("level 0 is all 1: a 28px face, a 16px logo, 23px lines", async () => {
  const { LEVELS, chatBodyLine, chatLogoSize } = await load();
  const zero = LEVELS.find((s) => s.level === 0)!;
  expect([zero.body, zero.chat, zero.ui]).toEqual([1, 1, 1]);
  expect(chatBodyLine(zero)).toBe(23);
  expect(chatLogoSize(28)).toBe(16);
});

test("each step up grows; no layer ever shrinks", async () => {
  const { LEVELS, MIN_LEVEL, MAX_LEVEL } = await load();
  expect(LEVELS.map((s) => s.level)).toEqual(Array.from({ length: MAX_LEVEL - MIN_LEVEL + 1 }, (_, i) => MIN_LEVEL + i));
  for (let i = 1; i < LEVELS.length; i++) {
    const [a, b] = [LEVELS[i - 1]!, LEVELS[i]!];
    expect(b.body).toBeGreaterThanOrEqual(a.body);
    expect(b.chat).toBeGreaterThanOrEqual(a.chat);
    expect(b.ui).toBeGreaterThanOrEqual(a.ui);
    expect(b.body + b.chat + b.ui).toBeGreaterThan(a.body + a.chat + a.ui);
  }
});

test("styles.css's [data-size] rules are LEVELS", async () => {
  const { LEVELS } = await load();
  const css = readFileSync(join(import.meta.dirname, "../src/styles.css"), "utf8");
  for (const s of LEVELS) {
    if (!s.level) continue;
    const rule = css.match(new RegExp(`:root\\[data-size="${s.level}"\\] \\{([^}]*)\\}`))?.[1] ?? "";
    const of = (layer: string) => {
      const m = rule.match(new RegExp(`--s-${layer}: calc\\((\\d+) / (\\d+)\\)`));
      return m ? Number(m[1]) / Number(m[2]) : 1;
    };
    expect([of("body"), of("chat"), of("ui")]).toEqual([s.body, s.chat, s.ui]);
  }
});

test("kept on this browser, on the root; level 0 keeps nothing; out of the table not taken", async () => {
  const { applyChatSizes, setChatLevel, MAX_LEVEL } = await load();
  applyChatSizes();
  expect(document.documentElement.dataset.size).toBeUndefined();
  setChatLevel(3);
  expect(localStorage.getItem("ui-size")).toBe("3");
  expect(document.documentElement.dataset.size).toBe("3");
  setChatLevel(MAX_LEVEL + 1);
  setChatLevel(1.5);
  expect(document.documentElement.dataset.size).toBe("3");
  setChatLevel(0);
  expect(localStorage.getItem("ui-size")).toBeNull();
  expect(document.documentElement.dataset.size).toBeUndefined();
});

test("a kept level comes back; the old px sizes are let go", async () => {
  localStorage.setItem("ui-size", "-2");
  localStorage.setItem("chat-size-px:sender", "40");
  localStorage.setItem("chat-size-px:body", "9");
  const { applyChatSizes } = await load();
  applyChatSizes();
  expect(document.documentElement.dataset.size).toBe("-2");
  expect(localStorage.getItem("chat-size-px:sender")).toBeNull();
  expect(localStorage.getItem("chat-size-px:body")).toBeNull();
});

test("a level kept that is no level: the page's own", async () => {
  localStorage.setItem("ui-size", "12");
  const { applyChatSizes } = await load();
  applyChatSizes();
  expect(document.documentElement.dataset.size).toBeUndefined();
});
