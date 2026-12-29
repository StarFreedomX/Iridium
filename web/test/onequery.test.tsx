// One path per thing asked and per thing drawn: what is asked ahead is asked under the key its
// readers read (a popover whole as it opens, docs/前端设计规范.md "弹窗、页面打开时就是完整的"), and a
// channel's agent is one row wherever it is listed (lib.ts agentRow), its light the same.
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { ChannelMember, Profile, Template, Session, SessionState } from "../src/api/types.gen";
import { cardAhead, cardQ, prefetchEdit } from "../src/chat/channel/gate";
import { agentRow } from "../src/chat/channel/lib";
import { appearancesQ, prefetchChannelCards, templatesQ, useChannelAppearances, useChannelTemplates, useTemplates } from "../src/libraries";

// This Iridium's node (Me.node).

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const LOCAL_ME = { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, public: false, admin: true, bash: true, usedToday: 0 };
const roles: Template[] = [{ id: "r1", name: "Tester", persona: "testing" }];

beforeEach(() => {
  queryClient.clear();
  queryClient.setQueryData(["me"], LOCAL_ME);
});
afterEach(() => {
  vi.restoreAllMocks();
  document.body.innerHTML = "";
});

const flush = () => act(async () => void (await new Promise((r) => setTimeout(r, 0))));

test("opening another channel reuses recent libraries until the invite button is pointed at", async () => {
  const templates = vi.spyOn(api, "templates").mockResolvedValue(roles);
  const appearances = vi.spyOn(api, "appearances").mockResolvedValue([]);
  queryClient.setQueryData(["apps"], { apps: [{ id: "peer", type: "iridium", online: true, far: true }], logins: [] });
  const updatedAt = Date.now() - 60_000;
  for (const node of [undefined, "peer"]) {
    queryClient.setQueryData(templatesQ(node).queryKey, roles, { updatedAt });
    queryClient.setQueryData(appearancesQ(node).queryKey, [], { updatedAt });
  }
  function Hand() {
    useChannelTemplates("c2", true);
    useChannelAppearances("c2", true);
    return null;
  }
  const root = createRoot(document.createElement("div"));
  try {
    prefetchChannelCards("c2", queryClient, true);
    await act(async () => root.render(<QueryClientProvider client={queryClient}><Hand /></QueryClientProvider>));
    expect(templates).not.toHaveBeenCalled();
    expect(appearances).not.toHaveBeenCalled();
    await act(async () => prefetchChannelCards("c2", queryClient, false));
    expect(templates).toHaveBeenCalledWith("peer", undefined);
    expect(appearances).toHaveBeenCalledWith("peer", undefined);
  } finally {
    act(() => root.unmount());
  }
});

test("编辑资料 asked ahead fills the roles under the key its role menu reads", async () => {
  vi.spyOn(api, "templates").mockResolvedValue(roles);
  vi.spyOn(api, "memberCard").mockResolvedValue({ name: "a" } as Profile);
  vi.spyOn(api, "personas").mockResolvedValue([]);
  prefetchEdit(queryClient, "c1", "s1", true);
  await flush();

  const drawn: string[][] = [];
  function Menu() {
    const r = useTemplates();
    drawn.push(r.map((x) => x.name));
    return null;
  }
  const root = createRoot(document.createElement("div"));
  act(() => root.render(<QueryClientProvider client={queryClient}><Menu /></QueryClientProvider>));
  // Whole on its first draw.
  expect(drawn[0]).toEqual(["Tester"]);
  act(() => root.unmount());
});

test("a card is one query: a node's agent's is neither read nor asked ahead here, its person's is", async () => {
  const asked = vi.spyOn(api, "memberCard").mockResolvedValue({ name: "x" } as Profile);
  // "far/…" is another node's, by its ID alone.
  expect(cardQ("far/alice").enabled).toBe(true);
  expect(cardQ("far/agent:k1").enabled).toBe(false);
  expect(cardQ("home/agent:s1").enabled).toBe(true);
  cardAhead(queryClient, "far/alice");
  cardAhead(queryClient, "far/agent:k1");
  cardAhead(queryClient, "home/agent:s1");
  await flush();
  expect(asked.mock.calls.map((c) => c[0])).toEqual(["far/alice", "home/agent:s1"]);
  expect(queryClient.getQueryData(cardQ("home/agent:s1").queryKey)).toEqual({ name: "x" });
});

test("an agent elsewhere that waits there has one light, the page's and the members' list's", () => {
  const m: ChannelMember = { member: "home/agent:s1", session: "s1", agent: "claude", nick: "a", status: "elsewhere" };
  const live = { id: "s1", agent: "claude", status: "elsewhere", needs: "permission" } as unknown as SessionState;
  const row = { id: "s1", agent: "claude", status: "elsewhere", needs: "permission" } as unknown as Session;
  // The page's header: seeded from the members, its live state; the members' list: the member row.
  const page = agentRow("s1", m, live, row, { agent: "claude", nick: "a" });
  const list = agentRow("s1", m, live, row);
  expect(page).toEqual(list);
  expect(list.status).toBe("waiting");
  // No carried state yet: the list row says it, not the member's bare status.
  expect(agentRow("s1", m, undefined, row).status).toBe("waiting");
  // Neither known: the member's.
  expect(agentRow("s1", m).status).toBe("elsewhere");
});
