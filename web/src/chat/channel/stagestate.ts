// Per-channel interactive web pages state (mounted static/service pages and ephemeral inline HTML
// cards opened from chat messages). Independent from ICU desktop screen (custream.ts / cuscreen.tsx)
// so Desktop and Pages never share one hijacked icon or mixed dropdown.
import { createContext, useEffect, useMemo, useSyncExternalStore } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useQuery } from "../../api/query";
import type { CULiveState, WebPage, WebPageSignal } from "../../api/types.gen";
import { rowIn, useCarried, useList } from "../../store";
import { farNode, isFar } from "../../node";
import { useStates } from "./gate";
import { webpagesQ } from "./webpages";
import { phaseOf } from "./workstate";

/** Channel ID hosting a mounted <StageOverlay>; empty outside ChannelPage. */
export const StageHost = createContext("");

const EXPANDED_KEY_PREFIX = "ir.stage.expanded:";
const SIZE_KEY_PREFIX = "ir.stage.size:";
const DISMISSED_KEY_PREFIX = "ir.stage.dismissed:";

/** A panel size the user dragged to, in px. */
export interface StageSize {
  w: number;
  h: number;
}

export interface InlineStagePage {
  id: string;
  title: string;
  url: string;
  openedAt: number;
}

export interface ChannelStageState {
  /** Opened by the user; false = shown only for pages newer than dismissedAt. */
  open: boolean;
  /** Desktop size preference remembered per channel (false = `size`, true = the whole pane). */
  expanded: boolean;
  /** The size dragged to, kept per channel; null = the default one. */
  size: StageSize | null;
  /** Active page tab: a mounted WebPage.id or "inline:<ref>". */
  activeTab: string;
  /** Latest webpage update the user closed (kept on this device): only a newer one shows by itself. */
  dismissedAt: number;
  /** Ephemeral inline HTML links opened from chat messages in this channel. */
  inlines: InlineStagePage[];
}

const DEFAULT_STATE: ChannelStageState = {
  open: false,
  expanded: false,
  size: null,
  activeTab: "",
  dismissedAt: 0,
  inlines: [],
};

const states = new Map<string, ChannelStageState>();
const subs = new Set<() => void>();
const emit = () => subs.forEach((f) => f());

function readExpandedPref(id: string): boolean {
  if (!id) return false;
  try {
    return window.localStorage.getItem(`${EXPANDED_KEY_PREFIX}${id}`) === "1";
  } catch {
    return false;
  }
}

function writeExpandedPref(id: string, expanded: boolean) {
  if (!id) return;
  try {
    if (expanded) window.localStorage.setItem(`${EXPANDED_KEY_PREFIX}${id}`, "1");
    else window.localStorage.removeItem(`${EXPANDED_KEY_PREFIX}${id}`);
  } catch {
    // Ignore storage quota / private mode errors.
  }
}

function readSize(id: string): StageSize | null {
  try {
    const [w, h] = (window.localStorage.getItem(`${SIZE_KEY_PREFIX}${id}`) ?? "").split("x").map(Number);
    return w && h ? { w, h } : null;
  } catch {
    return null;
  }
}

function writeSize(id: string, size: StageSize | null) {
  try {
    if (size) window.localStorage.setItem(`${SIZE_KEY_PREFIX}${id}`, `${size.w}x${size.h}`);
    else window.localStorage.removeItem(`${SIZE_KEY_PREFIX}${id}`);
  } catch {
    // Ignore storage quota / private mode errors.
  }
}

function readDismissed(id: string): number {
  try {
    return Number(window.localStorage.getItem(`${DISMISSED_KEY_PREFIX}${id}`)) || 0;
  } catch {
    return 0;
  }
}

function writeDismissed(id: string, at: number) {
  try {
    window.localStorage.setItem(`${DISMISSED_KEY_PREFIX}${id}`, String(at));
  } catch {
    // Ignore storage quota / private mode errors.
  }
}

function getState(id: string): ChannelStageState {
  if (!id) return DEFAULT_STATE;
  let st = states.get(id);
  if (!st) {
    st = { ...DEFAULT_STATE, expanded: readExpandedPref(id), size: readSize(id), dismissedAt: readDismissed(id) };
    states.set(id, st);
  }
  return st;
}

function patchState(id: string, patch: Partial<ChannelStageState>) {
  const prev = getState(id);
  const next: ChannelStageState = { ...prev, ...patch };
  states.set(id, next);
  if (patch.expanded !== undefined) {
    writeExpandedPref(id, patch.expanded);
  }
  if (patch.size !== undefined) writeSize(id, patch.size);
  if (next.dismissedAt !== prev.dismissedAt) writeDismissed(id, next.dismissedAt);
  emit();
}

export function useStageState(id: string): ChannelStageState {
  return useSyncExternalStore(
    (cb) => {
      subs.add(cb);
      return () => subs.delete(cb);
    },
    () => getState(id),
    () => DEFAULT_STATE,
  );
}

/** Open the channel's pages overlay directly (preserving the channel's remembered size unless specified). */
export function openStage(id: string, tab?: string, expanded?: boolean) {
  const prev = getState(id);
  const nextTab = tab ?? prev.activeTab;
  patchState(id, {
    open: true,
    ...(nextTab ? { activeTab: nextTab } : {}),
    ...(expanded !== undefined ? { expanded } : {}),
  });
}

/** Open an inline HTML file link directly inside the channel's pages overlay (preserving remembered desktop size). */
export function openInlineWebPage(channelId: string, item: { id: string; title: string; url: string }) {
  const prev = getState(channelId);
  const tabId = `inline:${item.id}`;
  const existing = prev.inlines.filter((x) => x.id !== tabId);
  const nextInlines = [{ id: tabId, title: item.title, url: item.url, openedAt: Date.now() }, ...existing].slice(0, 6);
  patchState(channelId, {
    open: true,
    activeTab: tabId,
    inlines: nextInlines,
  });
}

export function closeInlineWebPage(channelId: string, tabId: string) {
  const prev = getState(channelId);
  const nextInlines = prev.inlines.filter((x) => x.id !== tabId);
  patchState(channelId, {
    inlines: nextInlines,
    ...(prev.activeTab === tabId ? { activeTab: "" } : {}),
  });
}

export function setStageTab(id: string, tab: string) {
  patchState(id, { activeTab: tab, open: true });
}

export function setStageExpanded(id: string, expanded: boolean) {
  patchState(id, { expanded });
}

/** The panel dragged to a size of its own; null puts the default one back. */
export function setStageSize(id: string, size: StageSize | null) {
  patchState(id, { size, expanded: false });
}

/** A shared page closed in one channel stays closed throughout its group. */
export function hideStage(id: string, latestAt = 0, shared: WebPage[] = []) {
  if (shared.length) {
    const group = "guild:" + shared[0]!.target;
    patchState(group, { dismissedAt: Math.max(getState(group).dismissedAt, ...shared.map((p) => p.updated_at)) });
  }
  patchState(id, { open: false, dismissedAt: Math.max(getState(id).dismissedAt, latestAt) });
}

interface StageFrame {
  key: string;
  channel: string;
  tab: string;
  title: string;
  url: string;
  rev: number;
  /** Time it left the screen; 0 for the one in sight. */
  leftAt: number;
}

// One fixed parent in the document. Moving an iframe, even to sort by recency, reloads it.
const MAX_HIDDEN = 8;
let frames: StageFrame[] = [];
let channelAt = "";
let settling = "";

const watch = (cb: () => void) => {
  subs.add(cb);
  return () => void subs.delete(cb);
};
export const useStageFrames = () => useSyncExternalStore(watch, () => frames);
export const useStageChannel = () => useSyncExternalStore(watch, () => channelAt);

/** Mounted page IDs are unique across channels; inline refs belong to one chat. */
export const frameKey = (id: string, tab: string) => tab.startsWith("inline:") ? id + "/" + tab : tab;

export function seeFrame(channel: string, tab: string, url: string, title: string) {
  const key = frameKey(channel, tab);
  const old = frames.find((f) => f.key === key);
  const frame = { key, channel, tab, title, url, rev: old?.url === url ? old.rev : 0, leftAt: 0 };
  frames = old ? frames.map((f) => (f === old ? frame : f)) : [...frames, frame];
  emit();
  return () => {
    frames = frames.map((f) => (f.key === key ? { ...f, leftAt: Date.now() } : f));
    const hidden = frames.filter((f) => f.leftAt);
    if (hidden.length > MAX_HIDDEN) {
      const oldest = hidden.reduce((a, b) => a.leftAt <= b.leftAt ? a : b);
      frames = frames.filter((f) => f !== oldest);
    }
    emit();
  };
}

export function reloadFrame(key: string) {
  frames = frames.map((f) => (f.key === key ? { ...f, rev: f.rev + 1 } : f));
  emit();
}

/** Remove closed inline cards and obsolete frames, without fetching a hidden replacement. */
export function reconcileFrames(id: string, pages: WebPage[] | undefined, inlines: InlineStagePage[]) {
  const kept = frames.filter((f) => {
    if (f.tab.startsWith("inline:")) return f.channel !== id || inlines.some((x) => x.id === f.tab && x.url === f.url);
    if (!pages) return true;
    const page = pages.find((p) => p.id === f.tab);
    return page ? page.allowed && page.serve_url === f.url : f.channel !== id;
  });
  if (kept.length !== frames.length) {
    frames = kept;
    emit();
  }
}

export function dropFrames(before: number) {
  frames = frames.filter((f) => !f.leftAt || f.leftAt > before);
  emit();
}

/** Delay only automatic opening. A press opens right away, even while the channel settles. */
export function seeChannel(id: string): () => void {
  channelAt = settling = id;
  emit();
  const timer = setTimeout(() => {
    settling = "";
    emit();
  }, 350);
  return () => {
    clearTimeout(timer);
    if (channelAt !== id) return;
    channelAt = settling = "";
    emit();
  };
}

/** Whether any agent session that drove ICU in this channel is currently active (turn or background task). */
export function useCUAgentRunning(id: string, live?: CULiveState): boolean {
  const list = useList();
  const far = farNode(id);
  const sessionKeys = useMemo(() => {
    if (!id || id === "__home__" || !live?.active) return [];
    const out: string[] = [];
    const seen = new Set<string>();
    const add = (k: string) => {
      if (k && !seen.has(k)) {
        seen.add(k);
        out.push(k);
      }
    };
    for (const a of live.actions ?? []) {
      const s = a.session?.trim();
      if (!s) continue;
      add(s);
      if (far && !s.includes("/")) add(`${far}/${s}`);
    }
    return out;
  }, [id, far, live?.active, live?.actions]);

  const states = useStates(sessionKeys);
  if (sessionKeys.length === 0) return false;
  for (let i = 0; i < sessionKeys.length; i++) {
    const st = states[i];
    if (st) {
      if (phaseOf(st) !== "idle") return true;
      continue;
    }
    const row = rowIn(list, sessionKeys[i]);
    if (row && (row.status === "running" || row.status === "waiting" || row.status === "compacting")) return true;
  }
  return false;
}

/** As a page reload: what was in memory goes, what is stored stays. */
export function reloadStageStateForTest() {
  states.clear();
  emit();
}

export function resetStageStateForTest() {
  states.clear();
  frames = [];
  channelAt = settling = "";
  try {
    const keys: string[] = [];
    for (let i = 0; i < window.localStorage.length; i++) {
      const k = window.localStorage.key(i);
      if (k && (k.startsWith(EXPANDED_KEY_PREFIX) || k.startsWith(SIZE_KEY_PREFIX) || k.startsWith(DISMISSED_KEY_PREFIX))) keys.push(k);
    }
    for (const k of keys) window.localStorage.removeItem(k);
  } catch {
    // Ignore when localStorage is unavailable.
  }
  emit();
}

const NO_PAGES: WebPage[] = [];

/** A watch starts with a snapshot, which can race the list prefetched for this channel.
 *  Compare with that list, not a previous channel's revision or the browser's clock. */
function useChannelWebPages(id: string) {
  const qc = useQueryClient();
  const local = !!id && !isFar(id);
  const sig = useCarried<WebPageSignal>(local ? `webpages:${id}` : null);
  const q = useQuery({ ...webpagesQ(id), enabled: local });
  const data = local ? q.data : undefined;
  const pages = data?.pages ?? NO_PAGES;
  const latestAt = Math.max(0, ...pages.map((p) => p.updated_at));
  useEffect(() => {
    if (!sig || !data || q.isFetching || q.isError || sig.rev === data.seenRev) return;
    if (sig.count === pages.length && (sig.latest_at ?? 0) === latestAt) return;
    void qc.invalidateQueries({ queryKey: ["webpages", id] }, { cancelRefetch: false });
  }, [sig, data, q.isFetching, q.isError, pages, latestAt, qc, id]);

  return { pages, latestAt, listed: !!data };
}

/** Resolves visibility, channel vs guild grouping, count, and active tab for channel web pages & inline HTML. */
export function useResolvedStage(id: string) {
  const { pages, latestAt, listed } = useChannelWebPages(id);
  const st = useStageState(id);
  const inlines = st.inlines;
  const channelPages = useMemo(() => pages.filter((p) => p.scope !== "guild"), [pages]);
  const guildPages = useMemo(() => pages.filter((p) => p.scope === "guild"), [pages]);

  const hasWebPages = pages.length > 0 || inlines.length > 0;
  const hasChannelPages = channelPages.length > 0 || inlines.length > 0;
  const hasOnlyGuildPages = !hasChannelPages && guildPages.length > 0;

  // Shown by itself only for a page put up or updated since the user last closed it.
  const shared = useStageState(guildPages.length ? "guild:" + guildPages[0]!.target : "");
  const waiting = useSyncExternalStore(watch, () => !!id && settling === id);
  const newer = (p: WebPage) => p.updated_at > st.dismissedAt && (p.scope !== "guild" || p.updated_at > shared.dismissedAt);
  const shown = hasWebPages && (st.open || (!waiting && pages.some(newer)));

  const validTab = (tab: string): boolean => {
    if (!tab) return false;
    if (tab.startsWith("inline:")) return inlines.some((x) => x.id === tab);
    return pages.some((p) => p.id === tab);
  };

  let activeTab = st.activeTab;
  if (!activeTab || !validTab(activeTab)) {
    if (inlines.length > 0) activeTab = inlines[0]!.id;
    else if (channelPages.length > 0) activeTab = channelPages[0]!.id;
    else if (guildPages.length > 0) activeTab = guildPages[0]!.id;
    else activeTab = "";
  }

  const itemCount = pages.length + inlines.length;
  const liveDot = pages.some((p) => p.kind === "service" && p.proc_state === "running");

  return {
    pages,
    listed,
    channelPages,
    guildPages,
    inlines,
    hasWebPages,
    hasChannelPages,
    hasOnlyGuildPages,
    shown,
    expanded: st.expanded,
    size: st.size,
    activeTab,
    latestAt,
    itemCount,
    liveDot,
  };
}
