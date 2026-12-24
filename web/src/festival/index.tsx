import { memo } from "react";
import { SeasonalBackdrop } from "../frost";
import { useChoices, useFun } from "../fun";
import { useMinute } from "../ui";
import { FestivalBackdrop } from "./backdrop";
import { activeFestival, FESTIVALS, festivalForDate, isFestival, type FestivalId } from "./calendar";
import { SendEmblem } from "./emblem";

export { activeFestival, FESTIVALS, festivalForDate, isFestival, type FestivalId };
export { FestivalBackdrop, SendEmblem };

/** Returns the active festival for live composers (null when master switch is off or season is not showing a festival). */
export function useActiveFestival(): FestivalId | null {
  const enabled = useFun();
  const { season } = useChoices();
  const now = useMinute();
  return enabled ? activeFestival(season, new Date(now)) : null;
}

/** Returns the active festival for the Settings preview (ignores the master switch so users can preview before enabling). */
export function usePreviewFestival(): FestivalId | null {
  const { season } = useChoices();
  const now = useMinute();
  return activeFestival(season, new Date(now));
}

/** Unified composer backdrop: renders the active festival scene during festival windows or pins,
 *  and otherwise delegates completely unchanged to the four-season SeasonalBackdrop (frost.tsx). */
export const ComposerScene = memo(function ComposerScene({ quiet, burst }: { quiet: boolean; burst?: boolean }) {
  const festival = useActiveFestival();
  if (festival) return <FestivalBackdrop id={festival} quiet={quiet} burst={burst} />;
  return <SeasonalBackdrop quiet={quiet} burst={burst} />;
});
