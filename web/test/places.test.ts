import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "vitest";
import { formatPlace } from "../src/places";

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
