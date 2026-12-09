import { describe, expect, it } from "vitest";
import type { FileRef } from "../src/api/types.gen";
import { placed, shotsOf } from "../src/chat/gallery-lib";

const pic = (ref: string, path = `/p/${ref}.png`, kind: FileRef["kind"] = "image"): FileRef => ({ ref, path, name: `${ref}.png`, kind, mime: "image/png", size: 1, mtime: 1, thumb: true, w: 10, h: 20 }) as FileRef;

describe("gallery", () => {
  it("finds the pictures words put in place, in order, not in code", () => {
    expect(placed("a ![x](ir:bbbbbbbbbb) b ![](<ir:aaaaaaaaaa>) [file](ir:cccccccccc) `![c](ir:dddddddddd)`\n```\n![d](ir:eeeeeeeeee)\n```")).toEqual(["bbbbbbbbbb", "aaaaaaaaaa"]);
  });

  it("gives each picture once, served by its message's session, its thumbnail under it", () => {
    const url = (s: string, f: FileRef) => `/${s}/${f.ref}`;
    const under = (s: string, f: FileRef) => `/${s}/${f.ref}/thumb`;
    const shots = shotsOf(
      [
        { words: "", files: [pic("a")], session: "chan", person: true },
        { words: "", files: [pic("b"), pic("c")], session: "agent", person: false },
        { words: "", files: [pic("a")], session: "chan", person: true },
      ],
      url,
      under,
    );
    expect(shots.map((s) => s.full)).toEqual(["/chan/a", "/agent/b", "/agent/c"]);
    expect(shots[1]).toEqual({ full: "/agent/b", under: "/agent/b/thumb", name: "b.png", w: 10, h: 20 });
  });
});
