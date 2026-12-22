// What a Link asks and gives, as its cards say it: which Iridium uses which, and the one switch for
// Member of this Iridium. New Link, the confirm window, the request card and the Link page share it.
import { Monitor } from "lucide-react";
import type { LinkScope } from "./api/types.gen";
import { useApps } from "./data";
import { t } from "./i18n";
import { Avatar, Switch } from "./ui";
import { personPattern } from "./who";

/** This Iridium's name. */
export const useOwnName = () => useApps().data?.ownName || "Iridium";

/** A request's direction, the same words on both sides: "my-box 使用 Kumo-2". */
export const linkAsks = (back: LinkScope | null | undefined, peer: string, own: string) =>
  t(back?.only ? "link.asks.use" : back ? "link.asks.both" : "link.asks.share", { peer, own });

const CHIP = "g-tag inline-flex h-6 min-w-0 items-center gap-1.5 text-xs font-medium text-ink";

export function NodeChip({ name }: { name: string }) {
  return (
    <span className={`${CHIP} rounded-md px-1.5`}>
      <Monitor size={13} aria-hidden className="shrink-0 text-ink-2" />
      <span className="truncate">{name}</span>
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

/** Member of this Iridium for who (none given: the login that confirms at the other), off at first. */
export function MemberGrant({ who, on, onChange }: { who?: { id: string; name: string }; on: boolean; onChange: (on: boolean) => void }) {
  const own = useOwnName();
  return (
    <div className="flex min-h-10 items-center justify-between gap-3 px-2.5" data-member-grant="">
      <span className="flex min-w-0 flex-wrap items-center gap-1.5 py-1 text-sm text-ink">
        <NodeChip name={own} />
        {who && <WhoChip id={who.id} name={who.name} />}
        <span>{t(who ? "link.getsMember" : "link.confirmerMember")}</span>
      </span>
      <Switch label={`${own} ${who?.name ?? ""} ${t(who ? "link.getsMember" : "link.confirmerMember")}`} on={on} onChange={onChange} />
    </div>
  );
}
