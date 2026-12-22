// The composer's left key on a phone (kumo, 2026-12-22): 上滑键, it brings the sessions' sheet out,
// as a swipe up there does, which few find by themselves. Out, the dock's round key stands where it
// was, its picture turned over, and puts the sheet away. What the key was before, 添加文件, is in the
// dock's + (选择文件). Turned off in 设置 › 外观, the composer's key adds files again.
import { useEffect, useRef, useSyncExternalStore } from "react";
import { keep, kept } from "./ui";
import { t } from "./i18n";

const KEY = "pull-key";
const subs = new Set<() => void>();
const subscribe = (f: () => void) => (subs.add(f), () => void subs.delete(f));
const tell = () => subs.forEach((f) => f());

const pullKeyOn = () => kept(KEY) !== "0";
/** Turns 上滑键 on or off on this device (on: nothing kept). */
export function setPullKey(on: boolean) {
  keep(KEY, on ? null : "0");
  tell();
}
export const usePullKey = () => useSyncExternalStore(subscribe, pullKeyOn, () => true);

// What a key somewhere else on the page does: the sheet's (app.tsx), pressed in the composer; the
// open chat's file chooser (chat/composer.tsx), pressed in the dock.
type Act = "sheet" | "attach";
const acts: Partial<Record<Act, () => void>> = {};
/** Lends f, the newest one drawn, as act while this is on the page and on. */
export function useOffer(act: Act, f: (() => void) | undefined) {
  const now = useRef(f);
  now.current = f;
  const on = !!f;
  useEffect(() => {
    if (!on) return;
    const run = () => now.current?.();
    acts[act] = run;
    tell();
    return () => {
      if (acts[act] !== run) return;
      delete acts[act];
      tell();
    };
  }, [act, on]);
}
/** What is lent as act, if anything is. */
export const useOffered = (act: Act) => useSyncExternalStore(subscribe, () => acts[act], () => undefined);

/** 上滑's picture: a chevron up out of a sheet's grip; down, turned over: 收起. */
export const PullIcon = ({ size = 20, down }: { size?: number; down?: boolean }) => (
  <svg viewBox="0 0 24 24" width={size} height={size} fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" aria-hidden className={down ? "rotate-180" : undefined}>
    <path d="M5 13l7-7 7 7" />
    <path d="M8.5 18.5h7" />
  </svg>
);

/** 上滑键 in the composer: round, the dock's round key's size and place (mobiledock.tsx). */
export function PullKey({ onPress }: { onPress: () => void }) {
  return (
    <button type="button" aria-label={t("nav.sidebar")} title={t("nav.sidebar")} data-pull-key="" onClick={onPress} className="g-press grid size-8 shrink-0 place-items-center rounded-full bg-fill text-ink-2 outline-none focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:size-10">
      <PullIcon />
    </button>
  );
}
