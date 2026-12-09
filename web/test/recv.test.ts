import { describe, expect, test } from "vitest";
import type { App, Login } from "../src/api/types.gen";
import { personName } from "../src/chat/channel/lib";
import { appsNamed, recvWords, splitRecvPeople } from "../src/chat/channel/recv";
import { recvLabel } from "../src/chat/channel/scripts";
import { setLang } from "../src/i18n";

const app = (id: string, name: string, extra: Partial<App> = {}): App => ({ id, name, type: "bot", ...extra } as App);
const login = (a: string, id: string, name: string): Login => ({ app: a, id, name } as Login);

describe("splitRecvPeople", () => {
  const apps = [
    app("local", "本机", { host: true, type: "host" }),
    app("ir_web", "Ir-Web", { web: true, type: "web" }),
    app("koishi", "Koishi"),
    app("qq", "QQ"),
    app("hook", "Webhook"),
    app("pc1", "Mac", { type: "computer" }),
  ];
  const logins = [
    login("ir_web", "u1", "otae-c"),
    login("ir_web", "u2", "kumo"),
    login("koishi", "k1", "BotA"),
    login("koishi", "k2", "BotB"),
    login("qq", "q1", "QQBot"),
  ];

  test("drops ir_web/*, keeps web logins in main, groups non-web apps with <=1 login as direct", () => {
    const r = splitRecvPeople(["*"], apps, logins);
    expect(r.webLogins).toEqual([
      { entry: "ir_web/u1", name: "otae-c" },
      { entry: "ir_web/u2", name: "kumo" },
    ]);
    // Host and computers excluded; qq (1 login) and hook (0 logins) are direct toggles; koishi (2 logins) has sub-list.
    expect(r.apps.map((a) => ({ id: a.id, name: a.name, direct: a.direct, all: a.all, logins: a.logins }))).toEqual([
      {
        id: "koishi",
        name: "Koishi",
        direct: undefined,
        all: "koishi/*",
        logins: [
          { entry: "koishi/k1", name: "BotA" },
          { entry: "koishi/k2", name: "BotB" },
        ],
      },
      { id: "qq", name: "QQ", direct: "qq/*", all: undefined, logins: [] },
      { id: "hook", name: "Webhook", direct: "hook/*", all: undefined, logins: [] },
    ]);
  });

  test("only one login of a multi-login app in channel collapses to direct toggle", () => {
    const r = splitRecvPeople(["ir_web/u1", "koishi/k2"], apps, logins);
    expect(r.webLogins).toEqual([{ entry: "ir_web/u1", name: "otae-c" }]);
    expect(r.apps.map((a) => ({ id: a.id, direct: a.direct, all: a.all, logins: a.logins }))).toEqual([
      { id: "koishi", direct: "koishi/k2", all: undefined, logins: [] },
    ]);
  });
});

// A Link (another Iridium, an app of type iridium) is one row of its own, all of it: its people's
// words come as "<node>/<login>" (kumo, 2026-12-08: no Satori page).
describe("splitRecvPeople: a Link", () => {
  const apps = [app("ir_web", "Ir-Web", { web: true, type: "web" }), app("otae", "otae", { type: "iridium" }), app("koishi", "Koishi")];
  const logins = [login("otae", "u1", "otae-kumo"), login("otae", "u2", "otae-b"), login("koishi", "k1", "BotA")];
  test("everyone: the Link whole by its name, a Bot of one login by its own", () => {
    const r = splitRecvPeople(["*"], apps, logins);
    expect(r.apps.map((a) => ({ id: a.id, name: a.name, node: !!a.node, direct: a.direct, logins: a.logins.length }))).toEqual([
      { id: "otae", name: "otae", node: true, direct: "otae/*", logins: 0 },
      { id: "koishi", name: "Koishi", node: false, direct: "koishi/*", logins: 0 },
    ]);
  });
  test("a Link one of whose people is in the channel", () => {
    expect(splitRecvPeople(["otae/u1"], apps, logins).apps.map((a) => a.direct)).toEqual(["otae/*"]);
    expect(splitRecvPeople(["ir_web/u1"], apps, logins).apps).toEqual([]);
  });
});

// 唤醒's row says what its list ticks (kumo, 2026-12-08): all of this page's logins are 全体成员,
// never the app's name (Ir-Web).
describe("appsNamed", () => {
  const apps = [app("local", "本机", { host: true, type: "host" }), app("ir_web", "Ir-Web", { web: true, type: "web" }), app("qq", "QQ")];
  const logins = [login("ir_web", "u1", "kumo")];
  test("names ir_web/* as every member, the rest as they are", () => {
    setLang("zh");
    const named = appsNamed(apps);
    expect(named.map((a) => a.name)).toEqual(["Iridium", "全体成员", "QQ"]);
    const name = (e: string) => personName(e, named, logins);
    expect(recvLabel(["ir_web/*"], name, recvWords())).toBe("全体成员");
    expect(recvLabel(["ir_web/u1", "qq/*"], name, recvWords())).toBe("kumo、QQ");
    expect(recvLabel([], name, recvWords())).toBe("仅被 @ 时");
  });
});
