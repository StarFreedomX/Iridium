// Both invitation surfaces use the channel host's libraries.
import { useState } from "react";
import { Check, FileText, Palette, Shuffle } from "lucide-react";
import type { Template, Appearance, NewMember } from "../../api/types.gen";
import { useTemplates, useAppearances } from "../../libraries";
import { farNode } from "../../node";
import { allFolders, within } from "../../rolefolders";
import { t } from "../../i18n";
import { cn } from "../../ui";

export type Selection = Pick<NewMember, "template" | "appearance" | "nick">;
type Item = Template | Appearance;

function SelectionList({
  kind,
  items,
  hand,
  selected,
  pick,
}: {
  kind: "template" | "appearance";
  items: Item[];
  hand: boolean;
  selected?: string;
  pick: (id?: string) => void;
}) {
  const [folder, setFolder] = useState("");
  const [offset, setOffset] = useState(0);
  const choices = items.filter((x) => within(x.folder ?? "", folder));
  const folders = allFolders(items);
  const template = kind === "template";
  const Icon = template ? FileText : Palette;
  const tint = template ? "var(--wave-a, #608ad4)" : "var(--wave-b, #b676a0)";
  const label = t(template ? "role.roles" : "role.decors");
  const empty = t(template ? "invite.pickCard" : "invite.pickDecor");
  const first = offset % Math.max(choices.length, 1);
  const option = (item?: Item) => {
    const on = selected === item?.id;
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
        key={item?.id ?? ""}
        aria-pressed={on}
        onClick={() => pick(on ? undefined : item?.id)}
        title={details || title}
        data-card-option={item?.id ?? ""}
        className={cn(
          "g-press relative flex shrink-0 items-center gap-2 rounded-lg text-sm outline-none transition-[transform,background] focus-visible:ring-2 focus-visible:ring-ink/40",
          hand
            ? "h-full max-h-44 w-28 flex-col justify-center overflow-hidden bg-paper px-2 py-3 shadow-md ring-1 ring-edge"
            : "min-h-8 w-full px-2 py-1 text-left hover:bg-fill",
          hand && on && "-translate-y-1.5",
          !hand && on && "bg-fill",
        )}
      >
        {hand && <span className="absolute inset-x-0 top-0 h-[30%]" style={{ background: tint, opacity: on ? 1 : 0.2 }} />}
        {item && <span className={cn("relative grid place-items-center", hand ? "size-12 rounded-full bg-paper" : "size-6")}>{face}</span>}
        <span className="relative min-w-0 max-w-full">
          <span className="block truncate font-medium">{title}</span>
          {details && <span className={cn("block truncate text-xs text-ink-3", hand && "mt-1")}>{details}</span>}
        </span>
        {on && <Check size={15} strokeWidth={2.6} className={hand ? "absolute right-1 top-1 text-white" : "ml-auto shrink-0"} />}
      </button>
    );
  };
  return (
    <section data-library={kind} className={cn("flex min-h-0 min-w-0 flex-col", !template && "border-t border-edge")}>
      <div className="flex shrink-0 items-center gap-2 px-2 py-1 text-xs text-ink-3">
        <b className="mr-auto font-medium">{label}</b>
        {folders.length > 0 && (
          <select
            value={folder}
            aria-label={label + " " + t("role.folder")}
            onChange={(e) => {
              setFolder(e.target.value);
              setOffset(0);
            }}
            className="max-w-36 truncate bg-paper"
          >
            <option value="">{t("role.filterAll")}</option>
            {folders.map((f) => (
              <option key={f}>{f}</option>
            ))}
          </select>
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
  const node = farNode(channel);
  const templates = useTemplates(node);
  const appearances = useAppearances(node);
  return (
    <div className="grid min-h-0 flex-1 grid-rows-2" data-card-choices="">
      <SelectionList kind="template" hand={hand} items={templates} selected={value.template} pick={(template) => change({ ...value, template })} />
      <SelectionList kind="appearance" hand={hand} items={appearances} selected={value.appearance} pick={(appearance) => change({ ...value, appearance })} />
    </div>
  );
}
