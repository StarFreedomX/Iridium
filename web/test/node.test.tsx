// What is another Iridium's says so: its groups in the sidebar's tree, its people by its name.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test } from "vitest";
import type { App, Session, Workspace } from "../src/api/types.gen";
import { PersonCard } from "../src/chat/channel/person";
import { YouBubble } from "../src/chat/said";
import { nodeName, stripNodePrefix, useNode, useNodeName } from "../src/nodebadge";
import type { Placed } from "../src/node";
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

function Probe({ of, name }: { of: Placed; name: string }) {
  const n = useNode(of);
  const label = useNodeName(of, name);
  return <span data-id={n?.id ?? ""} data-label={label}>{label}</span>;
}

test("a group the server says is another Iridium's is that node's in the sidebar's tree", () => {
  const ses = (id: string, workspace: number) => ({ id, cwd: "/w", updatedAt: 1, agent: "claude", status: "idle", hosted: true, live: false, channel: true, workspace }) as Session;
  const ws = [{ id: 1, name: "proj", path: "/w" }, { id: 2, name: "shared", path: "/w", _data: { node: "bee" } }] as Workspace[];
  const tree = buildTree([ses("a", 1), ses("b", 2)], ws, "-", 0);
  expect(tree.workspaces.map((w) => [w.key, w.node])).toEqual([
    ["w1", undefined],
    ["w2", "bee"],
  ]);
});

test("nodeName and useNodeName prefix linked people once and leave agent nicknames intact", () => {
  expect(nodeName("kumo", undefined)).toBe("kumo");
  expect(nodeName("kumo", { name: "otae" })).toBe("otae/kumo");
  expect(nodeName("otae/kumo", { name: "otae" })).toBe("otae/kumo");

  // This Iridium is "home" (setup.ts <meta name="ir-node">).
  const onHome = renderWithApps(<Probe of={{ member: "otae/agent:s1", node: "home" }} name="Sora" />);
  expect(onHome.querySelector("[data-id]")?.getAttribute("data-id")).toBe("");
  expect(onHome.textContent).toBe("Sora");

  const onStar = renderWithApps(<Probe of={{ member: "otae/agent:s2", node: "starfx" }} name="Haru" />);
  expect(onStar.querySelector("[data-id]")?.getAttribute("data-id")).toBe("starfx");
  expect(onStar.textContent).toBe("Haru");

  const onOtae = renderWithApps(<Probe of={{ member: "otae/agent:s3", node: "otae" }} name="Mio" />);
  expect(onOtae.querySelector("[data-id]")?.getAttribute("data-id")).toBe("otae");
  expect(onOtae.textContent).toBe("Mio");

  const bare = renderWithApps(<Probe of="otae/kumo" name="kumo" />);
  expect(bare.querySelector("[data-id]")?.getAttribute("data-id")).toBe("otae");
  expect(bare.textContent).toBe("Otae-1/kumo");
});

test("where a person's node is shown beside the name, the name does not say it again", () => {
  expect(stripNodePrefix("Otae-1/kumo", { name: "Otae-1" })).toBe("kumo");
  expect(stripNodePrefix("kumo", { name: "Otae-1" })).toBe("kumo");

  const bubble = renderWithApps(<YouBubble text="hello" who={{ kind: "you", name: "kumo", device: "laptop", node: "otae" }} left />);
  const card = renderWithApps(<PersonCard user="otae/kumo" name="kumo" call={() => {}} />);
  for (const drawn of [bubble, card]) {
    expect(drawn.textContent).toContain("kumo");
    expect(drawn.textContent).toContain("Otae-1");
    expect(drawn.textContent).not.toContain("Otae-1/kumo");
  }
});
