import { describe, expect, test } from "vitest";
import { OTHER, shares } from "../src/usagequota";
import { showCreditsInline } from "../src/chat/meters";

const known = (id: string) => id === "kumo" || id === "phone";

describe("shares", () => {
  test("orders server-computed shares in the list order with unknown sources folded into 其他 last", () => {
    const got = shares(
      {
        group: "session",
        percent: 50,
        shares: [
          { terminal: "kumo", percent: 30 },
          { terminal: "phone", percent: 10 },
          { terminal: "stranger", percent: 6 },
          { terminal: "", percent: 4 },
        ],
      },
      known,
      ["phone", "kumo"],
    );
    expect(got).toEqual([
      ["phone", 10],
      ["kumo", 30],
      [OTHER, 10],
    ]);
  });

  test("falls back to 其他 when server shares are absent and empty when percent is 0", () => {
    expect(shares({ group: "weekly", percent: 40 }, known, [])).toEqual([[OTHER, 40]]);
    expect(shares({ group: "weekly", percent: 0 }, known, [])).toEqual([]);
  });
});

describe("showCreditsInline", () => {
  const half = [{ group: "session", percent: 35 }, { group: "weekly", percent: 80 }];
  const sessionFull = [{ group: "session", percent: 100 }, { group: "weekly", percent: 40 }];
  const weeklyFull = [{ group: "session", percent: 20 }, { group: "weekly", percent: 99.6 }];

  test("desktop shows remaining credits whenever > 0; portrait only once 5-hour or weekly hits 100%", () => {
    expect(showCreditsInline({ remaining: 1000 }, half, false)).toBe(true);
    expect(showCreditsInline({ remaining: 0 }, half, false)).toBe(false);
    expect(showCreditsInline(undefined, sessionFull, false)).toBe(false);
    expect(showCreditsInline({ remaining: 1000 }, half, true)).toBe(false);
    expect(showCreditsInline({ remaining: 1000 }, sessionFull, true)).toBe(true);
    expect(showCreditsInline({ remaining: 15.2, currency: "USD" }, weeklyFull, true)).toBe(true);
  });
});
