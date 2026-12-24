// The planet of rounded tiles on the pages of one thing alone (login, first entry, updating) and on
// the home page. Its drawing and its hand are internal/webapp/web/planet.js, shared with the gate
// pages; here it is put in the app's own.
import { useEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { beside, dots, mount, waiting, warm, type Options, type Planet } from "../../internal/webapp/web/planet.js";
import { arrived } from "./arrive";
import { cn, IrMark } from "./ui";

export type { Planet };

const ENGINE = {
  worker: () => new Worker(new URL("../../internal/webapp/web/planet-engine.js", import.meta.url), { type: "module", name: "planet" }),
  engine: () => import("../../internal/webapp/web/planet-engine.js"),
};
/** Made ahead (main.tsx), so that where it is shown it only comes to stand there. */
export const warmPlanet = () => typeof ResizeObserver !== "undefined" && warm(ENGINE);

/** The planet in `host`, while `on`. The options are read as they stand when it is put there. */
export function usePlanet(host: RefObject<HTMLElement | null>, on: boolean, options: () => Omit<Options, "worker" | "engine">): Planet | null {
  const [planet, setPlanet] = useState<Planet | null>(null);
  const of = useRef(options);
  of.current = options;
  useEffect(() => {
    const el = host.current;
    if (!on || !el || typeof ResizeObserver === "undefined") return;
    const p = mount(el, { ...of.current(), ...ENGINE });
    setPlanet(p);
    return () => {
      p.close();
      setPlanet(null);
    };
  }, [host, on]);
  return planet;
}

/** The eight dots that switch it. */
export function PlanetDots({ planet, zh, className }: { planet: Planet | null; zh: boolean; className?: string }) {
  const el = useRef<HTMLDivElement>(null);
  useEffect(() => (planet && el.current ? dots(el.current, planet, zh) : undefined), [planet, zh]);
  return <div ref={el} className={className} />;
}

/** What is waited for, in the planet's tiles, no words. */
export function PlanetWait({ planet, said, className }: { planet?: Planet | null; said: string; className?: string }) {
  const el = useRef<HTMLDivElement>(null);
  useEffect(() => (el.current ? waiting(el.current, said, planet ?? null) : undefined), [planet, said]);
  return <div ref={el} className={className} />;
}

/** A page of one thing alone: the planet at the left, its left part past the edge, the form at the
 *  right (on a phone the planet above, the form under it); no card. The same measures as the gate
 *  pages (internal/webapp/web/gate.css). bar: what stands at the top in place of the mark and the
 *  dots, given the dots (the desktop app's own bar: its window's keys are there). */
export function PlanetPage({ zh, children, bar }: { zh: boolean; children: ReactNode; bar?: (dots: ReactNode) => ReactNode }) {
  const root = useRef<HTMLDivElement>(null);
  const planet = usePlanet(root, true, () => ({ layout: beside }));
  // The form and the planet are seen together, half a second at most (as gate.js; kumo, 2026-12-23).
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const late = setTimeout(() => setOpen(true), 500);
    void planet?.ready.then(() => setOpen(true));
    return () => clearTimeout(late);
  }, [planet]);
  useEffect(() => void (open && arrived()), [open]);
  return (
    <div ref={root} data-opening={open ? undefined : ""} className="no-bar fixed inset-0 isolate overflow-x-hidden overflow-y-auto bg-paper text-ink select-none [&>.ir-planet]:-z-1 [&[data-opening]>.ir-planet]:opacity-0! [&[data-opening]>.grid]:opacity-0">
      <div className="pointer-events-none grid transition-opacity duration-280 min-h-full content-start justify-items-center px-7 pt-[calc(62px+max(0px,(100dvh-640px)*.3)+2*min(31vw,17dvh)+44px)] pb-[max(24px,env(safe-area-inset-bottom))] min-[720px]:content-center min-[720px]:justify-items-start min-[720px]:py-18 min-[720px]:pr-6 min-[720px]:pl-[calc(76.5vw-160px)]">
        <div className={"pointer-events-auto w-full max-w-80"}>{children}</div>
      </div>
      {bar ? (
        bar(<PlanetDots planet={planet} zh={zh} />)
      ) : (
        <>
          <div data-app-drag className="fixed inset-x-0 top-0 h-12" />
          <div className="pointer-events-none fixed top-[max(20px,env(safe-area-inset-top))] left-[max(24px,env(safe-area-inset-left))] flex items-center gap-2.5 text-[18px] font-semibold tracking-tight">
            <IrMark size={28} />
            <span>Iridium</span>
          </div>
          <PlanetDots planet={planet} zh={zh} className="fixed top-[max(15px,env(safe-area-inset-top))] right-[max(22px,env(safe-area-inset-right))] max-[600px]:right-[max(14px,env(safe-area-inset-right))]" />
        </>
      )}
    </div>
  );
}

/** What the page is for, and at its right a face where there is one to show or choose. */
export function PlanetHead({ title, line, face }: { title: string; line?: ReactNode; face?: ReactNode }) {
  return (
    <div className="mb-6.5 flex min-h-15 items-center justify-between gap-4">
      <div className="min-w-0">
        <h1 className="m-0 text-[23px] leading-[1.35] font-[650] tracking-[-0.015em] wrap-anywhere">{title}</h1>
        {line && <p className="m-0 mt-1 text-sm text-ink-3">{line}</p>}
      </div>
      {face}
    </div>
  );
}

/** The key that is words alone (skip, back, another way): under the advised one, at the title's left
 *  edge (kumo, 2026-12-22: in the middle, nothing either side of it, it hung there). */
export function PlanetWords({ children, onClick, disabled, className }: { children: ReactNode; onClick: () => void; disabled?: boolean; className?: string }) {
  return (
    <button type="button" onClick={onClick} disabled={disabled} className={cn("g-press mt-2 -ml-2 flex h-10 items-center gap-1 self-start rounded-md px-2 text-md text-ink-3 hover:text-ink disabled:opacity-50", className)}>
      {children}
    </button>
  );
}

/** A field as high and round as the keys beside it. */
export const PLANET_FIELD = "no-ring h-11.5 w-full rounded-[14px] bg-transparent px-3.5 text-md select-text shadow-[inset_0_0_0_1px_var(--edge)] outline-none transition-shadow placeholder:text-ink-3 focus:shadow-[inset_0_0_0_1px_color-mix(in_oklch,var(--ink)_40%,transparent)]";
