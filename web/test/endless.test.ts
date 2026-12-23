// An animation that never ends moves what the compositor moves by itself, or the page works out
// its styles and every layer's place each frame for as long as it is there (kumo, 2026-12-23: a
// running call's light held a third of a Mac's core, and each press waited behind it).
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const css = ["styles.css", "motion.css"].map((f) => readFileSync(`src/${f}`, "utf8").replace(/\/\*[\s\S]*?\*\//g, "")).join("\n");
/** An easter egg of one exact name (docs/动画.md g-jeb). */
const EGGS = new Set(["g-jeb"]);
const without = (v: string) => /\binfinite\b/.test(v);
/** Each animation: value with one without end, its parts. */
const lists = [...css.matchAll(/\banimation:([^;}]*)/g)].map(([, v]) => v!.split(/,(?![^(]*\))/).map((x) => x.trim())).filter((l) => l.some(without));
const names = new Set(lists.flat().filter(without).map((v) => /[a-z][\w-]*/.exec(v)![0]));
const frames = (name: string) => {
  const from = css.search(new RegExp(`@keyframes ${name}\\s*\\{`));
  if (from < 0) return "";
  let deep = 0, i = css.indexOf("{", from);
  const start = i;
  do deep += css[i] === "{" ? 1 : css[i] === "}" ? -1 : 0;
  while (deep && ++i < css.length);
  return css.slice(start + 1, i);
};

describe("animations without end", () => {
  it("are found", () => expect([...names]).toEqual(expect.arrayContaining(["shine", "row-breathe", "ring-turn", "ring-back", "g-breathe"])));
  it.each([...names].filter((n) => !EGGS.has(n)))("%s moves opacity and transforms alone", (name) => {
    const props = [...frames(name).matchAll(/([a-z-]+)\s*:/g)].map((m) => m[1]!);
    expect(props.length).toBeGreaterThan(0);
    expect(props.filter((p) => !["opacity", "transform", "translate", "scale", "rotate"].includes(p))).toEqual([]);
  });
  // At each iteration's end WebKit wakes the page and works out its styles, though the compositor
  // moves it: eight breathing lamps, each in its own time, held 4.6% of a Mac's core at rest
  // (2026-12-23). Several rounds are written into one iteration.
  it("none comes round often", () => {
    const short = lists
      .flat()
      .filter(without)
      .filter((v) => !/\bg-(jeb|wine-\w+) /.test(v)) // the easter eggs, off till asked for
      .filter((v) => {
        const [, times, secs] = /(?:calc\((\d+) \* )?([\d.]+)s\b/.exec(v)!;
        return Number(times ?? 1) * Number(secs) < 7;
      });
    expect(short).toEqual([]);
  });
  // WebKit keeps these off the compositor (measured in a WKWebView, macOS 26 and 27).
  it("none runs in reverse: keyframes of the way back instead", () => expect(lists.flat().filter((v) => without(v) && /\breverse\b/.test(v))).toEqual([]));
  it("none is beside one held at its end", () => expect(lists.flat().filter((v) => !without(v) && /\b(both|forwards)\b/.test(v))).toEqual([]));
});
