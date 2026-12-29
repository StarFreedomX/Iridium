import { describe, expect, test } from "vitest";
import { OTHER, shares } from "../src/usagequota";
import { VIA } from "../src/usagevia";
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

  test("preserves Link callers via+VIA+terminal key in byVia view instead of folding them into 其他", () => {
    const linkKey = `link-east${VIA}peer-u`;
    const knownWithLink = (id: string) => id === "me" || id === linkKey;
    const got = shares(
      {
        group: "weekly",
        percent: 40,
        shares: [
          { terminal: "me", percent: 20 },
          { terminal: "peer-u", via: "link-east", percent: 20 },
        ],
      },
      knownWithLink,
      ["me", linkKey],
    );
    expect(got).toEqual([
      ["me", 20],
      [linkKey, 20],
    ]);

    // In node-grouped view (byVia=false), raw terminal keys match directly.
    const gotByNode = shares(
      {
        group: "weekly",
        percent: 40,
        shares: [
          { terminal: "me", percent: 20 },
          { terminal: "peer-u", via: "link-east", percent: 20 },
        ],
      },
      (id) => id === "me" || id === "peer-u",
      [],
      false,
    );
    expect(gotByNode).toEqual([
      ["me", 20],
      ["peer-u", 20],
    ]);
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
