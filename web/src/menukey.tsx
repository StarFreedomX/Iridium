// The composer's left key on a phone: 添加文件, always unless 菜单键 is chosen in 设置 › 外观 (kumo,
// 2026-12-23), which brings the sessions' sheet out, as a swipe up there does. Out, the dock's round
// key stands where it was and puts the sheet away. The files are in the dock's + too (选择文件).
import { useEffect, useRef, useSyncExternalStore } from "react";
import { Bars, IconKey, keep, kept } from "./ui";
import { t } from "./i18n";

const KEY = "menu-key";
const subs = new Set<() => void>();
const subscribe = (f: () => void) => (subs.add(f), () => void subs.delete(f));
const tell = () => subs.forEach((f) => f());

const menuKeyOn = () => kept(KEY) === "1";
/** Turns 菜单键 on or off on this device (off: nothing kept). */
export function setMenuKey(on: boolean) {
  keep(KEY, on ? "1" : null);
  tell();
}
export const useMenuKey = () => useSyncExternalStore(subscribe, menuKeyOn, () => false);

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
/** What is lent as act, if anything is; none asked for, nothing drawn again as one is lent. */
export const useOffered = (act: Act | undefined) => useSyncExternalStore(subscribe, () => (act ? acts[act] : undefined), () => undefined);

/** 菜单键 in the composer: ≡, the home dock's own (mobiledock.tsx), a key as 添加文件 is. */
export const MenuKey = ({ onPress }: { onPress: () => void }) => (
  <IconKey label={t("nav.sidebar")} onClick={onPress}>
    <Bars size={18} />
  </IconKey>
);
