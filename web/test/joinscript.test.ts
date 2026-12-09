import { describe, expect, it } from "vitest";
import { installLine, } from "../src/apps";

// 添加电脑 (apps.tsx): the lines a person pastes on the computer that joins, a join code in them.
const at = "https://ir.example.com";

describe("installLine", () => {
  it("quotes a word that needs it, as each shell does", () => {
    expect(installLine("unix", at, ["computer", "it's"])).toContain("computer 'it'\\''s'");
    expect(installLine("win", at, ["computer", "它's"])).toContain("computer '它''s'");
  });
});
