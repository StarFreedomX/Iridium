// What a Link asks and gives, as its cards say it: which Iridium uses which, and the one switch for
// Member of this Iridium. New Link, the confirm window, the request card and the Link page share it.
import { Laptop, Smartphone } from "lucide-react";
import type { LinkScope } from "./api/types.gen";
import { useApps } from "./data";
import { t } from "./i18n";
import { NodeChip } from "./nodebadge";
import { Avatar, cn, Switch } from "./ui";
import { personPattern } from "./who";

/** This Iridium's name. */
export const useOwnName = () => useApps().data?.ownName || "Iridium";

/** A request's direction, the same words on both sides: "my-box 使用 Kumo-2". */
export const linkAsks = (back: LinkScope | null | undefined, peer: string, own: string) =>
  t(back?.only ? "link.asks.use" : back ? "link.asks.both" : "link.asks.share", { peer, own });

const CHIP = "g-tag inline-flex h-6 min-w-0 items-center gap-1.5 text-xs font-medium text-ink";

/** Another person's computer: the mark of one, its node's chip. */
export function ComputerChip({ id, name, os }: { id: string; name: string; os?: string }) {
  const I = os === "android" ? Smartphone : Laptop;
  return (
    <span className="inline-flex min-w-0 items-center gap-1.5">
      <I size={15} aria-hidden className="shrink-0 text-ink-3" />
      <NodeChip node={{ id, name, online: true }} />
    </span>
  );
}

export function WhoChip({ id, name, avatar }: { id?: string; name: string; avatar?: string }) {
  return (
    <span className={`${CHIP} rounded-full pr-2 pl-0.5`}>
      <Avatar src={avatar} name={name} size={18} pattern={personPattern(id)} />
      <span className="truncate">{name}</span>
    </span>
  );
}

/** Member of this Iridium for name (none: the login that confirms at the other), off at first: the
 *  one thing to decide, on a line of its own (kumo, 2026-12-23). */
export function MemberGrant({ name, on, onChange, className = "px-2.5 py-1 text-sm" }: { name?: string; on: boolean; onChange: (on: boolean) => void; className?: string }) {
  const label = name ? t("link.give", { name }) : t("link.giveConfirmer");
  return (
    <div className={cn("flex min-h-11 items-center justify-between gap-3", className)} data-member-grant="">
      <span className="flex min-w-0 flex-col">
        <span className="text-ink wrap-anywhere">{label}</span>
        <span className="text-ink-3">{t("link.giveWhat")}</span>
      </span>
      <Switch label={label} on={on} onChange={onChange} />
    </div>
  );
}
