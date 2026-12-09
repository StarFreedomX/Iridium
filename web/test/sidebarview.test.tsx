// The sidebar's groups (kumo, 2026-12-01): one level, every group a row at the top, one whose
// folder is in another's too; the folders in a group by their paths, a/b under a. No 显示方式,
// no 按子文件夹拆开, no path after a group's name.
import { describe, expect, test } from "vitest";
import type { Session, Workspace } from "../src/api/types.gen";
import { buildTree, flat, type Folder, type WsNode } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const S = (id: string, cwd: string, workspace: number, more: Partial<Session> = {}): Session => ({ id, agent: "claude", cwd, status: "idle", hosted: true, live: true, updatedAt: 0, title: id, workspace, channel: !more.subagent, ...more });

/** A group as the tree draws it: its rows, a folder's folders in it. */
const shape = (w: WsNode): string => {
  const f = (x: Folder): string => `${x.name}${x.children.length ? `(${x.children.map(f).join(",")})` : ""}`;
  return `${w.name}{${w.rows.map((r) => (r.kind === "session" ? r.s.id : `[${f(r.f)}]`)).join(",")}}`;
};

describe("the groups", () => {
  const ws: Workspace[] = [
    { id: 1, name: "A", path: "/p/A" },
    { id: 2, name: "B", path: "/p/A/B" },
    { id: 3, name: "Y", path: "/p/A/x/y" },
    { id: 4, name: "R", path: "m:/p/A/r" },
    { id: 5, name: "u", path: "/home/u", only: true },
    { id: 6, name: "proj", path: "/home/u/proj" },
  ];
  const list = [
    S("a", "/p/A", 1),
    S("ax", "/p/A/x", 1),
    S("b", "/p/A/B", 2),
    S("bs", "/p/A/B/s", 2),
    S("bd", "/p/A/B/s/t", 2),
    S("bq", "/p/A/B/q/r", 2),
    S("y", "/p/A/x/y", 3),
    S("r", "/p/A/r", 4, { computer: "m", own: true }),
    S("u", "/home/u", 5),
    S("proj", "/home/u/proj", 6),
  ];
  test("every group at the top, those in another's folder too (kept as they are); the folders in one by their paths", () => {
    const tr = buildTree(list, ws, "未归类", 0, new Map());
    expect(tr.top.map(shape)).toEqual(["A{a,[x]}", "B{b,[s(t)],[q/r]}", "Y{y}", "R{r}", "u{u}", "proj{proj}"]);
    expect(tr.top).toEqual(tr.workspaces);
    // Alt+↑↓ goes as drawn.
    expect(flat(tr).map((s) => s.id)).toEqual(["a", "ax", "b", "bs", "bd", "bq", "y", "r", "u", "proj"]);
  });
});
