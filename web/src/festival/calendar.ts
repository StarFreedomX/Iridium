import type { Season } from "../season";

export type FestivalId = "christmas";

/** Returns the active festival for a calendar date, or null outside festival windows. */
export function festivalForDate(date: Date): FestivalId | null {
  const month = date.getMonth() + 1;
  const day = date.getDate();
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
