// A template and an appearance each carry their own library address.
import { Choose } from "../../choose";
import { useState } from "react";
import { Check, FileText, Folder, Palette, Server, Shuffle } from "lucide-react";
import type { Template, Appearance, NewMember } from "../../api/types.gen";
import { useChannelTemplates, useChannelAppearances, type ScopedCard } from "../../libraries";
import { NodeBadge, NodeChip } from "../../nodebadge";
import { allFolders, within } from "../../rolefolders";
import { t } from "../../i18n";
import { cn } from "../../ui";

export type Selection = Pick<NewMember, "template" | "templateNode" | "appearance" | "appearanceNode" | "nick">;
type Item = ScopedCard<Template | Appearance>;

function SelectionList({
  kind,
  items,
  hand,
  selected,
  source = "",
  pick,
}: {
  kind: "template" | "appearance";
  items: Item[];
  hand: boolean;
  selected?: string;
  source?: string;
  pick: (id?: string, node?: string) => void;
}) {
  const [folder, setFolder] = useState("");
  const [offset, setOffset] = useState(0);
  const [filter, setFilter] = useState("*");
  const nodes = new Map(items.map((x) => [x.origin.source, x.origin.name]));
  const node = nodes.has(filter) ? filter : "*";
  const filtered = node === "*" ? items : items.filter((x) => x.origin.source === node);
  const folders = allFolders(filtered);
  const activeFolder = folders.includes(folder) ? folder : "";
  const choices = filtered.filter((x) => within(x.folder ?? "", activeFolder));
  const template = kind === "template";
  const Icon = template ? FileText : Palette;
  const tint = template ? "var(--wave-a, #608ad4)" : "var(--wave-b, #b676a0)";
  const label = t(template ? "role.roles" : "role.decors");
  const empty = t(template ? "invite.pickCard" : "invite.pickDecor");
  const first = offset % Math.max(choices.length, 1);
  const option = (item?: Item) => {
    const on = selected === item?.id && (!item || source === item.origin.source);
    const avatar = item && "avatar" in item && item.avatar;
    const title = item?.name ?? empty;
    const details = item && "persona" in item ? item.persona : item?.folder;
    const face = avatar ? (
      <img src={avatar} alt="" className={cn("shrink-0 rounded-full object-cover", hand ? "size-12 ring-2 ring-paper" : "size-6")} />
    ) : (
      <Icon size={hand ? 27 : 16} className="shrink-0" />
    );
    return (
      <button
        type="button"
        key={item ? item.origin.source + ":" + item.id : ""}
        aria-pressed={on}
        onClick={() => (on || !item ? pick() : pick(item.id, item.origin.source || undefined))}
        title={details || title}
        data-card-option={item?.id ?? ""}
        data-source={item?.origin.source}
        className={cn(
          "g-press relative flex shrink-0 items-center gap-2 rounded-lg text-sm outline-none transition-[transform,background] focus-visible:ring-2 focus-visible:ring-ink/40",
          hand
            ? "h-full max-h-44 w-28 flex-col justify-center overflow-hidden bg-paper px-2 py-3 shadow-md ring-1 ring-edge"
            : "min-h-8 w-full px-2 py-1 text-left hover:g-picked-in",
          hand && on && "-translate-y-1.5",
          !hand && on && "g-picked-in",
        )}
      >
        {hand && <span className="absolute inset-x-0 top-0 h-[30%]" style={{ background: tint, opacity: on ? 1 : 0.2 }} />}
        {item && (
          <span className={cn("relative grid place-items-center", hand ? "size-12 rounded-full bg-paper" : "size-6")}>
            {face}
            {hand && item.origin.info && <NodeBadge node={item.origin.info} size={14} />}
          </span>
        )}
        <span className="relative min-w-0 max-w-full">
          <span className={cn("flex min-w-0 items-center gap-1 font-medium", hand && "justify-center")}>
            <span className="truncate">{title}</span>
            {!hand && item?.origin.info && <NodeChip node={item.origin.info} compact className="max-w-20" />}
          </span>
          {details && <span className={cn("block truncate text-xs text-ink-3", hand && "mt-1")}>{details}</span>}
        </span>
        {on && <Check size={15} strokeWidth={2.6} className={hand ? "absolute right-1 top-1 text-white" : "ml-auto shrink-0"} />}
      </button>
    );
  };
  return (
    <section data-library={kind} className={cn("flex min-h-0 min-w-0 flex-col", !template && "border-t border-edge")}>
      <div className="flex shrink-0 items-center gap-2 px-2 py-1 text-xs text-ink-3">
        <b className="mr-auto shrink-0 font-medium">{label}</b>
        {nodes.size > 1 && (
          <Choose
            compact
            prefix={<Server size={12} className="shrink-0" />}
            label={label + " " + t("bot.node")}
            value={node}
            className="max-w-28"
            options={[{ value: "*", label: t("role.filterAll") }, ...Array.from(nodes, ([value, label]) => ({ value, label }))]}
            onChange={(v) => {
              setFilter(v);
              setOffset(0);
              if (!items.some((x) => (v === "*" || x.origin.source === v) && within(x.folder ?? "", folder))) setFolder("");
            }}
          />
        )}
        {folders.length > 0 && (
          <Choose
            compact
            prefix={<Folder size={12} className="shrink-0" />}
            value={activeFolder}
            label={label + " " + t("role.folder")}
            className="max-w-36"
            options={[{ value: "", label: t("role.filterAll") }, ...folders.map((f) => ({ value: f, label: f }))]}
            onChange={(v) => {
              setFolder(v);
              setOffset(0);
            }}
          />
        )}
        {hand && choices.length > 3 && (
          <button type="button" aria-label={t("cards.shuffle")} onClick={() => setOffset(offset + 3)}>
            <Shuffle size={14} />
          </button>
        )}
      </div>
      <div
        className={cn(
          "no-bar flex min-h-0 flex-1 overscroll-contain",
          hand ? "items-center gap-3 overflow-x-auto px-3 pt-3 pb-4" : "flex-col gap-0.5 overflow-y-auto px-1",
        )}
      >
        {!hand && option()}
        {[...choices.slice(first), ...choices.slice(0, first)].map(option)}
        {hand && !choices.length && <span className="m-auto text-sm text-ink-3">{empty}</span>}
      </div>
    </section>
  );
}

export function CardChoices({ channel, value, change, hand = false }: { channel: string; value: Selection; change: (s: Selection) => void; hand?: boolean }) {
  const templates = useChannelTemplates(channel);
  const appearances = useChannelAppearances(channel);
  return (
    <div className="grid min-h-0 flex-1 grid-rows-2" data-card-choices="">
      <SelectionList
        kind="template"
        hand={hand}
        items={templates}
        selected={value.template}
        source={value.templateNode}
        pick={(template, templateNode) => change({ ...value, template, templateNode })}
      />
      <SelectionList
        kind="appearance"
        hand={hand}
        items={appearances}
        selected={value.appearance}
        source={value.appearanceNode}
        pick={(appearance, appearanceNode) => change({ ...value, appearance, appearanceNode })}
      />
    </div>
  );
}
