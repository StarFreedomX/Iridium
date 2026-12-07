// The empty channel's hand of cards (kumo, 2026-12-07; docs/前端设计规范.md "空频道"): with no
// agent in it and nothing said, one line over a hand of this Iridium's roles (roles.tsx), fanned
// out on a computer, in a row a finger slides in the portrait layout. A card pressed is picked:
// raised a little where it lies in the fan, drawn in its full colour, ticked; several may be. The
// composer's send takes them (takePicks): with words, one message.create that brings them in first
// (docs/satori.md "_data.members"); with none, each invited as the + panel does (inviteOnly). The
// last card is the + panel's (its top, pressAdd) and the roles' page (its foot). Fewer than three
// roles (a new machine has none): a card for each other kind of agent detected (Claude Code, Codex,
// pi, dsh), its default model, laid out only, kept nowhere, till there are three (kumo, 2026-12-07:
// two too few, the cards too small, no "·" on them).
import { useQuery } from "../../api/query";
import { Check, Pencil, Plus } from "lucide-react";
import { useLayoutEffect, useRef, useState, useSyncExternalStore, type CSSProperties } from "react";
import { api } from "../../api/client";
import type { Agent, ChannelMembers, NewMember, Role } from "../../api/types.gen";
import { queryClient } from "../../api/client";
import { agentsQ } from "../../data";
import { useHueNumbers } from "../../hues";
import { t, useLang } from "../../i18n";
import { roleModel, useRoles } from "../../roles";
import { openSettings } from "../../route";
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

/** The kinds a hand is made up with, in this order. */
const FIRST_KINDS: Agent[] = ["claude", "codex", "pi", "dsh"];

/** The fewest cards a hand has, as far as the agents detected go. */
const LEAST = 3;

/** The cards: the roles kept; fewer than LEAST, a card for each kind detected that no role runs,
 *  till there are LEAST. */
function useCards(): Card[] {
  const roles = useRoles();
  const info = useQuery(agentsQ).data;
  const out: Card[] = roles.map((r) => ({ key: `role:${r.id}`, name: r.name, agent: r.agent, avatar: r.avatar, role: r, body: { role: r.id } }));
  const has = new Set((info ?? []).filter((a) => !a.missing).map((a) => a.agent));
  const run = new Set(roles.map((r) => r.agent));
  for (const k of FIRST_KINDS) {
    if (out.length >= LEAST) break;
    if (has.has(k) && !run.has(k)) out.push({ key: `kind:${k}`, name: (info ?? []).find((a) => a.agent === k)?.name || agentName(k), agent: k, body: { agent: k } });
  }
  return out;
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
  // The card last pointed at or pressed: the + card's foot is it, small, to edit (kumo, 2026-12-07).
  const [near, setNear] = useState<Card | null>(null);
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
  const cw = phone ? 120 : 152;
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
      className={cn("pointer-events-none absolute inset-x-0 top-0 z-1 flex flex-col items-center justify-center pb-[2vh] transition-opacity duration-(--dur-3) ease-(--ease-out)", !show && "opacity-0")}
      style={{ bottom }}
    >
      {/* Only the I and the r in the page's ink (kumo, 2026-12-07: in every language as written). */}
      <p className={cn("m-0 px-4 text-center tracking-[0.01em] text-ink-4", phone ? "mb-2 text-[calc(19px*var(--s))]" : "mb-10 text-[calc(26px*var(--s))]")}>
        <b className="font-bold text-ink">I</b>nvite any harness, <b className="font-bold text-ink">r</b>un anywhere.
      </p>
      <div className={cn("pointer-events-auto flex w-full items-end", phone ? "no-bar justify-start gap-2 overflow-x-auto px-4 pt-7 pb-6" : "justify-center pt-9 pb-8")} style={{ minHeight: phone ? 230 : 290 }}>
        {cards.map((c, i) => (
          <CardKey key={c.key} c={c} hue={hues.get(c.key) ?? 250} on={picked.some((x) => x.key === c.key)} style={at(i)} phone={phone} near={() => setNear(c)} press={() => show && (setNear(c), toggle(channel, c))} />
        ))}
        <MoreCard style={at(n)} phone={phone} channel={channel} near={near && cards.some((c) => c.key === near.key) ? near : null} hue={near ? (hues.get(near.key) ?? 250) : 250} />
      </div>
    </div>
  );
}

/** The tilt and drop a card has in the fan, raised a little more as it is pointed at or picked. */
const FANNED = "[transform:rotate(var(--r,0deg))_translateY(calc(var(--y,0px)-var(--lift,0px)))] transition-[transform,box-shadow,color] duration-(--dur-2) ease-(--ease-out)";

/** A role's card (or a kind's): face, name, what runs it, its persona's first line, on the paper
 *  under a band of its colour. Picked: the band deepens (its colour whole, gone over to it as an
 *  animation, no gradient once there), raised a little, ticked; the rest as it was (kumo,
 *  2026-12-07). */
function CardKey({ c, hue, on, style, phone, near, press }: { c: Card; hue: number; on: boolean; style: CSSProperties; phone: boolean; near: () => void; press: () => void }) {
  const models = useQuery(choicesQ(c.agent, HERE)).data;
  // What runs it, a line each: the agent, its model; no "·" between (kumo, 2026-12-07).
  const model = c.role ? roleModel(c.role, models?.models) : (draftDefault(models).def?.name ?? "");
  const intro = c.role?.persona?.split("\n").find((l) => l.trim())?.replace(/^#+\s*/, "") ?? "";
  // Mixed in sRGB: in OKLCH the paper's hue (0) would pull the wash toward red.
  const tint = `oklch(0.62 0.14 ${hue})`;
  return (
    <button
      type="button"
      aria-pressed={on}
      onPointerEnter={near}
      onFocus={near}
      onClick={press}
      style={style}
      className={cn(
        "relative flex shrink-0 flex-col overflow-hidden rounded-[16px] bg-paper p-3.5 text-left text-ink outline-none select-none focus-visible:ring-2 focus-visible:ring-ink/30",
        phone ? "h-42 w-30" : "h-52 w-38",
        FANNED,
        on ? "z-3 shadow-[0_12px_26px_rgba(0,0,0,0.22),0_0_0_0.5px_var(--edge)] [--lift:16px]" : "shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)] [--lift:0px] hover:z-2 hover:[--lift:8px]",
      )}
    >
      <span aria-hidden className="absolute inset-x-0 top-0 h-[42%] transition-[background-color] duration-(--dur-3) ease-(--ease-out)" style={{ backgroundColor: on ? tint : `color-mix(in srgb, ${tint} 22%, var(--paper))` }} />
      <span className={cn("absolute top-3 right-3 grid size-5 place-items-center rounded-full bg-[#fff] text-[#111] transition-opacity duration-(--dur-2)", on ? "opacity-100" : "opacity-0")}>
        <Check size={12} strokeWidth={3} />
      </span>
      <span className={cn("relative mb-auto grid place-items-center overflow-hidden rounded-full bg-paper text-ink shadow-[0_0_0_0.5px_var(--edge)]", phone ? "size-12" : "size-14")}>
        {c.avatar ? <img src={c.avatar} alt="" draggable={false} className="size-full object-cover" /> : <Logo agent={c.agent} size={phone ? 26 : 30} />}
      </span>
      <span className="relative block truncate text-[15px] leading-5 font-semibold">{c.name}</span>
      <small className="relative mt-0.5 flex min-w-0 items-center gap-1 text-[11.5px] leading-4 text-ink-3">
        <Logo agent={c.agent} size={11} className="shrink-0" />
        <span className="truncate">{agentName(c.agent)}</span>
      </small>
      <small className="relative block min-h-4 truncate text-[11.5px] leading-4 text-ink-3">{model}</small>
      <small className="relative mt-1 block min-h-4 truncate text-[11px] leading-4 text-ink-4">{intro}</small>
    </button>
  );
}

/** The last card: most of it the + panel's key (as the bar's +), washed in the green of an agent
 *  at work; its foot the roles' page: 编辑角色卡, or, once a card was pointed at or pressed, that
 *  card small (its face and name in its colour), to edit (kumo, 2026-12-07). */
function MoreCard({ style, phone, channel, near, hue }: { style: CSSProperties; phone: boolean; channel: string; near: Card | null; hue: number }) {
  return (
    <div style={style} className={cn("relative flex shrink-0 flex-col overflow-hidden rounded-[16px] bg-paper text-ink-3 shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)]", phone ? "h-42 w-30" : "h-52 w-38", FANNED)}>
      <button type="button" aria-label={t("hand.add")} onClick={() => pressAdd(channel)} className="g-press grid flex-1 place-items-center bg-[color-mix(in_srgb,var(--run)_16%,var(--paper))] text-[color-mix(in_srgb,var(--run)_80%,var(--ink))] outline-none transition-[background-color] duration-(--dur-2) hover:bg-[color-mix(in_srgb,var(--run)_26%,var(--paper))]">
        <Plus size={phone ? 44 : 56} strokeWidth={1.2} />
      </button>
      <button type="button" aria-label={t("hand.edit")} onClick={() => openSettings("roles")} className="g-press relative h-11 shrink-0 border-t border-edge text-[12px] whitespace-nowrap outline-none hover:text-ink">
        <span className={cn("absolute inset-0 grid place-items-center transition-opacity duration-(--dur-2)", near ? "opacity-0" : "opacity-100")}>{t("hand.edit")}</span>
        <span className={cn("absolute inset-1.5 flex items-center gap-1.5 overflow-hidden rounded-[9px] px-1.5 text-ink transition-[opacity,background-color] duration-(--dur-2)", near ? "opacity-100" : "opacity-0")} style={{ backgroundColor: `color-mix(in srgb, oklch(0.62 0.14 ${hue}) 22%, var(--paper))` }}>
          {near && (
            <>
              <span className="grid size-5 shrink-0 place-items-center overflow-hidden rounded-full bg-paper shadow-[0_0_0_0.5px_var(--edge)]">
                {near.avatar ? <img src={near.avatar} alt="" draggable={false} className="size-full object-cover" /> : <Logo agent={near.agent} size={11} />}
              </span>
              <span className="min-w-0 flex-1 truncate text-left text-[11.5px] font-semibold">{near.name}</span>
              <Pencil size={11} className="shrink-0 text-ink-3" />
            </>
          )}
        </span>
      </button>
    </div>
  );
}
