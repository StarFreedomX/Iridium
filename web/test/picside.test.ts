// How large a copy of a picture is asked for (src/chat/picdims.ts).
import { describe, expect, it } from "vitest";
import { sideFor, thumbSide } from "../src/chat/picdims";

describe("sideFor: how large a copy a picture's place needs", () => {
  it("a screen's shot in a small place", () => expect(sideFor(2560, 1704, 420, 280, false, 2)).toBe(1024));
  it("a tall strip is wide enough where only its top is drawn", () => expect(sideFor(1200, 9000, 120, 300, true, 2)).toBe(2048));
  it("one no larger than its copy would be: the original", () => expect(sideFor(1000, 700, 420, 294, false, 2)).toBeUndefined());
  it("one drawn larger than any copy: the original", () => expect(sideFor(1000, 20000, 420, 300, true, 2)).toBeUndefined());
});

describe("thumbSide: how large a message's picture is asked for", () => {
  it("a screen's shot, on a sharp screen and on a plain one", () => {
    expect(thumbSide(2560, 1440, 2)).toBe(768);
    expect(thumbSide(2560, 1440, 1)).toBe(512);
  });
  it("a phone's shot", () => expect(thumbSide(1170, 2532, 2)).toBe(1024));
  it("a long strip: no more than before", () => expect(thumbSide(1200, 9000, 2)).toBe(1024));
  it("its size not told, or it is small itself", () => {
    expect(thumbSide(undefined, undefined, 2)).toBe(1024);
    expect(thumbSide(400, 300, 2)).toBe(1024);
  });
});
