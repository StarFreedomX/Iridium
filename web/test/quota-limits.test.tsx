import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, test } from "vitest";
import type { QuotaLimitState, QuotaWindow } from "../src/api/types.gen";
import { quotaLimitNote, QuotaLimitVeil } from "../src/chat/meters";
import { eventParts, type EventPart, type EventWords } from "../src/chat/channel/lib";
import { zh } from "../src/i18n/zh";
import { en } from "../src/i18n/en";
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

    // #150.3: grace == 0 must not mention 任务宽限.
    const cutNoGrace: QuotaLimitState = {
      mode: "step",
      veilPercent: 60,
      tier: "all",
      reasonTier: "all",
      limitPercent: 5,
      usedPercent: 10,
      overdraftPercent: 0,
      phase: "hardcut",
    };
    expect(quotaLimitNote(cutNoGrace, "zh")).toBe("已达全部上限 5% · 回合已停止");
    expect(quotaLimitNote(cutNoGrace, "zh")).not.toContain("任务宽限");
  });

  test("channel eventParts renders quota_grace and quota_limit stop lines in ZH and EN with reset time (never 出错/failed)", () => {
    const flatten = (parts: EventPart[] | undefined) =>
      (parts ?? [])
        .map((p) => (typeof p === "string" ? p : "nick" in p ? p.nick : "by" in p ? p.by : ""))
        .join("");

    const wordsOf = (dict: Record<string, string>): EventWords => ({
      join: dict["channel.event.join"]!,
      leave: dict["channel.event.leave"]!,
      rename: dict["channel.event.rename"]!,
      recv: dict["channel.event.recv"]!,
      on: dict["channel.event.on"]!,
      wake: dict["channel.event.wake"]!,
      approvers: dict["channel.event.approvers"]!,
      everyone: dict["channel.event.everyone"]!,
      added: dict["channel.event.added"]!,
      removed: dict["channel.event.removed"]!,
      undelivered: dict["channel.event.undelivered"]!,
      undeliveredWhy: dict["channel.event.undeliveredWhy"]!,
      stopped: dict["channel.event.stopped"]!,
      silent: dict["channel.event.silent"]!,
      silentWhy: dict["channel.event.silentWhy"]!,
      silentStopped: dict["channel.event.silentStopped"]!,
      silentQuota: dict["channel.event.silentQuota"],
      silentQuotaAt: dict["channel.event.silentQuotaAt"],
      silentQuotaGrace: dict["channel.event.silentQuotaGrace"],
      silentQuotaGraceAt: dict["channel.event.silentQuotaGraceAt"],
      silentQuotaLimit: dict["channel.event.silentQuotaLimit"],
      silentQuotaLimitAt: dict["channel.event.silentQuotaLimitAt"],
      silentQuotaLimitTier: dict["channel.event.silentQuotaLimitTier"],
      silentQuotaLimitTierAt: dict["channel.event.silentQuotaLimitTierAt"],
      tiers: { basic: dict["quota.tierBasic"]!, admin: dict["quota.tierAdmin"]!, all: dict["quota.tierAll"]! },
      resetTime: () => "23:34",
      by: dict["channel.event.by"]!,
      sep: dict["channel.event.sep"]!,
    });

    const resets = Date.now() + 3_600_000;
    const graceZh = flatten(eventParts({ type: "silent", seq: 1, nick: "worker", reason: "quota_grace", resets }, wordsOf(zh)));
    expect(graceZh).toBe("#1 worker 已达任务宽限 · 回合已停止，23:34 恢复");
    expect(graceZh).not.toContain("出错");

    const graceEn = flatten(eventParts({ type: "silent", seq: 1, nick: "worker", reason: "quota_grace", resets }, wordsOf(en)));
    expect(graceEn).toBe("#1: worker reached task grace · turn stopped, resets 23:34");
    expect(graceEn).not.toContain("failed");

    const limitZh = flatten(eventParts({ type: "silent", seq: 1, nick: "worker", reason: "quota_limit", tier: "all", limit: 5, resets }, wordsOf(zh)));
    expect(limitZh).toBe("#1 worker 已达全部上限 5% · 回合已停止，23:34 恢复");
    expect(limitZh).not.toContain("出错");
    expect(limitZh).not.toContain("任务宽限");

    const limitEn = flatten(eventParts({ type: "silent", seq: 1, nick: "worker", reason: "quota_limit", tier: "all", limit: 5, resets }, wordsOf(en)));
    expect(limitEn).toBe("#1: worker reached All limit 5% · turn stopped, resets 23:34");
    expect(limitEn).not.toContain("failed");
    expect(limitEn).not.toContain("grace");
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
