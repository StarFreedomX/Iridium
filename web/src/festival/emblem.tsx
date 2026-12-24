import { LoaderCircle } from "lucide-react";
import { memo, useEffect, useId, useMemo, useState, type MouseEvent, type ReactNode } from "react";
import { useChoices } from "../fun";
import { cn } from "../ui";
import type { FestivalId } from "./calendar";
import { getCachedScene, loadFestivalScene } from "./registry";
import type { FestivalSceneDef } from "./types";

/** Shared Send-button behavior for festivals whose empty-state emblem is playful (Halloween pumpkin face cycle). */
export function emblemAction(
  festival: FestivalId | null,
  showEmblem: boolean,
  onSend: () => void,
): { playable: boolean; onClick: (e: MouseEvent<HTMLButtonElement>) => void } {
  const playable = festival === "halloween" && showEmblem;
  return {
    playable,
    onClick: (e) => {
      if (playable) {
        e.currentTarget.dispatchEvent(new CustomEvent("fx:emblem-click", { bubbles: true }));
        return;
      }
      onSend();
    },
  };
}

/** Renders the native composer Send pill, smoothly showing the active festival's 28x28 emblem
 *  only when `showEmblem` is true (strictly empty composer, no attachments, not composing, not busy). */
export const SendEmblem = memo(function SendEmblem({
  festival,
  showEmblem,
  busy,
  icon,
  arrowClassName,
}: {
  festival: FestivalId | null;
  showEmblem: boolean;
  busy?: boolean;
  icon: ReactNode;
  arrowClassName?: string;
}) {
  const { dongzhiFood } = useChoices();
  const rawId = useId();
  const scope = `fxs${rawId.replace(/[^a-zA-Z0-9]/g, "")}`;
  const [scene, setScene] = useState<FestivalSceneDef | null>(() => (festival ? (getCachedScene(festival) ?? null) : null));

  useEffect(() => {
    if (!festival) {
      setScene(null);
      return;
    }
    const cached = getCachedScene(festival);
    if (cached) {
      setScene(cached);
      return;
    }
    let cancelled = false;
    void loadFestivalScene(festival).then((loaded) => {
      if (!cancelled) setScene(loaded);
    });
    return () => {
      cancelled = true;
    };
  }, [festival]);

  const variant = festival === "dongzhi" ? dongzhiFood : undefined;
  const emblemMarkup = useMemo(
    () => (scene && festival ? scene.sendEmblem(scope, variant) : ""),
    [scene, festival, scope, variant],
  );

  const arrowPill = (
    <span
      className={cn(
        "grid size-7 place-items-center rounded-[calc(9px*var(--s))] bg-ink text-on-ink transition-opacity duration-(--dur-1) group-disabled/send:opacity-25 pointer-coarse:size-8 pointer-coarse:rounded-[calc(10px*var(--s))]",
        arrowClassName,
      )}
    >
      {busy ? <LoaderCircle size={14} className="animate-spin" /> : <span className="grid">{icon}</span>}
    </span>
  );

  if (!festival || !emblemMarkup) {
    return arrowPill;
  }

  return (
    <span className="fx-send-hook" data-festival={festival} data-emblem={showEmblem ? "1" : "0"}>
      <span aria-hidden="true" className="fx-send-emblem" dangerouslySetInnerHTML={{ __html: emblemMarkup }} />
      <span className="fx-send-arrow">{arrowPill}</span>
    </span>
  );
});
