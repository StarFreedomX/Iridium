// The empty channel's hand of cards (kumo, 2026-12-07; docs/前端设计规范.md "空频道"): with no
// agent in it and nothing said, one line over a hand of this Iridium's roles (roles.tsx), fanned
// out (fanOf), on a strip that scrolls sideways where it does not fit (a phone's, a narrow pane's;
// a phone's sways slowly at rest). A card pressed is picked: raised a little where it lies, drawn
// in its full colour, ticked; several may be. The one pressed last comes to the front, lifted out
// of the hand first and over the rest only once clear of them, then settled in front (liftStep);
// it goes back the same way. The
// composer's send takes them (takePicks): with words, one message.create that brings them in first
// (docs/satori.md "_data.members"); with none, each invited as the + panel does (inviteOnly). The
// last card is the + panel's (its top, pressAdd) and the roles' page (its foot: the card last
// pointed at, or while any is picked the one picked last). The cards (kumo, 2026-12-07): the
// roles, the one this person used last first (Role.used, their own), then one for each kind of
// agent detected, the one they started last first, its default model, laid out only, kept
// nowhere; at most eight (five on a phone), the rest in the + panel. Fewer than three: a kind
// shown again with another model till there are three (handOf). Each says its model and the
// effort it starts at.
// A card's colour is its face's, else one its key gives (hues.ts spread), kept apart from the
// others'. Pressed with a pointer, the composer keeps the keys: Enter sends the cards picked.
import { useQuery } from "../../api/query";
import { Check, Pencil, Plus } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore, type CSSProperties } from "react";
import { api } from "../../api/client";
import type { Agent, AgentChoices, ChannelMembers, Model, NewMember, Role, Session } from "../../api/types.gen";
import { queryClient } from "../../api/client";
import { agentsQ, useMe } from "../../data";
import { useHueNumbers } from "../../hues";
import { t, useLang } from "../../i18n";
import { effortName, roleModel, rolesBoardAhead, useRoles } from "../../roles";
import { openRoles } from "../../rolesopen";
import { errText, toast } from "../../toast";
import { useList } from "../../store";
import { agentName, AGENTS, cn, fine, Logo, PHONE, useMedia } from "../../ui";
import { choicesQ, draftDefault, draftEffort, HERE, knownModel, pickedEffort } from "../choices";
import { pressAdd } from "./adding";
import { wakeOn } from "./invite";
import { joining } from "./joining";
import { memberError } from "./key";

/** A card: what it shows, and who it brings in (a role, or a kind with its default model or, model
 *  set, with that one: its name). */
export type Card = { key: string; name: string; agent: Agent; avatar?: string; role?: Role; model?: string; body: NewMember };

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

/** The fewest cards a hand has, as far as the agents and their models go. */
const LEAST = 3;
/** The most a hand has on a computer (kumo, 2026-12-07) and on a phone (kumo, 2026-12-08), the +
 *  card besides; the rest in the + panel. */
export const MOST = 8;
export const MOST_PHONE = 5;

export { knownModel };

/** When me last started a session of each kind (ms): those it opened (Session.opener), no
 *  channel, no subagent. Exported for its test. */
export function kindsUsed(list: readonly Session[] | undefined, me: string | undefined): Map<Agent, number> {
  const out = new Map<Agent, number>();
  if (!me) return out;
  for (const x of list ?? []) {
    if (x.opener !== me || x.channel || x.subagent) continue;
    const at = x.createdAt || x.updatedAt;
    if (at > (out.get(x.agent) ?? 0)) out.set(x.agent, at);
  }
  return out;
}

/** The models a kind may be shown again with, the likeliest first: those it ran or was given an
 *  effort for, then as its agent lists them (its newest, strongest first); not its default, nor
 *  one a role of it runs (taken: those values). */
function othersOf(asked: AgentChoices | undefined, taken: Set<string>): Model[] {
  if (!asked) return [];
  const def = draftDefault(asked).def;
  const find = (v: string) => asked.models.find((m) => m.value === v) ?? asked.models.find((m) => m.resolved === v);
  const used = [asked.ran ?? "", ...Object.keys(asked.picked ?? {})].map((v) => (v ? find(v) : undefined));
  const out: Model[] = [];
  for (const m of [...used, ...asked.models]) {
    if (!m || m === def || !knownModel(m.value) || taken.has(m.value) || out.includes(m)) continue;
    out.push(m);
  }
  return out;
}

/** The hand: the roles, the most recently used first, then a card for each kind detected (kinds,
 *  in the kinds' order; named by name); fewer than LEAST, a kind again with another of its models
 *  (othersOf; asked: a kind's choices), each kind in turn, till there are LEAST; at most most
 *  (MOST, a phone's MOST_PHONE). Exported for its test. */
export function handOf(roles: Role[], kinds: Agent[], asked: (k: Agent) => AgentChoices | undefined, name: (k: Agent) => string, most = MOST): Card[] {
  const recent = [...roles].sort((a, b) => (b.used ?? 0) - (a.used ?? 0));
  const out: Card[] = recent.map((r) => ({ key: `role:${r.id}`, name: r.name, agent: r.agent, avatar: r.avatar, role: r, body: { role: r.id } }));
  for (const k of kinds) out.push({ key: `kind:${k}`, name: name(k), agent: k, body: { agent: k } });
  const more = kinds.map((k) => othersOf(asked(k), new Set(roles.filter((r) => r.agent === k && r.model).map((r) => r.model!))));
  for (let i = 0; out.length < LEAST && more.some((m) => i < m.length); i++)
    kinds.forEach((k, n) => {
      const m = more[n]![i];
      if (m && out.length < LEAST) out.push({ key: `kind:${k}:${m.value}`, name: name(k), agent: k, model: m.name, body: { agent: k, model: m.value } });
    });
  return out.slice(0, most);
}

/** The cards (handOf), fewer on a phone: the kinds' choices asked for only while they may be wanted. */
function useCards(phone: boolean): Card[] {
  const roles = useRoles();
  const info = useQuery(agentsQ).data;
  // The kinds detected, the one this person started last first.
  const used = kindsUsed(useList(), useMe().data?.id);
  const kinds = AGENTS.filter((k) => (info ?? []).some((a) => a.agent === k && !a.missing)).sort((a, b) => (used.get(b) ?? 0) - (used.get(a) ?? 0));
  const few = roles.length + kinds.length < LEAST;
  // One query a kind, the kinds a fixed list: as many hooks at each draw.
  const asked = AGENTS.map((k) => useQuery({ ...choicesQ(k, HERE), enabled: few && kinds.includes(k) }).data);
  return handOf(roles, kinds, (k) => (few ? asked[AGENTS.indexOf(k)] : undefined), (k) => (info ?? []).find((a) => a.agent === k)?.name || agentName(k), phone ? MOST_PHONE : MOST);
}

/** The fan of all cards (the + card the last), cw wide each, on a strip at least w wide (kumo,
 *  2026-12-08: the phone's as the computer's): as far apart as fits, a card less its edge at most
 *  and 45% of one at least (more: a strip wider than the pane, scrolled); each turned and dropped
 *  by how far it is from the middle. track, the strip's width; rest, where it is scrolled to at
 *  rest, the fan centred; slot(i): x its left, r its turn, y its drop. Exported for its test. */
export function fanOf(all: number, w: number, cw: number) {
  const pad = 24;
  const n = Math.max(1, all - 1);
  const pitch = all > 1 ? Math.min(cw - 16, Math.max(cw * 0.45, (w - 2 * pad - cw) / n)) : 0;
  const turn = Math.min(5, 36 / n);
  const span = pitch * (all - 1) + cw;
  const track = Math.max(w, span + 2 * pad);
  const x0 = (track - span) / 2;
  const mid = (all - 1) / 2;
  const slot = (i: number) => ({ x: x0 + i * pitch, r: (i - mid) * turn, y: (i - mid) ** 2 * turn * 0.8 });
  return { track, rest: (track - w) / 2, slot };
}

/** The card in front and the one on its way (kumo, 2026-12-08: none jumping over the others as it
 *  slides): front, the one in front (over all, raised a little, upright, its neighbours a little
 *  aside); up, one lifted straight out of the hand above its place, at its own turn; top, it over
 *  all while up. */
export type Lift = { front: string | null; up: string | null; top: boolean };
export const LIFT_REST: Lift = { front: null, up: null, top: false };

/** The next step toward target in front, each taken once the last has moved (null: there). One
 *  comes up out of the hand under the rest, goes over them once clear, and comes down in front;
 *  one in front goes up over the rest, under them once clear, and down into its place: the one
 *  coming the while it goes down, so they pass in the air in the hand's order. Exported for its
 *  test. */
export function liftStep(s: Lift, target: string | null): Lift | null {
  if (s.up !== null) {
    // Up and clear: over all if it is the one wanted, under the rest again if not.
    if (s.up === target) return { front: target, up: null, top: false };
    return { front: null, up: target, top: false };
  }
  if (s.front === target) return null;
  if (s.front !== null) return { front: null, up: s.front, top: true };
  return { front: null, up: target, top: false };
}

/** How long one step of the lift takes: motion.css --dur-4, a card's transition in the hand. */
const LIFT_MS = 280;

/** The hand, over the composer (bottom: its height), while show; it fades as it goes. */
export function Hand({ channel, show: blank, bottom }: { channel: string; show: boolean; bottom: number }) {
  useLang();
  const phone = useMedia(PHONE);
  const cards = useCards(phone);
  const picked = usePicks(channel);
  const dealtHere = useDealt(channel);
  const show = blank && !dealtHere;
  const [there, setThere] = useState(show);
  if (show && !there) setThere(true);
  const hues = useHueNumbers(cards.map((c) => [c.key, c.avatar]));
  // The card last pointed at or pressed: the + card's foot is it, small, to edit; while any is
  // picked, the one picked last, whatever is pointed at (kumo, 2026-12-07).
  const [pointed, setNear] = useState<Card | null>(null);
  const near = picked.length ? picked[picked.length - 1]! : pointed;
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
  // The card pressed last, in front while it is picked; none (a tap on no card, it unpicked): the
  // fan at rest, which it always comes back to.
  const [focus, setFocus] = useState<string | null>(null);
  const target = focus !== null && picked.some((x) => x.key === focus) ? focus : null;
  const cw = phone ? 120 : 152;
  const ch = phone ? 168 : 208;
  const fan = fanOf(cards.length + 1, w, cw);
  // Toward target a step at a time (liftStep), each once the last has moved.
  const [lift, setLift] = useState<Lift>(LIFT_REST);
  const [tick, setTick] = useState(0);
  const timer = useRef(0);
  useEffect(() => {
    if (timer.current) return;
    const next = liftStep(lift, target);
    if (!next) return;
    setLift(next);
    timer.current = window.setTimeout(() => ((timer.current = 0), setTick((n) => n + 1)), LIFT_MS);
  }, [lift, target, tick]);
  useEffect(() => () => clearTimeout(timer.current), []);
  // Scrolled to bring the card in front toward the middle, or back to the rest's place; at first
  // and as the width changes, there at once.
  const strip = useRef<HTMLDivElement>(null);
  const ti = target === null ? -1 : cards.findIndex((c) => c.key === target);
  const to = ti < 0 ? fan.rest : Math.max(0, Math.min(fan.track - w, fan.slot(ti).x + cw / 2 - w / 2));
  const first = useRef(true);
  useLayoutEffect(() => {
    const el = strip.current;
    if (!el || !w) return;
    el.scrollTo({ left: to, behavior: first.current ? "instant" : "smooth" });
    first.current = false;
  }, [to, w, there]);
  if (!there) return null;
  const n = cards.length; // the + card is the n-th
  // How high one is lifted: clear of the hand, its foot over the others' heads. How far the
  // ends hang below the middle (their drop and their turned corner): room kept under them.
  const rise = ch + 16;
  const low = Math.max(0, ...Array.from({ length: n + 1 }, (_, i) => fan.slot(i)).map((p) => p.y + (cw / 2) * Math.sin((Math.abs(p.r) * Math.PI) / 180)));
  const foot = (phone ? 12 : 20) + low;
  const ci = [lift.front, lift.up].map((k) => (k === null ? -1 : cards.findIndex((c) => c.key === k))).find((i) => i >= 0) ?? -1;
  const at = (i: number): CSSProperties => {
    const p = fan.slot(i);
    const key = cards[i]?.key;
    let x = p.x, r = p.r, y = p.y, k = 1, z = i + 1;
    // Its neighbours a little aside of the one in front, or on its way.
    if (ci >= 0 && i !== ci) x += (i < ci ? -1 : 1) * cw * 0.08;
    if (key !== undefined && key === lift.front) (r = p.r * 0.15), (y = -10), (k = 1.02), (z = n + 3);
    else if (key !== undefined && key === lift.up) (y = p.y - rise), (k = 1.04), (z = lift.top ? n + 3 : z);
    return { position: "absolute", left: 0, bottom: foot, zIndex: z, "--x": `${x}px`, "--r": `${r}deg`, "--y": `${y}px`, "--k": k } as CSSProperties;
  };
  const still = lift.front === null && lift.up === null;
  return (
    <div
      ref={box}
      onTransitionEnd={(e) => e.target === e.currentTarget && !show && setThere(false)}
      className={cn("pointer-events-none absolute inset-x-0 top-0 z-1 flex flex-col items-center justify-center transition-opacity duration-(--dur-3) ease-(--ease-out)", phone ? "pt-[16vh]" : "pb-[2vh]", !show && "opacity-0")}
      style={{ bottom }}
    >
      {/* Only the I and the r in the page's ink (kumo, 2026-12-07: in every language as written). */}
      <p className={cn("m-0 px-4 text-center tracking-[0.01em] text-ink-4", phone ? "mb-2 text-[calc(19px*var(--s))]" : "mb-10 text-[calc(26px*var(--s))]")}>
        <b className="font-bold text-ink">I</b>nvite any harness, <b className="font-bold text-ink">r</b>un anywhere.
      </p>
      {/* A strip that scrolls sideways where the fan does not fit (a finger's momentum, a mouse's
          wheel), as high as a card lifted out of the hand above it; a phone's fan sways slowly at
          rest (motion.css g-drift). A tap on no card: the fan at rest again. */}
      <div
        ref={strip}
        className="no-bar pointer-events-auto w-full overflow-x-auto overflow-y-hidden overscroll-x-contain"
        style={{ height: ch + foot + (phone ? 40 : 60) + rise, marginTop: -rise }}
        onWheel={(e) => fan.track > w && Math.abs(e.deltaY) > Math.abs(e.deltaX) && e.currentTarget.scrollBy({ left: e.deltaY })}
        onClick={(e) => (e.target === e.currentTarget || e.target === e.currentTarget.firstChild) && setFocus(null)}
      >
        <div className={cn("relative h-full", phone && "g-drift")} style={{ width: fan.track, "--drift-amp": still ? "6px" : "0px" } as CSSProperties}>
          {cards.map((c, i) => (
            <CardKey key={c.key} c={c} hue={hues.get(c.key) ?? 250} on={picked.some((x) => x.key === c.key)} style={at(i)} phone={phone} near={() => setNear(c)} press={(as, pointer) => show && (setNear(c), setFocus(c.key), toggle(channel, as), pointer && keysToComposer(channel))} />
          ))}
          <MoreCard style={at(n)} phone={phone} channel={channel} near={near && cards.some((c) => c.key === near.key) ? near : null} hue={near ? (hues.get(near.key) ?? 250) : 250} />
        </div>
      </div>
    </div>
  );
}

/** After a pointer's press on a card (computer): the keys the composer's of channel ch if they
 *  were nowhere, so Enter sends the cards picked. */
function keysToComposer(ch: string) {
  if (!fine() || (document.activeElement && document.activeElement !== document.body)) return;
  document.querySelector<HTMLElement>(`[data-keep="composer:${CSS.escape(ch)}"]`)?.focus({ preventScroll: true });
}

/** A card's place along the fan, its turn, its drop (or rise), raised a little more as it is
 *  pointed at or picked, and its scale; gliding there a long way's time (LIFT_MS) on a spring. */
const FANNED = "[transform:translateX(var(--x,0px))_rotate(var(--r,0deg))_translateY(calc(var(--y,0px)-var(--lift,0px)))_scale(var(--k,1))] transition-[transform,box-shadow,color] duration-(--dur-4) ease-(--ease-spring)";

/** A role's card (or a kind's): face, name, what runs it, its persona's first line, on the paper
 *  under a band of its colour. Picked: the band deepens (its colour whole, gone over to it as an
 *  animation, no gradient once there), raised a little, ticked; the rest as it was (kumo,
 *  2026-12-07). */
function CardKey({ c, hue, on, style, phone, near, press }: { c: Card; hue: number; on: boolean; style: CSSProperties; phone: boolean; near: () => void; press: (as: Card, pointer: boolean) => void }) {
  const models = useQuery(choicesQ(c.agent, HERE)).data;
  // What runs it, a line each: the agent, its model, its effort; no "·" between (kumo,
  // 2026-12-07). A model not known (pi's "unknown/unknown"): none said.
  const def = draftDefault(models).def;
  const value = c.role?.model ?? c.body.model ?? "";
  const model = c.role ? roleModel(c.role, models?.models) : (c.model ?? (def && knownModel(def.value) ? def.name : ""));
  // The effort it starts at, as the + panel's: the level last picked for its model (a role keeps
  // none); none, the agent's own, not said.
  const effort = draftEffort(models, value, pickedEffort(models, value));
  const entry = value ? models?.models.find((m) => m.value === value || m.resolved === value) : def;
  const intro = c.role?.persona?.split("\n").find((l) => l.trim())?.replace(/^#+\s*/, "") ?? "";
  // Mixed in sRGB: in OKLCH the paper's hue (0) would pull the wash toward red.
  const tint = `oklch(0.62 0.14 ${hue})`;
  return (
    <button
      type="button"
      aria-pressed={on}
      onPointerEnter={near}
      onFocus={near}
      // A pointer's press leaves the keys where they were (the composer: Enter sends the cards),
      // and gives them to the composer if they were nowhere; a key's (Space, Enter) picks.
      onMouseDown={(e) => fine() && e.preventDefault()}
      onClick={(e) => press(effort ? { ...c, body: { ...c.body, effort } } : c, e.detail > 0)}
      style={style}
      className={cn(
        "relative flex shrink-0 flex-col overflow-hidden rounded-[16px] bg-paper p-3.5 text-left text-ink outline-none select-none focus-visible:ring-2 focus-visible:ring-ink/30",
        phone ? "h-42 w-30" : "h-52 w-38",
        FANNED,
        // Picked, raised where it lies, under the next as before: never over a name (kumo, 2026-12-08).
        on ? "shadow-[0_12px_26px_rgba(0,0,0,0.22),0_0_0_0.5px_var(--edge)] [--lift:16px]" : "shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)] [--lift:0px] hover:[--lift:8px]",
      )}
    >
      {/* The band ends above the name: the face may cross its edge, the words never (kumo, 2026-12-08). */}
      <span aria-hidden className={cn("absolute inset-x-0 top-0 transition-[background-color] duration-(--dur-3) ease-(--ease-out)", phone ? "h-13.5" : "h-[42%]")} style={{ backgroundColor: on ? tint : `color-mix(in srgb, ${tint} 22%, var(--paper))` }} />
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
      <small className="relative block min-h-4 truncate text-[11.5px] leading-4 text-ink-3">{model && knownModel(model) ? model : ""}</small>
      <small className="relative block min-h-4 truncate text-[11.5px] leading-4 text-ink-3">{effort ? `${t("composer.effort")} ${effortName(effort, entry)}` : ""}</small>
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
      <button type="button" aria-label={t("hand.edit")} onPointerEnter={rolesBoardAhead} onPointerDown={rolesBoardAhead} onFocus={rolesBoardAhead} onClick={() => openRoles(near?.role?.id)} className="g-press relative h-11 shrink-0 border-t border-edge text-[12px] whitespace-nowrap outline-none hover:text-ink">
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
