// What is not on this Iridium carries its node's face at its own face's lower right (kumo,
// 2026-12-08, docs/node.md "目标"): one lookup (node.ts nodeOf), one badge (nodebadge.tsx); a card
// says 节点：<name>; a remote group not connected is greyed and says 已断开.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test } from "vitest";
import type { App, Session, Workspace } from "../src/api/types.gen";
import { seedHue } from "../src/hues";
import { t } from "../src/i18n";
import { badgeSize, nodeIn, nodeOf } from "../src/node";
import { NodeBadge, NodeGroupMark, NodeGroupState, NodeLine, useNode, WithNode } from "../src/nodebadge";
import { setCarried } from "../src/store";
import { buildTree } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const app = (id: string, more: Partial<App>): App => ({ id, name: id, online: true, usedToday: 0, ...more });
const otae = app("otae", { name: "otae", type: "iridium", avatar: "/v1/internal/apps/otae/avatar?v=1" });
const bee = app("bee", { name: "Bee", type: "iridium", online: false });
const bot = app("koishi", { name: "Koishi", type: "bot" });
const APPS = [otae, bee, bot, app("ir_web", { web: true })];

describe("nodeOf", () => {
  test("a row's own word first, then an ID whose app is a node", () => {
    expect(nodeOf({ node: "otae" })).toBe("otae");
    expect(nodeOf({ _data: { node: "bee" }, id: "otae/c1" }, APPS)).toBe("bee");
    expect(nodeOf("otae/mio", APPS)).toBe("otae");
    expect(nodeOf({ member: "bee/agent:s1" }, APPS)).toBe("bee");
    expect(nodeOf({ id: "otae/42", node: "" }, APPS)).toBe("otae");
  });
  test("this Iridium's: none", () => {
    expect(nodeOf(undefined)).toBeUndefined();
    expect(nodeOf("koishi/alice", APPS)).toBeUndefined();
    expect(nodeOf("ir_web/kumo", APPS)).toBeUndefined();
    expect(nodeOf("agent:s1", APPS)).toBeUndefined();
    expect(nodeOf("kumo", APPS)).toBeUndefined();
    // The apps not known yet: an ID alone says nothing.
    expect(nodeOf("otae/mio")).toBeUndefined();
    // A group of this one (its ID a number).
    const mine: Workspace = { id: 3, name: "proj", path: "/w" };
    expect(nodeOf(mine)).toBeUndefined();
  });
  test("nodeIn: its name, face and state; one not listed by its ID", () => {
    expect(nodeIn("otae", APPS)).toEqual({ id: "otae", name: "otae", face: otae.avatar, online: true });
    expect(nodeIn("bee", APPS)).toEqual({ id: "bee", name: "Bee", face: undefined, online: false });
    expect(nodeIn("gone", APPS)).toEqual({ id: "gone", name: "gone", face: undefined, online: false });
    expect(badgeSize(14)).toBe(8);
    expect(badgeSize(28)).toBe(13);
  });
});

describe("the badge", () => {
  let host: HTMLDivElement;
  let root: Root;
  let client: QueryClient;
  beforeEach(() => {
    host = document.createElement("div");
    document.body.append(host);
    root = createRoot(host);
    client = new QueryClient();
    client.setQueryData(["me"], { id: "o1", name: "kumo", app: "ir_web", login: "o1", usedToday: 0 });
    client.setQueryData(["apps"], { apps: APPS, logins: [], invites: [] });
  });
  afterEach(async () => {
    await act(async () => root.unmount());
    host.remove();
    client.clear();
  });
  const draw = async (el: ReactNode) => act(async () => root.render(<QueryClientProvider client={client}>{el}</QueryClientProvider>));
  const face = <span data-face="" />;

  test("the node's face, named; none given, its name's first letter on a disc of its colour, never Iridium's mark; not connected, greyed", async () => {
    await draw(
      <>
        <NodeBadge node={nodeIn("otae", APPS)} size={10} />
        <NodeBadge node={nodeIn("bee", APPS)} size={10} />
      </>,
    );
    const [a, b] = host.querySelectorAll<HTMLElement>("[data-node]");
    expect(a!.getAttribute("aria-label")).toBe("otae");
    expect(a!.querySelector("img")?.getAttribute("src")).toBe(otae.avatar);
    expect(a!.className).not.toContain("grayscale");
    expect(b!.getAttribute("aria-label")).toBe("Bee");
    expect(b!.querySelector("img")).toBeNull();
    expect(b!.querySelector("svg")).toBeNull();
    expect(b!.textContent).toBe("B");
    const disc = b!.firstElementChild as HTMLElement;
    expect(disc.style.getPropertyValue("--face")).toBe(`oklch(0.62 0.14 ${seedHue("bee")})`);
    expect(b!.className).toContain("grayscale");
    // No "Link" in words.
    expect(host.textContent).not.toMatch(/link/i);
  });

  test("on a face of another Iridium's only: a login there, an agent it runs here", async () => {
    setCarried("session:far1", { id: "far1", node: "otae" } as Partial<Session>);
    await draw(
      <>
        <WithNode of="otae/mio" size={16}>
          {face}
        </WithNode>
        <WithNode of="koishi/alice" size={16}>
          {face}
        </WithNode>
        <WithNode of="agent:far1" size={16}>
          {face}
        </WithNode>
        <WithNode of="agent:here" size={16}>
          {face}
        </WithNode>
      </>,
    );
    expect(host.querySelectorAll("[data-face]").length).toBe(4);
    expect([...host.querySelectorAll("[data-node]")].map((x) => x.getAttribute("data-node"))).toEqual(["otae", "otae"]);
    setCarried("session:far1", undefined);
  });

  test("a card's line: 节点：otae; this Iridium's none", async () => {
    function Card({ of }: { of: string }) {
      return <NodeLine node={useNode(of)} />;
    }
    await draw(
      <>
        <Card of="otae/mio" />
        <Card of="koishi/alice" />
      </>,
    );
    expect(host.textContent).toBe(t("node.field", { name: "otae" }));
  });

  test("a remote group: its mark badged; not connected, 已断开 after its name", async () => {
    await draw(
      <>
        <NodeGroupMark node={nodeIn("bee", APPS)}>{face}</NodeGroupMark>
        <NodeGroupState node={nodeIn("bee", APPS)} />
        <NodeGroupState node={nodeIn("otae", APPS)} />
        <NodeGroupState />
      </>,
    );
    expect(host.querySelector("[data-node]")?.getAttribute("aria-label")).toBe("Bee");
    // Its letter on its badge, then 已断开.
    expect(host.textContent).toBe("B" + t("status.offline"));
  });
});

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
