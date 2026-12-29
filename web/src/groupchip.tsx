// A choice as a pill: a group, a kind, a part; apart from guest.tsx, whose pickers have the page's
// data, for the desktop app's own page.
import { Check } from "lucide-react";
import type { CSSProperties, ReactNode } from "react";
import { cn } from "./ui";

/** A chip of a group or Harness kind (γ · borderless hue wash, selection-redesign-v2):
 *  unselected is transparent with dimmed desaturated icon; selected washes lightly with its hue
 *  and shows a bare check. Constant font-medium keeps chip widths stable when toggled. */
export function GroupChip({
  face,
  name,
  hue,
  on,
  onClick,
  disabled,
  kind = "toggle",
  title,
  className,
}: {
  face?: ReactNode;
  name: ReactNode;
  hue?: string;
  on: boolean;
  onClick?: () => void;
  disabled?: boolean;
  kind?: "toggle" | "action";
  title?: string;
  className?: string;
}) {
  const interactive = !!(onClick || disabled);
  const look = cn(
    "flex h-[27px] shrink-0 items-center gap-1.5 rounded-full px-2.5 text-xs font-medium whitespace-nowrap transition-[color,background-color,box-shadow,opacity] duration-(--dur-2)",
    on ? "g-chip-on pr-[8.5px]" : "bg-transparent text-ink-3",
    className,
  );
  const icon = face && (
    <span className={cn("grid shrink-0 transition-[filter,opacity] duration-(--dur-2)", !on && "opacity-44 grayscale group-enabled:group-hover:opacity-90 group-enabled:group-hover:grayscale-0")}>
      {face}
    </span>
  );
  const chk = interactive && on && kind === "toggle" && <Check size={11} strokeWidth={2.5} aria-hidden className="shrink-0 opacity-90" />;
  const style = hue ? ({ "--hue": hue } as CSSProperties) : undefined;
  if (!interactive)
    return (
      <span title={title} style={style} className={look}>
        {icon}
        {name}
      </span>
    );
  return (
    <button
      type="button"
      title={title}
      role={kind === "toggle" ? "checkbox" : undefined}
      aria-checked={kind === "toggle" ? on : undefined}
      disabled={disabled}
      onClick={onClick}
      style={style}
      className={cn(
        "group g-press enabled:cursor-pointer",
        look,
        on
          ? "enabled:hover:brightness-[0.97] disabled:opacity-75"
          : "enabled:hover:g-picked-in enabled:hover:text-ink-2 disabled:opacity-65",
      )}
    >
      {icon}
      {name}
      {chk}
    </button>
  );
}
