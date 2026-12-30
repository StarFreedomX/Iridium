// A template and an appearance each carry their own library address.
import { useState } from "react";
import { Check, FileText, Folder, Palette, Server, Shuffle } from "lucide-react";
import type { Template, Appearance, NewMember } from "../../api/types.gen";
import { Choose } from "../../choose";
import { useChannelTemplates, useChannelAppearances, type ScopedCard } from "../../libraries";
import { NodeChip } from "../../nodebadge";
import { allFolders, within } from "../../rolefolders";
import { t } from "../../i18n";
import { cn } from "../../ui";

export type Selection = Pick<NewMember, "template" | "templateNode" | "appearance" | "appearanceNode" | "nick">;
export type LibraryKind = "template" | "appearance";
type Item = ScopedCard<Template | Appearance>;

// The invitation list and the hand use the same filters, empty choice and scoped selection.
// Return just the changed fields: a late choice must not replace a newer name or the other library.
export function useCardList(kind: LibraryKind, items: Item[], value: Selection, change: (next: Selection) => void, shuffle = false) {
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
  const label = t(template ? "role.roles" : "role.decors");
  const empty = t(template ? "invite.pickCard" : "invite.pickDecor");
  const first = offset % Math.max(choices.length, 1);
  const source = (template ? value.templateNode : value.appearanceNode) ?? "";
  const option = (item?: Item) => {
    const on = value[kind] === item?.id && (!item || source === item.origin.source);
    const id = on ? undefined : item?.id;
    const origin = on ? undefined : item?.origin.source || undefined;
    return {
      item,
      on,
      key: item ? JSON.stringify([item.origin.source, item.id]) : "",
      title: item?.name ?? empty,
      details: item && "persona" in item ? item.persona : item?.folder,
      avatar: item && "avatar" in item ? item.avatar : undefined,
      pick: () => change(template ? { template: id, templateNode: origin } : { appearance: id, appearanceNode: origin }),
    };
  };
  const filters = (
    <>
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
      {shuffle && choices.length > 3 && (
        <button
          type="button"
          className="g-press grid size-7 shrink-0 place-items-center rounded-full hover:g-picked"
          aria-label={t("cards.shuffle")}
          onClick={() => setOffset(offset + 3)}
        >
          <Shuffle size={14} />
        </button>
      )}
    </>
  );
  return {
    kind,
    label,
    filters,
    page: JSON.stringify([kind, node, activeFolder, first]),
    options: [option(), ...choices.slice(first).map(option), ...choices.slice(0, first).map(option)],
  };
}

function SelectionList({ list }: { list: ReturnType<typeof useCardList> }) {
  const { kind, label, filters, options } = list;
  const Icon = kind === "template" ? FileText : Palette;
  return (
    <section data-library={kind} className={cn("flex min-h-0 min-w-0 flex-col", kind === "appearance" && "border-t border-edge")}>
      <div className="flex shrink-0 items-center gap-2 px-2 py-1 text-xs text-ink-3">
        <b className="mr-auto shrink-0 font-medium">{label}</b>
        {filters}
      </div>
      <div className="no-bar flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto overscroll-contain px-1">
        {options.map(({ key, item, title, details, avatar, on, pick }) => (
          <button
            type="button"
            key={key}
            aria-pressed={on}
            onClick={pick}
            title={details || title}
            data-card-option={item?.id ?? ""}
            data-source={item?.origin.source}
            className={cn(
              "g-press relative flex min-h-8 w-full shrink-0 items-center gap-2 rounded-lg px-2 py-1 text-left text-sm outline-none transition-[transform,background] hover:g-picked-in focus-visible:ring-2 focus-visible:ring-ink/40",
              on && "g-picked-in",
            )}
          >
            {item && (avatar ? <img src={avatar} alt="" className="size-6 shrink-0 rounded-full object-cover" /> : <Icon size={16} className="shrink-0" />)}
            <span className="min-w-0">
              <span className="flex min-w-0 items-center gap-1 font-medium">
                <span className="truncate">{title}</span>
                {item?.origin.info && <NodeChip node={item.origin.info} compact className="max-w-20" />}
              </span>
              {details && <span className="block truncate text-xs text-ink-3">{details}</span>}
            </span>
            {on && <Check size={15} strokeWidth={2.6} className="ml-auto shrink-0" />}
          </button>
        ))}
      </div>
    </section>
  );
}

export function CardChoices({ channel, value, change }: { channel: string; value: Selection; change: (s: Selection) => void }) {
  const update = (next: Selection) => change({ ...value, ...next });
  const templates = useCardList("template", useChannelTemplates(channel), value, update);
  const appearances = useCardList("appearance", useChannelAppearances(channel), value, update);
  return (
    <div className="grid min-h-0 flex-1 grid-rows-2" data-card-choices="">
      <SelectionList list={templates} />
      <SelectionList list={appearances} />
    </div>
  );
}
