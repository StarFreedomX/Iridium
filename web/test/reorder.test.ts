// Rows dragged to a new place (reorder.ts): the key a session is dropped at, and the groups' order.
import type { Color } from "../src/api/types.gen";
import { describe, expect, test } from "vitest";
import type { Session } from "../src/api/types.gen";
import { placeSession, sortList } from "../src/reorder";
import { colorsOf, placesOf, withGroupOrder, withMark } from "../src/guilds";

const s = (id: string, updatedAt: number, more: Partial<Session> = {}) => ({ id, updatedAt, agent: "claude", cwd: "/w", status: "idle", hosted: false, live: false, ...more }) as Session;

describe("reorder", () => {
  const p1 = s("p1", 50, { pinned: true });
  const p2 = s("p2", 40, { pinned: true });
  const a = s("a", 300);
  const b = s("b", 200);
  const c = s("c", 100);
  const sibs = sortList([c, a, p2, b, p1]);

  test("a session between two, at the top, at the foot", () => {
    expect(placeSession(sibs, c, a, "bottom")).toEqual({ order: 250, pinned: false });
    expect(placeSession(sibs, c, a, "top", 1000)).toEqual({ order: 1000, pinned: false });
    expect(placeSession(sibs, a, c, "bottom")).toEqual({ order: -900, pinned: false });
    // B above A: the key between A and the one above it would be, A's own at the top.
    const placed = placeSession(sibs, b, a, "top", 0);
    expect(sortList([...sibs.filter((x) => x.id !== "b"), { ...b, ...placed }]).map((x) => x.id)).toEqual(["p1", "p2", "b", "a", "c"]);
  });

});

describe("folders", () => {

  test("the carried guilds: places and colours made from them, a mark put, the groups reordered", () => {
    const ws = (id: number) => ({ id, name: `g${id}`, path: `/g${id}` });
    const g = { guilds: [ws(1), ws(2)], folders: [{ path: "/w/x", pinned: true, color: "red" as const }] };
    expect(placesOf(g)).toEqual({ groups: ["w1", "w2"], order: {}, pinned: ["/w/x"] });
    expect(placesOf(g)).toBe(placesOf(g));
    expect(colorsOf(g)).toEqual({ "/w/x": "red" });
    const put = withMark(g, "/w/z", { order: 5, pinned: true });
    expect(placesOf(put)).toEqual({ groups: ["w1", "w2"], order: { "/w/z": 5 }, pinned: ["/w/x", "/w/z"] });
    expect(withMark(withMark(g, "/w/x", { pinned: false }), "/w/x", { color: "" as Color }).folders).toEqual([]);
    expect(withGroupOrder(g, ["w2"]).guilds.map((w) => w.id)).toEqual([2, 1]);
  });

});
