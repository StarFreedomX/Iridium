// Rows dragged to a new place (reorder.ts): the key a session is dropped at, and the groups' order.
import type { Color } from "../src/api/types.gen";
import { describe, expect, test } from "vitest";
import type { Session } from "../src/api/types.gen";
import { placeGroup, placeSession, sortList } from "../src/reorder";
import { buildTree, nodeGroupKey, withNodes } from "../src/tree";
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


  test("linked node groups interleave with local groups via group_order while scratch and unsorted stay last", () => {
    const ws = (id: number, more: Record<string, unknown> = {}) => ({ id, name: `g${id}`, path: `/g${id}`, ...more });
    const farWs = (node: string, id: number) => ({ id, name: `${node}-${id}`, path: "", node });
    const localSessions = [
      s("s1", 100, { workspace: 1, cwd: "/g1", channel: true }),
      s("s2", 200, { workspace: 2, cwd: "/g2", channel: true }),
      s("s3", 300, { workspace: 3, cwd: "/tmp/scratch", channel: true }),
      s("s0", 50, { workspace: 0, cwd: "/loose", channel: true }),
    ];
    const localGuilds = [ws(1), ws(2), ws(3, { scratch: true })];
    const farGuilds = [farWs("bee", 5), farWs("bee", 6)];
    const farSessions = [
      s("bee/c5", 400, { workspace: 5, node: "bee" }),
      s("bee/c6", 350, { workspace: 6, node: "bee" }),
    ];

    // Without custom order: local groups, then linked groups in default order, then scratch, then w0.
    const baseGuilds = { guilds: localGuilds, folders: [] };
    const defaultTree = withNodes(buildTree(localSessions, localGuilds, "Unsorted", 0, undefined, placesOf(baseGuilds)), farGuilds, farSessions, placesOf(baseGuilds));
    expect(defaultTree.workspaces.map((w) => w.key)).toEqual(["w1", "w2", "wbee/5", "wbee/6", "w3", "w0"]);

    // Drag wbee/5 above w2: placeGroup + withGroupOrder persists mixed order in guilds.order.
    const shownKeys = defaultTree.workspaces.filter((w) => w.id !== 0 && !w.scratch).map((w) => w.key);
    const nextKeys = placeGroup(placesOf(baseGuilds).groups, shownKeys, nodeGroupKey("bee", 5), "w2", "top");
    expect(nextKeys).toEqual(["w1", "wbee/5", "w2", "w3", "wbee/6"]);
    const updated = withGroupOrder(baseGuilds, nextKeys);
    expect(placesOf(updated).groups).toEqual(["w1", "wbee/5", "w2", "w3", "wbee/6"]);

    // Rebuilding tree with updated places interleaves wbee/5 between w1 and w2, keeping scratch & w0 at end.
    const reorderedTree = withNodes(buildTree(localSessions, updated.guilds, "Unsorted", 0, undefined, placesOf(updated)), farGuilds, farSessions, placesOf(updated));
    expect(reorderedTree.workspaces.map((w) => w.key)).toEqual(["w1", "wbee/5", "w2", "wbee/6", "w3", "w0"]);
    expect(reorderedTree.top.map((w) => w.key)).toEqual(["w1", "wbee/5", "w2", "wbee/6", "w3", "w0"]);
  });
});
