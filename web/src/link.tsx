// The link to the daemon: a dot by its round trip (green under 500ms, yellow to 2s, red slower or
// cut off) and the milliseconds, small (kumo, 2026-11-26: the five bars gone again). With the sidebar shown, right of the name at its top (the user,
// 2026-11-08); on a phone, in the chat's top bar left of ⋯ (2026-11-06). The daemon serving a
// newer build than the page's (and the page not loading it by itself yet), in its place ↻ 刷新,
// which loads it (2026-11-08). Down while the daemon starts again after an update, 更新中 in place
// of 断开. The desktop app's own update sits in the app rail above Inbox, never here.
import { Activity, RotateCw } from "lucide-react";
import { useSyncExternalStore } from "react";
import { queryClient } from "./api/client";
import type { Me } from "./api/types.gen";
import { canUseHost } from "./data";
import { t } from "./i18n";
import { procsAhead, toggleProcs, useProcsOpen } from "./procsopen";
import { useLink } from "./store";
import { cn, Tip } from "./ui";
import { reloadServed, useStale } from "./upgrade";

/** Shared connection state for LinkDot and phone's compact [Ir] corner dot. */
export function useLinkStatus() {
  const link = useLink();
  const stale = useStale();
  const updating = link.live === false && !!link.starting;
  const label = updating ? t("top.updating") : link.live === false ? t("top.offline") : link.rtt !== null ? t("top.online", { ms: link.rtt }) : t("top.connecting");
  const tone = updating ? "bg-ink-4" : link.live === false ? "bg-err" : link.rtt === null ? "bg-ink-4" : link.rtt < 500 ? "bg-run" : link.rtt <= 2000 ? "bg-need" : "bg-err";
  const abnormal = !!(stale || link.live === false || (link.rtt !== null && link.rtt > 2000));
  return { link, stale, updating, label, tone, abnormal };
}

function useCachedMe(): Me | undefined {
  return useSyncExternalStore(
    (notify) =>
      queryClient.getQueryCache().subscribe((ev) => {
        if (ev.query.queryKey[0] === "me") notify();
      }),
    () => queryClient.getQueryData<Me>(["me"]),
    () => undefined,
  );
}

export function LinkDot({ className, side = "bottom" }: { className?: string; side?: "top" | "bottom" }) {
  const { link, stale, updating, label, tone } = useLinkStatus();
  const me = useCachedMe();
  const canProcs = canUseHost(me);
  const procsOpen = useProcsOpen();

  // Standalone pulse trigger used beside reload button when that occupies the status slot.
  const pulseKey = canProcs ? (
    <Tip label={t("procs.title")} side={side}>
      <button
        type="button"
        data-procs-trigger=""
        aria-label={t("procs.title")}
        aria-pressed={procsOpen}
        onPointerEnter={procsAhead}
        onPointerDown={procsAhead}
        onClick={toggleProcs}
        className={cn(
          "g-press grid size-6 shrink-0 place-items-center rounded-md text-ink-3 hover:g-picked hover:text-ink",
          procsOpen && "g-picked text-ink",
        )}
      >
        <Activity size={13} aria-hidden="true" />
      </button>
    </Tip>
  ) : null;
  if (stale && link.live !== false)
    return (
      <span className={cn("flex items-center gap-1", className)}>
        {pulseKey}
        <Tip label={t("top.reloadHint")} side={side}>
          <button type="button" onClick={reloadServed} className="g-pop g-press flex items-center gap-1 rounded-md px-1.5 text-xs font-medium text-ink-2 hover:text-ink">
            <RotateCw size={11} aria-hidden />
            {t("top.reload")}
          </button>
        </Tip>
      </span>
    );

  // Close after the name, little room (kumo, 2026-11-26): the number, its ms smaller in the same
  // colour on its baseline, then the dot (kumo, 2026-11-26: the dot behind), as big as ms's
  // letters (1ex of its size) and on the same baseline (otae, 2026-11-30).
  // For host users (kumo #199), the Activity pulse sits directly in front of latency in one unified
  // clickable block that toggles the non-modal Managed Processes floating overlay.
  const rttContent = (
    <>
      {link.live === false ? (
        updating ? t("top.updating") : t("top.offlineShort")
      ) : link.rtt !== null ? (
        // In a narrow sidebar's head its room is the name's (kumo, 2026-12-24): the dot alone, the number in its hint.
        <span className="flex items-baseline @max-[250px]/side-head:hidden">
          {link.rtt}
          <span className="text-[length:calc(9px*var(--s))]">ms</span>
        </span>
      ) : null}
      <span className={cn("size-[1ex] shrink-0 rounded-full text-[length:calc(9px*var(--s))] transition-colors duration-(--dur-2)", tone)} />
    </>
  );

  if (canProcs) {
    return (
      <Tip label={`${t("procs.title")} · ${label}`} side={side}>
        <button
          type="button"
          data-procs-trigger=""
          aria-label={`${t("procs.title")} · ${label}`}
          aria-pressed={procsOpen}
          onPointerEnter={procsAhead}
          onPointerDown={procsAhead}
          onClick={toggleProcs}
          className={cn(
            "g-press -ml-0.5 flex h-6.5 items-center gap-1 rounded-md px-1.5 @max-[250px]/side-head:px-1 text-[length:calc(11px*var(--s))] leading-none text-ink-3 tabular-nums hover:g-picked hover:text-ink",
            procsOpen && "g-picked text-ink",
            className,
          )}
        >
          <Activity size={13} aria-hidden="true" className="shrink-0" />
          <span className="flex items-baseline gap-1">{rttContent}</span>
        </button>
      </Tip>
    );
  }

  return (
    <Tip label={label} side={side} tap>
      <span className={cn("-ml-1 flex items-baseline gap-1 text-[length:calc(11px*var(--s))] leading-none text-ink-3 tabular-nums", className)} role="status" aria-label={label}>
        {rttContent}
      </span>
    </Tip>
  );
}
