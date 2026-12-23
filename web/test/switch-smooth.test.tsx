// @vitest-environment happy-dom
// Core invariants of session-to-session switching:
// 1. ChatPage keeps the top <header> mounted across channel switches so its frosted glass layer and
//    top-right WorkKey never tear down or drop out on frame 0.
// 2. pageTurn draws already-loaded channels synchronously on both single and rapid back-and-forth
//    switches without invoking document.startViewTransition or setting html[data-turn].
// 3. On a computer the page pressed for is drawn after the press, not in it (pane.tsx), and moved in
//    once it is there; on a phone, in the same draw.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { flushSync } from "react-dom";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { queryClient } from "../src/api/client";
import type { Session, SessionState } from "../src/api/types.gen";
import { ChatPage } from "../src/chat/chat";
import { channelLog } from "../src/chat/channel/log";
import { unlendWork } from "../src/chat/channel/workkey";
import { isWhole } from "../src/chats";
import { pageTurn, turned } from "../src/motion";
import { Pane } from "../src/pane";
import type { Route } from "../src/route";
import { t } from "../src/i18n";
import { setCarried } from "../src/store";

let host: HTMLDivElement;
let root: Root;

const rowOf = (id: string, title: string, agentSession: string): Session =>
  ({
    id,
    title,
    agent: "claude",
    cwd: "/work",
    status: "running",
    hosted: true,
    live: true,
    updatedAt: 1000,
    channel: true,
    agents: [{ session: agentSession, agent: "claude", nick: `${title}-bot`, status: "running" }],
  }) as unknown as Session;

const stateOf = (id: string, title = id, channel = false): SessionState =>
  ({
    id,
    title,
    agent: "claude",
    cwd: "/work",
    status: "running",
    hosted: true,
    live: true,
    updatedAt: 1000,
    channel,
    asks: [],
    tasks: [],
    queue: [],
    end: 0,
    proc: 1,
  }) as unknown as SessionState;

beforeEach(() => {
  (globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;
  host = document.createElement("div");
  document.body.appendChild(host);
  root = createRoot(host);
  vi.stubGlobal(
    "fetch",
    vi.fn(async (u: RequestInfo | URL) => {
      const url = String(u);
      if (url.includes("/reads")) return new Response(JSON.stringify({ readers: [] }), { status: 200, headers: { "Content-Type": "application/json" } });
      return new Response(JSON.stringify({}), { status: 200, headers: { "Content-Type": "application/json" } });
    }),
  );
  queryClient.clear();
  queryClient.setQueryData(["me"], { id: "local/u1", name: "kumo", app: "", node: "local", public: false, usedToday: 0, bash: true, admin: true });
  queryClient.setQueryData(["agents"], []);
  queryClient.setQueryData(["apps"], { apps: [], logins: [] });
  queryClient.setQueryData(["workspaces"], []);
});

afterEach(() => {
  act(() => root.unmount());
  host.remove();
  unlendWork("sw-a");
  unlendWork("sw-b");
  setCarried("list", null);
  setCarried("session:sw-a", null);
  setCarried("session:sw-b", null);
  setCarried("session:ag-a", null);
  setCarried("session:ag-b", null);
  setCarried("reads:sw-a", null);
  setCarried("reads:sw-b", null);
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

test("switching channels keeps the frosted header and WorkKey mounted without a frame-0 drop", () => {
  const rowA = rowOf("sw-a", "Alpha", "ag-a");
  const rowB = rowOf("sw-b", "Beta", "ag-b");
  setCarried("list", [rowA, rowB]);
  setCarried("session:sw-a", stateOf("sw-a", "Alpha", true));
  setCarried("session:sw-b", stateOf("sw-b", "Beta", true));
  setCarried("session:ag-a", stateOf("ag-a"));
  setCarried("session:ag-b", stateOf("ag-b"));
  setCarried("reads:sw-a", { readers: [] });
  setCarried("reads:sw-b", { readers: [] });
  queryClient.setQueryData(["members", "sw-a"], {
    channel: "sw-a",
    joined: true,
    me: "u1",
    members: [{ member: "agent:ag-a", session: "ag-a", agent: "claude", nick: "Alpha-bot" }],
  });
  queryClient.setQueryData(["members", "sw-b"], {
    channel: "sw-b",
    joined: true,
    me: "u1",
    members: [{ member: "agent:ag-b", session: "ag-b", agent: "claude", nick: "Beta-bot" }],
  });
  channelLog("sw-a").log.take({ data: [], start: 0, end: 0, more: false });
  channelLog("sw-b").log.take({ data: [], start: 0, end: 0, more: false });
  expect(isWhole("sw-a")).toBe(true);
  expect(isWhole("sw-b")).toBe(true);

  const renderChat = (id: string) =>
    act(() => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <Tooltip.Provider>
            <ChatPage id={id} />
          </Tooltip.Provider>
        </QueryClientProvider>,
      );
    });

  const workSelector = `header button[aria-label="${t("bar.label")} 1"]`;
  renderChat("sw-a");
  const headerBefore = host.querySelector("header");
  const workBefore = host.querySelector<HTMLButtonElement>(workSelector);
  expect(headerBefore).toBeTruthy();
  expect(workBefore).toBeTruthy();
  expect(host.querySelector("header h1")?.textContent).toBe("Alpha");

  renderChat("sw-b");
  const headerAfter = host.querySelector("header");
  const workAfter = host.querySelector<HTMLButtonElement>(workSelector);
  expect(headerAfter).toBe(headerBefore);
  expect(workAfter).toBe(workBefore);
  expect(host.querySelector("header h1")?.textContent).toBe("Beta");
  expect(host.querySelector("header .row-lamp")?.classList.contains("g-pop")).toBe(false);
});

test("pageTurn draws cached channels synchronously without startViewTransition or data-turn", () => {
  channelLog("sw-a").log.take({ data: [], start: 0, end: 0, more: false });
  channelLog("sw-b").log.take({ data: [], start: 0, end: 0, more: false });
  setCarried("session:sw-a", stateOf("sw-a", "Alpha", true));
  setCarried("session:sw-b", stateOf("sw-b", "Beta", true));

  const vtSpy = vi.fn();
  const prevVt = Object.getOwnPropertyDescriptor(document, "startViewTransition");
  Object.defineProperty(document, "startViewTransition", { value: vtSpy, configurable: true, writable: true });
  try {
    const turn = pageTurn(() => true);
    const drawn: string[] = [];
    turn({ name: "chat", id: "sw-a" }, { name: "chat", id: "sw-b" }, () => drawn.push("sw-b"));
    turn({ name: "chat", id: "sw-b" }, { name: "chat", id: "sw-a" }, () => drawn.push("sw-a"));
    turn({ name: "chat", id: "sw-a" }, { name: "chat", id: "sw-b" }, () => drawn.push("sw-b-2"));
    expect(drawn).toEqual(["sw-b", "sw-a", "sw-b-2"]);
    expect(vtSpy).not.toHaveBeenCalled();
    expect(document.documentElement.dataset.turn).toBeUndefined();
  } finally {
    if (prevVt) Object.defineProperty(document, "startViewTransition", prevVt);
    else Reflect.deleteProperty(document, "startViewTransition");
  }
});

test("a chat is moved in as it comes, not as it is asked for; one gone on from, not at all", () => {
  for (const id of ["sw-a", "sw-b"]) {
    channelLog(id).log.take({ data: [], start: 0, end: 0, more: false });
    setCarried(`session:${id}`, stateOf(id, id, true));
  }
  host.innerHTML = '<main class="g-turn"><div role="log"></div></main>';
  const animate = vi.fn(() => ({ cancel() {}, finished: Promise.resolve() }));
  Object.assign(host.querySelector('[role="log"]')!, { animate });
  const turn = pageTurn(() => true);
  const draw = vi.fn();
  turn({ name: "chat", id: "sw-a" }, { name: "chat", id: "sw-b" }, draw);
  expect(draw).toHaveBeenCalledTimes(1);
  expect(animate).not.toHaveBeenCalled();
  turned();
  expect(animate).toHaveBeenCalledTimes(1);
  turned();
  expect(animate).toHaveBeenCalledTimes(1);
  turn({ name: "chat", id: "sw-b" }, { name: "chat", id: "sw-a" }, draw);
  pageTurn(() => false)({ name: "chat", id: "sw-a" }, { name: "chat", id: "sw-b" }, draw);
  turned();
  expect(animate).toHaveBeenCalledTimes(1);
});

test("on a computer the press draws the old page once more at most, the new one whole after; on a phone at once", async () => {
  const seen: string[] = [];
  const Page = ({ id }: { id: string }) => (seen.push(id), <p>{id}</p>);
  const at = (id: string): Route => ({ name: "chat", id });
  const draw = (under: Route, phone: boolean) =>
    root.render(
      <Pane under={under} phone={phone}>
        {(r) => <Page id={r.name === "chat" ? r.id : ""} />}
      </Pane>,
    );
  await act(async () => draw(at("a"), false));
  (globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = false;
  flushSync(() => draw(at("b"), false));
  expect(host.textContent).toBe("a");
  flushSync(() => draw(at("c"), false));
  expect(host.textContent).toBe("a");
  await vi.waitFor(() => expect(host.textContent).toBe("c"));
  expect(seen).not.toContain("b");
  flushSync(() => draw(at("d"), true));
  expect(host.textContent).toBe("d");
  (globalThis as Record<string, unknown>).IS_REACT_ACT_ENVIRONMENT = true;
});
