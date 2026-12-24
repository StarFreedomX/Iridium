import { expect, test } from "vitest";
import { activeFestival, festivalForDate } from "../src/festival/calendar";
import { readSeason } from "../src/fun";
import { flowSeason, frost } from "../src/season";

test("auto follows the four solar-term seasons across the year and respects pinned or off modes", () => {
  const auto = (month: number, day: number) => frost("auto", new Date(2026, month - 1, day));
  expect(auto(2, 3)).toBe("winter");
  expect(auto(2, 4)).toBe("spring");
  expect(auto(5, 4)).toBe("spring");
  expect(auto(5, 5)).toBe("summer");
  expect(auto(8, 6)).toBe("summer");
  expect(auto(8, 7)).toBe("autumn");
  expect(auto(11, 6)).toBe("autumn");
  expect(auto(11, 7)).toBe("winter");
  expect(auto(12, 17)).toBe("winter");
  expect(frost("spring", new Date(2026, 11, 22))).toBe("spring");
  expect(frost("summer", new Date(2026, 11, 22))).toBe("summer");
  expect(frost("autumn", new Date(2026, 11, 22))).toBe("autumn");
  expect(frost("winter", new Date(2026, 5, 1))).toBe("winter");
  expect(frost("christmas", new Date(2026, 5, 1))).toBeNull();
  expect(frost("off", new Date(2026, 11, 22))).toBeNull();
});

test("festival calendar activates Christmas on Dec 23-26 in flow/auto and respects pins and off", () => {
  expect(festivalForDate(new Date(2026, 11, 22))).toBeNull();
  expect(festivalForDate(new Date(2026, 11, 23))).toBe("christmas");
  expect(festivalForDate(new Date(2026, 11, 24))).toBe("christmas");
  expect(festivalForDate(new Date(2026, 11, 25))).toBe("christmas");
  expect(festivalForDate(new Date(2026, 11, 26))).toBe("christmas");
  expect(festivalForDate(new Date(2026, 11, 27))).toBeNull();

  const eve = new Date(2026, 11, 24);
  expect(activeFestival("flow", eve)).toBe("christmas");
  expect(activeFestival("auto", eve)).toBe("christmas");
  expect(activeFestival("winter", eve)).toBeNull();
  expect(activeFestival("spring", eve)).toBeNull();
  expect(activeFestival("off", eve)).toBeNull();
  expect(activeFestival("christmas", new Date(2026, 5, 1))).toBe("christmas");
});

test("flowSeason holds each season steady then smoothly dissolves into the next", () => {
  // hold=40s, fade=10s -> slot=50s
  expect(flowSeason(0, 40, 10)).toEqual({ from: "spring", to: "spring", mix: 0 });
  expect(flowSeason(39_000, 40, 10)).toEqual({ from: "spring", to: "spring", mix: 0 });
  const mid = flowSeason(45_000, 40, 10);
  expect(mid.from).toBe("spring");
  expect(mid.to).toBe("summer");
  expect(mid.mix).toBeCloseTo(0.5, 5);
  expect(flowSeason(50_000, 40, 10)).toEqual({ from: "summer", to: "summer", mix: 0 });
  const wrap = flowSeason(195_000, 40, 10);
  expect(wrap.from).toBe("winter");
  expect(wrap.to).toBe("spring");
  expect(wrap.mix).toBeCloseTo(0.5, 5);
});

test("readSeason defaults unset and legacy values to flow while keeping explicit choices", () => {
  expect(readSeason(null)).toBe("flow");
  expect(readSeason("")).toBe("flow");
  expect(readSeason("solstice")).toBe("flow");
  expect(readSeason("mixed")).toBe("flow");
  expect(readSeason("christmas")).toBe("christmas");
  expect(readSeason("auto")).toBe("auto");
  expect(readSeason("flow")).toBe("flow");
  expect(readSeason("spring")).toBe("spring");
  expect(readSeason("summer")).toBe("summer");
  expect(readSeason("autumn")).toBe("autumn");
  expect(readSeason("winter")).toBe("winter");
  expect(readSeason("off")).toBe("off");
});
