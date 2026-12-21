// Unified per-channel stage state for ICU live screen + interactive web pages (mounted static/service
// pages and ephemeral inline HTML cards opened from chat messages). Coordinates with custream.ts so
// ICU and web pages share ONE top-right overlay container and ONE top-bar trigger key.
import { createContext, useEffect, useMemo, useRef, useSyncExternalStore } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { useQuery } from "../../api/query";
import type { CULiveState, WebPage, WebPageSignal } from "../../api/types.gen";
import { useCarried, useList } from "../../store";
import { farNode, isFar } from "../../node";
import { dismissCUScreen, isCUScreenShown, setCUScreenMode, useCUDismissedSeq, useCUScreenAuto, useCUScreenMode } from "./custream";
import { useStates } from "./gate";
import { phaseOf } from "./workstate";

/** Channel ID hosting a mounted <StageOverlay>; empty outside ChannelPage. */
export const StageHost = createContext("");

export interface InlineStagePage {
  id: string;
  title: string;
  url: string;
  openedAt: number;
}

export interface ChannelStageState {
  /** User explicitly toggled stage open/closed (null = follow auto-show rules). */
  open: boolean | null;
  expanded: boolean;
  /** Active tab: "cu", a mounted WebPage.id, or "inline:<ref>". */
  activeTab: string;
  /** Timestamp of latest webpage update dismissed by user so auto-show doesn't re-pop until a newer update. */
  dismissedAt: number;
  /** Ephemeral inline HTML links opened from chat messages in this channel. */
  inlines: InlineStagePage[];
}

const DEFAULT_STATE: ChannelStageState = {
  open: null,
  expanded: false,
  activeTab: "",
  dismissedAt: 0,
  inlines: [],
};

const states = new Map<string, ChannelStageState>();
const subs = new Set<() => void>();
const emit = () => subs.forEach((f) => f());

function getState(id: string): ChannelStageState {
  return states.get(id) ?? DEFAULT_STATE;
}

function patchState(id: string, patch: Partial<ChannelStageState>) {
  const prev = getState(id);
  const next: ChannelStageState = { ...prev, ...patch };
  states.set(id, next);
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

/** Open the channel's unified stage overlay, optionally switching to a specific tab and expanding. */
export function openStage(id: string, tab?: string, expanded?: boolean) {
  const prev = getState(id);
  const nextTab = tab ?? prev.activeTab;
  patchState(id, {
    open: true,
    ...(nextTab ? { activeTab: nextTab } : {}),
    ...(expanded !== undefined ? { expanded } : {}),
  });
  if (nextTab === "cu") {
    setCUScreenMode(id, "open");
  }
}

/** Open an inline HTML file link inside the channel's unified stage modal (expanded). */
export function openInlineWebPage(channelId: string, item: { id: string; title: string; url: string }) {
  const prev = getState(channelId);
  const tabId = `inline:${item.id}`;
  const existing = prev.inlines.filter((x) => x.id !== tabId);
  const nextInlines = [{ id: tabId, title: item.title, url: item.url, openedAt: Date.now() }, ...existing].slice(0, 6);
  patchState(channelId, {
    open: true,
    expanded: true,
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
  if (tab === "cu") {
    setCUScreenMode(id, "open");
  }
}

export function setStageExpanded(id: string, expanded: boolean) {
  patchState(id, { expanded });
}

export function hideStage(id: string, latestWebPageAt = 0) {
  const prev = getState(id);
  patchState(id, {
    open: false,
    expanded: false,
    dismissedAt: Math.max(prev.dismissedAt, latestWebPageAt),
  });
  setCUScreenMode(id, "hidden");
}

/** Collapses the unified stage on outside click without permanently muting future ICU runs. */
export function collapseStageOutside(id: string, latestWebPageAt = 0, cuSeq = 0) {
  const prev = getState(id);
  patchState(id, {
    open: false,
    expanded: false,
    dismissedAt: Math.max(prev.dismissedAt, latestWebPageAt),
  });
  dismissCUScreen(id, cuSeq);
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
    const row = list?.find((x) => x.id === sessionKeys[i]);
    if (row && (row.status === "running" || row.status === "waiting" || row.status === "compacting")) return true;
  }
  return false;
}

export function toggleStage(id: string, currentlyShown: boolean, defaultTab: string, latestWebPageAt = 0) {
  if (currentlyShown) {
    hideStage(id, latestWebPageAt);
  } else {
    openStage(id, defaultTab, false);
  }
}

export function resetStageStateForTest() {
  states.clear();
  emit();
}

export const webpagesQ = (id: string) => ({
  queryKey: ["webpages", id] as const,
  queryFn: () => api.webpages({ channel: id }),
  staleTime: 10_000,
});

/** Fetches and tracks interactive web pages mounted to channel `id` (including its guild's pages),
 *  automatically refreshing when the server carries a new `webpages:<id>` signal. */
export function useChannelWebPages(id: string) {
  const qc = useQueryClient();
  const far = isFar(id);
  const sig = useCarried<WebPageSignal>(`webpages:${id}`);
  const lastRevRef = useRef<number>(sig?.rev ?? 0);

  useEffect(() => {
    if (far || !sig?.rev) return;
    if (sig.rev !== lastRevRef.current) {
      lastRevRef.current = sig.rev;
      void qc.invalidateQueries({ queryKey: ["webpages", id] });
    }
  }, [far, id, qc, sig?.rev]);

  const q = useQuery({
    ...webpagesQ(id),
    enabled: !far && !!id,
  });

  const pages: WebPage[] = q.data?.pages ?? [];
  const latestAt = Math.max(sig?.latest_at ?? 0, ...pages.map((p) => p.updated_at || 0));

  return { pages, signal: sig, latestAt, query: q };
}

/** Resolves combined visibility, item count, and active tab across ICU + mounted web pages + inline HTML cards. */
export function useResolvedStage(id: string, canUseCU: boolean) {
  const far = isFar(id);
  const cuLive = useCarried<CULiveState>(`cu:${id}`);
  const cuMode = useCUScreenMode(id);
  const cuAuto = useCUScreenAuto();
  const cuDismissedSeq = useCUDismissedSeq(id);
  const cuShown = canUseCU && !far && isCUScreenShown(cuMode, cuAuto, !!cuLive?.active, cuLive?.seq ?? 0, cuDismissedSeq);
  const cuActive = canUseCU && !far && !!cuLive?.active;
  const cuAgentRunning = useCUAgentRunning(id, cuLive);

  const { pages, latestAt } = useChannelWebPages(id);
  const st = useStageState(id);

  const hasWebPages = pages.length > 0 || st.inlines.length > 0;
  const webAutoShown = pages.length > 0 && latestAt > st.dismissedAt && st.open !== false;
  const shown = st.open === true ? true : st.open === false ? cuShown : cuShown || webAutoShown || st.inlines.length > 0;

  // Determine valid active tab.
  const validTab = (tab: string): boolean => {
    if (tab === "cu") return canUseCU && !far;
    if (tab.startsWith("inline:")) return st.inlines.some((x) => x.id === tab);
    return pages.some((p) => p.id === tab);
  };

  let activeTab = st.activeTab;
  if (!activeTab || !validTab(activeTab)) {
    if (st.inlines.length > 0) activeTab = st.inlines[0]!.id;
    else if (cuActive) activeTab = "cu";
    else if (pages.length > 0) activeTab = pages[0]!.id;
    else if (canUseCU && !far) activeTab = "cu";
    else activeTab = "";
  }

  const itemCount = (cuActive || (canUseCU && !far && activeTab === "cu" && shown) ? 1 : 0) + pages.length + st.inlines.length;
  const runningWebService = pages.some((p) => p.kind === "service" && p.proc_state === "running");

  return {
    pages,
    inlines: st.inlines,
    cuLive,
    cuActive,
    cuAgentRunning,
    cuShown,
    hasWebPages,
    shown,
    expanded: st.expanded,
    activeTab,
    latestAt,
    itemCount,
    liveDot: cuActive || runningWebService,
  };
}
