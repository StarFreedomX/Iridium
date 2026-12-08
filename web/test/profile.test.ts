// Cards (docs/next/group.md "资料卡", "改资料"): an agent's menu as a list, the line a changed card
// leaves in a channel.
import { describe, expect, test } from "vitest";
import { eventParts, type EventWords } from "../src/chat/channel/lib";
import { memberMenu } from "../src/chat/channel/menu";

describe("an agent's menu", () => {
  const all = { may: true, call: true, models: 3, modes: 2, busy: true, session: true };
  const keys = (x: Parameters<typeof memberMenu>[0]) => memberMenu(x).map((i) => i.key);
  test("all of it, in order", () => {
    expect(keys(all)).toEqual(["call", "compact", "model", "stop", "recv", "edit", "remove"]);
  });
  test("存为角色 after 编辑资料, an agent of this Iridium's and not a guest's (kumo, 2026-12-08)", () => {
    expect(keys({ ...all, keep: true })).toEqual(["call", "compact", "model", "stop", "recv", "edit", "role", "remove"]);
    expect(keys({ ...all, keep: true, full: false })).not.toContain("role");
  });
  test("what it has none of is left out: no model, one mode, at rest", () => {
    expect(keys({ ...all, models: 0, modes: 1, busy: false })).toEqual(["call", "compact", "recv", "edit", "remove"]);
  });
  test("every agent may be taken out: no agent is a channel's own (kumo, 2026-12-06)", () => {
    expect(memberMenu(all).at(-1)).toEqual({ key: "remove" });
    expect(memberMenu({ ...all, session: false }).map((i) => i.key)).not.toContain("session");
  });
  test("one who only reads: nothing", () => {
    expect(keys({ ...all, may: false, call: false })).toEqual([]);
  });
});

describe("a changed card's line", () => {
  const w = {
    by: "（{by}）",
    profile: "{by} 更新了 {nick} 的资料：{what}",
    profileChannel: "{by} 更新了频道资料：{what}",
    profileNoBy: "{nick} 的资料已更新：{what}",
    profileChannelNoBy: "频道资料已更新：{what}",
    what: { name: "名称", persona: "设定", avatar: "头像" },
    whatSep: "、",
  } as unknown as EventWords;
  test("a member's: who, whose, what", () => {
    expect(eventParts({ type: "profile", member: "agent:s", nick: "pi2", what: ["persona", "avatar"], by: "kumo" }, w)).toEqual([{ by: "kumo" }, " 更新了 ", { nick: "pi2" }, " 的资料：设定、头像"]);
    expect(eventParts({ type: "profile", member: "agent:s", nick: "pi2", what: ["avatar"], by: "主机" }, w)).toEqual([{ by: "Iridium" }, " 更新了 ", { nick: "pi2" }, " 的资料：头像"]);
  });
  test("the channel's own", () => {
    expect(eventParts({ type: "profile", what: ["name"], by: "kumo" }, w)).toEqual([{ by: "kumo" }, " 更新了频道资料：名称"]);
  });
  test("by no one known: the same without", () => {
    expect(eventParts({ type: "profile", member: "agent:s", nick: "pi2", what: ["persona"] }, w)).toEqual([{ nick: "pi2" }, " 的资料已更新：设定"]);
  });
  test("fields cards no longer have (an intro, a background): left out; none else, no line", () => {
    expect(eventParts({ type: "profile", what: ["avatar", "background"] }, w)).toEqual(["频道资料已更新：头像"]);
    expect(eventParts({ type: "profile", member: "agent:s", nick: "pi2", what: ["intro", "background"], by: "kumo" }, w)).toBeUndefined();
  });
  test("nothing changed, or words not given: its own text is shown", () => {
    expect(eventParts({ type: "profile", nick: "pi2", by: "kumo" }, w)).toBeUndefined();
    expect(eventParts({ type: "profile", what: ["name"], by: "kumo" }, { by: "" } as unknown as EventWords)).toBeUndefined();
  });
});
