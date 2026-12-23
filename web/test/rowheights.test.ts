// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, test } from "vitest";
import { dropLegacyWhoKeys } from "../src/data";
import {
  loadRowHeights,
  persistedRowHeights,
  pruneRowHeights,
  rememberRowHeight,
  rememberWorkRows,
  rememberedWorkRows,
  resetRowHeights,
  ROW_PER_CHANNEL,
  setRowHeightsShelves,
} from "../src/chat/channel/rowheights";

function createMemShelf() {
  let stored: string | undefined;
  return {
    get raw() { return stored; },
    shelf: {
      get: async () => stored,
      put: async (v: string) => {
        stored = v;
      },
      drop: async () => {
        stored = undefined;
      },
    },
  };
}

let rowMem = createMemShelf();
let workMem = createMemShelf();

beforeEach(() => {
  localStorage.clear();
  rowMem = createMemShelf();
  workMem = createMemShelf();
  setRowHeightsShelves(rowMem.shelf, workMem.shelf);
});

afterEach(() => {
  resetRowHeights();
  localStorage.clear();
});

describe("the heights rows had, kept on this device (never in localStorage: its log grows with every write on a Mac)", () => {
  test("those seen latest are kept, by when they were seen, not by their number; so after a reload", async () => {
    const layout = "1.0000:1.0000";
    for (let i = 1; i <= ROW_PER_CHANNEL; i++) {
      rememberRowHeight("ch1", layout, 640, String(i), 40 + (i % 10), `s${i}`);
    }
    // The first two seen again, then seven more.
    rememberRowHeight("ch1", layout, 640, "1", 41, "s1");
    rememberRowHeight("ch1", layout, 640, "2", 42, "s2");
    for (let i = 201; i <= 205; i++) {
      rememberRowHeight("ch1", layout, 640, String(i), 50, `s${i}`);
    }
    rememberRowHeight("ch1", layout, 640, "turn:a", 80, "sa");
    rememberRowHeight("ch1", layout, 640, "turn:b", 90, "sb");

    const snap = persistedRowHeights("ch1", layout)!;
    expect(Object.keys(snap.rows)).toHaveLength(ROW_PER_CHANNEL);
    // The seven not seen for longest are gone.
    expect(snap.rows["1"]).toEqual([41, "s1"]);
    expect(snap.rows["2"]).toEqual([42, "s2"]);
    expect(snap.rows["3"]).toBeUndefined();
    expect(snap.rows["9"]).toBeUndefined();
    expect(snap.rows["10"]).toBeDefined();
    expect(snap.rows["turn:b"]).toEqual([90, "sb"]);

    // The page left and opened again: their order kept.
    window.dispatchEvent(new Event("pagehide"));
    expect(localStorage.getItem("ir:rowh1")).toBeNull();

    resetRowHeights();
    await loadRowHeights();
    rememberRowHeight("ch1", layout, 640, "206", 55, "s206");
    const afterReload = persistedRowHeights("ch1", layout)!;
    expect(afterReload.rows["1"]).toEqual([41, "s1"]);
    expect(afterReload.rows["10"]).toBeUndefined(); // next oldest evicted cleanly
  });

  test("those of messages gone are let go; the steps' rows are kept too", async () => {
    const layout = "1:1";
    for (let i = 0; i < 4; i++) {
      rememberRowHeight("ch-stream", layout, 700, `m${i}`, 100 + i, `sig${i}`);
      rememberWorkRows("ch-stream", i, 3);
    }
    pruneRowHeights("ch-stream", new Set(["m0", "m1"]));
    window.dispatchEvent(new Event("pagehide"));
    resetRowHeights();
    await loadRowHeights();
    expect(Object.keys(persistedRowHeights("ch-stream", layout)!.rows)).toEqual(["m0", "m1"]);
    expect(rememberedWorkRows("ch-stream", 2)).toBe(3);
  });

  test("what earlier versions kept in localStorage is taken over and removed there", async () => {
    localStorage.setItem(
      "ir:rowh1",
      JSON.stringify({ "legacy-ch": { w: 500, layout: "1:1", at: 123, rows: { m1: [88, "s1"] } } }),
    );
    localStorage.setItem("ir:workrows1", JSON.stringify({ "legacy-ch 7": [5, 123] }));
    localStorage.setItem("ir:who1", "[1]");
    localStorage.setItem("ir:who2", "[2]");
    localStorage.setItem("ir:who3", "[3]");
    localStorage.setItem("ir:who4", "[4]");

    dropLegacyWhoKeys();
    expect(localStorage.getItem("ir:who1")).toBeNull();
    expect(localStorage.getItem("ir:who2")).toBeNull();
    expect(localStorage.getItem("ir:who3")).toBeNull();
    expect(localStorage.getItem("ir:who4")).toBe("[4]");

    await loadRowHeights();
    expect(localStorage.getItem("ir:rowh1")).toBeNull();
    expect(localStorage.getItem("ir:workrows1")).toBeNull();
    expect(persistedRowHeights("legacy-ch", "1:1")?.rows.m1).toEqual([88, "s1"]);
    expect(rememberedWorkRows("legacy-ch", 7)).toBe(5);
    expect(rowMem.raw).toContain("legacy-ch");
    expect(workMem.raw).toContain("legacy-ch 7");
  });
});
