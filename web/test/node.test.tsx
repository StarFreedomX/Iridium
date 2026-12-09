// What is not on this Iridium carries its node's face at its own face's lower right (kumo,
// 2026-12-08, docs/node.md "目标"): one lookup (node.ts nodeOf), one badge (nodebadge.tsx); a card
// says 节点：<name>; a remote group not connected is greyed and says 已断开.
import { expect, test } from "vitest";
import type { Session, Workspace } from "../src/api/types.gen";
import { buildTree } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

test("a group the server says is another Iridium's is that node's in the sidebar's tree", () => {
  const ses = (id: string, workspace: number) => ({ id, cwd: "/w", updatedAt: 1, agent: "claude", status: "idle", hosted: true, live: false, channel: true, workspace }) as Session;
  // Fixture: the field the server is to send (docs/node.md "Link 共享"); read through nodeOf only.
  const ws = [{ id: 1, name: "proj", path: "/w" }, { id: 2, name: "shared", path: "/w", _data: { node: "bee" } }] as Workspace[];
  const tree = buildTree([ses("a", 1), ses("b", 2)], ws, "-", 0);
  expect(tree.workspaces.map((w) => [w.key, w.node])).toEqual([
    ["w1", undefined],
    ["w2", "bee"],
  ]);
});
