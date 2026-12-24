import type { Season } from "../season";
import { dongzhiDay, isLunarNewYearsEve, qingmingDay, toLunarDate } from "./lunar";

export type FestivalId = "spring-festival" | "lantern" | "qingming" | "duanwu" | "qixi" | "midautumn" | "chongyang" | "halloween" | "dongzhi" | "christmas";

/** Returns the active festival for a local calendar date, or null outside festival windows.
 *  - Spring Festival (春节): Chinese New Year's Eve (除夕, final day of 12th lunar month) through 正月初七 (8 days).
 *  - Lantern Festival (元宵): 正月十四 – 正月十六 (3 days).
 *  - Qingming (清明): day before Qingming through day after (3 days, April 3-6).
 *  - Dragon Boat Festival (端午): 五月初四 – 五月初六 (3 days).
 *  - Qixi (七夕): 七月初六 – 七月初八 (3 days).
 *  - Mid-Autumn (中秋): 八月十四 – 八月十六 (3 days).
 *  - Chongyang (重阳): 九月初八 – 九月初十 (3 days).
 *  - Halloween (万圣): Oct 30 – Nov 1 (3 days; lunar Chongyang takes precedence on rare Oct 30 overlap).
 *  - Winter Solstice (冬至): day before Dongzhi through Dongzhi day (2 days, Dec 20-22; zero overlap with Christmas).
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
  if (lunar && !lunar.isLeap && lunar.month === 5 && lunar.day >= 4 && lunar.day <= 6) {
    return "duanwu";
  }
  if (lunar && !lunar.isLeap && lunar.month === 7 && lunar.day >= 6 && lunar.day <= 8) {
    return "qixi";
  }
  if (lunar && !lunar.isLeap && lunar.month === 8 && lunar.day >= 14 && lunar.day <= 16) {
    return "midautumn";
  }
  if (lunar && !lunar.isLeap && lunar.month === 9 && lunar.day >= 8 && lunar.day <= 10) {
    return "chongyang";
  }

  const qm = qingmingDay(date.getFullYear());
  if (month === 4 && day >= qm - 1 && day <= qm + 1) return "qingming";

  if ((month === 10 && day >= 30) || (month === 11 && day === 1)) return "halloween";
  const dz = dongzhiDay(date.getFullYear());
  if (month === 12 && day >= dz - 1 && day <= dz) return "dongzhi";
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
