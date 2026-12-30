// Each placed agent owns its launch draft.
import { Popover } from "@base-ui/react/popover";
import { ColorDots } from "../../colors";
import { Menu } from "@base-ui/react/menu";
import { Choose } from "../../choose";
import { MenuItems } from "../../sidebar";
import { useQueryClient } from "@tanstack/react-query";
import { useQueries, useQuery } from "../../api/query";
import { ChevronLeft, Plus, PanelRightClose, Layers, Minus, RefreshCw, ChevronRight, EyeOff } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState, type PointerEvent } from "react";
import { api, queryClient } from "../../api/client";
import type { Agent, AgentChoices, ChannelMembers, Model, NewMember } from "../../api/types.gen";
import { agentsAt, canUseHost, manages, useAppsAt, useMe } from "../../data";
import { isAgent } from "../../who";
import { isFar } from "../../node";
import { enqueueColorPreview, handColor, handColors, setHandColor } from "../../agentcolor";
import { withHandNames, enqueueNamePreview, handName, setHandNick } from "../../namepreview";
import { Marked, colorVar } from "../../marked";
import { BRAND, cardTint } from "../../hues";
import { t, useLang } from "../../i18n";
import { useChannelTemplates, useChannelAppearances, findCard, recentKindsQ } from "../../libraries";
import { openRoles } from "../../rolesopen";
import { errText, toast } from "../../toast";
import { useCarried } from "../../store";
import { agentName, cn, Logo, fine, PopSurface, MenuPortal, useLongPress, useMenuAt, usePointAnchor } from "../../ui";
import { autoIntendChoices, choicesQ, draftDefault, draftEffort, knownModel, notePicked, pickedEffort, rememberedModel } from "../choices";
import { levelName } from "../effort";
import { CardEffortLine, CardQuotaBars, presetName, startKeys, nextPick, featKeys } from "../meters";
import { type PickedDir, addingAt, pressAdd } from "./adding";
import { availableAgents } from "../../agentkinds";
import { AgentLocationRow, farAt, wakeOn } from "./invite";
import { joining } from "./joining";
import { patchPick, setFocusPick, placeCard, removeCard, moveCard, undeal, useDealt, useFocusPick, usePicks } from "./picks";
import { CardChoices } from "./cardchoices";
import { validNick } from "./lib";
import { nodeArg } from "../../places";

export type Card = { key: string; name: string; agent: Agent; avatar?: string; nodeName?: string; model?: Model; levels: string[]; body: NewMember };
type Source = Card & { choices?: AgentChoices; used: number };

const membersIn = (channel: string) => queryClient.getQueryData<ChannelMembers>(["members", channel]);
const hasAgent = (ms?: ChannelMembers) => ms?.members.some((m) => m.session || isAgent(m.member));

function firstWake(ms?: ChannelMembers) {
  if (hasAgent(ms)) return [];
  return ms?.me ? wakeOn("self", ms.me) : undefined;
}

// Send an explicit tag instead of its hidden preview, on both invitation paths.
function cardsForSend(cards: Card[]) {
  return withHandNames(cards).map((c) => {
    if (!c.body.color) return c;
    const { previewColor, ...body } = c.body;
    return { ...c, body };
  });
}

export function membersOf(channel: string, cards: Card[]): NewMember[] {
  const on = firstWake(membersIn(channel));
  return cardsForSend(cards).map((c, i) => ({ ...c.body, on: i === 0 ? on : [] }));
}

/** Queue every joining line immediately. Decide who wakes on plain speech only
 *  when each invitation starts, after the preceding one succeeded or failed. */
export async function inviteOnly(ch: string, cards: Card[]) {
  let joined = false;
  const refused: { name: string; reason: string }[] = [];
  let chain: Promise<unknown> = Promise.resolve();
  for (const c of cardsForSend(cards)) {
    const name = handName(c);
    const p = chain.then(async () => {
      const on = joined ? [] : firstWake(membersIn(ch));
      try {
        const ms = await api.addMember(ch, { ...c.body, on, greet: true });
        joined = true;
        queryClient.setQueryData(["members", ch], ms);
        void queryClient.invalidateQueries({ queryKey: ["modeluses"] });
        return "";
      } catch (e) {
        refused.push({ name, reason: errText(e) });
        return null;
      }
    });
    chain = p;
    joining(ch, name, p);
  }
  await chain;
  if (!refused.length) return;
  const empty = !joined && !hasAgent(membersIn(ch));
  if (empty) undeal(ch, cards);
  const names = refused.map((x) => x.name).join(t("channel.event.sep"));
  toast(t(empty ? "channel.inviteFailed" : "channel.reinvite", { names }), {
    error: true,
    description: [...new Set(refused.map((x) => x.reason))].join("\n"),
  });
}

/** Keep the joining lines until the send settles. The composer owns recovery. */
export async function sentWith<T>(ch: string, cards: Card[], sent: Promise<T>) {
  for (const c of cards)
    joining(
      ch,
      handName(c),
      sent.then(
        () => "",
        () => null,
      ),
    );
  const result = await sent;
  void queryClient.invalidateQueries({ queryKey: ["members", ch] });
  void queryClient.invalidateQueries({ queryKey: ["modeluses"] });
  return result;
}

/** Wheel geometry for a card centered at cx when the viewport center is at vx along a large
 *  fan-shaped wheel of radius R: returns live tilt angle (deg) and circular-arc drop (px). */
export function wheelArc(cx: number, vx: number, radius: number, maxDeg = 12) {
  const dx = cx - vx;
  const r = Math.max(-maxDeg, Math.min(maxDeg, (dx / radius) * (180 / Math.PI)));
  const rad = (r * Math.PI) / 180;
  const y = radius * (1 - Math.cos(rad));
  return { r, y };
}

/** The fan-wheel layout of all cards (the + card last), cw wide each, in a viewport w wide
 *  (kumo, 2026-12-13): keeps at least 86% of each card uncovered (> 80% visible area even with
 *  tilt). When all cards fit in w, centers the fan; when they overflow, starts from the left
 *  (rest = 0) so the extra cards curve off the right edge and rotate upright into center as the
 *  user scrolls horizontally. Exported for its test. */
export function fanOf(all: number, w: number, cw: number) {
  const narrow = w < 520;
  const pad = narrow ? 20 : 32;
  const n = Math.max(1, all - 1);
  const minPitch = cw * 0.86;
  const maxPitch = cw * 0.94;
  const pitch = all > 1 ? Math.min(maxPitch, Math.max(minPitch, (w - 2 * pad - cw) / n)) : 0;
  const span = pitch * (all - 1) + cw;
  const overflow = span + 2 * pad > w;
  const track = Math.max(w, span + 2 * pad);
  const x0 = overflow ? pad : (track - span) / 2;
  const radius = Math.max(narrow ? 1100 : 1800, narrow ? w * 2.8 : w * 2.4);
  const maxDeg = narrow ? 11 : 12;
  const slot = (i: number, scrollLeft = 0) => {
    const x = x0 + i * pitch;
    const vx = overflow ? scrollLeft + w / 2 : track / 2;
    const { r, y } = wheelArc(x + cw / 2, vx, radius, maxDeg);
    return { x, r, y };
  };
  return { track, rest: 0, pitch, radius, maxDeg, overflow, slot };
}

function useSources(channel: string) {
  const qc = useQueryClient();
  const via = isFar(channel) ? channel : undefined;
  const me = useMe().data;
  const { data: info } = useQuery(agentsAt(channel));
  const { data: apps } = useAppsAt(channel);
  const full = canUseHost(me);
  const { kinds, farNodes, noAgents } = availableAgents(info, apps, full, !!via);
  const hosts = [{ id: "", name: apps?.ownName || t("term.local"), kinds }, ...farNodes.map(({ app, kinds }) => ({ id: app.id, name: app.name, kinds }))].filter((h) => h.kinds.length);
  const catalog = hosts.flatMap((h) => h.kinds.map((agent) => ({ h, agent, at: h.id ? farAt(h.id, agent, via) : { channel } })));
  const lists = useQueries({ queries: catalog.map(({ agent, at }) => choicesQ(agent, at)) });
  const revision = useCarried<number>("modeluses") ?? 0;
  const { data: recent } = useQuery({ ...recentKindsQ(via, revision), enabled: via ? full : manages(me) });
  const sig = catalog.map(({ agent, h }) => h.id + ":" + agent).join("|");
  useEffect(() => {
    for (const { agent, at } of catalog) autoIntendChoices(qc, agent, at);
  }, [qc, channel, sig]);
  const sources: Source[] = [];
  for (const [i, { h, agent, at }] of catalog.entries()) {
    const choices = lists[i]?.data;
    const saved = (recent ?? []).filter((x) => (x.node ?? "") === h.id && x.agent === agent);
    const preferred = draftDefault(choices, rememberedModel(agent, at)).def;
    const models: Model[] = (choices?.models ?? []).filter((m) => knownModel(m.value));
    if (preferred && !knownModel(preferred.value) && knownModel(preferred.resolved) && !models.some((m) => m.value === preferred.resolved)) {
      models.unshift({ ...preferred, value: preferred.resolved || "" });
    }
    for (const x of saved)
      if (!x.hidden && x.model && !models.some((m) => m.value === x.model || m.resolved === x.model) && !choices?.models.length)
        models.push({ value: x.model, name: x.model });
    if (!models.length) models.push({ ...preferred, value: "", name: preferred?.name || agentName(agent) });
    for (const model of models) {
      const use = saved.find((x) => (x.model || "") === model.value || (!!model.resolved && x.model === model.resolved));
      const levels = model.noEffort ? [] : (model.efforts ?? choices?.efforts ?? []);
      const effort = pickedEffort(choices, model.value) || draftEffort(choices, model.value, use?.effort ?? "");
      const key = JSON.stringify([h.id, agent, model.value]);
      sources.push({
        key,
        agent,
        choices,
        model,
        levels,
        avatar: model.avatar || use?.avatar,
        nodeName: h.name,
        name: model.name || agentName(agent),
        used: use?.hidden ? -1 : (use?.used ?? (model === preferred || model.value === preferred?.resolved || model.default ? 1 : 0)),
        body: {
          agent,
          ...(h.id ? { node: h.id } : {}),
          ...(model.value ? { model: model.value } : {}),
          ...(effort ? { effort } : {}),
          ...(use?.preset ? { preset: use.preset } : {}),
          ...(use?.attach ? { attach: use.attach } : {}),
        },
      });
    }
  }
  return { hosts, apps, noAgents, sources: sources.sort((a, b) => b.used - a.used) };
}

// Remember the touch layout across channels opened with the keyboard already up.
let lastRoom: { w: number; h: number } | undefined;

const typing = () => {
  const el = document.activeElement as HTMLElement | null;
  return (
    !!el &&
    (el.isContentEditable ||
      el.tagName === "TEXTAREA" ||
      (el.tagName === "INPUT" && !["button", "checkbox", "radio", "range", "submit"].includes((el as HTMLInputElement).type)))
  );
};

function useBox(hidden: boolean) {
  const el = useRef<HTMLDivElement>(null);
  const [size, set] = useState({ w: 800, h: 540 });
  useLayoutEffect(() => {
    const node = el.current;
    if (hidden || !node) return;
    let closing = 0;
    const read = () => {
      const { clientWidth: w, clientHeight: h } = node;
      if (!w || !h) return;
      const hold = !fine() && (typing() || closing !== 0);
      const room = hold && lastRoom?.w === w && lastRoom.h > h ? lastRoom : { w, h };
      if (!hold) lastRoom = room;
      set((prev) => (prev.w === room.w && prev.h === room.h ? prev : room));
    };
    // Blur precedes the keyboard's closing resize.
    const blur = () => {
      clearTimeout(closing);
      closing = window.setTimeout(() => {
        closing = 0;
        read();
      }, 1000);
    };
    const ro = new ResizeObserver(read);
    ro.observe(node);
    document.addEventListener("focusout", blur);
    read();
    return () => {
      ro.disconnect();
      document.removeEventListener("focusout", blur);
      clearTimeout(closing);
    };
  }, [hidden]);
  return { el, ...size };
}

function cardFace(card: Card, size: string, avatar?: string) {
  const url = avatar || card.avatar;
  return (
    <span className={cn(size, "relative grid shrink-0 place-items-center overflow-hidden rounded-full bg-paper ring-2 ring-paper shadow-md")}>
      {url ? <img alt="" draggable={false} className="size-full object-cover" src={url} /> : <Logo agent={card.agent} size={28} />}
    </span>
  );
}

function Strength({ card, set }: { card: Card; set: (level: string) => void }) {
  const level = card.body.effort ?? "";
  if (!card.levels.length && !level) return null;
  return (
    <div className="w-full min-w-0 px-2 pb-2" data-strength="">
      <CardEffortLine level={level} levels={card.levels} set={set} name={(v) => card.model?.effortNames?.[v] ?? levelName(v)} small />
    </div>
  );
}

type Drag = { key: string; origin: number; x: number; y: number; dx: number; dy: number; mode: "place" | "remove" | "sort" | "pending"; target: number };
const paper = "flex shrink-0 flex-col items-center rounded-2xl bg-paper text-center ring-1 ring-edge shadow-[0_5px_16px_rgba(0,0,0,.12)]";
const tiny = "g-press grid size-6 shrink-0 place-items-center rounded-full text-ink-3 hover:g-picked hover:text-ink";
let serial = 0;
function HandColor({ channel, card, cards }: { channel: string; card: Card; cards: readonly Card[] }) {
  const [open, setOpen] = useState(false);
  const color = handColor(card);
  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Popover.Trigger type="button" className={cn(tiny, "absolute top-1 right-1")} aria-label={t("color.tags")} title={t("color.tags")}>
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

export function LeadCard({ channel, card }: { channel: string; card: Card }) {
  const appearance = findCard(useChannelAppearances(channel, true), card.body.appearance, card.body.appearanceNode);
  const template = findCard(useChannelTemplates(channel, true), card.body.template, card.body.templateNode);
  const avatar = appearance?.avatar || template?.avatar || card.avatar;
  return (
    <div className="mx-3 mb-1 flex items-center gap-1.5 text-xs text-ink-3">
      <span aria-hidden>→</span>
      {avatar ? <img alt="" src={avatar} className="size-4 rounded-face object-cover" /> : <Logo size={14} agent={card.agent} />}
      <Marked key={card.key} color={handColor(card)}>
        {handName(card)}
      </Marked>
    </div>
  );
}

export function Hand({ channel, show, bottom }: { channel: string; show: boolean; bottom?: number }) {
  const dealt = useDealt(channel);
  if (!show || dealt) return null;
  return <Table key={channel} channel={channel} bottom={bottom} />;
}

function Table({ channel, bottom }: { channel: string; bottom?: number }) {
  const qc = useQueryClient();
  const { hosts, apps, noAgents, sources } = useSources(channel);
  const me = useMe().data;
  const lang = useLang();
  const [dirs, setDirs] = useState<Record<string, PickedDir>>({});
  const [menuAt, setMenuAt] = useMenuAt();
  const anchor = usePointAnchor(menuAt);
  const [menuCard, setMenuCard] = useState<Source>();
  const hideModel = async (c: Source) => {
    try {
      await api.deleteKindUse({ node: c.body.node, agent: c.agent, model: c.body.model });
      await qc.invalidateQueries({ queryKey: ["modeluses"] });
    } catch (e) {
      toast(errText(e), { error: true });
    }
  };
  const cards = usePicks(channel);
  const selected = useFocusPick(channel);
  const current = cards.find((c) => c.key === selected);
  const topIndex = current ? cards.indexOf(current) : cards.length - 1;
  const templates = useChannelTemplates(channel, true);
  const appearances = useChannelAppearances(channel, true);
  const hidden = noAgents && !cards.length;
  const { el, w, h } = useBox(hidden);
  const small = w < 640 || h < 432;
  const compact = h < 342;
  const width = compact ? 116 : small ? 132 : 158;
  const panel = !!current && w >= 740;
  const drawerW = Math.min(370, w * 0.4);
  const area = w - (panel ? drawerW : 0);
  const step = Math.min(width + 12, Math.max(42, (area - 38 - width) / Math.max(1, cards.length - 1)));
  const span = Math.max(0, (cards.length - 1) * step + width);
  const stack = useRef<HTMLDivElement>(null);
  const strip = useRef<HTMLDivElement>(null);
  const [scroll, scrollTo] = useState(0);
  const [node, setNode] = useState("*");
  const [kind, setKind] = useState<Agent>();
  const [overrides, override] = useState<Record<string, Partial<NewMember>>>({});
  const [drag, move] = useState<Drag>();
  const held = useRef<Drag | undefined>(undefined);
  const swiped = useRef(false);
  const [editing, edit] = useState("");
  const host = hosts.find((x) => x.id === node);
  const eligible = sources.filter((c) => (!host ? c.used >= 0 : (c.body.node ?? "") === node && (!kind || kind === c.agent)));
  const shown = host
    ? eligible
    : eligible.filter((c, i) => c.used > 1 || eligible.findIndex((x) => x.agent === c.agent && x.body.node === c.body.node) === i).slice(0, small ? 5 : 8);
  const display = shown.length ? shown : eligible.slice(0, 5);
  const fan = fanOf(display.length + 1, area, width);
  const picked = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (selected) {
      if (picked.current?.scrollIntoView) picked.current.scrollIntoView({ block: "nearest", inline: "nearest" });
    } else if (stack.current) stack.current.scrollLeft = stack.current.scrollWidth;
  }, [cards.length, selected]);
  useEffect(() => {
    strip.current?.scrollTo?.(0, 0);
    scrollTo(0);
  }, [node, kind]);
  const focus = (key: string) => setFocusPick(channel, key);
  const update = (card: Card, body: Partial<NewMember>) => patchPick(channel, card.key, body);
  const place = (source: Source) => {
    const at = addingAt(channel);
    const cwd = dirs[source.key]?.place ?? (source.body.node && at?.node === source.body.node ? nodeArg(source.body.node, at.cwd) : undefined);
    const { choices: _, used: __, ...c } = source;
    const key = "placed-" + ++serial;
    placeCard(channel, { ...c, key, body: { ...source.body, ...(cwd ? { cwd } : {}) } });
    enqueueNamePreview(channel, key);
    enqueueColorPreview(channel, key);
    focus("");
    keysToComposer(channel);
  };
  const down = (e: PointerEvent<HTMLElement>, key: string, index: number) => {
    if (e.button !== 0) return;
    e.currentTarget.setPointerCapture?.(e.pointerId);
    swiped.current = false;
    held.current = { key, origin: index, x: e.clientX, y: e.clientY, dx: 0, dy: 0, mode: "pending", target: index };
  };
  const dragTo = (e: PointerEvent<HTMLElement>) => {
    const d = held.current;
    if (!d) return;
    const x = e.clientX - d.x,
      y = e.clientY - d.y;
    if (d.mode === "pending") {
      if (d.origin < 0 && y < -10 && -y > Math.abs(x)) d.mode = "place";
      if (d.origin >= 0 && y > 10 && y > Math.abs(x)) d.mode = "remove";
      if (d.origin >= 0 && Math.abs(x) > 10 && Math.abs(x) >= Math.abs(y)) d.mode = "sort";
    }
    if (d.mode === "pending") return;
    swiped.current = true;
    d.dx = d.mode === "sort" ? x : 0;
    d.dy = d.mode === "remove" ? Math.max(0, y) : d.mode === "place" ? Math.min(0, y) : 0;
    if (d.mode === "sort") d.target = Math.max(0, Math.min(cards.length - 1, d.origin + Math.round(d.dx / step)));
    move({ ...d });
  };
  const cancel = () => {
    held.current = undefined;
    move(undefined);
  };
  const up = (e: PointerEvent<HTMLElement>, source?: Source) => {
    dragTo(e);
    const d = held.current;
    if (d?.mode === "sort") moveCard(channel, d.key, d.target);
    if (d?.mode === "remove" && d.dy > 42) removeCard(channel, d.key);
    if (source && d?.mode === "place" && d.dy < -28) place(source);
    cancel();
  };
  const canHide = !host && !isFar(channel) && canUseHost(me);
  const openMenu = (card: Source, point: { x: number; y: number }) => {
    cancel();
    setMenuCard(card);
    setMenuAt(point);
  };
  const press = useLongPress(
    (point) => {
      const source = display.find((x) => x.key === held.current?.key);
      if (source) openMenu(source, point);
    },
    { suppressTouchClick: true },
  );
  const gesture = (c: Card, index: number, source?: Source) => ({
    onPointerDown: (e: PointerEvent<HTMLButtonElement>) => down(e, c.key, index),
    onPointerMove: dragTo,
    onPointerCancel: cancel,
    onPointerUp: (e: PointerEvent<HTMLButtonElement>) => up(e, source),
    onClick: (e: React.MouseEvent) => {
      if (e.detail && swiped.current) {
        swiped.current = false;
        return;
      }
      if (source) place(source);
      else focus(selected === c.key ? "" : c.key);
    },
  });
  if (hidden) return null;

  // Expand the scrollport upward only while dragging, leaving its track in place.
  const lift = drag?.mode === "place" ? -drag.dy : 0;
  const faceSize = compact ? "size-8" : small ? "size-[42px]" : "size-[54px]";
  const dock = "calc(var(--phone-dock-bottom,0px) + var(--phone-dock-h,70px))";
  return (
    <div ref={el} data-hand-mode="compose" className="absolute inset-x-0 top-12 z-1 flex overflow-hidden text-ink" style={{ bottom: bottom ? `max(${bottom}px, ${dock})` : dock }}>
      <div className="no-bar flex min-w-0 flex-1 flex-col justify-center-safe overflow-y-auto" style={{ paddingTop: small ? 4 : 12 }}>
        {!cards.length && !compact && (
          <div className="mb-5 text-center text-xl font-medium tracking-tight text-ink-3 sm:text-2xl">
            <b className="text-ink">I</b>nvite any harness, <b className="text-ink">r</b>un anywhere.
          </div>
        )}
        {cards.length > 0 && (
          <div
            ref={stack}
            data-placed=""
            className="no-bar relative isolate min-h-0 shrink-0 overflow-x-auto overscroll-contain"
            style={{ height: compact ? 150 : small ? 197 : 232 }}
          >
            <div className="relative mx-auto h-full" style={{ width: span }}>
              {cards.map((c, i) => {
                const active = selected === c.key,
                  d = drag?.key === c.key ? drag : undefined;
                let slot = i;
                if (drag?.mode === "sort") {
                  if (i > drag.origin && i <= drag.target) slot--;
                  if (i < drag.origin && i >= drag.target) slot++;
                }
                const template = findCard(templates, c.body.template, c.body.templateNode);
                const avatar = findCard(appearances, c.body.appearance, c.body.appearanceNode)?.avatar || template?.avatar;
                const nick = c.body.nick || c.body.previewNick;
                const color = handColor(c);
                const folded = step < width - 8 && i !== topIndex && !d;
                const edge = i < topIndex ? "left" : "right";
                return (
                  <div
                    ref={active ? picked : undefined}
                    key={c.key}
                    data-placed-card={c.key}
                    className={cn(
                      paper,
                      "absolute top-4 bottom-4 justify-between overflow-hidden",
                      !d && "transition-transform duration-200",
                      active && "ring-2 ring-ink",
                    )}
                    style={{
                      width,
                      transform: `translate3d(${slot * step + (d?.dx ?? 0)}px,${(d?.dy ?? 0) - (active ? 6 : 0)}px,0)`,
                      zIndex: d ? cards.length + 1 : cards.length - Math.abs(i - topIndex),
                      opacity: d?.mode === "remove" ? Math.max(0.18, 1 - d.dy / 88) : 1,
                    }}
                  >
                    <button
                      type="button"
                      data-agent-pick=""
                      aria-label={handName(c)}
                      aria-pressed={active}
                      {...gesture(c, i)}
                      className="relative flex min-h-0 w-full flex-1 touch-none flex-col items-center justify-center gap-1 px-2 select-none"
                    >
                      <span
                        className={cn("absolute inset-x-0 top-0", folded ? "h-[35%]" : "h-[48%]")}
                        style={{ background: color ? colorVar(color) : cardTint(BRAND[c.agent] ?? 240), opacity: active ? 0.42 : color ? 0.22 : 0.17 }}
                      />
                      {folded ? (
                        <span className="absolute inset-y-0 flex flex-col items-center" style={{ [edge]: 0, width: step }}>
                          <span className="grid h-[35%] shrink-0 place-items-end pb-1">{cardFace(c, "size-8", avatar)}</span>
                          <span className="flex min-h-0 gap-0.5 pt-1.5 pb-2 text-start">
                            {nick && <b className="truncate text-xs leading-4 font-semibold [writing-mode:vertical-rl]">{nick}</b>}
                            <span className={cn("truncate [writing-mode:vertical-rl]", nick ? "text-[10px] leading-3 text-ink-3" : "text-xs font-semibold")}>
                              {c.name.replace(/^Claude\s+/i, "")}
                            </span>
                          </span>
                        </span>
                      ) : (
                        <>
                          {cardFace(c, faceSize, avatar)}
                          <span className="relative block max-w-full truncate text-xs text-ink-2">{c.name}</span>
                          {template && (
                            <b className="max-w-full truncate text-xs" title={template.persona}>
                              {template.name}
                            </b>
                          )}
                        </>
                      )}
                    </button>
                    {!folded && (
                      <>
                        <button
                          data-tool=""
                          type="button"
                          className={cn(tiny, "absolute top-1 left-1")}
                          aria-label={t("cards.remove")}
                          onClick={() => removeCard(channel, c.key)}
                        >
                          <Minus size={14} />
                        </button>
                        <HandColor channel={channel} card={c} cards={cards} />
                        <div className="flex w-full shrink-0 items-center justify-center px-2 pb-1">
                          {editing === c.key ? (
                            <input
                              autoFocus
                              aria-label={t("local.name")}
                              placeholder={c.body.previewNick || t("cards.autoName")}
                              defaultValue={c.body.nick ?? ""}
                              className="min-w-0 flex-1 border-b border-ink text-center text-sm outline-none"
                              onBlur={(e) => {
                                const v = e.target.value.trim();
                                if (!v || validNick(v)) setHandNick(channel, c.key, v);
                                else toast(t("channel.nickBad"), { error: true });
                                edit("");
                              }}
                              onKeyDown={(e) => {
                                if (e.key === "Enter") e.currentTarget.blur();
                                if (e.key === "Escape") {
                                  e.currentTarget.value = c.body.nick ?? "";
                                  e.currentTarget.blur();
                                }
                                e.stopPropagation();
                              }}
                            />
                          ) : (
                            <div className="relative flex h-6 min-w-0 max-w-full items-center justify-center px-5">
                              <button
                                type="button"
                                className={cn("h-6 min-w-0 truncate", nick ? "text-sm font-semibold" : "text-xs text-ink-3")}
                                title={t("hand.rename")}
                                onClick={() => edit(c.key)}
                              >
                                {nick ? (
                                  <Marked color={color} inline>
                                    {nick}
                                  </Marked>
                                ) : (
                                  t("cards.autoName")
                                )}
                              </button>
                              <button
                                type="button"
                                className={cn(tiny, "absolute right-0 size-5")}
                                title={t("hand.reroll")}
                                aria-label={t("hand.reroll")}
                                onClick={() => enqueueNamePreview(channel, c.key, true)}
                              >
                                <RefreshCw size={12} />
                              </button>
                            </div>
                          )}
                        </div>
                        <Strength card={c} set={(effort) => update(c, { effort })} />
                      </>
                    )}
                  </div>
                );
              })}
            </div>
          </div>
        )}
        <div
          ref={strip}
          data-model-strip=""
          onScroll={(e) => scrollTo(e.currentTarget.scrollLeft)}
          onWheel={(e) => {
            const a = e.currentTarget;
            if (a.scrollWidth > a.clientWidth && Math.abs(e.deltaY) > Math.abs(e.deltaX)) a.scrollLeft += e.deltaY;
          }}
          className="no-bar relative isolate min-h-0 shrink-0 overflow-x-auto overscroll-contain"
          style={{ height: (compact ? 155 : small ? 205 : 255) + lift, paddingTop: lift, marginTop: -lift, zIndex: lift ? 1 : undefined }}
        >
          <div className="relative h-full" style={{ width: fan.track }}>
            {display.map((s, i) => {
              const c = { ...s, body: { ...s.body, ...overrides[s.key] } };
              const slot = fan.slot(i, scroll);
              const preset = c.body.preset || c.choices?.presets?.default || "";
              const app = c.body.node ? apps?.apps.find((a) => a.id === c.body.node) : undefined;
              const keysFor = (p: string) => startKeys(c.choices?.attached, "effort", lang, c.body.attach ?? "", p, (id) => id);
              const { keys } = keysFor(preset);
              const { featKey } = featKeys(keys, () => set({ attach: nextPick(keys) }));
              const dy = drag?.key === c.key ? drag.dy : 0;
              const set = (part: Partial<NewMember>) => override((prev) => ({ ...prev, [c.key]: { ...prev[c.key], ...part } }));
              return (
                <div
                  key={c.key}
                  data-model-source=""
                  {...(canHide ? press : {})}
                  onContextMenu={
                    canHide
                      ? (e) => {
                          if (press.onContextMenu(e)) return;
                          e.preventDefault();
                          openMenu(c, { x: e.clientX, y: e.clientY });
                        }
                      : undefined
                  }
                  className={cn(paper, "absolute top-3 bottom-7 justify-between", dy ? "z-30" : "transition-transform hover:z-20")}
                  style={{ width, transform: `translate3d(${slot.x}px,${slot.y + dy}px,0) rotate(${slot.r}deg)` }}
                >
                  <button
                    type="button"
                    aria-label={`${c.name} · ${c.nodeName}`}
                    data-card-pick=""
                    {...gesture(c, -1, c)}
                    className="relative flex min-h-0 w-full flex-1 touch-pan-x flex-col items-center justify-center gap-1 overflow-hidden rounded-t-2xl px-2 select-none"
                  >
                    <span className="absolute inset-x-0 top-0 h-[35%]" style={{ background: cardTint(BRAND[c.agent] ?? 220), opacity: 0.23 }} />
                    {cardFace(c, faceSize)}
                    <b className="relative max-w-full truncate text-sm">{c.name}</b>
                  </button>
                  {!compact && (
                    <AgentLocationRow channel={channel} app={app} card={{ dir: dirs[c.key], set: (dir) => setDirs((prev) => ({ ...prev, [c.key]: dir })) }} />
                  )}
                  {!compact && c.choices?.presets?.presets?.length && c.choices.presets.presets.length > 1 ? (
                    <Choose
                      compact
                      className="max-w-[90%]"
                      label={t("composer.preset")}
                      value={preset}
                      onChange={(v) => set({ preset: v, ...(!keysFor(v).fits ? { attach: undefined } : {}) })}
                      options={c.choices.presets.presets.map((x) => ({ value: x.id, label: presetName(x.id, x) }))}
                    />
                  ) : null}
                  <div className="flex w-full min-w-0 items-center justify-center">
                    <Strength
                      card={c}
                      set={(effort) => {
                        set({ effort });
                        notePicked(qc, c.agent, c.model?.value ?? "", effort, c.choices);
                      }}
                    />
                    {featKey}
                  </div>
                  <CardQuotaBars
                    agent={c.agent}
                    using={[c.body.model, c.model?.resolved, c.model?.name]}
                    local={!isFar(channel)}
                    node={c.body.node}
                    picked={false}
                    phone={small}
                  />
                </div>
              );
            })}
            <button
              type="button"
              aria-label={t("channel.invite")}
              onClick={() => pressAdd(channel)}
              className={cn(paper, "g-press absolute top-3 bottom-7 justify-center text-ink-3")}
              style={{
                width,
                transform: `translate3d(${fan.slot(display.length, scroll).x}px,${fan.slot(display.length, scroll).y}px,0) rotate(${fan.slot(display.length, scroll).r}deg)`,
              }}
            >
              <Plus size={24} />
            </button>
          </div>
        </div>
        <div className="no-bar mx-auto flex max-w-full shrink-0 items-center gap-1 overflow-x-auto px-3 pb-1 text-xs">
          <button type="button" aria-label={t("settings.roles")} className={tiny} onClick={() => openRoles()}>
            <Layers size={16} />
          </button>
          {host ? (
            <>
              <button
                type="button"
                aria-label={t("cards.back")}
                className={tiny}
                onClick={() => {
                  setNode("*");
                  setKind(undefined);
                }}
              >
                <ChevronLeft size={16} />
              </button>
              <span className="shrink-0 font-medium">{host.name}</span>
              {host.kinds.map((k) => (
                <button
                  type="button"
                  key={k}
                  className={cn(tiny, "rounded-lg", kind === k && "g-picked text-ink")}
                  aria-label={agentName(k)}
                  aria-pressed={kind === k}
                  onClick={() => setKind(kind === k ? undefined : k)}
                >
                  <Logo agent={k} size={15} />
                </button>
              ))}
            </>
          ) : (
            hosts.map((x) => (
              <button
                type="button"
                key={x.id}
                className="g-press flex shrink-0 items-center gap-1 rounded-full px-3 py-1.5 text-ink-2 ring-1 ring-inset ring-edge hover:g-picked hover:text-ink"
                onClick={() => setNode(x.id)}
              >
                {x.name}
                <ChevronRight size={12} />
              </button>
            ))
          )}
        </div>
      </div>
      {menuCard && (
        <Menu.Root open={!!menuAt} onOpenChange={(open) => !open && setMenuAt(null)}>
          <MenuPortal>
            <Menu.Positioner anchor={anchor} side="bottom" align="start" sideOffset={4} collisionPadding={8} className="z-50">
              <MenuItems items={[{ icon: <EyeOff size={15} />, label: t("cards.hide"), run: () => void hideModel(menuCard) }]} label={menuCard.name} />
            </Menu.Positioner>
          </MenuPortal>
        </Menu.Root>
      )}
      {current && (
        <>
          {!panel && <button type="button" aria-label={t("cards.close")} className="absolute inset-0 z-50 bg-black/15" onClick={() => focus("")} />}
          <aside
            data-agent-drawer=""
            className={cn("g-slide flex min-h-0 flex-col gap-1 border-l border-edge bg-paper py-3 shadow-lg", !panel && "absolute inset-y-0 right-0 z-51")}
            style={{ width: panel ? drawerW : Math.min(w * 0.86, 350) }}
          >
            <header className="flex shrink-0 items-center gap-2 px-3 text-sm">
              <b className="min-w-0 flex-1 truncate">
                <Marked key={current.key} color={handColor(current)} inline>
                  {handName(current)}
                </Marked>
              </b>
              <button aria-label={t("cards.close")} type="button" className={tiny} onClick={() => focus("")}>
                <PanelRightClose size={16} />
              </button>
            </header>
            <CardChoices
              hand
              channel={channel}
              value={{
                template: current.body.template,
                templateNode: current.body.templateNode,
                appearance: current.body.appearance,
                appearanceNode: current.body.appearanceNode,
              }}
              change={(sel) => update(current, sel)}
            />
          </aside>
        </>
      )}
    </div>
  );
}
/** After a pointer's press on a card (computer): the keys the composer's of channel ch if they
 *  were nowhere, so Enter sends the cards picked. */
function keysToComposer(ch: string) {
  if (!fine() || (document.activeElement && document.activeElement !== document.body)) return;
  document.querySelector<HTMLElement>(`[data-keep="composer:${CSS.escape(ch)}"]`)?.focus({ preventScroll: true });
}
