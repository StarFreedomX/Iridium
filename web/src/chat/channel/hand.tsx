// Each placed agent owns its launch draft.
import { Menu } from "@base-ui/react/menu";
import { Choose } from "../../choose";
import { MenuItems } from "../../sidebar";
import { useQueryClient } from "@tanstack/react-query";
import { useQueries, useQuery } from "../../api/query";
import { ArrowLeft, Check, ChevronLeft, CircleSlash, EyeOff, FileText, Folder, Layers, Palette, Plus, Server } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState, type PointerEvent, type ReactNode } from "react";
import { api, queryClient } from "../../api/client";
import type { Agent, AgentChoices, ChannelMembers, Model, NewMember } from "../../api/types.gen";
import { agentsAt, canUseHost, manages, useAppsAt, useMe } from "../../data";
import { isAgent } from "../../who";
import { isFar } from "../../node";
import { enqueueColorPreview, handColor } from "../../agentcolor";
import { withHandNames, enqueueNamePreview, handName } from "../../namepreview";
import { Marked } from "../../marked";
import { BRAND, cardTint, seedHue } from "../../hues";
import { t, useLang } from "../../i18n";
import { useChannelTemplates, useChannelAppearances, findCard, recentKindsQ, rolesBoardAhead } from "../../libraries";
import { openRoles } from "../../rolesopen";
import { errText, toast } from "../../toast";
import { useCarried } from "../../store";
import { agentName, cn, Logo, fine, PeerFace, MenuPortal, useLongPress, useMenuAt, usePointAnchor } from "../../ui";
import { autoIntendChoices, choicesQ, draftDefault, draftEffort, knownModel, notePicked, pickedEffort, rememberedModel } from "../choices";
import { levelName } from "../effort";
import { CardEffortLine, CardQuotaBars, presetName, startKeys, nextPick, featKeys } from "../meters";
import { type PickedDir, addingAt, pressAdd } from "./adding";
import { availableAgents } from "../../agentkinds";
import { AgentLocationRow, farAt, wakeOn } from "./invite";
import { joining } from "./joining";
import { patchPick, setFocusPick, placeCard, removeCard, moveCard, undeal, useDealt, useFocusPick, usePicks } from "./picks";
import { useCardList, type Selection, type LibraryKind } from "./cardchoices";
import { HandMember } from "./handmember";
import { HandFan, handSize, useHandWheel } from "./handfan";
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

function useSources(channel: string) {
  const qc = useQueryClient();
  const via = isFar(channel) ? channel : undefined;
  const me = useMe().data;
  const { data: info } = useQuery(agentsAt(channel));
  const { data: apps } = useAppsAt(channel);
  const full = canUseHost(me);
  const { kinds, farNodes, noAgents } = availableAgents(info, apps, full, !!via);
  const hosts = [{ id: "", name: apps?.ownName || t("term.local"), kinds }, ...farNodes.map(({ app, kinds }) => ({ id: app.id, name: app.name, kinds }))].filter(
    (h) => h.kinds.length,
  );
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

type Drag = {
  key: string;
  origin: number;
  x: number;
  y: number;
  dx: number;
  dy: number;
  mode: "place" | "remove" | "sort" | "pan" | "pending";
  target: number;
  start: number;
  strip?: HTMLElement;
};
const paper =
  "group/hand relative flex h-full w-full shrink-0 flex-col items-start overflow-hidden rounded-2xl bg-paper text-left text-ink shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)] select-none has-[[data-card-pick]:focus-visible]:ring-2";
const tiny = "g-press grid size-7 shrink-0 place-items-center rounded-full text-ink-3 hover:g-picked hover:text-ink";
const tab =
  "g-press flex shrink-0 items-center gap-1 rounded-full px-2.5 py-1.5 font-medium hover:g-picked aria-pressed:g-picked aria-pressed:text-ink pointer-coarse:min-h-9";
let serial = 0;

function CardTop({
  small,
  title,
  tint,
  avatar,
  mark,
  count,
  children,
}: {
  small: boolean;
  title: string;
  tint: string;
  avatar?: string;
  mark: ReactNode;
  count: number;
  children: ReactNode;
}) {
  return (
    <>
      <span className="pointer-events-none absolute inset-x-0 top-0 h-[34%] opacity-25 transition-opacity group-hover/hand:opacity-35" style={{ background: tint }} />
      <span
        className={cn(
          "pointer-events-none relative grid shrink-0 place-items-center overflow-hidden rounded-full border-2 border-paper bg-paper ring-1 ring-edge",
          small ? "size-[42px]" : "size-16",
        )}
      >
        {avatar ? <img alt="" draggable={false} className="size-full object-cover" src={avatar} /> : mark}
      </span>
      {count > 0 && (
        <span
          className={cn(
            "pointer-events-none absolute grid place-items-center rounded-full bg-paper text-[11px] font-semibold shadow-sm",
            small ? "top-1.5 right-5 size-4" : "top-2.5 right-7 size-5",
          )}
        >
          {count === 1 ? <Check size={small ? 10 : 13} strokeWidth={2.8} /> : `×${count}`}
        </span>
      )}
      <b
        className={cn(
          "pointer-events-none relative line-clamp-2 w-full shrink-0 text-balance font-semibold wrap-anywhere",
          small ? "mt-1.5 text-[13px] leading-[14px]" : "mt-2 text-[16px] leading-[18px]",
        )}
      >
        {title}
      </b>
      {children}
    </>
  );
}

function NodeMark({ id, name, src }: { id: string; name: string; src?: string }) {
  return id ? <PeerFace id={id} name={name} src={src} size={15} /> : <Server size={14} className="shrink-0" />;
}

export function LeadCard({ channel, card }: { channel: string; card: Card }) {
  const avatar = findCard(useChannelAppearances(channel, true), card.body.appearance, card.body.appearanceNode)?.avatar || card.avatar;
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
  const templates = useChannelTemplates(channel, true);
  const appearances = useChannelAppearances(channel, true);
  const hidden = noAgents && !cards.length;
  const { el, w, h } = useBox(hidden);
  const size = handSize(w, h);
  const { small, stackHeight } = size;
  const compact = h < 342;
  const [view, setView] = useState<LibraryKind>("template");
  const [front, setFront] = useState("");
  const main = current ?? cards.find((c) => c.key === front) ?? cards.at(-1);
  const width = small ? 234 : 242;
  const folding = cards.length * (width + 12) > w - 20;
  const gap = folding ? 8 : 12;
  const step = folding ? Math.max(50, Math.min(82, Math.floor((w - 32 - width) / Math.max(1, cards.length - 1)))) : width + gap;
  const span = width + (cards.length - 1) * step;
  const stack = useRef<HTMLDivElement>(null);
  const leading = main ? cards.indexOf(main) : -1;
  useHandWheel(stack, !hidden && !!cards.length);
  useLayoutEffect(() => {
    const row = stack.current;
    if (!row || leading < 0 || row.scrollWidth <= row.clientWidth) return;
    row.scrollTo({ left: 14 + leading * step + (width - row.clientWidth) / 2, behavior: "instant" });
  }, [leading, step, span, width, w, hidden]);

  const [node, setNode] = useState("*");
  const [kind, setKind] = useState<Agent>();
  const [overrides, override] = useState<Record<string, Partial<NewMember>>>({});
  const [drag, move] = useState<Drag>();
  const held = useRef<Drag | undefined>(undefined);
  const swiped = useRef(false);
  const host = hosts.find((x) => x.id === node);
  const eligible = sources.filter((c) => (!host ? c.used >= 0 : (c.body.node ?? "") === node && (!kind || kind === c.agent)));
  const shown = host
    ? eligible
    : eligible.filter((c, i) => c.used > 1 || eligible.findIndex((x) => x.agent === c.agent && x.body.node === c.body.node) === i).slice(0, w < 640 ? 5 : 8);
  const display = shown.length ? shown : eligible.slice(0, 5);
  const focus = (key: string) => {
    if (key) setFront(key);
    setFocusPick(channel, key);
  };
  const openLibrary = (key: string, tab: LibraryKind) => {
    if (selected === key && tab === view) return focus("");
    setView(tab);
    focus(key);
  };
  const choose = (change: Selection) => {
    if (current) patchPick(channel, current.key, change);
  };
  const templateList = useCardList("template", current && view === "template" ? templates : [], current?.body ?? {}, choose, true);
  const appearanceList = useCardList("appearance", current && view === "appearance" ? appearances : [], current?.body ?? {}, choose, true);
  const library = current && (view === "template" ? templateList : appearanceList);
  useEffect(() => {
    if (!selected) return;
    const close = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !e.defaultPrevented && !document.querySelector("[data-overlay-keep]")) setFocusPick(channel, "");
    };
    window.addEventListener("keydown", close);
    return () => window.removeEventListener("keydown", close);
  }, [channel, selected]);
  const place = (source: Source) => {
    const at = addingAt(channel);
    const cwd = dirs[source.key]?.place ?? (source.body.node && at?.node === source.body.node ? nodeArg(source.body.node, at.cwd) : undefined);
    const { choices: _, used: __, ...c } = source;
    const key = "placed-" + ++serial;
    setFront(key);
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
    const strip = index < 0 && e.pointerType === "mouse" ? (e.currentTarget.closest<HTMLElement>("[data-model-strip]") ?? undefined) : undefined;
    const start = (index < 0 ? strip : stack.current)?.scrollLeft ?? 0;
    held.current = { key, origin: index, x: e.clientX, y: e.clientY, dx: 0, dy: 0, mode: "pending", target: index, start, strip };
  };
  const dragTo = (e: PointerEvent<HTMLElement>) => {
    const d = held.current;
    if (!d) return;
    const x = e.clientX - d.x,
      y = e.clientY - d.y;
    if (d.mode === "pending") {
      if (d.origin < 0 && y < -10 && -y > Math.abs(x)) d.mode = "place";
      if (d.origin >= 0 && y > 10 && y > Math.abs(x)) d.mode = "remove";
      if (Math.abs(x) > 10 && Math.abs(x) >= Math.abs(y)) {
        if (d.origin >= 0) d.mode = "sort";
        else if (d.strip) d.mode = "pan";
      }
    }
    if (d.mode === "pending") return;
    swiped.current = true;
    if (d.mode === "pan" && d.strip) {
      d.strip.scrollLeft = d.start - x;
      return;
    }
    d.dy = d.mode === "remove" ? Math.max(0, y) : d.mode === "place" ? Math.min(0, y) : 0;
    if (d.mode === "sort") {
      const row = stack.current!;
      if (row.scrollWidth > row.clientWidth) {
        const box = row.getBoundingClientRect();
        if (e.clientX < box.left + 36) row.scrollLeft -= 8;
        else if (e.clientX > box.right - 36) row.scrollLeft += 8;
      }
      d.dx = x + row.scrollLeft - d.start;
      d.target = Math.max(0, Math.min(cards.length - 1, d.origin + Math.round(d.dx / step)));
    }
    move({ ...d });
  };
  const cancel = () => {
    held.current = undefined;
    move(undefined);
  };
  const up = (e: PointerEvent<HTMLElement>, pick: () => void) => {
    dragTo(e);
    const d = held.current;
    if (d?.mode === "sort") moveCard(channel, d.key, d.target);
    if (d?.mode === "remove" && d.dy > 42) removeCard(channel, d.key);
    if (d?.mode === "place" && d.dy < -28) pick();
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
  const gesture = (key: string, index: number, pick: () => void) => ({
    onPointerDown: (e: PointerEvent<HTMLButtonElement>) => down(e, key, index),
    onPointerMove: dragTo,
    onPointerCancel: cancel,
    onPointerUp: (e: PointerEvent<HTMLButtonElement>) => up(e, pick),
    onClick: (e: React.MouseEvent) => {
      if (e.detail && swiped.current) {
        swiped.current = false;
        return;
      }
      pick();
    },
  });
  if (hidden) return null;

  const lift = drag?.mode === "place" ? -drag.dy : 0;
  const dock = "calc(var(--phone-dock-bottom,0px) + var(--phone-dock-h,70px))";
  // Text and controls stop short of the part under the next card (at most 14% of the width).
  const inset = small ? "pt-3 pl-2.5 pr-[21px]" : "pt-5 pl-3.5 pr-[30px]";
  const line = small ? "text-[10px] leading-3" : "text-[11.5px] leading-4";
  const modelCards = () => [
    ...display.map((s) => {
      const c = { ...s, body: { ...s.body, ...overrides[s.key] } };
      const preset = c.body.preset || c.choices?.presets?.default || "";
      const app = c.body.node ? apps?.apps.find((a) => a.id === c.body.node) : undefined;
      const keysFor = (p: string) => startKeys(c.choices?.attached, "effort", lang, c.body.attach ?? "", p, (id) => id);
      const { keys } = keysFor(preset);
      const set = (part: Partial<NewMember>) => override((prev) => ({ ...prev, [c.key]: { ...prev[c.key], ...part } }));
      const { featKey } = featKeys(keys, () => set({ attach: nextPick(keys) }));
      const count = cards.filter((p) => p.agent === c.agent && p.body.node === c.body.node && p.body.model === c.body.model).length;
      const level = c.body.effort ?? "";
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
          className={cn(paper, inset)}
          style={drag?.key === c.key ? { transform: `translateY(${drag.dy}px)` } : undefined}
        >
          <button
            type="button"
            aria-label={`${c.name} · ${c.nodeName}`}
            data-card-pick=""
            {...gesture(c.key, -1, () => place(c))}
            className="absolute inset-0 touch-pan-x rounded-2xl outline-none"
          />
          <CardTop
            small={small}
            title={c.name}
            tint={cardTint(BRAND[c.agent] ?? 220)}
            avatar={c.avatar}
            mark={<Logo agent={c.agent} size={small ? 22 : 32} />}
            count={count}
          >
            {c.choices?.presets?.presets && c.choices.presets.presets.length > 1 ? (
              <Choose
                compact
                align="start"
                prefix={<Logo agent={c.agent} size={small ? 10 : 12} />}
                className={cn("relative -ml-1 h-5! max-w-full! shrink-0 gap-0.5! pr-0! text-ink-2", small && "text-[10px]!")}
                label={t("composer.preset")}
                value={preset}
                onChange={(v) => set({ preset: v, ...(!keysFor(v).fits ? { attach: undefined } : {}) })}
                options={c.choices.presets.presets.map((x) => ({ value: x.id, label: presetName(x.id, x) }))}
              />
            ) : (
              <span className={cn("pointer-events-none relative mt-1 flex w-full shrink-0 items-center gap-1 text-ink-2", line)}>
                <Logo agent={c.agent} size={small ? 10 : 12} />
                <span className="truncate">{agentName(c.agent)}</span>
              </span>
            )}
          </CardTop>
          <div className={cn("pointer-events-none absolute flex flex-col", small ? "right-[21px] bottom-1 left-2.5" : "right-[30px] bottom-2 left-3.5")}>
            <div className={cn("flex min-w-0 items-center justify-between text-ink-2 [&_button]:pointer-events-auto [&_button]:size-6!", small ? "h-6" : "h-7")}>
              {(c.levels.length > 0 || level) && (
                <CardEffortLine
                  level={level}
                  levels={c.levels}
                  small={small}
                  className={line}
                  name={(v) => c.model?.effortNames?.[v] ?? levelName(v)}
                  set={(effort) => {
                    set({ effort });
                    notePicked(qc, c.agent, c.model?.value ?? "", effort, c.choices);
                  }}
                />
              )}
              {featKey}
            </div>
            <AgentLocationRow channel={channel} app={app} card={{ dir: dirs[c.key], set: (dir) => setDirs((prev) => ({ ...prev, [c.key]: dir })), small }} />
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
    }),
    <button
      type="button"
      key="add"
      aria-label={t("channel.invite")}
      {...gesture("add", -1, () => pressAdd(channel))}
      className={cn(paper, "g-press touch-pan-x items-center! justify-center text-ink-3!")}
    >
      <Plus size={24} />
    </button>,
  ];

  const options = library?.options.map(({ key, item, title, on, avatar, details, pick }) => {
    const Icon = !item ? CircleSlash : view === "template" ? FileText : Palette;
    return (
      <button
        type="button"
        key={key}
        aria-pressed={on}
        aria-label={item ? `${title} · ${item.origin.name}` : title}
        data-card-option={item?.id ?? ""}
        data-source={item?.origin.source}
        title={details || title}
        {...gesture(key, -1, pick)}
        style={drag?.key === key ? { transform: `translateY(${drag.dy}px)` } : undefined}
        className={cn(paper, inset, "touch-pan-x", drag?.key !== key && "transition-transform duration-(--dur-2)", on && "-translate-y-2")}
      >
        <CardTop
          small={small}
          title={title}
          tint={item ? cardTint(seedHue(key)) : "var(--ink-4)"}
          mark={<Icon size={small ? 20 : 30} />}
          avatar={avatar}
          count={on ? 1 : 0}
        >
          {details && (
            <span className={cn("mt-1 line-clamp-2 w-full shrink-0 text-balance wrap-anywhere text-ink-2", line)}>
              {view === "appearance" && <Folder size={12} className="mr-1 inline-block" />}
              {details}
            </span>
          )}
          {item && (
            <span className={cn("mt-auto mb-3 flex w-full items-center gap-1 text-ink-3", line)}>
              <NodeMark id={item.origin.source} name={item.origin.name} src={item.origin.info?.face} />
              <span className="truncate">{item.origin.name}</span>
            </span>
          )}
        </CardTop>
      </button>
    );
  });

  const controls = (
    <>
      <button
        type="button"
        aria-label={t("settings.roles")}
        className={tiny}
        onPointerEnter={rolesBoardAhead}
        onPointerDown={rolesBoardAhead}
        onClick={() => openRoles()}
      >
        <Layers size={16} />
      </button>
      {library ? (
        <>
          <button type="button" aria-label={t("composer.model")} className={tab} onClick={() => focus("")}>
            <ArrowLeft size={14} />
            {t("composer.model")}
          </button>
          {[templateList, appearanceList].map((list) => (
            <button type="button" key={list.kind} className={tab} aria-pressed={view === list.kind} onClick={() => setView(list.kind)}>
              {list.label}
            </button>
          ))}
          {library.filters}
        </>
      ) : host ? (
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
            <button type="button" key={k} className={tab} aria-pressed={kind === k} onClick={() => setKind(kind === k ? undefined : k)}>
              <Logo agent={k} size={15} />
              {agentName(k)}
            </button>
          ))}
        </>
      ) : (
        hosts.map((x) => (
          <button type="button" key={x.id} className={cn(tab, "gap-1.5 bg-paper px-3 shadow-sm ring-1 ring-edge")} onClick={() => setNode(x.id)}>
            <NodeMark id={x.id} name={x.name} src={x.id ? apps?.apps.find((a) => a.id === x.id)?.avatar : undefined} />
            {x.name}
          </button>
        ))
      )}
    </>
  );

  const slot = (i: number) => {
    if (drag?.mode === "sort") {
      if (i === drag.origin) return drag.target;
      if (i > drag.origin && i <= drag.target) return i - 1;
      if (i < drag.origin && i >= drag.target) return i + 1;
    }
    return i;
  };
  const left = (i: number, full: number) => i * step + (i > full ? width + gap - step : 0);
  return (
    <div
      ref={el}
      data-hand-mode="compose"
      className="absolute inset-x-0 top-12 z-1 flex overflow-hidden text-ink"
      style={{ bottom: bottom ? `max(${bottom}px, ${dock})` : dock }}
    >
      <div className="no-bar flex min-w-0 flex-1 flex-col justify-center-safe overflow-y-auto">
        <div
          ref={stack}
          data-placed=""
          className="no-bar relative isolate flex shrink-0 items-center overflow-x-auto overflow-y-hidden overscroll-x-contain"
          style={{ height: !cards.length && compact ? 0 : stackHeight }}
        >
          {cards.length ? (
            <div className="relative mx-auto h-full shrink-0" style={{ width: span + 28 }}>
              {cards.map((c, i) => {
                const active = c === current;
                const d = drag?.key === c.key ? drag : undefined;
                const folded = folding && c !== main;
                const x = d ? left(i, leading) + d.dx : left(slot(i), slot(leading));
                return (
                  <div
                    key={c.key}
                    data-placed-card={c.key}
                    className={cn("absolute top-1/2 left-3.5 -translate-y-1/2", small ? "h-[100px]" : "h-24", !d && "transition-transform duration-(--dur-2)")}
                    style={{
                      width: folded ? step - gap : width,
                      transform: `translate3d(${x}px,${(d?.dy ?? 0) - (active ? 5 : 0)}px,0)`,
                      zIndex: d ? 2 : active ? 1 : undefined,
                      opacity: d?.mode === "remove" ? Math.max(0.18, 1 - d.dy / 88) : 1,
                    }}
                  >
                    <HandMember
                      channel={channel}
                      card={c}
                      cards={cards}
                      folded={folded}
                      template={findCard(templates, c.body.template, c.body.templateNode)}
                      appearance={findCard(appearances, c.body.appearance, c.body.appearanceNode)}
                      active={active ? view : undefined}
                      open={(tab) => openLibrary(c.key, tab)}
                    >
                      <button
                        type="button"
                        data-agent-pick=""
                        aria-label={handName(c)}
                        aria-pressed={active}
                        {...gesture(c.key, i, () => {
                          if (folded && !current) setFront(c.key);
                          else openLibrary(c.key, current ? view : "template");
                        })}
                        className={cn("absolute inset-0 rounded-2xl outline-none", folded ? "touch-pan-x" : "touch-none")}
                      />
                    </HandMember>
                  </div>
                );
              })}
            </div>
          ) : !compact ? (
            <div className="mx-auto px-3 text-center font-medium tracking-tight text-ink/35" style={{ fontSize: Math.max(16, Math.min(28, w / (small ? 21 : 40))) }}>
              <b className="text-ink">I</b>nvite any harness, <b className="text-ink">r</b>un anywhere.
            </div>
          ) : null}
        </div>
        <HandFan
          page={library?.page ?? JSON.stringify(["models", node, kind])}
          size={size}
          lift={lift}
          raised={lift ? drag?.key : undefined}
          cards={options ?? modelCards()}
          controls={controls}
        />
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
    </div>
  );
}
/** After a pointer's press on a card (computer): the keys the composer's of channel ch if they
 *  were nowhere, so Enter sends the cards picked. */
function keysToComposer(ch: string) {
  if (!fine() || (document.activeElement && document.activeElement !== document.body)) return;
  document.querySelector<HTMLElement>(`[data-keep="composer:${CSS.escape(ch)}"]`)?.focus({ preventScroll: true });
}
