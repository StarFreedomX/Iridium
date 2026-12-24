import type { Season } from "../season";
import { isLunarNewYearsEve, toLunarDate } from "./lunar";

export type FestivalId = "spring-festival" | "lantern" | "christmas";

/** Returns the active festival for a local calendar date, or null outside festival windows.
 *  - Spring Festival (春节): Chinese New Year's Eve (除夕, final day of 12th lunar month) through 正月初七 (8 days).
 *  - Lantern Festival (元宵): 正月十四 – 正月十六 (3 days).
 *  - Christmas (圣诞): Dec 23 – Dec 26 (4 days).
 */
export function festivalForDate(date: Date): FestivalId | null {
  const month = date.getMonth() + 1;
  const day = date.getDate();

  const lunar = toLunarDate(date);
  if (lunar && (isLunarNewYearsEve(lunar) || (!lunar.isLeap && lunar.month === 1 && lunar.day <= 7))) {
    return "spring-festival";
  }
  if (lunar && !lunar.isLeap && lunar.month === 1 && lunar.day >= 14 && lunar.day <= 16) {
    return "lantern";
  }

  if (month === 12 && day >= 23 && day <= 26) return "christmas";
  return null;
}

/** Resolves whether a festival should take over the composer for the current season setting:
 *  - "flow" (default) or "auto": activates automatically during a festival's date window.
 *  - "off" or an explicitly pinned season ("spring"|"summer"|"autumn"|"winter"): never shows a festival.
 */
export function activeFestival(mode: Season, date: Date): FestivalId | null {
  if (mode === "flow" || mode === "auto") return festivalForDate(date);
  return null;
}
