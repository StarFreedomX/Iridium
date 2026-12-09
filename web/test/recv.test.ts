import { describe, expect, test } from "vitest";
import type { ChannelApp, ChannelLogin } from "../src/api/types.gen";
import { splitRecvPeople } from "../src/chat/channel/recv";

// The apps and logins among a channel's people, as GET …/members gives them (the server leaves
// the host and the computers out, and says of each app whether all of it is in: whole).
const app = (id: string, name: string, extra: Partial<ChannelApp> = {}): ChannelApp => ({ id, name, type: "bot", member: `${id}/*`, whole: true, ...extra });
const login = (a: string, id: string, name: string, extra: Partial<ChannelLogin> = {}): ChannelLogin => ({ app: a, id, name, member: `${a}/${id}`, ...extra });
const rows = (r: ReturnType<typeof splitRecvPeople>) => r.apps.map((a) => ({ id: a.id, name: a.name, node: !!a.node, direct: a.direct, all: a.all, logins: a.logins.map((l) => `${l.entry} ${l.name}`) }));

describe("splitRecvPeople", () => {
  const apps = [app("ir_web", "Ir-Web", { web: true, type: "web" }), app("koishi", "Koishi"), app("qq", "QQ"), app("hook", "Webhook")];
  const logins = [login("ir_web", "u1", "otae-c"), login("ir_web", "u2", "kumo"), login("koishi", "k1", "BotA"), login("koishi", "k2", "BotB"), login("qq", "q1", "QQBot")];

  test("drops ir_web/*, keeps web logins in main, groups non-web apps with <=1 login as direct", () => {
    const r = splitRecvPeople(apps, logins);
    expect(r.webLogins.map((l) => `${l.entry} ${l.name}`)).toEqual(["ir_web/u1 otae-c", "ir_web/u2 kumo"]);
    // qq (1 login) and hook (0 logins) are direct toggles; koishi (2 logins) has sub-list.
    expect(rows(r)).toEqual([
      { id: "koishi", name: "Koishi", node: false, direct: undefined, all: "koishi/*", logins: ["koishi/k1 BotA", "koishi/k2 BotB"] },
      { id: "qq", name: "QQ", node: false, direct: "qq/*", all: undefined, logins: [] },
      { id: "hook", name: "Webhook", node: false, direct: "hook/*", all: undefined, logins: [] },
    ]);
  });

  test("an app not in whole: its one login is its row, more are its list with no all", () => {
    const r = splitRecvPeople([app("koishi", "Koishi", { whole: false }), app("qq", "QQ", { whole: false })], logins);
    expect(rows(r)).toEqual([
      { id: "koishi", name: "Koishi", node: false, direct: undefined, all: undefined, logins: ["koishi/k1 BotA", "koishi/k2 BotB"] },
      { id: "qq", name: "QQ", node: false, direct: "qq/q1", all: undefined, logins: [] },
    ]);
  });
});

// A Link (another Iridium, an app of type iridium) is one row of its own, all of it: its people's
// words come as "<node>/<login>" (kumo, 2026-12-08: no Satori page).
describe("splitRecvPeople: a Link", () => {
  const apps = [app("ir_web", "Ir-Web", { web: true, type: "web" }), app("otae", "otae", { type: "iridium" }), app("koishi", "Koishi")];
  const logins = [login("otae", "u1", "otae-kumo"), login("otae", "u2", "otae-b"), login("koishi", "k1", "BotA")];
  test("everyone: the Link whole by its name, a Bot of one login by its own", () => {
    expect(rows(splitRecvPeople(apps, logins))).toEqual([
      { id: "otae", name: "otae", node: true, direct: "otae/*", all: undefined, logins: [] },
      { id: "koishi", name: "Koishi", node: false, direct: "koishi/*", all: undefined, logins: [] },
    ]);
  });
});

// A channel of another Iridium (node "otae", kumo #5108): the same apps and logins, as the server
// here names what otae answered (linknode.go nodeIDs.members): an app "<node>/<id>", a person of
// its pages "<node>/<login>", a Bot's login "<node>/<app>/<login>", this Iridium itself ("kumo"
// there) a Link of otae's. The same rows as otae's own page has: the people by their names, a Bot
// under its own name with its logins under it, never a row titled by a login.
describe("splitRecvPeople: a channel of another Iridium", () => {
  const apps = [
    app("otae/ir_web", "ir_web", { web: true, type: "", member: "otae/ir_web/*" }),
    app("otae/kumo", "kumo", { type: "iridium", member: "otae/kumo/*" }),
    app("otae/qq", "QQ", { member: "otae/qq/*" }),
    app("otae/hook", "Webhook", { member: "otae/hook/*" }),
  ];
  const logins = [
    login("otae/ir_web", "u1", "otae", { member: "otae/u1", node: "otae" }),
    login("otae/kumo", "u9", "kumo", { member: "u9" }),
    login("otae/qq", "1", "kumo_QQ", { member: "otae/qq/1", node: "otae" }),
    login("otae/qq", "2", "otae_QQ", { member: "otae/qq/2", node: "otae" }),
  ];
  test("people, then each app by its own name, its logins under it", () => {
    const r = splitRecvPeople(apps, logins);
    expect(r.webLogins).toEqual([{ entry: "otae/u1", name: "otae", avatar: undefined, node: "otae" }]);
    expect(rows(r)).toEqual([
      { id: "otae/kumo", name: "kumo", node: true, direct: "otae/kumo/*", all: undefined, logins: [] },
      { id: "otae/qq", name: "QQ", node: false, direct: undefined, all: "otae/qq/*", logins: ["otae/qq/1 kumo_QQ", "otae/qq/2 otae_QQ"] },
      { id: "otae/hook", name: "Webhook", node: false, direct: "otae/hook/*", all: undefined, logins: [] },
    ]);
  });
});
