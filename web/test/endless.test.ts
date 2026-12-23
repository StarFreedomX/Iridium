// An animation that never ends moves what the compositor moves by itself, or the page works out
// its styles and every layer's place each frame for as long as it is there (kumo, 2026-12-23: a
// running call's light held a third of a Mac's core, and each press waited behind it).
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const css = ["styles.css", "motion.css"].map((f) => readFileSync(`src/${f}`, "utf8").replace(/\/\*[\s\S]*?\*\//g, "")).join("\n");
/** An easter egg of one exact name (docs/动画.md g-jeb). */
const EGGS = new Set(["g-jeb"]);
const names = new Set<string>();
const back: string[] = [];
for (const [, value] of css.matchAll(/\banimation:([^;}]*\binfinite\b[^;}]*)/g))
  for (const one of value!.split(/,(?![^(]*\))/).filter((v) => /\binfinite\b/.test(v))) {
    names.add(/[a-z][\w-]*/.exec(one.trim())![0]);
    if (/\breverse\b/.test(one)) back.push(one.trim());
  }
const frames = (name: string) => {
  const from = css.search(new RegExp(`@keyframes ${name}\\s*\\{`));
  if (from < 0) return undefined;
  let deep = 0, i = css.indexOf("{", from);
  const start = i;
  do deep += css[i] === "{" ? 1 : css[i] === "}" ? -1 : 0;
  while (deep && ++i < css.length);
  return css.slice(start + 1, i);
};

describe("animations without end", () => {
  it("are found", () => expect([...names]).toEqual(expect.arrayContaining(["shine", "row-breathe", "ring-turn", "ring-back"])));
  it.each([...names].filter((n) => !EGGS.has(n)))("%s moves opacity and transforms alone", (name) => {
    const props = [...frames(name)!.matchAll(/([a-z-]+)\s*:/g)].map((m) => m[1]);
    expect(props.length).toBeGreaterThan(0);
    expect(props.filter((p) => !["opacity", "transform", "translate", "scale", "rotate"].includes(p!))).toEqual([]);
  });
  // WebKit does not hand "reverse" to the compositor: keyframes of the way back instead.
  it("none runs in reverse", () => expect(back).toEqual([]));
});
