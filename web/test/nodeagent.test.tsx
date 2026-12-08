// An agent of another Iridium drawn by the same code as one of this one's (who.ts; docs/link.md
// "谁"; kumo, 2026-12-08: "依赖注入 … 复用驱动器"): one AgentFace, one AgentCard, one WorkLine,
// what may be done with it here (canOf) what its node lets a guest of its channel do, done there by
// "otae/k1", "otae/c1" (its line opened, its record read, its turn stopped, its model set, its menu
// the same but 编辑资料): nothing asked here by its session as this one's. A node's
// channel's members: its agents agents, its people people (person.tsx usePeople). A person of
// another Iridium carries the face it gave (lib.ts msgOf).
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test } from "vitest";
import { speakAs } from "../src/api/client";
import type { App, ChannelMembers, Login } from "../src/api/types.gen";
import { msgOf, type AgentRow } from "../src/chat/channel/lib";
import { GroupView, personWho } from "../src/chat/channel/page";
import { grouped, ordered } from "../src/chat/channel/rows";
import { AgentCard, AgentFace } from "../src/chat/channel/members";
import { usePeople } from "../src/chat/channel/person";
import { WorkLine } from "../src/chat/work";
import { collectSpans, resetSpans } from "../src/chat/spans";
import { t } from "../src/i18n";
import { CAN_ALL, CAN_NODE, CAN_NONE, canOf, localSession } from "../src/who";
import { setCarried } from "../src/store";
import { Dialog } from "@base-ui/react/dialog";
import { RecordPage } from "../src/chat/recordwindow";
import { route } from "../src/route";
import type { AgentQuota, Session, SessionState } from "../src/api/types.gen";
import { useQuery } from "../src/api/query";
import { agentsAt } from "../src/data";
import { useRoles } from "../src/roles";
import { ChannelCard } from "../src/chat/channel/channelcard";
import { TopRight } from "../src/chat/channel/top";
import { useRecvGroups } from "../src/chat/channel/recv";
import { sessionTags } from "../src/colors";
import { sessionActions } from "../src/sidebar";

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
  test("all of it for one of this Iridium's, one a node runs for it too; a node's own its line opened alone", () => {
    expect(canOf("agent:s1")).toEqual(CAN_ALL);
    // Run by otae for this one: its id is this one's.
    expect(localSession({ member: "agent:s1", node: "otae" })).toBe("s1");
    expect(canOf({ member: "agent:s1", node: "otae" })).toEqual(CAN_ALL);
    expect(canOf(kaede)).toEqual(CAN_NODE);
    expect(canOf({ id: "otae/agent:k1", _data: { node: "otae" } })).toEqual(CAN_NODE);
    // What its node lets a guest of its channel do there: stop it, set its model, answer its asks;
    // not its card, not its usage.
    expect(CAN_NODE).toEqual({ ...CAN_NONE, open: true, lamp: true, record: true, stop: true, model: true, ask: true });
    // A person of a node's, an app's login: none.
    expect(canOf({ id: "otae/mio", _data: { node: "otae" } })).toEqual(CAN_NONE);
  });
});

describe("a node's agent by this one's face and card", () => {
  test("its face: its picture as otae gave it, otae's badge, no lamp before its state came; pressed, its card: name, runs, node, 提及; no 编辑资料; nothing asked by k1", async () => {
    const box = await draw(<AgentFace channel="otae/c1" a={kaede} call={() => {}} record={() => {}} may size={28} />);
    const face = box.querySelector<HTMLButtonElement>("button[aria-label^='Kaede']")!;
    expect(face.querySelector("img")?.getAttribute("src")).toBe(AVATAR);
    expect(face.querySelector("[data-node]")?.getAttribute("data-node")).toBe("otae");
    // Its state not come from otae: no lamp.
    expect(face.querySelectorAll(".rounded-full.bg-paper").length).toBe(0);
    await act(async () => face.click());
    const card = document.body.textContent ?? "";
    expect(card).toContain("Kaede");
    expect(card).toContain("Claude Opus");
    expect(card).toContain("otae");
    expect(card).toContain(t("channel.call"));
    expect(card).not.toContain(t("profile.edit"));
    // Its menu, before its state came from otae: 提及 alone.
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

describe("a node's agent's line opened (CAN_NODE)", () => {
  /** block.list's answer: two calls of k1's record at otae, lines 10 and 12. */
  const record = () => {
    speakAs("ir_web", "o1");
    act(() => resetSpans());
    const bodies: { channel_id?: string }[] = [];
    globalThis.fetch = (async (u: RequestInfo | URL, init?: RequestInit) => {
      asked.push(String(u));
      if (!String(u).endsWith("/block.list")) return new Response("{}", { status: 404 });
      bodies.push(JSON.parse(String(init?.body)));
      const data = [
        { id: "10.0", content: '<iridium:tool name="Bash" id="t1"><iridium:input>{"command":"go test"}</iridium:input><iridium:result at="11.0">ok</iridium:result></iridium:tool>' },
        { id: "12.0", content: '<iridium:tool name="Read" id="t2"><iridium:input>{"file_path":"/a.go"}</iridium:input><iridium:result at="13.0">x</iridium:result></iridium:tool>' },
      ];
      return new Response(JSON.stringify({ data, _data: { start: 10, end: 20, more: false } }), { headers: { "content-type": "application/json" } });
    }) as typeof fetch;
    return bodies;
  };

  test("its steps read from its record through its node, by otae/k1; its stop key stops it there; nothing asked by k1 as this one's", async () => {
    const bodies = record();
    const box = await draw(<WorkLine channel="otae/c1" n={7} session="otae/k1" work={{ steps: 2, running: false, tool: "Read", from: 10, to: 20, ms: 900 }} may can={CAN_NODE} />);
    const key = box.querySelector<HTMLButtonElement>("button[aria-expanded]")!;
    expect(key.disabled).toBe(false);
    await act(async () => key.click());
    await act(async () => new Promise((r) => setTimeout(r, 20)));
    expect(key.getAttribute("aria-expanded")).toBe("true");
    expect(bodies[0]).toMatchObject({ channel_id: "otae/k1", next: "10", direction: "after" });
    expect(bodies.every((b) => b.channel_id === "otae/k1")).toBe(true);
    const rows = [...box.querySelectorAll("[aria-haspopup=dialog]")].map((b) => b.textContent);
    expect(rows).toHaveLength(2);
    expect(rows[0]).toContain("go test");
    const running = await draw(<WorkLine channel="otae/c1" n={8} session="otae/k1" work={{ steps: 1, running: true, tool: "Bash", from: 10, at: Date.now() }} may can={CAN_NODE} />);
    // Its stop key: its turn stopped at otae, by otae/k1 (docs/link.md "谁").
    const stop = running.querySelector<HTMLButtonElement>(`button[aria-label="${t("channel.stop")}"]`)!;
    expect(stop).not.toBeNull();
    await act(async () => stop.click());
    expect(asked.filter((u) => /\/interrupt$/.test(u))).toEqual(["/v1/internal/sessions/otae%2Fk1/interrupt"]);
    expect(byK1()).toEqual([]);
  });

  test("its turn in the channel as one of this one's: one head, one line of its two steps, its record by otae/k1", async () => {
    const bodies = record();
    const user = { id: "otae/agent:k1", name: "Kaede", avatar: AVATAR, is_bot: true, _data: { node: "otae", agent: "claude", runs: "Claude Opus" } };
    const said = msgOf({ id: "6", content: 'Looking first.<iridium:work steps="2" tool="Read" at="1" ms="900" from="10" to="20"/>', user, created_at: 1, _data: { kind: "progress", session: "k1" } } as never)!;
    const reply = msgOf({ id: "7", content: "Here is what I found.", user, created_at: 2, _data: { kind: "reply", session: "k1" } } as never)!;
    const groups = grouped(ordered([said, reply], new Map(), []), () => false);
    expect(groups).toHaveLength(1);
    const who = personWho({ id: "o1", name: "kumo" } as never, [], [], []);
    const box = await draw(<GroupView g={groups[0]!} channel="otae/c1" agents={[]} who={who} record={() => {}} call={() => {}} may quoted={() => undefined} bars={() => null} />);
    await act(async () => new Promise((r) => setTimeout(r, 20)));
    expect(box.textContent?.match(/Kaede/g)).toHaveLength(1);
    // One line, opened: its steps read through otae.
    const lines = box.querySelectorAll<HTMLButtonElement>("button[aria-expanded]");
    expect(lines).toHaveLength(1);
    expect(lines[0]!.disabled).toBe(false);
    expect(bodies.length).toBeGreaterThan(0);
    expect(bodies.every((b) => b.channel_id === "otae/k1")).toBe(true);
    // Kept on this device by the same key.
    expect(collectSpans([said]).map((x) => x.session)).toEqual(["otae/k1"]);
    expect(byK1()).toEqual([]);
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
    expect(canOf(k)).toEqual(CAN_NODE);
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

describe("a node's agent's state, as its node gives it (GET internal/sessions/{otae/k1})", () => {
  // What otae gives this one of Kaede (a guest's view), carried as one of this one's is.
  const ST = { id: "otae/k1", node: "otae", agent: "claude", status: "running", hosted: true, live: true, updatedAt: 1, asks: [], tasks: [], queue: [], end: 0, proc: 1, model: "opus", context: { used: 50_000, max: 200_000, at: 1 } } as unknown as SessionState;
  const Q: AgentQuota = { agent: "claude", windows: [{ group: "session", percent: 40 }, { group: "weekly", percent: 10 }], at: Date.now(), live: true };
  beforeEach(() => {
    setCarried("session:otae/k1", ST);
    client.setQueryData(["quota"], { agents: [] });
    client.setQueryData(["quota", "session", "otae/k1"], Q);
  });
  afterEach(() => setCarried("session:otae/k1", undefined));

  test("its face's lamp and its card's state as there; its card's keys 提及 and 上下文 (its record through otae, by otae/k1)", async () => {
    const opened: string[] = [];
    const box = await draw(<AgentFace channel="otae/c1" a={kaede} call={() => {}} record={(id) => void opened.push(id)} may size={28} />);
    const face = box.querySelector<HTMLButtonElement>("button[aria-label^='Kaede']")!;
    expect(face.getAttribute("aria-label")).toContain(t("status.running"));
    expect(face.querySelector(".row-lamp")?.getAttribute("data-s")).toBe("running");
    await act(async () => face.click());
    const card = document.body.textContent ?? "";
    expect(card).toContain("Kaede");
    expect(card).toContain("otae");
    expect(card).toContain(t("status.running"));
    expect(card).toContain(t("channel.call"));
    expect(card).not.toContain(t("profile.edit"));
    const key = [...document.querySelectorAll("button")].find((b) => b.textContent === t("channel.session"))!;
    await act(async () => key.click());
    expect(opened).toEqual(["otae/k1"]);
    await act(async () => new Promise((r) => setTimeout(r, 50)));
    expect(byK1()).toEqual([]);
  });

  test("the bars after its name: its context's ring and its quota's bars as there; no usage opened from them", async () => {
    const user = { id: "otae/agent:k1", name: "Kaede", avatar: AVATAR, is_bot: true, _data: { node: "otae", agent: "claude", runs: "Opus 5.5 High" } };
    const said = msgOf({ id: "7", content: "Here is what I found.", user, created_at: 2, _data: { kind: "reply", session: "k1" } } as never)!;
    const g = grouped(ordered([said], new Map(), []), () => false)[0]!;
    const who = personWho({ id: "o1", name: "kumo" } as never, [], [], []);
    const box = await draw(<GroupView g={g} channel="otae/c1" agents={[]} who={who} record={() => {}} call={() => {}} may quoted={() => undefined} bars={() => null} />);
    const lead = box.querySelector("[data-lead]")!;
    expect(lead.textContent).toContain("Opus 5.5 High");
    const ring = lead.querySelector<HTMLButtonElement>(`button[aria-label^="${t("ctx.title")}"]`);
    expect(ring).not.toBeNull();
    expect(ring!.getAttribute("aria-label")).toContain("50");
    const bars = lead.querySelector<HTMLButtonElement>(`button[aria-label^="${t("quota.title")}"]`);
    expect(bars).not.toBeNull();
    expect(bars!.querySelectorAll(".bg-fill-2")).toHaveLength(2);
    // Its face's lamp, as there.
    expect(box.querySelector(".row-lamp")?.getAttribute("data-s")).toBe("running");
    // The ring's popover: its context, the key to its record (read through otae).
    await act(async () => ring!.click());
    expect(document.body.textContent).toContain("200k");
    expect([...document.querySelectorAll("button")].filter((b) => b.textContent === t("channel.session"))).toHaveLength(1);
    // The bars held or right-pressed: not this one's usage of it.
    const was = route().name;
    await act(async () => bars!.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true })));
    expect(route().name).toBe(was);
    await act(async () => new Promise((r) => setTimeout(r, 50)));
    expect(byK1()).toEqual([]);
    expect(asked.some((u) => /usage/.test(u))).toBe(false);
  });

  test("not come: no bars, nothing in their room", async () => {
    setCarried("session:otae/k1", undefined);
    const user = { id: "otae/agent:k1", name: "Kaede", is_bot: true, _data: { node: "otae", agent: "claude", runs: "Opus 5.5 High" } };
    const said = msgOf({ id: "8", content: "Done.", user, created_at: 2, _data: { kind: "reply", session: "k1" } } as never)!;
    const g = grouped(ordered([said], new Map(), []), () => false)[0]!;
    const who = personWho({ id: "o1", name: "kumo" } as never, [], [], []);
    const box = await draw(<GroupView g={g} channel="otae/c1" agents={[]} who={who} record={() => {}} call={() => {}} may quoted={() => undefined} bars={() => null} />);
    const lead = box.querySelector("[data-lead]")!;
    expect(lead.querySelector(`button[aria-label^="${t("ctx.title")}"]`)).toBeNull();
    expect(lead.querySelector(`button[aria-label^="${t("quota.title")}"]`)).toBeNull();
  });
});

describe("a node's agent's record's window (上下文)", () => {
  test("its record read through otae by otae/k1, what it was given asked of otae too; no first screen", async () => {
    speakAs("ir_web", "o1");
    setCarried("session:otae/k1", { id: "otae/k1", node: "otae", agent: "claude", status: "idle", hosted: true, live: true, updatedAt: 1, asks: [], tasks: [], queue: [], end: 0, proc: 1 } as unknown as SessionState);
    const bodies: { channel_id?: string }[] = [];
    globalThis.fetch = (async (u: RequestInfo | URL, init?: RequestInit) => {
      asked.push(String(u));
      if (!String(u).endsWith("/block.list")) return new Response("{}", { status: 404 });
      bodies.push(JSON.parse(String(init?.body)));
      return new Response(JSON.stringify({ data: [{ id: "10.0", content: "Found it in a.go." }], _data: { start: 10, end: 11, more: false } }), { headers: { "content-type": "application/json" } });
    }) as typeof fetch;
    await draw(
      <Dialog.Root open>
        <RecordPage at={{ id: "otae/k1", name: "Kaede" }} />
      </Dialog.Root>,
    );
    await act(async () => new Promise((r) => setTimeout(r, 50)));
    expect(document.body.textContent).toContain("Kaede");
    expect(bodies.length).toBeGreaterThan(0);
    expect(bodies.every((b) => b.channel_id === "otae/k1")).toBe(true);
    expect(asked.filter((u) => /\/first/.test(u))).toEqual([]);
    expect(asked.filter((u) => /injections/.test(u)).every((u) => u.includes("/sessions/otae%2Fk1/injections"))).toBe(true);
    expect(byK1()).toEqual([]);
    setCarried("session:otae/k1", undefined);
  });
});

describe("a node's agent's menu (docs/link.md \"谁\"; kumo, 2026-12-08: 远端和本地一样)", () => {
  const MODELS = [
    { value: "opus", name: "Opus", efforts: ["low", "high"] },
    { value: "haiku", name: "Haiku", efforts: ["low", "high"] },
  ];
  const state = (id: string, more: object = {}) => ({ id, agent: "claude", status: "running", hosted: true, live: true, updatedAt: 1, asks: [], tasks: [], queue: [], end: 0, proc: 1, model: "opus", models: MODELS, efforts: ["low", "high"], ...more }) as unknown as SessionState;
  let sent: { method: string; url: string; body?: unknown }[];
  beforeEach(() => {
    speakAs("ir_web", "o1");
    sent = [];
    globalThis.fetch = (async (u: RequestInfo | URL, init?: RequestInit) => {
      const url = String(u);
      asked.push(url);
      sent.push({ method: init?.method ?? "GET", url, ...(init?.body ? { body: JSON.parse(String(init.body)) } : {}) });
      if (/\/roles$/.test(url) && (init?.method ?? "GET") === "GET") return new Response("[]", { headers: { "content-type": "application/json" } });
      if (url.endsWith("/v1/internal/sessions/otae%2Fk1")) return new Response(JSON.stringify(state("otae/k1", { node: "otae" })), { headers: { "content-type": "application/json" } });
      if (/\/members(\/|$)/.test(url)) return new Response(JSON.stringify({ channel: "otae/c1", joined: true, members: [] }), { headers: { "content-type": "application/json" } });
      return new Response("{}", { headers: { "content-type": "application/json" } });
    }) as typeof fetch;
    setCarried("session:otae/k1", state("otae/k1", { node: "otae" }));
    setCarried("session:s1", state("s1"));
    client.setQueryData(["members", "otae/c1"], { channel: "otae/c1", joined: true, members: [{ member: "otae/agent:k1", name: "Kaede", node: "otae", agent: "claude", on: [] }] });
    client.setQueryData(["members", "c1"], { channel: "c1", joined: true, members: [{ member: "agent:s1", session: "s1", agent: "claude", nick: "Mio", on: [] }] });
    client.setQueryData(["agents"], []);
    client.setQueryData(["roles", 0], []);
  });
  afterEach(() => {
    setCarried("session:otae/k1", undefined);
    setCarried("session:s1", undefined);
  });
  /** The menu of a's face, opened by the right button: its items' labels. */
  const menuOf = async (channel: string, a: AgentRow) => {
    const box = await draw(<AgentFace channel={channel} a={a} call={() => {}} record={() => {}} may size={28} />);
    const face = box.querySelector<HTMLButtonElement>(`button[aria-label^='${a.nick}']`)!;
    await act(async () => face.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, clientX: 10, clientY: 10 })));
    await act(async () => new Promise((r) => setTimeout(r, 30)));
    const items = [...document.querySelectorAll<HTMLElement>("[role=menuitem]")];
    return { items, labels: items.map((i) => i.textContent ?? "") };
  };
  const item = (items: HTMLElement[], label: string) => items.find((i) => (i.textContent ?? "").startsWith(label))!;
  const name = (l: string) => [t("channel.call"), t("channel.compact"), t("composer.model"), t("channel.stop"), t("channel.recv"), t("profile.edit"), t("profile.roleSave"), t("channel.session"), t("channel.remove")].find((x) => l.startsWith(x));

  test("its items those of one of this Iridium's, but 编辑资料 (not a guest's there); the colour's six dots at the foot of both", async () => {
    const tagged = (labels: string[]) => labels.filter((l) => !name(l)).length;
    const mineMenu = (await menuOf("c1", mine)).labels;
    for (const r of roots.splice(0)) await act(async () => r.unmount());
    document.body.innerHTML = "";
    const farMenu = (await menuOf("otae/c1", kaede)).labels;
    const local = mineMenu.map(name).filter(Boolean);
    const far = farMenu.map(name).filter(Boolean);
    // No 上下文 in either (its card's key: menu.ts memberMenu).
    expect(local).toEqual([t("channel.call"), t("channel.compact"), t("composer.model"), t("channel.stop"), t("channel.recv"), t("profile.edit"), t("profile.roleSave"), t("channel.remove")]);
    expect(far).toEqual(local.filter((x) => x !== t("profile.edit")));
    expect([tagged(mineMenu), tagged(farMenu)]).toEqual([6, 6]);
  });

  test("each done there, by otae/k1, otae/agent:k1, otae/c1; nothing asked by k1 as this one's", async () => {
    const box = await draw(<AgentFace channel="otae/c1" a={kaede} call={() => {}} record={() => {}} may size={28} />);
    const face = box.querySelector<HTMLButtonElement>("button[aria-label^='Kaede']")!;
    const open = async () => {
      await act(async () => face.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, clientX: 10, clientY: 10 })));
      await act(async () => new Promise((r) => setTimeout(r, 30)));
      return [...document.querySelectorAll<HTMLElement>("[role=menuitem]")];
    };
    const press = async (label: string) => {
      const items = await open();
      if (!item(items, label)) throw new Error(`${label} not in ${items.map((i) => i.textContent).join("|")}`);
      await act(async () => item(items, label).click());
      await act(async () => new Promise((r) => setTimeout(r, 30)));
    };
    await press(t("channel.compact"));
    const compact = sent.find((x) => x.url.endsWith("/message.create"));
    expect(compact?.body).toMatchObject({ channel_id: "otae/c1" });
    expect(JSON.stringify(compact?.body)).toContain('<at id=\\"otae/agent:k1\\"/> /compact');
    await press(t("channel.stop"));
    expect(sent.filter((x) => x.url.endsWith("/interrupt")).map((x) => x.url)).toEqual(["/v1/internal/sessions/otae%2Fk1/interrupt"]);
    await press(t("profile.roleSave"));
    expect(sent.find((x) => x.method === "POST" && x.url.endsWith("/v1/internal/roles"))?.body).toEqual({ session: "otae/k1" });
    // Its model, from the model menu its state there gives.
    const items = await open();
    await act(async () => item(items, t("composer.model")).click());
    await act(async () => new Promise((r) => setTimeout(r, 30)));
    const haiku = [...document.querySelectorAll<HTMLElement>("[role=menuitemradio]")].find((x) => x.textContent?.includes("Haiku"));
    expect(haiku).toBeTruthy();
    await act(async () => haiku!.click());
    await act(async () => new Promise((r) => setTimeout(r, 30)));
    expect(sent.find((x) => x.url.endsWith("/model"))).toMatchObject({ method: "PUT", url: "/v1/internal/sessions/otae%2Fk1/model", body: { model: "haiku" } });
    // What wakes it: every person's words, set there.
    document.body.querySelectorAll("[role=menu]").forEach((m) => m.remove());
    const again = await open();
    await act(async () => item(again, t("channel.recv")).click());
    await act(async () => new Promise((r) => setTimeout(r, 30)));
    const all = [...document.querySelectorAll<HTMLElement>("[role=menuitem]")].find((x) => x.textContent === t("channel.recvEveryone"));
    expect(all).toBeTruthy();
    await act(async () => all!.click());
    await act(async () => new Promise((r) => setTimeout(r, 30)));
    const patch = sent.find((x) => x.method === "PATCH");
    expect(patch?.url).toBe("/v1/internal/channels/otae%2Fc1/members/otae%2Fagent%3Ak1");
    expect(JSON.stringify(patch?.body)).toContain('"from":["*"]');
    // Out and archived (移出并归档, as one here; whether it may, otae's to say): asked first, then done there.
    await act(async () => void document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })));
    await act(async () => void (document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })));
    await act(async () => new Promise((r) => setTimeout(r, 30)));
    await press(t("channel.remove"));
    const keys = [...document.querySelectorAll<HTMLButtonElement>("[role=alertdialog] button")];
    expect(keys.find((b) => b.textContent === t("channel.removeOnly"))).toBeTruthy();
    const out = keys.find((b) => b.textContent === t("channel.removeArchive"));
    expect(out).toBeTruthy();
    await act(async () => out!.click());
    await act(async () => new Promise((r) => setTimeout(r, 30)));
    expect(sent.find((x) => x.method === "DELETE")).toMatchObject({ url: "/v1/internal/channels/otae%2Fc1/members/otae%2Fagent%3Ak1?archive=1" });
    // (otae/agent:k1 in its member's route is its node's, not this one's agent:k1.)
    expect(byK1().filter((u) => !u.includes("otae%2Fagent%3Ak1"))).toEqual([]);
  });
});

// A node's channel as one here (docs/link.md "对方 agent 的操作"; kumo, 2026-12-08: 远端和本地一样):
// its +, what it adds its node's (its kinds, its roles), its card's 编辑资料, its row's menu and
// colour, what wakes an agent of it by its apps too, each done there by "otae/c1".
describe("a node's channel", () => {
  let sent: { method: string; url: string; body?: unknown }[];
  const json = (v: unknown) => new Response(JSON.stringify(v), { headers: { "content-type": "application/json" } });
  beforeEach(() => {
    speakAs("ir_web", "o1");
    sent = [];
    globalThis.fetch = (async (u: RequestInfo | URL, init?: RequestInit) => {
      const url = String(u);
      asked.push(url);
      sent.push({ method: init?.method ?? "GET", url, ...(init?.body ? { body: JSON.parse(String(init.body)) } : {}) });
      if (url.startsWith("/v1/internal/agents?channel=otae%2Fc1")) return json([{ agent: "claude", name: "Claude Code" }]);
      if (url.startsWith("/v1/internal/roles?channel=otae%2Fc1")) return json([{ id: "r1", name: "Sora", agent: "claude" }]);
      if (url.endsWith("/v1/internal/channels/otae%2Fc1/profile")) return json({ id: "otae/c1", kind: "channel", name: "room", mine: true });
      if (/\/members(\/|$)/.test(url)) return json({ channel: "otae/c1", joined: true, members: [] });
      return json({});
    }) as typeof fetch;
    client.setQueryData(["members", "otae/c1"], {
      channel: "otae/c1",
      joined: true,
      members: [
        { member: "otae/agent:k1", name: "Kaede", node: "otae", agent: "claude", on: [] },
        { member: "otae/qq/*", name: "QQ", node: "otae" },
        { member: "otae/tg/a", name: "Ann", node: "otae" },
        { member: "otae/tg/b", name: "Bob", node: "otae" },
      ],
    });
  });

  test("its + and its card's 编辑资料, the card's profile and what is added asked of otae", async () => {
    const top = await draw(<TopRight id="otae/c1" />);
    expect(top.querySelector(`button[aria-label="${t("channel.invite")}"]`)).toBeTruthy();
    await act(async () => new Promise((r) => setTimeout(r, 30)));
    const kinds = await renderHook(() => useQuery(agentsAt("otae/c1")).data);
    const roles = await renderHook(() => useRoles("otae/c1"));
    await act(async () => new Promise((r) => setTimeout(r, 30)));
    expect(kinds.value()?.map((k) => k.agent)).toEqual(["claude"]);
    expect(roles.value().map((r) => r.name)).toEqual(["Sora"]);
    const card = await draw(<ChannelCard id="otae/c1" agent={"" as never} done={() => {}} />);
    await act(async () => new Promise((r) => setTimeout(r, 30)));
    expect(card.textContent).toContain(t("profile.edit"));
    expect(asked).toContain("/v1/internal/channels/otae%2Fc1/profile");
    expect(asked.some((u) => u === "/v1/internal/agents" || u === "/v1/internal/roles")).toBe(false);
  });

  test("its row's menu and colour: channel.update of otae/c1", async () => {
    const row = { id: "otae/c1", title: "room", agent: "", cwd: "", status: "idle", hosted: false, live: false, updatedAt: 1, channel: true, node: "otae" } as unknown as Session;
    const tags = sessionTags(row);
    expect(tags).toBeTruthy();
    await act(async () => tags!.set("blue"));
    const pin = sessionActions(row, () => {}).find((x) => x.label === t("menu.pin"))!;
    await act(async () => pin.run());
    await act(async () => new Promise((r) => setTimeout(r, 30)));
    const updates = sent.filter((x) => x.url.endsWith("/channel.update")).map((x) => x.body);
    expect(updates).toEqual([
      { channel_id: "otae/c1", _data: { color: "blue" } },
      { channel_id: "otae/c1", _data: { pinned: true } },
    ]);
  });

  test("what wakes an agent of it: its people, its agents, its apps under 应用", async () => {
    const g = await renderHook(() => useRecvGroups("otae/c1", "otae/agent:k1"));
    await act(async () => new Promise((r) => setTimeout(r, 10)));
    const { main, apps } = g.value();
    expect(main.map((o) => o.entry)).toEqual(["*"]);
    expect(apps.map((a) => ({ id: a.id, direct: a.direct, all: a.all, logins: a.logins.map((l) => l.entry) }))).toEqual([
      { id: "otae/qq", direct: "otae/qq/*", all: undefined, logins: [] },
      { id: "otae/tg", direct: undefined, all: undefined, logins: ["otae/tg/a", "otae/tg/b"] },
    ]);
  });
});

/** What hook f gives, drawn once and read as it changes. */
async function renderHook<T>(f: () => T): Promise<{ value: () => T }> {
  let last: T;
  const Probe = () => {
    last = f();
    return null;
  };
  await draw(<Probe />);
  return { value: () => last };
}
