// Picked cards above the composer. Press a name to edit the nickname.
import { useState } from "react";
import { BRAND, CARD_GAP, cardTint, useHueNumbers } from "../../hues";
import { t } from "../../i18n";
import { toast } from "../../toast";
import { cn, PHONE, useMedia } from "../../ui";
import type { Card } from "./hand";
import { validNick } from "./lib";
import { repick, setFocusPick, useFocusPick } from "./picks";

function PickChip({ channel, card, hue, focused }: { channel: string; card: Card; hue: number; focused: boolean }) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState("");
  const nick = card.body.nick ?? "";
  const tint = cardTint(hue);

  const startEdit = () => {
    setDraft(nick);
    setEditing(true);
  };

  const commit = () => {
    const next = draft.trim();
    setEditing(false);
    if (next === nick) return;
    if (next && !validNick(next)) {
      toast(t("channel.nickBad"), { error: true });
      return;
    }
    const nextBody = { ...card.body };
    if (next) nextBody.nick = next;
    else delete nextBody.nick;
    repick(channel, { ...card, body: nextBody });
  };

  const active = editing || focused;
  return (
    <div
      data-hand-chip={card.key}
      data-active={active || undefined}
      style={{ backgroundColor: `color-mix(in srgb, ${tint} 22%, var(--paper))` }}
      className={cn(
        "inline-flex h-7 max-w-full shrink-0 items-center gap-1.5 rounded-full pr-2.5 pl-1.5 text-[12px] text-ink-2 transition-[background-color,box-shadow,color] duration-(--dur-2) ease-(--ease-out)",
        active ? "g-picked" : "hover:g-picked focus-within:g-picked",
      )}
    >
      <span aria-hidden className="ml-1 size-2.5 shrink-0 rounded-full ring-1 ring-black/15 dark:ring-white/20" style={{ background: tint }} />
      {nick || editing ? (
        <>
          <button
            type="button"
            data-hand-chip-focus=""
            onClick={() => setFocusPick(channel, card.key)}
            className="max-w-24 cursor-pointer truncate text-left text-ink-2 outline-none hover:text-ink"
          >
            {card.name}
          </button>
          <span aria-hidden className="text-[11px] text-ink-2">
            →
          </span>
          {editing ? (
            <input
              type="text"
              data-hand-chip-input=""
              aria-label={t("hand.rename")}
              value={draft}
              autoFocus
              size={Math.max(4, Math.min(14, draft.length + 1))}
              onFocus={(e) => e.currentTarget.select()}
              onChange={(e) => setDraft(e.target.value)}
              onBlur={commit}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.nativeEvent.isComposing) {
                  e.preventDefault();
                  commit();
                } else if (e.key === "Escape") {
                  e.preventDefault();
                  setEditing(false);
                }
              }}
              className="no-ring min-w-10 max-w-28 border-b border-ink-3 bg-transparent px-0.5 font-semibold text-ink outline-none"
            />
          ) : (
            <button
              type="button"
              data-hand-chip-name=""
              title={t("hand.rename")}
              onClick={startEdit}
              className="max-w-28 cursor-pointer truncate rounded px-0.5 font-semibold text-ink outline-none hover:bg-ink/[0.06] focus-visible:ring-1 focus-visible:ring-ink/30"
            >
              {nick}
            </button>
          )}
        </>
      ) : (
        <button
          type="button"
          data-hand-chip-name=""
          title={t("hand.rename")}
          onClick={() => {
            setFocusPick(channel, card.key);
            startEdit();
          }}
          className="max-w-28 cursor-pointer truncate rounded px-0.5 font-semibold text-ink outline-none hover:bg-ink/[0.06] focus-visible:ring-1 focus-visible:ring-ink/30"
        >
          {card.name}
        </button>
      )}
    </div>
  );
}

/** On phones, keep the composer in place as more cards are picked. */
export function HandPickChips({ channel, cards }: { channel: string; cards: readonly Card[] }) {
  const phone = useMedia(PHONE);
  const focusedKey = useFocusPick(channel);
  const hues = useHueNumbers(cards.map((c) => [c.key, c.decor?.avatar || c.avatar, BRAND[c.agent]]), CARD_GAP);
  if (!cards.length) return null;
  return (
    <div
      data-hand-picks=""
      className={cn("flex min-w-0 items-center gap-1.5 px-2", phone ? "no-bar -mt-1 mb-0.5 touch-pan-x overflow-x-auto overscroll-x-contain py-1" : "mb-1.5 flex-wrap")}
    >
      {cards.map((c) => (
        <PickChip key={c.key} channel={channel} card={c} hue={hues.get(c.key) ?? 250} focused={cards.length > 1 && focusedKey === c.key} />
      ))}
    </div>
  );
}
