// Sidebar & mobile dock trigger key for the global Managed Processes window (procs.tsx).
import { useQuery } from "./api/query";
import { Cpu } from "lucide-react";
import { canUseHost, useMe } from "./data";
import { t, useLang } from "./i18n";
import { closeProcs, openProcs, procsAhead, procsQ, useProcsOpen } from "./procsopen";
import { cn, Tip } from "./ui";

export function ProcsKey({ dock, active }: { dock?: boolean; active?: boolean }) {
  useLang();
  const me = useMe().data;
  const open = useProcsOpen();
  const allowed = canUseHost(me);
  const { data } = useQuery({
    ...procsQ,
    enabled: allowed,
    refetchInterval: open ? 2000 : 30_000,
    retry: false,
  });
  if (!allowed) return null;

  const running = (data?.procs ?? []).filter((p) => p.state === "running" || p.state === "starting").length;
  const label = running > 0 ? `${t("procs.title")}, ${running}` : t("procs.title");
  const isPressed = active ?? open;
  const btnClass = dock
    ? cn(
        "g-press relative flex h-8 min-w-8 shrink-0 items-center justify-center rounded-lg px-2 text-ink-2 outline-none transition-colors duration-(--dur-1) hover:text-ink focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:h-9 pointer-coarse:min-w-9",
        isPressed && "g-picked text-ink",
      )
    : cn(
        "g-press relative grid size-8 shrink-0 place-items-center rounded-md text-ink-3 hover:g-picked hover:text-ink pointer-coarse:size-9",
        isPressed && "g-picked text-ink",
      );

  return (
    <Tip label={label}>
      <button
        type="button"
        aria-label={label}
        aria-pressed={isPressed}
        data-dock-key={dock ? "procs" : undefined}
        onPointerEnter={procsAhead}
        onPointerDown={procsAhead}
        onFocus={procsAhead}
        onClick={() => (open ? closeProcs() : openProcs())}
        className={btnClass}
      >
        <Cpu size={dock ? 18 : 17} aria-hidden="true" />
        {running > 0 && (
          <span
            className="g-pop absolute top-0.5 right-0 grid h-4 min-w-4 place-items-center rounded-full bg-ink-2 px-1 text-[length:calc(10px*var(--s))] leading-none font-semibold text-on-ink tabular-nums"
            style={{ boxShadow: "0 0 0 1.5px var(--row-bg, var(--paper))" }}
          >
            {running > 99 ? "99+" : running}
          </span>
        )}
      </button>
    </Tip>
  );
}
