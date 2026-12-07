// The code band whole-window (kumo, 2026-12-07): the home page no longer shows it, and the Tips
// panel's 全屏 opens it over everything, as the game's layer is (game/overlay.tsx): all of it the
// band's to play on, no outside, so its × stays; Esc too. Only the flag is in the first load; the
// layer and the band's code come as it is opened.
import { X } from "lucide-react";
import { lazy, Suspense, useEffect, useSyncExternalStore } from "react";
import { t } from "../i18n";
import { IconKey } from "../ui";

let open = false;
const subs = new Set<() => void>();
const set = (on: boolean) => {
  if (on === open) return;
  open = on;
  subs.forEach((f) => f());
};
export const openBand = () => set(true);
const useBandOpen = () => useSyncExternalStore((f) => (subs.add(f), () => void subs.delete(f)), () => open);

const Splash = lazy(() => import("../splash/splash").then((m) => ({ default: m.Splash })));

export function BandMount() {
  const on = useBandOpen();
  useEffect(() => {
    if (!on) return;
    const esc = (e: KeyboardEvent) => e.key === "Escape" && set(false);
    addEventListener("keydown", esc);
    return () => removeEventListener("keydown", esc);
  }, [on]);
  if (!on) return null;
  return (
    <div className="g-fade fixed inset-0 z-50 bg-paper">
      <Suspense fallback={null}>
        <Splash show />
      </Suspense>
      <IconKey label={t("home.bandQuit")} onClick={() => set(false)} className="absolute top-2 right-2 z-2 text-ink-3 pointer-coarse:top-[max(8px,env(safe-area-inset-top))]">
        <X size={17} />
      </IconKey>
    </div>
  );
}
