// 唤醒's list (wakelist.tsx, recv.tsx useRecvGroups) of a channel as it was when kumo #5108 was
// seen: a channel of another Iridium (otae) read from this one (kumo's), whose people are a few
// logins of otae's pages, a QQ Bot of two logins (kumo_QQ, otae_QQ), a Bot of one login (Koishi), a
// Bot taken whole (Webhook) and this Iridium itself, otae's Link, named "kumo" as a person there
// is; its agents otae's own and one this Iridium runs. The rows are those otae's own page draws
// for the same channel: 全体成员, the people, the agents (@), then each app once by its own name,
// QQ's logins folded under it, never a row titled by a login. Drawn from the members' answer in
// both, ids as the server gives them here (linknode.go nodeIDs.members).
import { Menu } from "@base-ui/react/menu";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test } from "vitest";
import type { ChannelMembers, Login } from "../src/api/types.gen";
import { useRecvGroups, type RecvGroups } from "../src/chat/channel/recv";
import { WakeList } from "../src/chat/channel/wakelist";
import { t } from "../src/i18n";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// This Iridium is the app "kk" at otae (named kumo there); otae is the app "otae" here.
const FAR = "otae/c1";
const far: ChannelMembers = {
  channel: FAR,
  joined: true,
  me: "me1",
  // guild.member.list of it (api.ts farMembers): otae's agents, the agent this Iridium runs there,
  // this Iridium's own logins (a person, its own QQ Bot's two: the rows that were drawn as apps).
  members: [
    { member: "otae/agent:a1", name: "Kaede", node: "otae", agent: "claude" },
    { member: "otae/agent:a2", name: "Mio", node: "otae", agent: "codex" },
    { member: "otae/agent:a3", name: "Rin", node: "otae", agent: "claude" },
    { member: "agent:s9", name: "Sora", agent: "claude" },
    { member: "me1", name: "kumo" },
    { member: "hereqq/7", name: "kumo_QQ" },
    { member: "hereqq/8", name: "otae_QQ" },
  ],
  apps: [
    { id: "otae/ir_web", name: "ir_web", web: true, member: "otae/ir_web/*", whole: true },
    { id: "otae/kk", name: "kumo", type: "iridium", member: "otae/kk/*", whole: true },
    { id: "otae/qq", name: "QQ", type: "bot", member: "otae/qq/*", whole: true },
    { id: "otae/koishi", name: "Koishi", type: "bot", member: "otae/koishi/*" },
    { id: "otae/hook", name: "Webhook", type: "bot", member: "otae/hook/*", whole: true },
  ],
  logins: [
    { app: "otae/ir_web", id: "u1", name: "kumo", member: "otae/u1", node: "otae" },
    { app: "otae/ir_web", id: "u2", name: "otae", member: "otae/u2", node: "otae" },
    { app: "otae/ir_web", id: "u3", name: "WindowsSov8", member: "otae/u3", node: "otae" },
    { app: "otae/kk", id: "me1", name: "kumo", member: "me1" },
    { app: "otae/kk", id: "agent:s9", name: "Sora", member: "agent:s9" },
    { app: "otae/qq", id: "1", name: "kumo_QQ", member: "otae/qq/1", node: "otae" },
    { app: "otae/qq", id: "2", name: "otae_QQ", member: "otae/qq/2", node: "otae" },
    { app: "otae/koishi", id: "k1", name: "Koishi", member: "otae/koishi/k1", node: "otae" },
  ],
};

// The same channel as otae's own page reads it: the rows of its own members' answer.
const LOCAL = "c1";
const local: ChannelMembers = {
  channel: LOCAL,
  joined: true,
  me: "ir_web/u2",
  members: [
    { member: "*" },
    { member: "agent:a1", session: "a1", agent: "claude", name: "Claude Opus", nick: "Kaede", shown: "Kaede" },
    { member: "agent:a2", session: "a2", agent: "codex", name: "GPT", nick: "Mio", shown: "Mio" },
    { member: "agent:a3", session: "a3", agent: "claude", name: "Claude Opus", nick: "Rin", shown: "Rin" },
    // The agent kumo's Iridium runs: a row of otae's by otae's own id for it (the fixture's: only
    // where its row is and what it is called are compared, SEAT).
    { member: "agent:x9", session: "x9", agent: "claude", name: "Sora", nick: "Sora", shown: "Sora" },
  ],
  apps: [
    { id: "ir_web", name: "ir_web", web: true, member: "ir_web/*", whole: true },
    { id: "kk", name: "kumo", type: "iridium", member: "kk/*", whole: true },
    { id: "qq", name: "QQ", type: "bot", member: "qq/*", whole: true },
    { id: "koishi", name: "Koishi", type: "bot", member: "koishi/*" },
    { id: "hook", name: "Webhook", type: "bot", member: "hook/*", whole: true },
  ],
  logins: [
    { app: "ir_web", id: "u1", name: "kumo", member: "ir_web/u1" },
    { app: "ir_web", id: "u2", name: "otae", member: "ir_web/u2" },
    { app: "ir_web", id: "u3", name: "WindowsSov8", member: "ir_web/u3" },
    { app: "kk", id: "me1", name: "kumo", member: "kk/me1" },
    { app: "kk", id: "agent:s9", name: "Sora", member: "kk/agent:s9" },
    { app: "qq", id: "1", name: "kumo_QQ", member: "qq/1" },
    { app: "qq", id: "2", name: "otae_QQ", member: "qq/2" },
    { app: "koishi", id: "k1", name: "Koishi", member: "koishi/k1" },
  ],
};

let client: QueryClient;
let fetched: typeof fetch;
const roots: ReturnType<typeof createRoot>[] = [];
beforeEach(() => {
  fetched = globalThis.fetch;
  globalThis.fetch = (async () => new Response("{}", { status: 404 })) as typeof fetch;
  client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity } } });
  client.setQueryData(["me"], { id: "me1", name: "kumo", app: "ir_web", login: "me1", local: true, public: false, usedToday: 0 });
  client.setQueryData(["apps"], { apps: [{ id: "otae", name: "otae", type: "iridium", online: true, usedToday: 0 }], logins: [] as Login[], invites: [] });
  client.setQueryData(["members", FAR], far);
  client.setQueryData(["members", LOCAL], local);
});
afterEach(async () => {
  for (const r of roots.splice(0)) await act(async () => r.unmount());
  client.clear();
  globalThis.fetch = fetched;
  document.body.innerHTML = "";
});
async function draw(node: ReactNode) {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  await act(async () => root.render(<QueryClientProvider client={client}>{node}</QueryClientProvider>));
}

/** The groups of channel's 唤醒 in the menu of the agent whose member is skip. */
async function groupsOf(channel: string, skip: string): Promise<RecvGroups> {
  let got: RecvGroups | undefined;
  function Probe() {
    got = useRecvGroups(channel, skip);
    return null;
  }
  await draw(<Probe />);
  return got!;
}

type Shape = { main: string[]; apps: { name: string; direct?: string; all?: string; logins: string[] }[] };
/** The groups as rows: "<entry> <label>", each entry made by id (far's ids as otae's own). */
const shape = (g: RecvGroups, id: (entry: string) => string = (e) => e): Shape => ({
  main: g.main.map((o) => `${id(o.entry)} ${o.label}`),
  apps: g.apps.map((a) => ({ name: a.name, direct: a.direct && id(a.direct), all: a.all && id(a.all), logins: a.logins.map((l) => `${id(l.entry)} ${l.label}`) })),
});
/** A member of otae's channel by its id here, as otae has it (linknode.go memberThere): one of
 *  otae's "<otae>/…" without it, a person of its pages a login of ir_web; one of this Iridium's a
 *  login of its app there (kk). */
const SEAT: Record<string, string> = { "agent:s9": "agent:x9" };
const there = (e: string) => {
  if (e === "*") return e;
  if (SEAT[e]) return SEAT[e];
  if (!e.startsWith("otae/")) return `kk/${e}`;
  const rest = e.slice("otae/".length);
  return rest.startsWith("agent:") || rest.includes("/") ? rest : `ir_web/${rest}`;
};

const EVERYONE = () => t("channel.recvEveryone");

describe("唤醒 of a channel of another Iridium (kumo #5108)", () => {
  test("全体成员, the people, the agents, then each app once by its own name; QQ's logins under QQ", async () => {
    const g = await groupsOf(FAR, "otae/agent:a1");
    expect(shape(g)).toEqual({
      main: [`* ${EVERYONE()}`, "otae/u1 kumo", "otae/u2 otae", "otae/u3 WindowsSov8", "otae/agent:a2 @Mio", "otae/agent:a3 @Rin", "agent:s9 @Sora"],
      apps: [
        { name: "kumo", direct: "otae/kk/*", all: undefined, logins: [] },
        { name: "QQ", direct: undefined, all: "otae/qq/*", logins: ["otae/qq/1 kumo_QQ", "otae/qq/2 otae_QQ"] },
        { name: "Koishi", direct: "otae/koishi/k1", all: undefined, logins: [] },
        { name: "Webhook", direct: "otae/hook/*", all: undefined, logins: [] },
      ],
    });
    // No row titled by a login of QQ's, at either level of rows.
    const titles = [...g.main.map((o) => o.label), ...g.apps.map((a) => a.name)];
    expect(titles.filter((x) => /_QQ$/.test(x))).toEqual([]);
    // Nothing twice, and not the agent whose menu it is.
    const entries = [...g.main.map((o) => o.entry), ...g.apps.flatMap((a) => [a.direct, a.all, ...a.logins.map((l) => l.entry)].filter((x): x is string => !!x))];
    expect(new Set(entries).size).toBe(entries.length);
    expect(entries).not.toContain("otae/agent:a1");
    expect(g.main.filter((o) => o.label.startsWith("@")).map((o) => o.entry)).toEqual(["otae/agent:a2", "otae/agent:a3", "agent:s9"]);
  });

  test("the same rows as its own Iridium's page has for it", async () => {
    const here = shape(await groupsOf(FAR, "otae/agent:a1"), there);
    const home = shape(await groupsOf(LOCAL, "agent:a1"));
    expect(here).toEqual(home);
    expect(home.apps.map((a) => a.name)).toEqual(["kumo", "QQ", "Koishi", "Webhook"]);
  });

  test("drawn: the rows in order, QQ one row that unfolds to its two logins", async () => {
    function List() {
      const { main, apps } = useRecvGroups(FAR, "otae/agent:a1");
      return (
        <Menu.Root open>
          <Menu.Portal>
            <Menu.Positioner>
              <Menu.Popup>
                <WakeList main={main} apps={apps} from={["otae/qq/2"]} flip={() => () => {}} />
              </Menu.Popup>
            </Menu.Positioner>
          </Menu.Portal>
        </Menu.Root>
      );
    }
    await draw(<List />);
    await act(async () => new Promise((r) => setTimeout(r, 20)));
    // The rows one sees: not those of a Bot's logins still folded (inert).
    // Each by its name (its face may be a letter).
    const label = (x: Element) => x.querySelector(":scope > span.truncate")?.textContent ?? "";
    const seen = () => [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].filter((x) => !x.closest("[inert]")).map(label);
    const top = [t("on.at"), EVERYONE(), "kumo", "otae", "WindowsSov8", "@Mio", "@Rin", "@Sora", "kumo", "QQ", "Koishi", "Webhook"];
    expect(seen()).toEqual(top);
    // The two named kumo: the person, then the Link (its row presses all of it).
    const kumos = [...document.querySelectorAll<HTMLElement>("[data-wake]")].filter((x) => label(x) === "kumo").map((x) => x.dataset.wake);
    expect(kumos).toEqual(["otae/u1", "otae/kk/*"]);
    // Told apart by their faces: the person's with otae's badge on it (a person of otae's), the
    // Link's a node's own face, no badge.
    const badge = (entry: string) => !!document.querySelector(`[data-wake="${entry}"] [data-node="otae"]`);
    expect([badge("otae/u1"), badge("otae/kk/*")]).toEqual([true, false]);
    // QQ: one row, ticked as one of its logins is, its logins under it once pressed.
    const fold = document.querySelector<HTMLElement>('[data-fold="otae/qq"]')!;
    const head = fold.querySelector<HTMLElement>("[aria-expanded]")!;
    expect(document.querySelectorAll("[data-fold]")).toHaveLength(1);
    expect(label(head)).toBe("QQ");
    expect(head.getAttribute("aria-expanded")).toBe("false");
    expect(head.dataset.on).toBeDefined();
    await act(async () => head.click());
    expect(head.getAttribute("aria-expanded")).toBe("true");
    expect(seen()).toEqual([...top.slice(0, 10), t("channel.everyone"), "kumo_QQ", "otae_QQ", ...top.slice(10)]);
    expect([...fold.querySelectorAll<HTMLElement>("[data-wake]")].map((x) => `${x.dataset.wake}${x.dataset.on !== undefined ? " on" : ""}`)).toEqual(["otae/qq/*", "otae/qq/1", "otae/qq/2 on"]);
  });
});
