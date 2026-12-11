// What is not on this Iridium carries its node's face at its own face's lower right (kumo,
// 2026-12-08, docs/node.md "目标"): one lookup (node.ts nodeOf), one badge (nodebadge.tsx); a card
// says 节点：<name>; a remote group not connected is greyed and says 已断开.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test } from "vitest";
import type { App, Session, Workspace } from "../src/api/types.gen";
import { MemberFace } from "../src/chat/channel/face";
import { WithNode } from "../src/nodebadge";
import { buildTree } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const roots: ReturnType<typeof createRoot>[] = [];
afterEach(() => {
  for (const r of roots.splice(0)) act(() => r.unmount());
  document.body.innerHTML = "";
});

function renderWithApps(ui: ReactNode) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const app = (id: string, name: string): App => ({ id, name, type: "iridium", online: true, usedToday: 0 });
  client.setQueryData(["apps"], { apps: [app("otae", "Otae-1"), app("starfx", "StarFX")], logins: [], invites: [] });
  const box = document.createElement("div");
  document.body.append(box);
  const root = createRoot(box);
  roots.push(root);
  act(() =>
    root.render(
      <QueryClientProvider client={client}>
        <Tooltip.Provider>{ui}</Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  return box;
}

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

test("useNode/MemberFace shows true running node and omits badge when running on this node", () => {
  // This Iridium is "home" (setup.ts <meta name="ir-node">).
  // An agent in otae's channel running locally on "home" must NOT fall back to otae's badge.
  const onHome = renderWithApps(<MemberFace member="otae/agent:s1" name="Sora" agent="claude" node="home" size={18} />);
  expect(onHome.querySelector("[data-node]")).toBeNull();

  // An agent in otae's channel running on third node "starfx" carries starfx's badge.
  const onStar = renderWithApps(<MemberFace member="otae/agent:s2" name="Haru" agent="claude" node="starfx" size={18} />);
  expect(onStar.querySelector("[data-node]")?.getAttribute("data-node")).toBe("starfx");

  // An agent running on otae itself carries otae's badge.
  const onOtae = renderWithApps(<MemberFace member="otae/agent:s3" name="Mio" agent="claude" node="otae" size={18} />);
  expect(onOtae.querySelector("[data-node]")?.getAttribute("data-node")).toBe("otae");

  // A bare remote identity with no explicit node still falls back to its ID's node.
  const bare = renderWithApps(<WithNode of="otae/kumo" size={18}><span /></WithNode>);
  expect(bare.querySelector("[data-node]")?.getAttribute("data-node")).toBe("otae");
});
