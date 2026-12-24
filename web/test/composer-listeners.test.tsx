// Empty composer visual listener hint (`→ [avatar] Name, ...`): shown only while the box is empty
// and never sent as part of the message text.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { knowMe, queryClient } from "../src/api/client";
import type { Session, SessionState } from "../src/api/types.gen";
import type { AgentRow } from "../src/chat/channel/lib";
import { ChannelPage } from "../src/chat/channel/page";
import { Composer } from "../src/chat/composer";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const SESSION: SessionState = {
  id: "ch-hint",
  title: "Test",
  agent: "claude",
  cwd: "/w",
  status: "idle",
  hosted: false,
  live: false,
  updatedAt: 1,
  channel: true,
  asks: [],
  tasks: [],
  queue: [],
  end: 0,
  proc: -1,
};

const LISTENERS: AgentRow[] = [
  { session: "s1", member: "self/agent:s1", agent: "claude", nick: "Yoru", name: "Claude", status: "idle", on: [{ message: { from: ["*"] } }] },
  { session: "s2", member: "self/agent:s2", agent: "codex", nick: "Mina", name: "Codex", status: "idle", on: [{ message: { from: ["self/kumo"] } }] },
];

const roots: Root[] = [];
function draw(listeners?: AgentRow[]) {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  act(() => {
    root.render(
      <QueryClientProvider client={queryClient}>
        <Tooltip.Provider>
          <Composer
            s={SESSION}
            turn={false}
            listeners={listeners}
            onSent={() => {}}
            onSentDone={() => {}}
            cycleMode={() => {}}
            openModel={() => {}}
            openMode={() => {}}
            openUsage={() => {}}
            openContext={() => false}
          />
        </Tooltip.Provider>
      </QueryClientProvider>,
    );
  });
  return host;
}

beforeEach(() => {
  queryClient.clear();
  localStorage.clear();
  vi.stubGlobal("fetch", async () => new Response("{}", { status: 404, headers: { "content-type": "application/json" } }));
});

afterEach(() => {
  for (const r of roots.splice(0)) act(() => r.unmount());
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
});

const ME = { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, public: false, admin: true, bash: true, usedToday: 0 };

describe("Composer empty listener hint", () => {
  test("names who wakes while the box is empty, gone once the user types", () => {
    const el = draw(LISTENERS);
    const hint = el.querySelector<HTMLElement>("[data-composer-listeners]")!;
    expect(hint.textContent).toContain("Yoru");
    expect(hint.textContent).toContain("Mina");

    const box = el.querySelector<HTMLTextAreaElement>("textarea")!;
    expect(box.value).toBe("");
    act(() => {
      const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!;
      setter.call(box, "hello");
      box.dispatchEvent(new Event("input", { bubbles: true }));
    });
    expect(el.querySelector("[data-composer-listeners]")).toBeNull();
  });

  test("renders nothing when no agents are configured to wake on plain messages", () => {
    const el = draw([]);
    expect(el.querySelector("[data-composer-listeners]")).toBeNull();
  });

  // Its members never come here: the hint is the list row's (ChannelAgent.wakeFrom), a node's channel's too.
  test.each(["ch-first", "otae/ch-first"])("the page of %s has it before its members come", async (id) => {
    knowMe(ME);
    queryClient.setQueryData(["me"], ME);
    vi.stubGlobal("fetch", () => new Promise(() => {}));
    const row = {
      id, agent: "claude", cwd: "/w", hosted: false, live: true, channel: true, name: "dev", status: "idle", createdAt: 1, updatedAt: 1,
      ...(id.includes("/") ? { node: "otae" } : {}),
      agents: [
        { session: "s1", agent: "claude", nick: "Heihachi", wakeFrom: [ME.id] },
        { session: "s2", agent: "codex", nick: "Yoru", wakeFrom: ["home/other"] },
        { session: "s3", agent: "codex", nick: "Mina" },
      ],
    } as Session;
    setCarried("list", id.includes("/") ? [] : [row]);
    setCarried("noderows", { guilds: [], channels: id.includes("/") ? [row] : [] });
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    roots.push(root);
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Tooltip.Provider>
            <ChannelPage id={id} record={() => {}} />
          </Tooltip.Provider>
        </QueryClientProvider>,
      ),
    );
    expect(queryClient.getQueryData(["members", id])).toBeUndefined();
    const hint = host.querySelector("[data-composer-listeners]")!.textContent;
    expect(hint).toContain("Heihachi");
    expect(hint).not.toMatch(/Yoru|Mina/);
  });
});
