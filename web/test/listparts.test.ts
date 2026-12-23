// The list in two on the stream (stream.ts, the server's session.LiveKey; kumo, 2026-12-18): the
// sessions not archived ("live") and those archived ("archived") come apart, and are carried as
// "list", whole; the archived ones are not sent again as the others change.
import { afterAll, expect, test, vi } from "vitest";
import type { RowsChange, Session } from "../src/api/types.gen";
import { getCarried } from "../src/store";
import { follow } from "../src/stream";

class Sock {
  static last: Sock | undefined;
  static OPEN = 1;
  static CLOSED = 3;
  static CONNECTING = 0;
  readyState = 1;
  sent: string[] = [];
  onopen?: () => void;
  onmessage?: (m: { data: string }) => void;
  onclose?: () => void;
  constructor() {
    Sock.last = this;
  }
  send(s: string) {
    this.sent.push(s);
  }
  close() {}
}
vi.stubGlobal("WebSocket", Sock);
afterAll(() => vi.unstubAllGlobals());

const s = (id: string, archived = false): Session => ({ id, agent: "claude", cwd: "/w", status: "idle", hosted: true, live: true, updatedAt: 1, ...(archived ? { archived } : {}) });
const state = (key: string, value: unknown) => Sock.last!.onmessage!({ data: JSON.stringify({ op: 7, body: { type: "state", data: { key, value } } }) });
const ids = () => getCarried<Session[]>("list")?.map((x) => x.id);

test("live and archived are carried as one list; either may change alone", () => {
  follow(null);
  Sock.last!.onopen!();
  expect(JSON.parse(Sock.last!.sent[0]!).body._watch).toEqual(expect.arrayContaining(["live", "archived"]));
  expect(JSON.parse(Sock.last!.sent[0]!).body._watch).not.toContain("list");
  state("live", [s("a"), s("b")]);
  expect(ids()).toEqual(["a", "b"]);
  state("archived", [s("old", true)]);
  expect(ids()).toEqual(["a", "b", "old"]);
  // Only the live part again: the archived ones stay.
  state("live", [s("a")]);
  expect(ids()).toEqual(["a", "old"]);
  // One archived: it leaves one part and comes in the other.
  state("archived", [s("a", true), s("old", true)]);
  state("live", []);
  expect(ids()).toEqual(["a", "old"]);
  expect(getCarried<Session[]>("list")?.every((x) => x.archived)).toBe(true);
});

test("a part whole once goes on by the rows that changed; the others stay the objects they were", () => {
  const rows = (key: string, rows: RowsChange) => Sock.last!.onmessage!({ data: JSON.stringify({ op: 7, body: { type: "state", data: { key, rows } } }) });
  expect(JSON.parse(Sock.last!.sent[0]!).body._rows).toBe(true);
  state("live", [s("a"), s("b"), s("c")]);
  state("archived", [s("old", true)]);
  const was = getCarried<Session[]>("list")!;
  // c said something and is first now, b is gone, d is new, last.
  rows("live", { set: [{ at: 0, row: { ...s("c"), last: { role: "assistant", text: "hi" } } }, { at: 2, row: s("d") }], gone: ["b"] });
  expect(ids()).toEqual(["c", "a", "d", "old"]);
  const now = getCarried<Session[]>("list")!;
  expect(now[0]!.last?.text).toBe("hi");
  expect(now[1]).toBe(was[0]);
  expect(now[3]).toBe(was[3]);
  // One archived: gone from one part, put in the other.
  rows("live", { gone: ["a"] });
  rows("archived", { set: [{ at: 1, row: s("a", true) }] });
  expect(ids()).toEqual(["c", "d", "old", "a"]);
  // A stream opened again begins whole.
  state("live", [s("e")]);
  expect(ids()).toEqual(["e", "old", "a"]);
});
