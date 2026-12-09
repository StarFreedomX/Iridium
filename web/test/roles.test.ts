// Roles (src/roles.tsx): a role's line, and what starting as one sends.
import { describe, expect, test } from "vitest";
import type { Role } from "../src/api/types.gen";
import { picked, roleStart } from "../src/roles";

const fish: Role = { id: "r1", name: "大肥鱼", agent: "dsh", model: "deepseek/flash", modelName: "DeepSeek Harness deepseek/flash" };

describe("starting as a role", () => {
  test("only what this once changes is sent; an effort picked always (the role keeps none)", () => {
    expect(roleStart(fish, { effort: "high" })).toEqual({ role: "r1", effort: "high" });
    expect(roleStart(fish, { effort: "max" })).toEqual({ role: "r1", effort: "max" });
    expect(roleStart(fish, { model: "deepseek/pro", preset: "plan" })).toEqual({ role: "r1", model: "deepseek/pro", preset: "plan" });
  });
  test("a preset or key of the role's let go of: none of the role's (\"-\")", () => {
    const keyed = { ...fish, preset: "plan", attach: "omd.ultra" };
    expect(roleStart(keyed, { preset: "", attach: "" })).toEqual({ role: "r1", preset: "-", attach: "-" });
    expect(roleStart(keyed, { preset: "plan", attach: "omd.ultra" })).toEqual({ role: "r1" });
    expect(roleStart(fish, { attach: "" })).toEqual({ role: "r1" });
    expect(picked(keyed, { attach: "" })).toMatchObject({ preset: "plan", attach: "" });
  });
});
