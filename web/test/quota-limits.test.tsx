import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, test } from "vitest";
import type { QuotaLimitState, QuotaWindow } from "../src/api/types.gen";
import { quotaLimitNote, QuotaLimitVeil } from "../src/chat/meters";
import { setLang } from "../src/i18n";
import { OTHER, shares } from "../src/usagequota";

describe("quota limits", () => {
  test("shares prefers backend-computed w.shares as single source of truth", () => {
    const w: QuotaWindow = {
      group: "weekly",
      percent: 80,
      shares: [
        { terminal: "master", percent: 55 },
        { terminal: "member", percent: 15 },
        { terminal: "stranger", percent: 5 },
        { terminal: "", percent: 5 },
      ],
    };
    const known = (id: string) => id === "master" || id === "member";
    const got = shares(w, known, ["member", "master"]);
    expect(got).toEqual([
      ["member", 15],
      ["master", 55],
      [OTHER, 10],
    ]);
  });

  test("quotaLimitNote always displays real limitPercent, never veilPercent", () => {
    setLang("zh");
    const okState: QuotaLimitState = {
      mode: "step",
      veilPercent: 60,
      tier: "basic",
      limitPercent: 20,
      usedPercent: 0,
      phase: "ok",
    };
    const note = quotaLimitNote(okState, "zh");
    expect(note).toContain("20%");
    expect(note).not.toContain("60%");

    const blocked: QuotaLimitState = {
      mode: "step",
      veilPercent: 60,
      tier: "basic",
      reasonTier: "basic",
      limitPercent: 20,
      usedPercent: 20,
      phase: "blocked",
      unlockAt: Date.now() + 2 * 3_600_000,
    };
    expect(quotaLimitNote(blocked, "zh")).toContain("已达成员上限 20%");
    expect(quotaLimitNote(blocked, "zh")).toContain("恢复");

    const over: QuotaLimitState = {
      mode: "step",
      veilPercent: 60,
      tier: "basic",
      reasonTier: "basic",
      limitPercent: 20,
      usedPercent: 23,
      overdraftPercent: 5,
      overPercent: 3,
      phase: "overdraft",
    };
    expect(quotaLimitNote(over, "zh")).toContain("宽限 +3% / 5%");
    expect(quotaLimitNote(over, "zh")).not.toContain("超支");

    const cut: QuotaLimitState = {
      mode: "step",
      veilPercent: 60,
      tier: "basic",
      reasonTier: "basic",
      limitPercent: 20,
      usedPercent: 25,
      overdraftPercent: 5,
      phase: "hardcut",
    };
    expect(quotaLimitNote(cut, "zh")).toContain("已达任务宽限 · 回合已停止");
    expect(quotaLimitNote(cut, "zh")).not.toContain("超支");
  });

  test("QuotaLimitVeil renders outer blocker at veilPercent and overdraft slice only during overdraft", () => {
    const okHtml = renderToStaticMarkup(
      <QuotaLimitVeil
        limit={{ mode: "step", veilPercent: 60, tier: "basic", limitPercent: 20, usedPercent: 0, phase: "ok" }}
        percent={40}
      />,
    );
    expect(okHtml).toContain("data-quota-veil");
    expect(okHtml).toContain("left:60%");
    expect(okHtml).not.toContain("data-quota-overdraft");

    const overHtml = renderToStaticMarkup(
      <QuotaLimitVeil
        limit={{ mode: "step", veilPercent: 60, tier: "basic", limitPercent: 20, usedPercent: 23, overdraftPercent: 5, overPercent: 3, phase: "overdraft" }}
        percent={63}
      />,
    );
    expect(overHtml).toContain("data-quota-veil");
    expect(overHtml).toContain("data-quota-overdraft");
    expect(overHtml).toContain("width:3%");
  });
});
