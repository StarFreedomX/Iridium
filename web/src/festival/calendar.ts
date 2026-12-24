// Festival almanac resolver: maps calendar dates to active seasonal festival scenes
// while keeping the four-season frost modes ("flow", "auto", pinned seasons, "off") intact.
import type { Season } from "../season";

export const FESTIVALS = ["christmas"] as const;
export type FestivalId = (typeof FESTIVALS)[number];

export function isFestival(value: string | null | undefined): value is FestivalId {
  return value !== null && value !== undefined && (FESTIVALS as readonly string[]).includes(value);
}

/** Returns the festival active on `date` (local calendar), or null outside festival windows. */
export function festivalForDate(date: Date): FestivalId | null {
  const month = date.getMonth() + 1;
  const day = date.getDate();
  // Christmas window: Dec 23 – Dec 26 (covers Christmas Eve, Christmas Day & Boxing Day).
  if (month === 12 && day >= 23 && day <= 26) return "christmas";
  return null;
}

/** Resolves the active festival for a user's `season` preference on `date`.
 *  - "off" or an explicitly pinned season ("spring"|"summer"|"autumn"|"winter"): never shows a festival.
 *  - A pinned festival: always shows that festival.
 *  - "flow" (default) or "auto": shows the festival active on `date`, falling back to four-season frost outside festival windows. */
export function activeFestival(mode: Season, date: Date): FestivalId | null {
  if (mode === "off") return null;
  if (isFestival(mode)) return mode;
  if (mode === "flow" || mode === "auto") return festivalForDate(date);
  return null;
}
