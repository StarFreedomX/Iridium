import { expect, test } from "vitest";
import type { Session, Workspace } from "../src/api/types.gen";
import { buildTree, mineTree } from "../src/tree";

// 只看自己: the rows mine alone, the archive's too; a group with none goes, but one own keeps, or
// one a kept group is in.
test("mineTree", () => {
  const ch = (id: string, workspace: number, x: Partial<Session> = {}) => ({ id, title: id, agent: "", cwd: "", status: "idle", hosted: false, live: false, updatedAt: 1, channel: true, workspace, ...x }) as unknown as Session;
  const ws = (id: number, x: Partial<Workspace> = {}) => ({ id, name: `g${id}`, path: "", ...x }) as Workspace;
  const list = [ch("mine1", 1), ch("theirs1", 1), ch("theirs2", 2), ch("theirs3", 3), ch("mine4", 4), ch("theirs5", 5), ch("old", 1, { archived: true }), ch("mineOld", 1, { archived: true })];
  const t = buildTree(list, [ws(1), ws(2), ws(3), ws(4, { parent: 3 }), ws(5)], "未归类");
  const m = mineTree(t, (s) => s.id.startsWith("mine"), (w) => w.id === 5);
  expect(m.workspaces.map((w) => [w.id, w.rows.length, w.count]).sort()).toEqual([[1, 1, 1], [3, 0, 0], [4, 1, 1], [5, 0, 0]]);
  expect(m.archived.map((s) => s.id)).toEqual(["mineOld"]);
});
