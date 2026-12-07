// The empty channel's hand of cards (kumo, 2026-12-07; docs/前端设计规范.md "空频道"): with no
// agent in it and nothing said, one line over a hand of this Iridium's roles (roles.tsx), fanned
// out on a computer, in a row a finger slides in the portrait layout. A card pressed is picked:
// raised a little where it lies in the fan, drawn in its full colour, ticked; several may be. The
// composer's send takes them (takePicks): with words, one message.create that brings them in first
// (docs/satori.md "_data.members"); with none, each invited as the + panel does (inviteOnly). The
// last card is the + panel's (its top, pressAdd) and the roles' page (its foot). A new machine with
// no role: a card for each agent detected that a role would run (Claude Code, Codex), its default
// model, laid out only, kept nowhere.
import { useQuery } from "../../api/query";
import { Check, Plus } from "lucide-react";
import { useLayoutEffect, useRef, useState, useSyncExternalStore, type CSSProperties } from "react";
import { api } from "../../api/client";
import type { Agent, ChannelMembers, NewMember, Role } from "../../api/types.gen";
import { queryClient } from "../../api/client";
import { agentsQ } from "../../data";
import { useHueNumbers } from "../../hues";
import { t, useLang } from "../../i18n";
import { roleLine, useRoles } from "../../roles";
import { openManage } from "../../route";
import { errText, toast } from "../../toast";
import { agentName, cn, Logo, PHONE, useMedia } from "../../ui";
import { choicesQ, draftDefault, HERE } from "../choices";
import { pressAdd } from "./adding";
import { wakeOn } from "./invite";
import { joining } from "./joining";
import { memberError } from "./key";

/** A card: what it shows, and who it brings in (a role, or a kind with its default model). */
export type Card = { key: string; name: string; agent: Agent; avatar?: string; role?: Role; body: NewMember };

// The cards picked, a channel's each; what the composer's send takes.
const picks = new Map<string, Card[]>();
const subs = new Set<() => void>();
const tell = () => subs.forEach((f) => f());
const NONE: Card[] = [];
const sub = (f: () => void) => (subs.add(f), () => void subs.delete(f));

/** The cards picked in channel ch. */
export const usePicks = (ch: string) => useSyncExternalStore(sub, () => picks.get(ch) ?? NONE);

function toggle(ch: string, c: Card) {
  const now = picks.get(ch) ?? [];
  picks.set(ch, now.some((x) => x.key === c.key) ? now.filter((x) => x.key !== c.key) : [...now, c]);
  tell();
}

// The channels whose cards were just played: the hand goes at once (not when the first agent is
// in); played in vain (refused), it comes back.
const dealt = new Set<string>();
const useDealt = (ch: string) => useSyncExternalStore(sub, () => dealt.has(ch));
const undeal = (ch: string) => void (dealt.delete(ch) && tell());

/** The cards picked in ch, taken as the composer sends: none picked after, the hand going. */
export function takePicks(ch: string): Card[] {
  const out = picks.get(ch) ?? [];
  if (out.length) {
    picks.delete(ch);
    dealt.add(ch);
    tell();
  }
  return out;
}

/** What wakes card i of those brought in at once, as the + panel has it: the channel's first
 *  agent, the words of the one bringing it in; another, its @ alone. */
const onOf = (ch: string, i: number) => {
  const ms = queryClient.getQueryData<ChannelMembers>(["members", ch]);
  const first = i === 0 && !(ms?.members ?? []).some((m) => m.session);
  return wakeOn(first ? "self" : "at", ms?.me);
};

/** Cards picked, sent with no words: each invited as the + panel adds one (greeted, its
 *  正在邀请 line till it is in, joining.tsx), one after another. */
export function inviteOnly(ch: string, cards: Card[]) {
  const ons = cards.map((_, i) => onOf(ch, i));
  let chain: Promise<unknown> = Promise.resolve();
  const all: Promise<string | null>[] = [];
  cards.forEach((c, i) => {
    const p = chain.then(() =>
      api.addMember(ch, { ...c.body, on: ons[i], greet: true }).then(
        (ms) => (queryClient.setQueryData<ChannelMembers>(["members", ch], ms), ""),
        (e) => (toast(memberError(e), { error: true, description: errText(e) }), null),
      ),
    );
    chain = p;
    all.push(p);
    joining(ch, c.name, p);
  });
  void Promise.all(all).then((r) => r.every((x) => x === null) && undeal(ch));
}

/** Cards brought in by words being sent (sent: that send): each said as being invited till it is
 *  in (joining.tsx); the send refused, they go. */
export function sentWith(ch: string, cards: Card[], sent: Promise<unknown>) {
  for (const c of cards) joining(ch, c.name, sent.then(() => "", () => null));
  sent.catch(() => undeal(ch));
}

/** The kinds a new machine's cards are of, the first two it has. */
const FIRST_KINDS: Agent[] = ["claude", "codex", "pi", "dsh"];

/** The cards: the roles kept; none, a card for each of the first two kinds detected. */
function useCards(): Card[] {
  const roles = useRoles();
  const info = useQuery(agentsQ).data;
  if (roles.length) return roles.map((r) => ({ key: `role:${r.id}`, name: r.name, agent: r.agent, avatar: r.avatar, role: r, body: { role: r.id } }));
  const has = new Set((info ?? []).filter((a) => !a.missing).map((a) => a.agent));
  return FIRST_KINDS.filter((k) => has.has(k))
    .slice(0, 2)
    .map((k) => ({ key: `kind:${k}`, name: (info ?? []).find((a) => a.agent === k)?.name || agentName(k), agent: k, body: { agent: k } }));
}

/** The hand, over the composer (bottom: its height), while show; it fades as it goes. */
export function Hand({ channel, show: blank, bottom }: { channel: string; show: boolean; bottom: number }) {
  useLang();
  const cards = useCards();
  const picked = usePicks(channel);
  const dealtHere = useDealt(channel);
  const show = blank && !dealtHere;
  const phone = useMedia(PHONE);
  const [there, setThere] = useState(show);
  if (show && !there) setThere(true);
  const hues = useHueNumbers(cards.map((c) => [c.key, c.avatar]));
  // The fan's room: the pane's width, read as it changes (the cards closer as it narrows).
  const box = useRef<HTMLDivElement>(null);
  const [w, setW] = useState(0);
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const ro = new ResizeObserver(() => setW(el.clientWidth));
    ro.observe(el);
    setW(el.clientWidth);
    return () => ro.disconnect();
  }, [there]);
  if (!there) return null;
  const n = cards.length; // the + card is the n-th
  const cw = phone ? 88 : 104;
  // One card's step along the fan: as far apart as fits, never wider than a card less its edge.
  const pitch = Math.max(30, Math.min(cw - 16, (w - cw - 48) / Math.max(1, n)));
  // Each card's turn and drop, by how far it is from the middle (the + card the fan's last).
  const turn = Math.min(5, 36 / Math.max(1, n));
  const at = (i: number): CSSProperties => {
    if (phone) return {};
    const d = i - n / 2;
    return { "--r": `${d * turn}deg`, "--y": `${d * d * turn * 0.8}px`, marginLeft: i ? pitch - cw : 0 } as CSSProperties;
  };
  return (
    <div
      ref={box}
      onTransitionEnd={(e) => e.target === e.currentTarget && !show && setThere(false)}
      className={cn("pointer-events-none absolute inset-x-0 top-0 z-1 flex flex-col items-center justify-center transition-opacity duration-(--dur-3) ease-(--ease-out)", !show && "opacity-0")}
      style={{ bottom }}
    >
      {/* Only the I and the r in the page's ink (kumo, 2026-12-07: in every language as written). */}
      <p className="m-0 mb-1 px-4 text-center text-[calc(15px*var(--s))] tracking-[0.02em] text-ink-4">
        <b className="font-bold text-ink">I</b>nvite any harness, <b className="font-bold text-ink">r</b>un anywhere.
      </p>
      <div className={cn("pointer-events-auto flex w-full items-end", phone ? "no-bar justify-start gap-2 overflow-x-auto px-4 pt-7 pb-6" : "justify-center pt-9 pb-8")} style={{ minHeight: phone ? 180 : 200 }}>
        {cards.map((c, i) => (
          <CardKey key={c.key} c={c} hue={hues.get(c.key) ?? 250} on={picked.some((x) => x.key === c.key)} style={at(i)} phone={phone} press={() => show && toggle(channel, c)} />
        ))}
        <MoreCard style={at(n)} phone={phone} channel={channel} />
      </div>
    </div>
  );
}

/** The tilt and drop a card has in the fan, raised a little more as it is pointed at or picked. */
const FANNED = "[transform:rotate(var(--r,0deg))_translateY(calc(var(--y,0px)-var(--lift,0px)))] transition-[transform,box-shadow,color] duration-(--dur-2) ease-(--ease-out)";

/** A role's card (or a kind's): face, name, what runs it, its persona's first line. Not picked,
 *  on the paper with its colour washed in at the top; picked, its colour whole, raised, ticked. */
function CardKey({ c, hue, on, style, phone, press }: { c: Card; hue: number; on: boolean; style: CSSProperties; phone: boolean; press: () => void }) {
  const models = useQuery(choicesQ(c.agent, HERE)).data;
  const line = c.role ? roleLine(c.role, models?.models) : [agentName(c.agent), draftDefault(models).def?.name].filter(Boolean).join(" · ");
  const intro = c.role?.persona?.split("\n").find((l) => l.trim())?.replace(/^#+\s*/, "") ?? "";
  // Mixed in sRGB: in OKLCH the paper's hue (0) would pull the wash toward red.
  const tint = `oklch(0.62 0.14 ${hue})`;
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={press}
      style={{ ...style, ...(on ? { backgroundImage: `linear-gradient(160deg, oklch(0.62 0.14 ${hue}), oklch(0.44 0.12 ${hue}))` } : { backgroundImage: `linear-gradient(180deg, color-mix(in srgb, ${tint} 22%, var(--paper)) 0 42%, var(--paper) 42%)` }) }}
      className={cn(
        "relative flex shrink-0 flex-col rounded-[13px] p-2.5 text-left outline-none select-none focus-visible:ring-2 focus-visible:ring-ink/30",
        phone ? "h-31 w-22" : "h-34 w-26",
        FANNED,
        on ? "text-[#fff] shadow-[0_10px_22px_rgba(0,0,0,0.28)] [--lift:16px]" : "bg-paper text-ink shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)] [--lift:0px] hover:[--lift:8px]",
        on ? "z-3" : "hover:z-2",
      )}
    >
      <span className={cn("absolute top-2 right-2 grid size-4 place-items-center rounded-full bg-[#fff] text-[#111] transition-opacity duration-(--dur-1)", on ? "opacity-100" : "opacity-0")}>
        <Check size={10} strokeWidth={3} />
      </span>
      <span className="mb-auto grid size-9 place-items-center overflow-hidden rounded-full bg-paper text-ink shadow-[0_0_0_0.5px_var(--edge)]">
        {c.avatar ? <img src={c.avatar} alt="" draggable={false} className="size-full object-cover" /> : <Logo agent={c.agent} size={20} />}
      </span>
      <span className={cn("block truncate text-[12.5px] leading-4 font-semibold", on ? "text-[#fff]" : "text-ink")}>{c.name}</span>
      <small className={cn("block truncate text-[10px] leading-3.5", on ? "text-[#ffffffd9]" : "text-ink-3")}>{line}</small>
      <small className={cn("block truncate text-[10px] leading-3.5", on ? "text-[#ffffffb3]" : "text-ink-4")}>{intro || " "}</small>
    </button>
  );
}

/** The last card: most of it the + panel's key (as the bar's +), its foot the roles' page. */
function MoreCard({ style, phone, channel }: { style: CSSProperties; phone: boolean; channel: string }) {
  return (
    <div style={style} className={cn("relative flex shrink-0 flex-col overflow-hidden rounded-[13px] bg-fill text-ink-3", phone ? "h-31 w-22" : "h-34 w-26", FANNED)}>
      <button type="button" aria-label={t("hand.add")} onClick={() => pressAdd(channel)} className="g-press grid flex-1 place-items-center outline-none hover:text-ink">
        <Plus size={26} strokeWidth={1.5} />
      </button>
      <button type="button" onClick={() => openManage("roles")} className="g-press h-7 shrink-0 border-t border-edge text-[10px] whitespace-nowrap outline-none hover:text-ink">
        {t("hand.edit")}
      </button>
    </div>
  );
}
