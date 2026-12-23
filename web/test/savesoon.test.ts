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

test("one an agent works in is written as first come, then 30 s after it began to change; an idle one at once", async () => {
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
    await vi.advanceTimersByTimeAsync(1_000);
  };
  await piece("works");
  await piece("rests");
  expect(puts).toEqual(["chat:works", "chat:rests"]);
  puts.length = 0;
  for (let i = 0; i < 20; i++) await piece("works");
  expect(puts).toEqual([]);
  await piece("rests");
  expect(puts).toEqual(["chat:rests"]);
  for (let i = 0; i < 14; i++) await piece("works");
  expect(puts).toEqual(["chat:rests", "chat:works"]);
  vi.unstubAllGlobals();
  vi.useRealTimers();
});
