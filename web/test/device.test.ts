// The device's own cache (docs/plan.md "本机缓存"): what a sweep lets go, what the worker keeps,
// and that the worker and the page have one database.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, test } from "vitest";
import type { Block } from "../src/api/types.gen";
import { DB, DB_VERSION, DEFAULTS, plan, type Entry } from "../src/device/store";
import { KEY_DB } from "../src/devicekey";

const DAY = 86_400_000;
const MB = 1024 * 1024;
const now = 100 * DAY;
const e = (key: string, size: number, daysAgo: number, cat: Entry["cat"] = "image"): Entry => ({ key, cat, size, used: now - daysAgo * DAY });

describe("a sweep", () => {
  test("past the size, the least lately used first, till the rest is within it", () => {
    const es = [e("new", 60 * MB, 0), e("old", 60 * MB, 3), e("mid", 60 * MB, 1, "face"), e("chat", 30 * MB, 2, "chat")];
    // 210 MB over 200: the oldest alone.
    expect(plan(es, now, DEFAULTS)).toEqual(["old"]);
    // Within 100: old, chat, mid let go, new left.
    expect(plan(es, now, { ...DEFAULTS, capMB: 100 })).toEqual(["old", "chat", "mid"]);
    expect(plan(es, now, { ...DEFAULTS, capMB: 1000 })).toEqual([]);
  });
});

describe("a chat's copy", async () => {
  const { newestPage } = await import("../src/device/chats");
  const { ChannelLog } = await import("../src/chat/channel/log");
  const blk = (line: number, kind: Block["kind"], text?: string, sub = 0): Block => ({ at: `${line}.${sub}`, kind, text });

  test("keeps the newest page: back to 20 things said, from a line's first block", () => {
    const blocks: Block[] = [];
    for (let i = 0; i < 30; i++) blocks.push(blk(i * 2, "user", `q${i}`), blk(i * 2 + 1, "tool", undefined, 0), blk(i * 2 + 1, "assistant", `a${i}`, 1));
    const p = newestPage(blocks, 0, false);
    expect(p.blocks[0]!.at).toBe("40.0");
    expect(p.blocks.length).toBe(30);
    expect([p.start, p.end, p.more]).toEqual([40, 60, true]);
    // A short chat whole.
    const few = blocks.slice(0, 6);
    expect(newestPage(few, 0, false)).toEqual({ blocks: few, start: 0, end: 4, more: false });
  });

  test("the channel's copy: a message taken back since goes, a reaction since comes", async () => {
    const msg = (n: number, text: string, reactions?: { emoji: string; count: number; users: { id: string }[] }[]) => ({ id: String(n), content: text, user: { id: "u", name: "u" }, _data: { ...(reactions ? { reactions } : {}) } });
    const log = new ChannelLog("c", async () => ({ data: [], start: 0, end: 0, more: false }) as never);
    const { msgOf } = await import("../src/chat/channel/lib");
    log.restore([msgOf(msg(1, "a") as never)!, msgOf(msg(2, "b") as never)!, msgOf(msg(3, "c") as never)!], false);
    expect(log.msgs.map((m) => m.n)).toEqual([1, 2, 3]);
    log.take({ data: [msg(1, "a"), msg(3, "c"), msg(4, "d")], start: 1, end: 4, more: false } as never);
    expect(log.msgs.map((m) => m.n)).toEqual([1, 3, 4]);
    expect(log.restored).toBe(false);
    expect(log.late).toBe(1);
  });

});

// The device's key had the cache's database too (2026-12-03..08): whichever page made "ir-device"
// first had its stores alone, and where the web app had run the login page kept no key: every
// login there unbound, the desktop app's gone at each restart. Each has its own now.
test("the device's key is kept apart from the cache", () => {
  const gate = readFileSync(join(__dirname, "../../internal/webapp/web/gate.js"), "utf8");
  const key = readFileSync(join(__dirname, "../src/devicekey.ts"), "utf8");
  expect(gate.match(/const KEY_DB = '([^']+)'/)?.[1]).toBe(KEY_DB);
  expect(KEY_DB).not.toBe(DB);
  expect(DB_VERSION).toBeGreaterThan(1); // the cache's stores made where only the key's were
  // "ir-device" opened by the key's code only without a version (the old key read): never made there.
  for (const src of [gate, key]) expect(src).not.toMatch(/indexedDB\.open\(["']ir-device["'],/);
});
