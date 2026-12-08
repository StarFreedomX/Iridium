// Who an id is (who.ts; kumo, 2026-12-08): one reading for every id, so that another Iridium's
// agent in its channel here (Kaede at otae) is an agent as this one's are: its words under its own
// face and name, its turn's lines one run, its work on its lines, never a person's grey bubbles.
// Its node from the row's own word (_data.node), never from a slash: an app's login here is
// "<app>/<login>" too.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { describe, expect, test } from "vitest";
import { speakAs, type ChannelMessage } from "../src/api/client";
import type { App, Login } from "../src/api/types.gen";
import { betweenAgents, named } from "../src/chat/channel/folds";
import { msgOf, quoteAt, type Msg } from "../src/chat/channel/lib";
import { GroupView } from "../src/chat/channel/page";
import { doneBefore, grouped, openAsks, ordered, senderOf } from "../src/chat/channel/rows";
import { peopleOf } from "../src/chat/channel/setup";
import { fwdMsgOf } from "../src/chat/forward";
import { farNode, nodeOf } from "../src/node";
import { agentID, localSession, who } from "../src/who";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const app = (id: string, more: Partial<App>): App => ({ id, name: id, online: true, usedToday: 0, ...more });
const APPS = [app("otae", { type: "iridium", name: "otae" }), app("koishi", { type: "bot" }), app("ir_web", { web: true })];

describe("who", () => {
  test("this Iridium's agent, by its member id", () => {
    expect(who("agent:s1")).toEqual({ kind: "agent", id: "agent:s1", local: "agent:s1", session: "s1" });
    expect(localSession("agent:s1")).toBe("s1");
  });
  test("another Iridium's agent: its node from the user's own word, its session there", () => {
    const w = who({ id: "otae/agent:k1", _data: { node: "otae" } });
    expect(w).toEqual({ kind: "agent", id: "otae/agent:k1", local: "agent:k1", session: "k1", node: "otae" });
    // No session of this Iridium's: no route here takes it.
    expect(localSession({ id: "otae/agent:k1", _data: { node: "otae" } })).toBeUndefined();
    // A member's row says it as node.
    expect(who({ member: "otae/agent:k1", node: "otae" }).kind).toBe("agent");
  });
  test("another Iridium's person and app's login", () => {
    expect(who({ id: "otae/mio", _data: { node: "otae" } })).toEqual({ kind: "person", id: "otae/mio", local: "mio", login: "mio", node: "otae" });
    expect(who({ id: "otae/koishi/alice", _data: { node: "otae" } })).toEqual({ kind: "app", id: "otae/koishi/alice", local: "koishi/alice", app: "koishi", login: "alice", node: "otae" });
  });
  test("an app's login here: never a node's for its slash", () => {
    expect(who("koishi/alice")).toEqual({ kind: "app", id: "koishi/alice", local: "koishi/alice", app: "koishi", login: "alice" });
    expect(who("koishi/alice", APPS).node).toBeUndefined();
    // Not even "<app>/agent:…": with nothing saying its app is a node's, an app's login.
    expect(who("koishi/agent:x").kind).toBe("app");
    expect(who("koishi/agent:x", APPS).kind).toBe("app");
    expect(who("ir_web/kumo")).toMatchObject({ kind: "person", app: "ir_web", login: "kumo" });
    expect(who("koishi/*")).toMatchObject({ kind: "app", app: "koishi", login: "*" });
    expect(who("kumo")).toMatchObject({ kind: "person", login: "kumo" });
  });
  test("a node's app's login here (its agent at this one's channel): by the apps, the node it is of", () => {
    expect(who("otae/agent:k1", APPS)).toMatchObject({ kind: "agent", session: "k1", node: "otae" });
    expect(who("otae/agent:k1").kind).toBe("app");
  });
  test("in a node's channel, its ids in words are its by the channel's node", () => {
    expect(farNode("otae/c1")).toBe("otae");
    expect(farNode("c1")).toBeUndefined();
    expect(nodeOf("otae/agent:k1", "otae")).toBe("otae");
    expect(who("otae/agent:k1", farNode("otae/c1"))).toMatchObject({ kind: "agent", node: "otae" });
    // This one's own come back as they are here.
    expect(who("agent:s1", "otae")).toMatchObject({ kind: "agent", session: "s1" });
    expect(who("agent:s1", "otae").node).toBeUndefined();
  });
  test("a command, Iridium itself", () => {
    expect(who("script:daily")).toMatchObject({ kind: "script", script: "daily" });
    expect(who({ id: "otae/script:daily", _data: { node: "otae" } })).toMatchObject({ kind: "script", script: "daily", node: "otae" });
    expect(who("system").kind).toBe("system");
    expect(who("iridium").kind).toBe("system");
    expect(who("").kind).toBe("system");
  });
  test("agentID: the member id as it is here", () => {
    expect(agentID({ session: "s1" })).toBe("agent:s1");
    expect(agentID({ session: "k1", node: "otae" })).toBe("otae/agent:k1");
  });
});

// Kaede, an agent of otae, in otae's channel here: what message.list (and the events) bring.
const kaede = { id: "otae/agent:k1", name: "Kaede", is_bot: true, avatar: "/v1/internal/nodes/otae/avatar?src=%2Fv1%2Finternal%2Fchannels%2Fk1%2Favatar&v=3", _data: { node: "otae", runs: "Claude Opus", agent: "claude" } };
const cm = (n: number, user: ChannelMessage["user"], content: string, data: ChannelMessage["_data"] = {}): ChannelMessage => ({ id: String(n), content, user, created_at: 1_000_000 + n * 1000, _data: data });

describe("msgOf: another Iridium's agent", () => {
  test("an agent, of its node, its face as its node gave it; its work and what it did read; no record here", () => {
    const m = msgOf(cm(2, kaede, 'Let me read it.<iridium:work steps="3" from="10" to="40" ms="5000" tool="Read"/>', { kind: "progress", session: "k1", block: "10.0", from: 3, to: 9 }))!;
    expect(m.author).toEqual({ kind: "agent", session: "k1", nick: "Kaede", name: "Claude Opus", node: "otae", avatar: kaede.avatar, agent: "claude" });
    expect(m.text).toBe("Let me read it.");
    expect(m.work).toMatchObject({ steps: 3, from: 10, to: 40, ms: 5000 });
    // Where it is from in its record: that record is at otae.
    expect(m.src).toBeUndefined();
    const did = msgOf(cm(3, kaede, 'Done.<iridium:activity bash="2" read="1"/>', { kind: "reply", session: "k1" }))!;
    expect(did.did).toMatchObject({ bash: 2, read: 1 });
  });
  test("this Iridium's agent as it was: its record its own", () => {
    const m = msgOf(cm(2, { id: "agent:s1", name: "Mio", _data: { runs: "Codex" } }, "hi", { kind: "reply", session: "s1", block: "5.0" }))!;
    expect(m.author).toEqual({ kind: "agent", session: "s1", nick: "Mio", name: "Codex" });
    expect(m.src).toEqual({ session: "s1", block: "5.0" });
  });
  test("a person of the node, a command, no one", () => {
    expect(msgOf(cm(1, { id: "otae/mio", name: "Mio", _data: { node: "otae" } }, "hey"))!.author).toEqual({ kind: "person", id: "otae/mio", name: "Mio", node: "otae" });
    expect(msgOf(cm(1, { id: "script:daily", name: "daily" }, "x"))!.author).toEqual({ kind: "script", name: "daily" });
    expect(msgOf(cm(1, { id: "system" }, "x", { kind: "event" }))!.author).toEqual({ kind: "none" });
  });
  test("an agent's words carried before 0.2.108 (_data.far) are drawn as they were", () => {
    const m = msgOf(cm(1, { id: "otae/agent:k1", name: "Kaede", _data: { node: "otae" } }, "old", { far: true }))!;
    expect(m.author.kind).toBe("person");
    expect(m.far).toBe(true);
  });
});

describe("its turn, as this one's agents' are", () => {
  const turn = [cm(1, { id: "otae/mio", name: "Mio", _data: { node: "otae" } }, '<at id="otae/agent:k1" name="Kaede"/> look'), cm(2, kaede, 'Let me read it.<iridium:work steps="2" from="10" to="20"/>', { kind: "progress" }), cm(3, kaede, 'Now the tests.<iridium:work steps="4" from="20" to="60"/>', { kind: "progress" }), cm(4, kaede, "All pass.", { kind: "reply" })];
  const msgs = turn.map((m) => msgOf(m)!);
  test("one run under one head, apart from an agent of the same session id here", () => {
    const groups = grouped(ordered(msgs, new Map(), []), () => false);
    expect(groups.map((g) => g.lines.length)).toEqual([1, 3]);
    expect(groups[1]!.author).toMatchObject({ kind: "agent", node: "otae" });
    const here: Msg = { n: 9, text: "x", files: [], author: { kind: "agent", session: "k1", nick: "Kaede", name: "" } };
    expect(senderOf(msgs[1]!, () => false)).not.toBe(senderOf(here, () => false));
    // What its words named: an agent, by its id there.
    expect(named(turn[0]!.content, new Set(), "otae")).toEqual({ agents: 1, people: 0 });
    // What it did before a line is said on the line before it, as for this one's.
    expect([...doneBefore(msgs)]).toEqual([3, 4]);
  });
  test("its asks are not answered here; quoting it calls it by its nick", () => {
    const ask: Msg = { ...msgs[1]!, kind: "ask", ask: { requestId: "r1", kind: "permission", tool: "Bash" } as Msg["ask"] };
    expect(openAsks([ask], []).size).toBe(0);
    expect(quoteAt(msgs[1]!, false, [{ session: "k1", nick: "here", call: "here" }])).toBe("Kaede");
  });
  test("words between it and another agent of its node fold as between this one's", () => {
    const other = msgOf(cm(5, { id: "otae/agent:r1", name: "Ren", is_bot: true, _data: { node: "otae" } }, '<at id="otae/agent:k1"/> over to you', { kind: "reply" }))!;
    const back = msgOf(cm(6, kaede, "done", { kind: "reply" }))!;
    expect(betweenAgents(other, [...msgs, other], new Set(), "otae")).toBe(true);
    expect(betweenAgents(back, [...msgs, other, back], new Set(["kaede"]), "otae")).toBe(true);
  });
  test("forwarded, it is written by its id here", () => {
    expect(fwdMsgOf(msgs[3]!).user).toBe("otae/agent:k1");
  });
  test("a node's channel's people: not its agents", () => {
    expect(peopleOf({ members: [{ member: "otae/agent:k1", node: "otae" }, { member: "otae/mio", node: "otae" }] as never })).toEqual(["otae/mio"]);
  });

  test("drawn: its face with its node's badge, its name, its lines one run with their work, no bubble; nothing asked of its session here", async () => {
    const asked: string[] = [];
    const fetched = globalThis.fetch;
    globalThis.fetch = (async (u: RequestInfo | URL) => {
      asked.push(String(u));
      return new Response("{}", { status: 404 });
    }) as typeof fetch;
    const client = new QueryClient({ defaultOptions: { queries: { enabled: false } } });
    client.setQueryData(["apps"], { apps: APPS, logins: [] as Login[], invites: [] });
    // One not a guest: its lines' records asked for, through otae; not given (an older otae),
    // each line what its message says.
    client.setQueryData(["me"], { id: "o1", name: "kumo", app: "ir_web", login: "o1", local: true, public: false, usedToday: 0 });
    speakAs("ir_web", "o1");
    const box = document.createElement("div");
    document.body.append(box);
    const root = createRoot(box);
    const g = grouped(ordered(msgs, new Map(), []), () => false)[1]!;
    try {
      await act(async () =>
        root.render(
          <QueryClientProvider client={client}>
            <GroupView g={g} channel="otae/c1" agents={[]} who={() => ({ mine: false, who: { kind: "you", name: "?", device: "none" } }) as never} record={() => {}} call={() => {}} may quoted={() => undefined} bars={() => null} />
          </QueryClientProvider>,
        ),
      );
      // No person's bubble: an agent's words.
      expect(box.querySelector("[data-bubble-bg]")).toBeNull();
      // One head, its name, what it runs as.
      expect(box.querySelectorAll(".chat-sender-name").length).toBe(1);
      expect(box.querySelector(".chat-sender-name")?.textContent).toBe("Kaede");
      expect(box.textContent).toContain("Claude Opus");
      // Its face pressed opens its card: a button, its picture as otae gave it, otae's badge on it.
      const face = box.querySelector<HTMLButtonElement>('button[aria-label^="Kaede"]');
      expect(face).not.toBeNull();
      expect(face!.querySelector("img")?.getAttribute("src")).toBe(kaede.avatar);
      expect(face!.querySelector("[data-node]")?.getAttribute("data-node")).toBe("otae");
      // Its three lines, each with its words; the two in between with their work's line.
      expect([...box.querySelectorAll("[data-seq]")].map((x) => x.getAttribute("data-seq"))).toEqual(["2", "3", "4"]);
      expect(box.textContent).toContain("Let me read it.");
      expect(box.textContent).toContain("All pass.");
      await act(async () => new Promise((r) => setTimeout(r, 20)));
      expect(box.textContent).toMatch(/2.*4/s);
      // Nothing of a session here asked by its id there.
      expect(asked.filter((u) => /sessions\/k1|channels\/k1|agent%3Ak1/.test(u))).toEqual([]);
      // Pressed: its card, its node said.
      await act(async () => face!.click());
      const card = document.body.querySelector('[role="dialog"]') ?? document.body;
      expect(card.textContent).toContain("Kaede");
      expect(card.textContent).toContain("otae");
    } finally {
      await act(async () => root.unmount());
      box.remove();
      client.clear();
      globalThis.fetch = fetched;
    }
  });
});
