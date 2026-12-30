import { Popover } from "@base-ui/react/popover";
import { FileText, MessageCircle, Palette, RefreshCw, X } from "lucide-react";
import { useState, type ReactNode } from "react";
import type { Appearance, Template } from "../../api/types.gen";
import { enqueueColorPreview, handColor, handColors, setHandColor } from "../../agentcolor";
import { Choose } from "../../choose";
import { ColorDots } from "../../colors";
import { BRAND, cardTint } from "../../hues";
import { t } from "../../i18n";
import { Marked, colorVar } from "../../marked";
import { enqueueNamePreview, setHandNick } from "../../namepreview";
import { toast } from "../../toast";
import { cn, Logo, PopSurface } from "../../ui";
import { levelName } from "../effort";
import type { LibraryKind } from "./cardchoices";
import type { Card } from "./hand";
import { validNick } from "./lib";
import { patchPick, removeCard } from "./picks";

const tiny = "g-press grid size-6 shrink-0 place-items-center rounded-full text-ink-3 hover:g-picked hover:text-ink pointer-coarse:size-7";

function HandColor({ channel, card, cards }: { channel: string; card: Card; cards: readonly Card[] }) {
  const [open, setOpen] = useState(false);
  const color = handColor(card);
  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Popover.Trigger type="button" className={tiny} aria-label={t("color.tags")} title={t("color.tags")}>
        <span
          className="size-3 rounded-full ring-1 ring-black/15 dark:ring-white/25"
          style={{ background: color ? colorVar(color) : cardTint(BRAND[card.agent] ?? 240) }}
        />
      </Popover.Trigger>
      <PopSurface side="top" align="end" sideOffset={6} className="w-[min(280px,calc(100vw-16px))] p-2">
        <ColorDots
          value={color}
          used={handColors(cards, card.key)}
          onChange={(next) => {
            setHandColor(channel, card, next);
            setOpen(false);
          }}
          reroll={() => {
            enqueueColorPreview(channel, card.key, true);
            setOpen(false);
          }}
        />
      </PopSurface>
    </Popover.Root>
  );
}

function HandName({ channel, card }: { channel: string; card: Card }) {
  const [editing, edit] = useState(false);
  const nick = card.body.nick || card.body.previewNick;
  if (editing) {
    return (
      <input
        autoFocus
        aria-label={t("local.name")}
        placeholder={card.body.previewNick || t("cards.autoName")}
        defaultValue={card.body.nick ?? ""}
        className="h-6 min-w-0 flex-1 border-b border-ink text-sm outline-none"
        onBlur={(e) => {
          const v = e.target.value.trim();
          if (!v || validNick(v)) setHandNick(channel, card.key, v);
          else toast(t("channel.nickBad"), { error: true });
          edit(false);
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter") e.currentTarget.blur();
          if (e.key === "Escape") {
            e.currentTarget.value = card.body.nick ?? "";
            e.currentTarget.blur();
          }
          e.stopPropagation();
        }}
      />
    );
  }
  return (
    <>
      <button
        type="button"
        className={cn("min-w-0 truncate rounded text-left hover:g-picked", nick ? "text-base font-semibold" : "text-xs text-ink-3")}
        title={t("hand.rename")}
        onClick={() => edit(true)}
      >
        {nick ? (
          <Marked color={handColor(card)} inline>
            {nick}
          </Marked>
        ) : (
          t("cards.autoName")
        )}
      </button>
      <button type="button" className={tiny} title={t("hand.reroll")} aria-label={t("hand.reroll")} onClick={() => enqueueNamePreview(channel, card.key, true)}>
        <RefreshCw size={13} />
      </button>
    </>
  );
}

type MemberProps = {
  channel: string;
  card: Card;
  cards: readonly Card[];
  folded: boolean;
  template?: Template;
  appearance?: Appearance;
  active?: LibraryKind;
  open: (kind: LibraryKind) => void;
  children: ReactNode;
};

export function HandMember({ channel, card, cards, folded, template, appearance, active, open, children }: MemberProps) {
  const color = handColor(card);
  const tint = color ? colorVar(color) : cardTint(BRAND[card.agent] ?? 240);
  const avatar = appearance?.avatar || card.avatar;
  const level = card.body.effort ?? "";
  const efforts = card.levels.map((v) => ({ value: v, label: v ? (card.model?.effortNames?.[v] ?? levelName(v)) : t("effort.default") }));
  if (efforts.length && !card.levels.includes("")) efforts.push({ value: "", label: t("effort.default") });
  const face = (
    <span className={cn("grid place-items-center overflow-hidden rounded-full border-2 border-paper bg-paper ring-1 ring-edge", folded ? "size-9" : "size-12")}>
      {avatar ? <img alt="" draggable={false} className="size-full object-cover" src={avatar} /> : <Logo agent={card.agent} size={folded ? 17 : 23} />}
    </span>
  );
  const chip = (kind: LibraryKind, name?: string) => {
    const Icon = kind === "template" ? FileText : Palette;
    const label = t(kind === "template" ? "profile.role" : "role.decor");
    return (
      <button
        type="button"
        aria-label={label}
        aria-pressed={active === kind}
        title={name}
        className={cn(
          "g-press flex min-w-0 items-center gap-1 rounded-md px-1.5 py-1 text-xs hover:g-picked pointer-coarse:py-2",
          active === kind && "g-picked",
          name ? "font-semibold text-ink" : "text-ink-2",
        )}
        onClick={() => open(kind)}
      >
        <Icon size={12} className="shrink-0" />
        <span className="truncate">{name || label}</span>
      </button>
    );
  };
  return (
    <div
      className="relative h-full overflow-hidden rounded-2xl bg-paper text-left shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)] has-[[data-agent-pick]:focus-visible]:ring-2"
      style={active ? { outline: `1px solid ${tint}` } : undefined}
    >
      <span className={cn("absolute top-0 left-0 opacity-30", folded ? "h-[43%] w-full" : "h-full w-[38px]")} style={{ backgroundColor: tint }} />
      {children}
      <div className={cn("absolute -translate-y-1/2", folded ? "pointer-events-none inset-x-0 top-[36%] flex justify-center" : "top-1/2 left-2.5")}>
        {folded ? (
          face
        ) : (
          <button type="button" className="g-press relative rounded-full" aria-label={t("role.decor")} onClick={() => open("appearance")}>
            {face}
          </button>
        )}
        {cards.length > 1 && cards[0] === card && (
          <span
            role="img"
            aria-label={t("hand.lead")}
            title={t("hand.lead")}
            className="pointer-events-none absolute right-0 bottom-0 grid size-4 place-items-center rounded-full bg-paper shadow-sm"
            style={{ color: tint }}
          >
            <MessageCircle size={11} fill="currentColor" />
          </span>
        )}
      </div>
      {folded ? (
        <span className="pointer-events-none absolute inset-x-0 bottom-4 truncate px-1 text-center text-xs font-medium">
          {card.body.nick || card.body.previewNick || card.name}
        </span>
      ) : (
        <div className="pointer-events-none absolute inset-y-1.5 right-1.5 left-16 flex flex-col justify-between [&_button]:pointer-events-auto [&_input]:pointer-events-auto">
          <div className="flex min-w-0 items-center">
            <HandName channel={channel} card={card} />
            <div className="flex-1" />
            <HandColor channel={channel} card={card} cards={cards} />
            <button type="button" className={tiny} aria-label={t("cards.remove")} onClick={() => removeCard(channel, card.key)}>
              <X size={14} />
            </button>
          </div>
          <div className="flex min-w-0 items-center gap-1 text-ink-2">
            <span className="line-clamp-2 min-w-0 flex-1 text-[11.5px] leading-3.5 wrap-anywhere">{card.name}</span>
            {efforts.length > 1 ? (
              <Choose
                compact
                className="max-w-17 shrink-0 text-[11px]!"
                label={t("composer.effort")}
                value={level}
                options={efforts}
                onChange={(effort) => patchPick(channel, card.key, { effort: effort || undefined })}
              />
            ) : level ? (
              <span className="text-xs">{card.model?.effortNames?.[level] ?? levelName(level)}</span>
            ) : null}
          </div>
          <div className="-ml-1 flex min-w-0 items-center gap-0.5">
            {chip("template", template?.name)}
            {chip("appearance", appearance?.name)}
          </div>
        </div>
      )}
    </div>
  );
}
