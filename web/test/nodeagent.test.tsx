// An agent of another Iridium drawn by the same code as one of this one's (who.ts; docs/link.md
// "谁"; kumo, 2026-12-08: "依赖注入 … 复用驱动器"): one AgentFace, one AgentCard, one WorkLine,
// what may be done with it here (canOf) all off: nothing asked here by its session there. A node's
// channel's members: its agents agents, its people people (person.tsx usePeople). A person of
// another Iridium carries the face it gave (lib.ts msgOf).
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test } from "vitest";
import type { App, ChannelMembers, Login } from "../src/api/types.gen";
import { msgOf, type AgentRow } from "../src/chat/channel/lib";
import { GroupView, personWho } from "../src/chat/channel/page";
import { grouped, ordered } from "../src/chat/channel/rows";
import { AgentCard, AgentFace } from "../src/chat/channel/members";
import { usePeople } from "../src/chat/channel/person";
import { WorkLine } from "../src/chat/work";
import { t } from "../src/i18n";
import { CAN_ALL, CAN_NONE, canOf, localSession } from "../src/who";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const app = (id: string, more: Partial<App>): App => ({ id, name: id, online: true, usedToday: 0, ...more });
const APPS = [app("otae", { type: "iridium", name: "otae" }), app("ir_web", { web: true })];
const ME = { id: "o1", name: "kumo", app: "ir_web", login: "o1", local: true, public: false, usedToday: 0 };

// Kaede, an agent of otae, as its channel's member and its message's author give it here.
const AVATAR = "/v1/internal/nodes/otae/avatar?src=%2Fk1&v=3";
const kaede: AgentRow = { session: "k1", member: "otae/agent:k1", agent: "claude", nick: "Kaede", name: "Claude Opus", status: "idle", on: [], avatar: AVATAR, node: "otae" };
const mine: AgentRow = { session: "s1", member: "agent:s1", agent: "claude", nick: "Mio", name: "Claude Opus", status: "running", on: [] };

let client: QueryClient;
let asked: string[];
let fetched: typeof fetch;
const roots: ReturnType<typeof createRoot>[] = [];
beforeEach(() => {
  asked = [];
  fetched = globalThis.fetch;
  globalThis.fetch = (async (u: RequestInfo | URL) => {
    asked.push(String(u));
    return new Response("{}", { status: 404 });
  }) as typeof fetch;
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  client.setQueryData(["me"], ME);
  client.setQueryData(["apps"], { apps: APPS, logins: [] as Login[], invites: [] });
});
afterEach(async () => {
  for (const r of roots.splice(0)) await act(async () => r.unmount());
  client.clear();
  globalThis.fetch = fetched;
  document.body.innerHTML = "";
});
async function draw(node: ReactNode): Promise<HTMLDivElement> {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  await act(async () =>
    root.render(
      <QueryClientProvider client={client}>
        <Tooltip.Provider>{node}</Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  return host;
}
/** Whatever was asked of this Iridium by k1, or drawn from where k1 would be its session here. */
const byK1 = () => [...asked, ...[...document.querySelectorAll("img")].map((i) => i.getAttribute("src") ?? "")].filter((u) => /sessions\/k1|channels\/k1|agent%3Ak1|[?&]session=k1/.test(u));

describe("what may be done with an agent here", () => {
  test("all of it for one of this Iridium's, one a node runs for it too; none for a node's own", () => {
    expect(canOf("agent:s1")).toEqual(CAN_ALL);
    // Run by otae for this one: its id is this one's.
    expect(localSession({ member: "agent:s1", node: "otae" })).toBe("s1");
    expect(canOf({ member: "agent:s1", node: "otae" })).toEqual(CAN_ALL);
    expect(canOf(kaede)).toEqual(CAN_NONE);
    expect(canOf({ id: "otae/agent:k1", _data: { node: "otae" } })).toEqual(CAN_NONE);
  });
});

describe("a node's agent by this one's face and card", () => {
  test("its face: its picture as otae gave it, otae's badge, no lamp; pressed, its card: name, runs, node, 提及; no record, no 编辑资料; nothing asked by k1", async () => {
    const box = await draw(<AgentFace channel="otae/c1" a={{ ...kaede, status: "running" }} call={() => {}} record={() => {}} may size={28} />);
    const face = box.querySelector<HTMLButtonElement>("button[aria-label^='Kaede']")!;
    expect(face.querySelector("img")?.getAttribute("src")).toBe(AVATAR);
    expect(face.querySelector("[data-node]")?.getAttribute("data-node")).toBe("otae");
    // Its state is its own Iridium's: no lamp.
    expect(face.querySelectorAll(".rounded-full.bg-paper").length).toBe(0);
    await act(async () => face.click());
    const card = document.body.textContent ?? "";
    expect(card).toContain("Kaede");
    expect(card).toContain("Claude Opus");
    expect(card).toContain("otae");
    expect(card).toContain(t("channel.call"));
    expect(card).not.toContain(t("profile.edit"));
    expect(card).not.toContain(t("channel.session"));
    // Its menu: 提及 alone.
    await act(async () => face.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, clientX: 10, clientY: 10 })));
    await act(async () => new Promise((r) => setTimeout(r, 50)));
    expect(byK1()).toEqual([]);
  });

  test("its card alone (as words naming it open it): no kind said, its kind's logo", async () => {
    await draw(<AgentCard channel="otae/c1" a={{ ...kaede, agent: "" as AgentRow["agent"], name: "", avatar: undefined }} call={() => {}} record={() => {}} may done={() => {}} />);
    expect(document.body.textContent).toContain("Kaede");
    expect(document.body.textContent).not.toContain(t("profile.edit"));
    await act(async () => new Promise((r) => setTimeout(r, 50)));
    expect(byK1()).toEqual([]);
  });

  test("this one's agent: the same card with its keys and its state", async () => {
    await draw(<AgentCard channel="c1" a={mine} call={() => {}} record={() => {}} may done={() => {}} />);
    expect(document.body.textContent).toContain(t("profile.edit"));
    expect(document.body.textContent).toContain(t("channel.session"));
  });
});

describe("a node's agent's work line", () => {
  test("what its message says: running, its call; done, its steps and time; nothing opened, no stop, nothing asked by k1", async () => {
    const running = await draw(<WorkLine channel="otae/c1" n={1} session="k1" work={{ steps: 3, running: true, tool: "Bash", from: 10, at: Date.now() }} may can={CAN_NONE} />);
    expect(running.textContent).toContain("Bash");
    expect(running.querySelectorAll("button")).toHaveLength(0);
    const done = await draw(<WorkLine channel="otae/c1" n={2} session="k1" work={{ steps: 3, running: false, tool: "Read", from: 10, to: 20, ms: 12_000 }} may can={CAN_NONE} />);
    expect(done.textContent).toContain(t("work.steps", { n: 3 }));
    expect(done.textContent).toContain(t("work.sec", { s: 12 }));
    expect(done.querySelectorAll("button")).toHaveLength(0);
    const writing = await draw(<WorkLine channel="otae/c1" n={3} session="k1" writing may can={CAN_NONE} />);
    expect(writing.firstElementChild).not.toBeNull();
    const older = await draw(<WorkLine channel="otae/c1" n={4} session="k1" did={{ bash: 2, failed: 0, cmds: "", read: 1, web: 0, agents: 0, other: 0, files: 0, add: 0, del: 0, paths: [] }} may can={CAN_NONE} />);
    expect(older.textContent).toContain("bash 2");
    await act(async () => new Promise((r) => setTimeout(r, 50)));
    expect(byK1()).toEqual([]);
  });

  test("an agent's words carried before 0.2.108: its stop key while it writes, its own way to stop", async () => {
    let stopped = 0;
    const el = await draw(<WorkLine channel="otae/c1" n={5} session="far:otae/c1:5" writing may can={{ ...CAN_NONE, stop: true }} stop={async () => void stopped++} />);
    const key = el.querySelector("button")!;
    await act(async () => key.click());
    expect(stopped).toBe(1);
    expect(asked).toEqual([]);
  });
});

describe("a node's channel's members", () => {
  test("its agents agents' rows (of no session here), its people people", async () => {
    let rows: AgentRow[] = [];
    const members: ChannelMembers = {
      channel: "otae/c1",
      joined: true,
      members: [
        { member: "otae/agent:k1", name: "Kaede", node: "otae", agent: "claude", avatar: AVATAR },
        { member: "otae/mio", name: "Mio", node: "otae" },
      ],
    };
    function Probe() {
      rows = usePeople(members);
      return null;
    }
    await draw(<Probe />);
    const [k, m] = rows;
    expect(k).toMatchObject({ member: "otae/agent:k1", session: "k1", agent: "claude", nick: "Kaede", node: "otae", avatar: AVATAR });
    expect(k!.person).toBeUndefined();
    expect(canOf(k)).toEqual(CAN_NONE);
    expect(m).toMatchObject({ member: "otae/mio", nick: "Mio", node: "otae", person: true, session: "" });
  });
});

describe("a node's person", () => {
  const FACE = "/v1/internal/nodes/otae/avatar?src=%2Fmio&v=1";
  test("their own name and face as their Iridium gave them, drawn as a login's here is", async () => {
    const m = msgOf({ id: "1", content: "hey", user: { id: "otae/mio", name: "Mio", avatar: FACE, _data: { node: "otae" } }, created_at: 1 })!;
    expect(m.author).toEqual({ kind: "person", id: "otae/mio", name: "Mio", node: "otae", avatar: FACE });
    const g = grouped(ordered([m], new Map(), []), () => false)[0]!;
    const who = personWho({ id: "o1", name: "kumo" } as never, [], [], []);
    const box = await draw(<GroupView g={g} channel="otae/c1" agents={[]} who={who} record={() => {}} call={() => {}} may quoted={() => undefined} bars={() => null} />);
    expect(box.textContent).toContain("Mio");
    const img = [...box.querySelectorAll("img")].find((i) => i.getAttribute("src") === FACE);
    expect(img).toBeTruthy();
    expect(box.querySelector("[data-node]")?.getAttribute("data-node")).toBe("otae");
  });
});
