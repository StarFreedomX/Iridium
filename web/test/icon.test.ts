// lucide's icons in one path (src/icon.ts): every icon the library has, read whole.
import { readdirSync } from "node:fs";
import { join } from "node:path";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import createLucideIcon, { inOne, outline, type IconData } from "../src/icon";

describe("outline", () => {
  it("starts where it is, whatever it follows", () => {
    expect(outline(["path", { d: "m14.5 12.5-8 8a2 2 0 1 1-3-3l8-8" }])).toBe("M14.5 12.5l-8 8a2 2 0 1 1-3-3l8-8");
    expect(outline(["path", { d: "M2 3 4 5" }])).toBe("M2 3L4 5");
    expect(outline(["path", { d: "m.5.75H8" }])).toBe("M.5 .75H8");
  });
  it("draws the plain shapes", () => {
    expect(outline(["circle", { cx: "12", cy: "12", r: "3" }])).toBe("M9 12a3 3 0 1 0 6 0a3 3 0 1 0 -6 0z");
    expect(outline(["line", { x1: "2", x2: "22", y1: "4", y2: "5" }])).toBe("M2 4L22 5");
    expect(outline(["polyline", { points: "1 2 3 4" }])).toBe("M1 2 3 4");
    expect(outline(["rect", { x: "2", y: "3", width: "4", height: "5" }])).toBe("M2 3h4v5h-4z");
    expect(outline(["rect", { x: "2", y: "2", width: "20", height: "10", rx: "1" }])).toBe("M3 2h18a1 1 0 0 1 1 1v8a1 1 0 0 1 -1 1h-18a1 1 0 0 1 -1 -1v-8a1 1 0 0 1 1 -1z");
  });
  it("leaves alone what is more than its shape", () => {
    const dot: IconData["node"][number] = ["circle", { cx: "7.5", cy: "7.5", r: ".5", fill: "currentColor", key: "x" }];
    expect(inOne([["path", { d: "M1 2v3" }], dot])).toEqual([["path", { d: "M1 2v3", key: "one" }], dot]);
  });
});

it("takes in every icon of the library", async () => {
  const dir = join(import.meta.dirname, "../node_modules/lucide-react/dist/esm/icons");
  const files = readdirSync(dir).filter((f) => f.endsWith(".mjs"));
  const all = await Promise.all(files.map(async (f) => ((await import(/* @vite-ignore */ join(dir, f))) as { __iconData?: IconData }).__iconData));
  let icons = 0;
  for (const d of all) {
    if (!d) continue;
    icons++;
    const left = inOne(d.node).slice(1);
    expect(left.every(([, a]) => "fill" in a), d.name).toBe(true);
    expect(inOne(d.node)[0]![1].d ?? "M", d.name).not.toMatch(/NaN|undefined/);
  }
  expect(icons).toBeGreaterThan(1500);
});

it("is the library's own svg but for its strokes", async () => {
  const { Network } = await import("lucide-react");
  const { __iconData: network } = (await import(/* @vite-ignore */ join(import.meta.dirname, "../node_modules/lucide-react/dist/esm/icons/network.mjs"))) as { __iconData: IconData };
  const Ours = createLucideIcon(network), svg = (e: Parameters<typeof renderToStaticMarkup>[0]) => /<svg[^>]*>/.exec(renderToStaticMarkup(e))![0].match(/[\w-]+="[^"]*"/g)!.sort();
  for (const props of [{}, { size: 14, className: "a b", strokeWidth: 1.5 }, { "aria-label": "x", fill: "currentColor", color: "red" }]) expect(svg(createElement(Ours, props))).toEqual(svg(createElement(Network, props)));
});
