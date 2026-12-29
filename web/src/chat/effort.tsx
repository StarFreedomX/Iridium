// The thinking effort as a slider of stops (Codex's), in the model key's panel: dragged, tapped on
// the track or moved with the keys, it snaps to a level; only a level let go of is sent. The fill is
// a jelly in 通用渐变's hues (chat/liquid.ts, drawn by chat/liquidpaint.ts; kumo, 2026-12-23).
// LiquidTrack is shared by EffortSlider (discrete stops with notches) and QuotaLimitSlider
// (continuous 0..99% + unlimited at right end, kumo #110, Mr_Yaeko #125).
import { effortAt } from "../splash/figure";
import { Slider } from "@base-ui/react/slider";
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type PointerEvent as ReactPointerEvent, type ReactNode } from "react";
import { t, useLang } from "../i18n";
import { zh, type Key } from "../i18n/zh";
import { buzz, cn, focusRing } from "../ui";
import { flowIn, type Flowing } from "./liquid";

/** The agents' own names of levels the page has no name for (dsh: a provider's Ultra), by id. */
const AGENT_NAMES = new Map<string, string>();
/** Keeps the agents' names of their levels, as the models list them. */
export function noteLevelNames(models: { effortNames?: { [k: string]: string } }[]) {
  for (const m of models) for (const [id, name] of Object.entries(m.effortNames ?? {})) AGENT_NAMES.set(id, name);
}

/** A level by its name in the page's language; one the page does not know as the agent names it
 *  (dsh's providers name theirs), else as it is (pi's own). */
export const levelName = (level: string) => (`effort.${level}` in zh ? t(`effort.${level}` as Key) : (AGENT_NAMES.get(level) ?? level));

/** Where the slider rests for level among levels: its stop, known; with none set or one this model
 *  does not take, medium's stop (else the middle one), not known: no level is named (never
 *  "default", the user, 2026-11-16), the liquid as ever (greyed, it read as broken; the user,
 *  2026-11-08). */
export function restAt(levels: string[], level?: string): { i: number; known: boolean } {
  const i = level ? levels.indexOf(level) : -1;
  if (i >= 0) return { i, known: true };
  const m = levels.indexOf("medium");
  return { i: m >= 0 ? m : Math.floor((levels.length - 1) / 2), known: false };
}

/** The keys the slider moves by: kept from the menu around it, whose list would move on them too. */
const SLIDER_KEY = /^(Arrow|Page|Home$|End$)/;

/** Shared jelly-filled slider track and floating white knob used by both EffortSlider and QuotaLimitSlider. */
export function LiquidTrack({
  value,
  min = 0,
  max,
  step = 1,
  stops,
  dots,
  activeDot,
  compact,
  ariaLabel,
  getAriaValueText,
  onValueChange,
  onValueCommitted,
}: {
  value: number;
  min?: number;
  max: number;
  step?: number;
  stops?: number;
  dots?: readonly string[];
  activeDot?: number;
  compact?: boolean;
  ariaLabel: string;
  getAriaValueText: (formatted: string, value: number) => string;
  onValueChange: (v: number) => void;
  onValueCommitted: (v: number) => void;
}) {
  const span = Math.max(1, max - min);
  const frac = Math.max(0, Math.min(1, (value - min) / span));
  const track = useRef<HTMLDivElement>(null);
  const tube = useRef<HTMLSpanElement>(null);
  const liquid = useRef<Flowing>(null);
  const held = useRef<number | null>(null);
  const fracNow = useRef(frac);
  fracNow.current = frac;
  const stopCount = stops ?? Math.min(span + 1, 10);
  useLayoutEffect(() => {
    liquid.current = flowIn(tube.current!, fracNow.current, stopCount, !!document.querySelector("[data-still]"));
    return () => {
      liquid.current?.stop();
      liquid.current = null;
    };
  }, []);
  useLayoutEffect(() => liquid.current?.aim(frac, held.current), [frac]);
  const down = (e: ReactPointerEvent) => {
    if (e.button !== 0 || !e.isPrimary) return;
    const { left, width, height } = track.current!.getBoundingClientRect(), from = e.clientX, id = e.pointerId;
    liquid.current?.poke(from - left);
    const move = (m: PointerEvent) => {
      if (m.pointerId !== id || (held.current === null && Math.abs(m.clientX - from) < 2)) return;
      held.current = (m.clientX - left - height / 2) / Math.max(1, width - height);
      liquid.current?.aim(fracNow.current, held.current);
    };
    const over = new AbortController();
    const up = (m: PointerEvent) => {
      if (m.pointerId !== id) return;
      over.abort();
      held.current = null;
      liquid.current?.aim(fracNow.current, null);
    };
    addEventListener("pointermove", move, { passive: true, signal: over.signal });
    addEventListener("pointerup", up, { signal: over.signal });
    addEventListener("pointercancel", up, { signal: over.signal });
  };
  const dotCount = dots?.length ?? 0;
  return (
    <Slider.Root
      thumbAlignment="edge-client-only"
      value={value}
      min={min}
      max={max}
      step={step}
      onValueChange={(v) => onValueChange(v as number)}
      onValueCommitted={(v) => onValueCommitted(v as number)}
      aria-label={ariaLabel}
      {...focusRing}
      className="group/effort min-w-0"
    >
      <Slider.Control onPointerDownCapture={down} className={cn("relative flex cursor-grab touch-none items-center data-dragging:cursor-grabbing", compact ? "h-6 pointer-coarse:h-9" : "h-7 pointer-coarse:h-10")}>
        <Slider.Track ref={track} data-track className="relative h-(--eh) w-full rounded-full bg-fill-2 shadow-[inset_0_1px_2px_oklch(0_0_0/0.12)]">
          <span aria-hidden data-tint-surface="" className="pointer-events-none absolute inset-0" style={{ "--frac": frac } as CSSProperties}>
            {dots &&
              dots.map((l, k) => (
                <span
                  key={l}
                  className={cn("absolute top-1/2 size-1 -translate-1/2 rounded-full transition-colors duration-(--dur-2)", k === activeDot ? "bg-transparent" : "bg-ink-4")}
                  style={{ left: `calc(var(--eh) / 2 + (100% - var(--eh)) * ${dotCount > 1 ? k / (dotCount - 1) : 0})` }}
                />
              ))}
            <span ref={tube} className="effort-tube absolute inset-0 rounded-full" />
            <span className="effort-knob group-data-in/effort:outline-2 group-data-in/effort:outline-offset-1 group-data-in/effort:outline-ink-3" />
          </span>
          <Slider.Thumb getAriaValueText={getAriaValueText} aria-label={ariaLabel} className="size-(--eh) opacity-0 outline-none" />
        </Slider.Track>
      </Slider.Control>
    </Slider.Root>
  );
}

/** The effort slider. value: the level in use (set, or the agent's own); set sends one, and says
 *  whether it was taken: till the session's state says so, the slider stays where it was let go.
 *  aside: what sits at the track's right (UltraCode's switch); tag: words before the level's name
 *  (UltraCode, when on).
 *  bare: no line of words over the track (the phone's layout under a list of models: a rule over
 *  it says what it is, kumo 2026-11-25). page: a line of a page of rows (a role's, roleboard.tsx),
 *  its words as the rows' are, the splash behind not moved by it. loose: value is the level a
 *  start would run at, not one set: let go of there, it is set. compact: flush 20px track for
 *  AgentCard (kumo, 2026-12-21). */
export function EffortSlider({ levels, value, set, aside, tag, bare, page, loose, compact }: { levels: string[]; value?: string; set: (level: string) => Promise<boolean>; aside?: ReactNode; tag?: ReactNode; bare?: boolean; page?: boolean; loose?: boolean; compact?: boolean }) {
  useLang();
  const [want, setWant] = useState<string | null>(null);
  const [drag, setDrag] = useState<number | null>(null);
  if (want !== null && value === want) setWant(null);
  const rest = restAt(levels, want ?? value);
  const i = drag ?? rest.i;
  const known = rest.known || drag !== null;
  const n = levels.length;
  const frac = n > 1 ? i / (n - 1) : 0;
  // The splash behind, where there is one, goes with the level (splash/).
  useEffect(() => void (known && !page && effortAt(levels[i] ?? "", frac)), [i, known]);
  const commit = (k: number) => {
    setDrag(null);
    const level = levels[k];
    if (!level || (level === (want ?? value) && !(loose && want === null))) return;
    setWant(level);
    void set(level).then((ok) => ok || setWant(null));
  };
  const name = (
    <span key={known ? levels[i] : ""} className={cn("g-fade whitespace-nowrap", page ? "text-[15px]" : compact ? "text-xs font-medium" : "text-sm font-medium", !!aside && "justify-self-center", known ? "text-ink-2" : "text-ink-3")}>
      {known ? levelName(levels[i]!) : ""}
    </span>
  );
  return (
    <div
      data-compact={compact ? "" : undefined}
      className={cn("effort-slider select-none [-webkit-touch-callout:none]", compact ? "px-0 py-0.5" : cn("px-2.5", bare ? "py-0.5" : "pt-1.5 pb-2"))}
      onKeyDown={(e) => SLIDER_KEY.test(e.key) && e.stopPropagation()}
      style={{ "--eh": compact ? "20px" : "24px" } as CSSProperties}
    >
      {/* With a key beside it (UltraCode), two columns: the track and that key, the level's name over
          the key, centred on it (the user, 2026-11-06). Without one, the track the whole width, the
          name at the end of the line over it: nothing left empty at its right (the user, 2026-11-06). */}
      <div className={cn("grid items-center", compact ? "gap-x-2.5" : "gap-x-3", aside ? "grid-cols-[minmax(0,1fr)_auto]" : "grid-cols-1")}>
        <div className={cn("flex min-w-0 items-center justify-between gap-2", page ? "h-12 text-[15px]" : compact ? "h-5 text-xs" : "h-6 text-xs", bare && !tag && "hidden")}>
          <span className={page ? undefined : "text-ink-3"}>{t("composer.effort")}</span>
          <span className="flex min-w-0 items-center gap-2">
            {tag}
            {!aside && name}
          </span>
        </div>
        {aside && !bare && name}
        <LiquidTrack
          value={i}
          min={0}
          max={Math.max(0, n - 1)}
          step={1}
          stops={n}
          dots={levels}
          activeDot={i}
          compact={compact}
          ariaLabel={t("composer.effort")}
          getAriaValueText={(_, v) => (known ? levelName(levels[v] ?? "") : "")}
          onValueChange={(v) => (v !== i && buzz(), setDrag(v))}
          onValueCommitted={(v) => commit(v)}
        />
        {aside && <span className="justify-self-center">{aside}</span>}
      </div>
    </div>
  );
}

/** Continuous 0..99% quota limit slider (100 = unlimited), reusing LiquidTrack's exact jelly tube & white knob. */
export function QuotaLimitSlider({
  value,
  onChange,
  onCommit,
  ariaLabel,
}: {
  /** 0..99% cap, or undefined for unlimited (rests at 100). */
  value: number | undefined;
  onChange?: (cap: number | undefined) => void;
  onCommit: (cap: number | undefined) => void;
  ariaLabel: string;
}) {
  useLang();
  const [drag, setDrag] = useState<number | null>(null);
  const rest = value === undefined ? 100 : Math.max(0, Math.min(99, Math.round(value)));
  const cur = drag ?? rest;
  const toCap = (v: number) => (v >= 100 ? undefined : Math.max(0, Math.min(99, Math.round(v))));
  return (
    <div
      className="effort-slider select-none [-webkit-touch-callout:none]"
      onKeyDown={(e) => SLIDER_KEY.test(e.key) && e.stopPropagation()}
      style={{ "--eh": "24px" } as CSSProperties}
    >
      <LiquidTrack
        value={cur}
        min={0}
        max={100}
        step={1}
        stops={11}
        ariaLabel={ariaLabel}
        getAriaValueText={(_, v) => (v >= 100 ? t("quota.unlimited") : `${v}%`)}
        onValueChange={(v) => {
          setDrag(v);
          onChange?.(toCap(v));
        }}
        onValueCommitted={(v) => {
          setDrag(null);
          onCommit(toCap(v));
        }}
      />
    </div>
  );
}
