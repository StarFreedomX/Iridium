// Agent colours follow the hosting node, even when the viewer has no local session row.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import type { App, Login, Me, Session, SessionState } from "../src/api/types.gen";
import type { AgentRow } from "../src/chat/channel/lib";
import { AgentFace } from "../src/chat/channel/members";
import { api } from "../src/api/client";
import { setOwnNode } from "../src/places";
import { useAgentColor } from "../src/agentcolor";
import { sessionTags } from "../src/colors";
import { t } from "../src/i18n";
import { fromServer } from "../src/pending";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const app = (id: string, more: Partial<App>): App => ({ id, name: id, online: true, usedToday: 0, ...more });
// This Iridium is "home" (Me.node): its agents "home/agent:<session>".
const APPS = [app("otae", { type: "iridium", name: "otae" }), app("home", { web: true })];
const ME: Me = { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, public: false, admin: true, bash: true, usedToday: 0 };

const mio: AgentRow = { session: "s1", member: "home/agent:s1", agent: "claude", nick: "Mio", name: "Claude Opus", status: "idle", on: [] };
const kaede: AgentRow = { session: "k1", member: "otae/agent:k1", agent: "claude", nick: "Kaede", name: "Claude Opus", status: "idle", on: [], node: "otae" };
const row = (color?: Session["color"]): Session => ({ id: "s1", agent: "claude", cwd: "/w", status: "idle", updatedAt: 1, ...(color ? { color } : {}) }) as Session;

let client: QueryClient;
const roots: ReturnType<typeof createRoot>[] = [];
beforeEach(() => {
  setOwnNode("home");
  vi.stubGlobal("fetch", async () => new Response("{}", { status: 404 }));
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  client.setQueryData(["apps"], { apps: APPS, logins: [] as Login[], invites: [] });
  // What its menu draws, there as it opens.
  client.setQueryData(["members", "c1"], {
    channel: "c1",
    joined: true,
    members: [
      { member: "home/agent:s1", session: "s1", agent: "claude", nick: "Mio", on: [] },
      { member: "home/agent:s2", session: "s2", color: "#ee403d" },
    ],
  });
  client.setQueryData(["members", "otae/c1"], { channel: "otae/c1", joined: true, members: [{ member: "otae/agent:k1", name: "Kaede", node: "otae", agent: "claude", on: [] }] });
  client.setQueryData(["agents"], []);
  client.setQueryData(["roles", 0], []);
  setCarried("list", fromServer([row("green")]));
});
afterEach(async () => {
  for (const r of roots.splice(0)) await act(async () => r.unmount());
  client.clear();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  setCarried("list", fromServer([]));
  document.body.innerHTML = "";
});
async function draw(node: ReactNode, me: Me = ME): Promise<HTMLDivElement> {
  client.setQueryData(["me"], me);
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
/** Waits for what f says, the page's own timers and promises let through meanwhile. */
const until = (f: () => void) =>
  vi.waitFor(async () => {
    await act(async () => new Promise((r) => setTimeout(r)));
    f();
  }, 10_000);
function Colour({ a }: { a: AgentRow }) {
  return <output>{useAgentColor(a) ?? "none"}</output>;
}
/** The colour a's name is drawn in now. */
const colourOf = async (a: AgentRow) => (await draw(<Colour a={a} />)).textContent;
const menuOf = async (box: HTMLElement, nick: string) => {
  const face = box.querySelector<HTMLButtonElement>(`button[aria-label^='${nick}']`)!;
  await act(async () => face.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, clientX: 10, clientY: 10 })));
  await until(() => expect(document.querySelector('[role="menuitem"]')).not.toBeNull());
  return document.querySelector<HTMLElement>(`[aria-label="${t("color.tags")}"]`)!;
};

describe("an agent's colour", () => {
  test("an agent is recoloured from its member menu, with similar tags disabled, never from its sidebar row", async () => {
    expect(await colourOf(mio)).toBe("green");
    expect(sessionTags(row("green"))).toBeUndefined();
    expect(sessionTags({ ...row("green"), channel: true })?.value).toBe("green");
    const box = await draw(<AgentFace channel="c1" a={mio} call={() => {}} record={() => {}} may size={28} />);
    const save = vi.spyOn(api, "patchMemberCard").mockResolvedValue({} as Awaited<ReturnType<typeof api.patchMemberCard>>);
    const dots = await menuOf(box, "Mio");
    const tag = (color: "red" | "blue") => dots.querySelector<HTMLElement>(`[aria-label="${t("color.tagged", { color: t(`color.${color}`) })}"]`)!;
    expect(tag("red").getAttribute("aria-disabled")).toBe("true");
    await act(async () => tag("blue").click());
    expect(save).toHaveBeenCalledWith(mio.member, { color: "blue" }, "c1");
  });

  test("randomising a linked agent's colour saves the draw through the channel host", async () => {
    setCarried("session:otae/k1", { id: "k1", agent: "claude", cwd: "/w", status: "idle", updatedAt: 1, color: "purple", asks: [], tasks: [], queue: [], end: 0, proc: 1, node: "otae" } as unknown as SessionState);
    expect(await colourOf(kaede)).toBe("purple");
    const box = await draw(<AgentFace channel="otae/c1" a={kaede} call={() => {}} record={() => {}} may size={28} />);
    const save = vi.spyOn(api, "patchMemberCard").mockResolvedValue({} as Awaited<ReturnType<typeof api.patchMemberCard>>);
    const dots = await menuOf(box, "Kaede");
    vi.stubGlobal("fetch", async (url: string) => {
      const u = new URL(url, "http://test");
      return u.pathname.endsWith("/color-preview") && u.searchParams.get("channel") === "otae/c1" && u.searchParams.get("used") === "purple"
        ? Response.json({ color: "#127ca2" })
        : new Response("{}", { status: 404 });
    });
    await act(async () => dots.querySelector<HTMLElement>(`[aria-label="${t("color.random")}"]`)!.click());
    expect(save).toHaveBeenCalledWith(kaede.member, { color: "#127ca2" }, "otae/c1");
  });

  test("a far: remote-driven session in this channel reads its live session state", async () => {
    const farDriven: AgentRow = { session: "f1", member: "home/agent:f1", agent: "claude", nick: "Naimao", name: "Claude Opus", status: "idle", on: [] };
    client.setQueryData(["members", "c1"], { channel: "c1", joined: true, members: [{ member: "home/agent:f1", session: "f1", agent: "claude", nick: "Naimao", on: [] }] });
    setCarried("session:f1", { id: "f1", agent: "claude", cwd: "/w", status: "idle", updatedAt: 1, color: "orange", asks: [], tasks: [], queue: [], end: 0, proc: 1, node: "otae" } as unknown as SessionState);

    expect(await colourOf(farDriven)).toBe("orange");
  });

  test("a far-channel agent running on a third node or this node still reads its colour from the channel host session", async () => {
    const onThird: AgentRow = { session: "h1", member: "otae/agent:h1", agent: "claude", nick: "Haru", name: "Claude Opus", status: "idle", on: [], node: "starfx" };
    const onSelf: AgentRow = { session: "s9", member: "otae/agent:s9", agent: "claude", nick: "Sora", name: "Claude Opus", status: "idle", on: [], node: "home" };
    setCarried("session:otae/h1", { id: "otae/h1", agent: "claude", cwd: "/w", status: "idle", updatedAt: 1, color: "green", asks: [], tasks: [], queue: [], end: 0, proc: 1, node: "starfx" } as unknown as SessionState);
    setCarried("session:otae/s9", { id: "otae/s9", agent: "claude", cwd: "/w", status: "idle", updatedAt: 1, color: "blue", asks: [], tasks: [], queue: [], end: 0, proc: 1, node: "home" } as unknown as SessionState);
    expect(await colourOf(onThird)).toBe("green");
    expect(await colourOf(onSelf)).toBe("blue");
  });
});
