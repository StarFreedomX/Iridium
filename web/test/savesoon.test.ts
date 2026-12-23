// device/chats.ts saveSoon: a chat being written in is not written whole at each piece.
import { expect, test, vi } from "vitest";
import type { Session } from "../src/api/types.gen";

const puts: string[] = [];
vi.mock("../src/device/store", async (real) => ({
  ...(await real<typeof import("../src/device/store")>()),
  getConf: async () => ({ chats: true }),
  db: async () => ({ transaction: () => ({ objectStore: (s: string) => ({ put: (v: { key: string }) => s === "chats" && puts.push(v.key) }) }) }),
  done: async () => {},
}));

test("a chat an agent works in is not written whole at each piece, but what came last is; an idle one is at each", async () => {
  vi.useFakeTimers();
  vi.stubGlobal("requestIdleCallback", undefined);
  const { saveSoon } = await import("../src/device/chats");
  const { channelLog } = await import("../src/chat/channel/log");
  const { setCarried } = await import("../src/store");
  setCarried("list", [{ id: "works", status: "running" }, { id: "rests", status: "idle" }] as Session[]);
  const piece = async (id: string) => {
    const { log } = channelLog(id);
    log.loaded = true;
    log.msgs = [{ n: log.version + 1, text: "a" } as never];
    log.version++;
    saveSoon(id);
    await vi.advanceTimersToNextTimerAsync();
  };
  await piece("works");
  await piece("rests");
  expect(puts).toEqual(["chat:works", "chat:rests"]);
  puts.length = 0;
  for (let i = 0; i < 5; i++) await piece("works");
  expect(puts).toEqual([]);
  for (let i = 0; i < 1_000 && !puts.length; i++) await vi.advanceTimersToNextTimerAsync();
  expect(puts).toEqual(["chat:works"]);
  for (let i = 0; i < 2; i++) await piece("rests");
  expect(puts).toEqual(["chat:works", "chat:rests", "chat:rests"]);
  vi.unstubAllGlobals();
  vi.useRealTimers();
});
