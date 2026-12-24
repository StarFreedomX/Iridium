import { describe, expect, test } from "vitest";
import type { ChannelApp, ChannelLogin } from "../src/api/types.gen";
import { onePerPair, splitRecvPeople } from "../src/chat/channel/recv";
import { togglePair } from "../src/chat/channel/scripts";

// The apps and logins among a channel's people, as GET …/members gives them (the server leaves
// the host and the computers out, and says of each app whether all of it is in: whole).
// An app by its ID (bare), its logins' member IDs whole ("<node>/<login>"); a Bot, an app and its
// login both ("home/bot:<id>").
const app = (id: string, name: string, extra: Partial<ChannelApp> = {}): ChannelApp => ({ id, name, member: `${id}/*`, whole: true, ...extra });
const login = (a: string, id: string, name: string, extra: Partial<ChannelLogin> = {}): ChannelLogin => ({ app: a, id, name, member: `${a}/${id}`, ...extra });
const bot = (id: string, name: string, node = "home"): [ChannelApp, ChannelLogin] => [app(id, name, { type: "bot", member: `${node}/${id}/*`, whole: false }), login(id, id, name, { member: `${node}/${id}` })];
const rows = (r: ReturnType<typeof splitRecvPeople>) => r.apps.map((a) => ({ id: a.id, name: a.name, node: !!a.node, direct: a.direct, all: a.all, logins: a.logins.map((l) => `${l.entry} ${l.name}`) }));

// This Iridium "home" (docs/node.md "身份"): its own people's app "home" (its people
// "home/<login>").
const web = () => app("home", "Ir-Web", { web: true, type: "web", member: "home/*" });
const person = (id: string, name: string) => login("home", id, name, { member: `home/${id}` });
describe("splitRecvPeople", () => {
  const [koishi, asKoishi] = bot("bot:k1", "Koishi");
  test("drops home/*, keeps web logins in main, a Bot one row by itself", () => {
    const r = splitRecvPeople([web(), koishi], [person("u1", "otae-c"), person("u2", "kumo"), asKoishi]);
    expect(r.webLogins.map((l) => `${l.entry} ${l.name}`)).toEqual(["home/u1 otae-c", "home/u2 kumo"]);
    expect(rows(r)).toEqual([{ id: "bot:k1", name: "Koishi", node: false, direct: "home/bot:k1", all: undefined, logins: [] }]);
  });
});

// A Link (another Iridium, an app of type iridium) unfolds its known human users under its row
// (plus 全体成员 for "<node>/*") so an agent can target a specific Link user; agent kinds and
// sessions are filtered out, and a Link with no known users stays a single direct row.
describe("splitRecvPeople: a Link", () => {
  const [koishi, asKoishi] = bot("bot:k1", "Koishi");
  const apps = [
    web(),
    app("otae", "otae", { type: "iridium", member: "otae/*" }),
    app("empty", "empty", { type: "iridium", member: "empty/*" }),
    koishi,
  ];
  const logins = [
    login("otae", "u1", "otae-kumo", { member: "otae/u1" }),
    login("otae", "u2", "otae-b", { member: "otae/u2" }),
    login("otae", "claude", "Claude", { member: "otae/claude" }),
    login("otae", "agent:s1", "Sara", { member: "otae/agent:s1" }),
    asKoishi,
  ];
  test("unfolds known Link users while filtering agent logins, and keeps empty Links direct", () => {
    expect(rows(splitRecvPeople(apps, logins))).toEqual([
      { id: "otae", name: "otae", node: true, direct: undefined, all: "otae/*", logins: ["otae/u1 otae-kumo", "otae/u2 otae-b"] },
      { id: "empty", name: "empty", node: true, direct: "empty/*", all: undefined, logins: [] },
      { id: "bot:k1", name: "Koishi", node: false, direct: "home/bot:k1", all: undefined, logins: [] },
    ]);
  });
});

// A channel of another Iridium (node "otae", kumo #5108): the same apps and logins as otae has
// them (docs/node.md "身份"): each app by its ID there (bare), its own people's "otae" (a person
// of its pages "otae/<login>"), a Bot "otae/bot:<id>", this Iridium itself ("kumo" there, node
// "home") a Link of otae's. The same rows as otae's own page has: the people and a Bot by their names.
describe("splitRecvPeople: a channel of another Iridium", () => {
  const [qq, asQQ] = bot("bot:q1", "QQ", "otae");
  const apps = [app("otae", "ir_web", { web: true, member: "otae/*" }), app("home", "kumo", { type: "iridium", member: "home/*" }), qq];
  const logins = [
    login("otae", "u1", "otae", { member: "otae/u1", node: "otae" }),
    login("home", "u9", "kumo", { member: "home/u9" }),
    { ...asQQ, node: "otae" },
  ];
  test("people, then the Link and the Bot by their own names", () => {
    const r = splitRecvPeople(apps, logins);
    expect(r.webLogins).toEqual([{ entry: "otae/u1", name: "otae", avatar: undefined, node: "otae" }]);
    expect(rows(r)).toEqual([
      { id: "home", name: "kumo", node: true, direct: undefined, all: "home/*", logins: ["home/u9 kumo"] },
      { id: "bot:q1", name: "QQ", node: false, direct: "otae/bot:q1", all: undefined, logins: [] },
    ]);
  });
});

// A pair bound across a Link (docs/link.md "账号绑定") is one person: one row in 唤醒, the web
// login's; either login ticked is the row ticked, unticking takes both out.
describe("bound pairs", () => {
  const pair: Record<string, string> = { "home/kumo": "otae/kumo", "otae/kumo": "home/kumo" };
  const other = (id: string) => pair[id];
  test("one row, the web login's", () => {
    const split = splitRecvPeople(
      [web(), app("otae", "otae", { type: "iridium", member: "otae/*", whole: false })],
      [login("home", "kumo", "kumo", { member: "home/kumo" }), login("otae", "kumo", "kumo", { member: "otae/kumo" }), login("otae", "mio", "mio", { member: "otae/mio" })],
    );
    const one = onePerPair(split, other);
    expect(one.webLogins.map((l) => l.entry)).toEqual(["home/kumo"]);
    expect(rows(one)).toEqual([{ id: "otae", name: "otae", node: true, direct: undefined, all: undefined, logins: ["otae/mio mio"] }]);
  });
  test("a Link of the pair's login alone goes", () => {
    const split = splitRecvPeople([web(), app("otae", "otae", { type: "iridium", member: "otae/*", whole: false })], [login("home", "kumo", "kumo", { member: "home/kumo" }), login("otae", "kumo", "kumo", { member: "otae/kumo" })]);
    expect(onePerPair(split, other).apps).toEqual([]);
  });
  test("toggle", () => {
    expect(togglePair(["otae/kumo"], "home/kumo", "otae/kumo")).toEqual([]);
    expect(togglePair(["home/kumo", "otae/kumo", "x"], "home/kumo", "otae/kumo")).toEqual(["x"]);
    expect(togglePair([], "home/kumo", "otae/kumo")).toEqual(["home/kumo"]);
  });
});
