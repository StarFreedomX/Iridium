// The folder groups the pickers offer (guest.tsx shownGroups, folderGrants): those the sidebar
// lists, in its order; one given before and not listed now, still there to take off (kumo,
// 2026-12-07: not every group ever made).
import { describe, expect, test } from "vitest";
import { folderGrants } from "../src/guest";

describe("groups offered", () => {
  test("one given and not listed: kept, marked gone", () => {
    const rows = folderGrants([{ id: 1, name: "Iridium" }], [], { guilds: [1, 2], channels: [] });
    expect(rows.map((r) => [r.id, !!r.gone])).toEqual([["g:1", false], ["g:2", true]]);
  });
});
