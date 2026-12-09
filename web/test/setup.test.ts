// 群聊配置's own reckoning (src/chat/channel/setup.ts): the people as member strings, a new
// session's draft as the ChannelSetup it is made with, the key's count, who may act.
import { describe, expect, test } from "vitest";
import { pressLogin, } from "../src/chat/channel/setup";

// A guest is in a channel by its own name alone (docs/api.md "身份"): 全部 does not bring it
// in, and naming everyone else does not gather it into 全部.
describe("a login apart (a guest)", () => {
  const apart = (m: string) => m === "ir_web/mika";
  const loginsOf = (app: string) => (app === "ir_web" ? ["kumo", "mika"] : []);
  test("pressed: its own name in or out, 全部 kept", () => {
    expect(pressLogin(["ir_web/*", "bot/*"], ["ir_web", "bot"], loginsOf, "ir_web", "mika", undefined, apart)).toEqual(["ir_web/*", "bot/*", "ir_web/mika"]);
    expect(pressLogin(["ir_web/*", "ir_web/mika"], ["ir_web"], loginsOf, "ir_web", "mika", undefined, apart)).toEqual(["ir_web/*"]);
  });
  test("everyone else named: gathered into 全部, its name kept apart", () => {
    expect(pressLogin(["ir_web/mika"], ["ir_web"], loginsOf, "ir_web", "kumo", undefined, apart)).toEqual(["ir_web/mika", "ir_web/*"]);
  });
});
