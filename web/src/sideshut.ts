// The sidebar shut on a computer (kumo, 2026-11-26): its [Ir] pressed, it folds away to the left
// and the main pane's top bar takes the mark, the name and the link, as a phone's does; [Ir] there
// brings it back. Kept on this device.
import { useLayoutEffect, useState, useSyncExternalStore } from "react";
import { keep, kept } from "./ui";

export const SHUT_KEY = "ir.sidebarShut";
export const shutKept = (storage?: () => Storage) => kept(SHUT_KEY, storage) === "1";
export const keepShut = (shut: boolean, storage?: () => Storage) => keep(SHUT_KEY, shut ? "1" : null, storage);

/** A value of this page alone, listened to. */
export function cell<T>(start: T) {
  let v = start;
  const subs = new Set<() => void>();
  const listen = (f: () => void) => (subs.add(f), () => void subs.delete(f));
  return {
    set: (to: T) => {
      if (to === v) return;
      v = to;
      for (const f of subs) f();
    },
    use: () => useSyncExternalStore(listen, () => v),
    /** As use, told before the frame is painted: what is set as it is drawn itself (a ref). */
    useNow: () => {
      const [now, setNow] = useState(() => v);
      useLayoutEffect(() => (setNow(() => v), listen(() => setNow(() => v))), []);
      return now;
    },
  };
}
/** Where the sidebar takes the settings' list, over its own under the head, which stays (kumo,
 *  2026-12-23: the top row never changes); null: no sidebar here. */
export const settingsSlot = cell<HTMLElement | null>(null);
/** In the settings the sidebar holds their list, so it is out though shut elsewhere; its [Ir]
 *  folds it till they are left. */
export const settingsFold = cell(false);
