import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "vitest";
import { atNode, cutAt, formatPlace, knowApps, nodeArg, placeArg, placePath, setOwnNode } from "../src/places";

// The cases internal/place is tested by too.
type Cases = {
  apps: Record<string, string>;
  split: { in: string; name?: string; path: string }[];
  format: { app: string; path: string; out: string }[];
  key: { app: string; path: string; key: string; back?: string }[];
};
const c: Cases = JSON.parse(readFileSync(join(import.meta.dirname, "../../internal/place/testdata/places.json"), "utf8"));

test("format", () => {
  for (const x of c.format) expect(formatPlace(x.app ? { machine: x.app, path: x.path } : { path: x.path }, (id) => c.apps[id])).toBe(x.out);
});

test("an argument whole, either side by its ID: the host, a computer, another Iridium", () => {
  knowApps({ ownName: "Kumo-2", apps: [{ id: "a1", type: "computer" }, { id: "n1", type: "iridium" }] });
  expect(atNode()).toBe("host@Kumo-2");
  expect(atNode("pc", "otae")).toBe("pc@otae");
  expect(placeArg(undefined, "~/x")).toBe("host@Kumo-2:~/x");
  expect(placeArg("a1", "/tmp")).toBe("a1@Kumo-2:/tmp");
  expect(placeArg("n1", "/srv")).toBe("host@n1:/srv");
  expect(nodeArg("n2", "/g")).toBe("host@n2:/g");
  expect(formatPlace({ path: "/x" }, () => undefined)).toBe("host@Kumo-2:/x");
  expect(placePath("host@otae:/srv")).toBe("/srv");
});

test("a prefix cut: the host and this node none", () => {
  setOwnNode("Kumo-2");
  expect(cutAt("host@kumo-2")).toEqual({});
  expect(cutAt("Mac@Kumo-2")).toEqual({ computer: "Mac" });
  expect(cutAt("HOST@otae")).toEqual({ node: "otae" });
  expect(cutAt("pc@otae")).toEqual({ computer: "pc", node: "otae" });
  for (const p of ["pc", "@otae", "@", "pc@"]) expect(cutAt(p)).toBeNull();
});
