// What the settings of the web page (manage.tsx) and of the desktop app (appwin/settings.tsx) are
// both laid out with: the list's rows and groups, and the top bar, a chat's own.
import { ChevronLeft } from "lucide-react";
import type { ReactNode, Ref } from "react";
import { cn, IconKey } from "./ui";

/** The top bar over the settings' pages, as high and as far in as a chat's (chat/chat.tsx Bar): the
 *  part's mark and name after root, or the way back to it from a page within (part: what it is
 *  within); at the right, the page's keys. No word of it bold (kumo, 2026-12-23). */
export function SettingsBar({ lead, mark, root, part, back, backLabel, title, titleRef, children }: { lead?: ReactNode; mark: ReactNode; root: string; part?: string; back?: () => void; backLabel: string; title?: ReactNode; titleRef?: Ref<HTMLHeadingElement>; children?: ReactNode }) {
  const slash = <span aria-hidden className="shrink-0 text-ink-4">/</span>;
  return (
    <header data-app-drag className="glass absolute inset-x-0 top-0 z-20 shadow-[0_0.5px_0_var(--edge)]">
      <div className="flex h-12 items-center gap-1 pr-2 pl-2 pointer-coarse:h-13">
        <div className="flex min-w-0 flex-1 items-center gap-2.5 pl-2">
          {lead}
          {back ? (
            <IconKey label={backLabel} tipSide="bottom" onClick={back} className="-mx-1.75 size-8 shrink-0">
              <ChevronLeft size={18} />
            </IconKey>
          ) : (
            <span className="grid size-4.5 shrink-0 place-items-center">{mark}</span>
          )}
          <div className="flex min-w-0 items-center gap-1.5 text-base whitespace-nowrap">
            <span className="shrink-0 text-ink-3">{root}</span>
            {slash}
            {back && part && (
              <>
                <button type="button" onClick={back} className="g-press -mx-1 shrink-0 rounded-md px-1 text-ink-3 hover:g-picked hover:text-ink">
                  {part}
                </button>
                {slash}
              </>
            )}
            <h1 ref={titleRef} className="m-0 flex min-w-0 items-baseline gap-2 text-base font-normal text-ink">
              {title}
            </h1>
          </div>
        </div>
        {children}
      </div>
    </header>
  );
}

/** The room of a page under the bar: its words begin under the bar's own. */
export const UNDER_BAR = "scroll-pt-16 px-8.5 pt-16.5 pb-10 pointer-coarse:pt-17.5";

/** A single-line settings sidebar row aligned with sidebar.tsx (30px height, 15px text-md, 18px icon). */
export function NavRow({
  flip,
  icon,
  label,
  end,
  selected,
  onClick,
  aria,
  extra,
}: {
  flip?: string;
  icon: ReactNode;
  label: string;
  end?: ReactNode;
  selected: boolean;
  onClick: () => void;
  aria: string;
  extra?: Record<string, unknown>;
}) {
  return (
    <div
      data-flip={flip}
      role="treeitem"
      aria-selected={selected}
      aria-label={aria}
      tabIndex={0}
      onClick={onClick}
      onKeyDown={(e) => {
        if (e.target !== e.currentTarget) return;
        if (e.key === "Enter" || e.key === " ") (e.preventDefault(), onClick());
      }}
      className={cn(
        "group relative flex h-7.5 cursor-default items-center gap-2 rounded-md pr-1.5 pl-2 text-ink transition-colors select-none pointer-coarse:h-10",
        selected ? "g-picked-row [--row-bg:var(--picked)]" : "hover:g-picked-row hover:[--row-bg:var(--picked)]",
      )}
      {...extra}
    >
      <span className="grid size-4.5 shrink-0 place-items-center">{icon}</span>
      <span className="min-w-0 flex-1 truncate text-md leading-[23px] text-ink">{label}</span>
      {end}
    </div>
  );
}

/** A group in the settings sidebar: separated purely by whitespace rhythm (no hairline dividers),
 *  with a quiet non-collapsible micro title. */
export function NavGroup({ first, title, extra, children }: { first?: boolean; title?: string; extra?: ReactNode; children: ReactNode }) {
  return (
    <section aria-label={title} className={cn("flex flex-col", !first && "mt-3")}>
      {title && (
        <div className="mb-0.5 flex h-5.5 items-center justify-between pr-1 pl-2">
          <span className="text-[11px] leading-4 font-medium tracking-[0.02em] text-ink-3">{title}</span>
          {extra}
        </div>
      )}
      {children}
    </section>
  );
}
