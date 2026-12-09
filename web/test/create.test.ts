// The "+": whose agents a folder offers, and a place pressed elsewhere opening it (places.ts).
import { describe, expect, test } from "vitest";
import type { Machine } from "../src/machines";
import { agentsAt } from "../src/machines";

const win: Machine = { id: "m1", name: "otae-2", os: "windows", home: "C:\\Users\\o", sep: "\\", agents: [{ agent: "dsh" }], online: true } as Machine;

describe("agentsAt", () => {
  test("a folder at another machine offers that machine's alone, in its own path", () => {
    expect(agentsAt("m1:C:/Code/Ds_Benchmark", [win])).toEqual({ m: win, cwd: "C:\\Code\\Ds_Benchmark" });
  });
});
