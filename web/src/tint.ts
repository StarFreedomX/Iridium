// 颜色 (kumo #301, #307): what the phone's dock key, the sheet's grip and the home's line are
// drawn in, kept on this device. 流动 by default, the colours drifting round (wavehue.ts; kumo,
// 2026-12-15), 黑白 ink on paper (black in the light theme, white in the dark), or one colour chosen as a
// tag's is (a preset or any HEX, colors.tsx ColorDots), drawn as a slight fixed gradient, a little
// see-through, fitted to either theme (styles.css [data-tint]). The root's data-tint, --tint and
// --tint-on alone carry it: turning it over redraws nothing.
import type { Color } from "./api/types.gen";
import { deviceSetting } from "./devicesetting";
import { colorVar, inkOn, isColor } from "./tagcolor";

export type Tint = "ink" | "wave" | Color;

/** A 颜色 as said (kept, told by the app). */
export const isTint = (v: unknown): v is Tint => v === "ink" || v === "wave" || (typeof v === "string" && isColor(v));

const tint = deviceSetting<Tint>("tint", (v) => (isTint(v) ? v : "wave"), "wave");

const show = (t: Tint) => {
  const root = document.documentElement;
  const fixed = t !== "ink" && t !== "wave";
  root.dataset.tint = fixed ? "fixed" : t;
  if (fixed) {
    root.style.setProperty("--tint", colorVar(t));
    root.style.setProperty("--tint-on", inkOn(t));
  } else {
    root.style.removeProperty("--tint");
    root.style.removeProperty("--tint-on");
  }
};

/** A pack's colour in its place (packs.tsx), none of this device's changed. */
let over: Color | undefined;

/** 颜色 as it is drawn: a pack's, else this device's. */
export const tintNow = (): Tint => over ?? tint.now();

/** Draws c in 颜色's place; none: 颜色 again. */
export function overTint(c?: Color) {
  const next = c && isColor(c) ? c : undefined;
  if (over === next) return;
  over = next;
  show(tintNow());
  tint.set(tint.now()); // who listens is told
}

/** This device's 颜色. */
export const chosenTint = tint.now;

/** Sets this device's 颜色, kept. */
export function setTint(t: Tint) {
  show(over ?? t);
  tint.set(t);
}

/** 颜色 as the setting shows it. */
export const useTint = tint.use;

/** Whenever it changes (wavehue.ts starts or stops its drift). */
export const onTint = tint.listen;

/** The root as kept, at the page's start. */
export function restoreTint() {
  show(tint.now());
}
