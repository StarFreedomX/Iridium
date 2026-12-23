// A card's banner (kumo, 2026-11-16: not a grey strip): two pale colours, its colour tag's, else its
// face's own two, else of the hue its name hashes to (kumo, 2026-12-23: the face itself blurred over it
// mixed black, brown and beige to mud). One implementation for the profile card, the role card and
// their editing.
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import type { Color } from "./api/types.gen";
import { beside, huesOfFace, seedHue, type Two } from "./hues";
import { colorVar } from "./tagcolor";

/** Fills its parent (which is `relative overflow-hidden`) with the banner's colours (styles.css
 *  .face-glow). The face is the one drawn in [data-glow-face] of the same [data-glow]; none there:
 *  its name's hue (a command's card, its face of no colour). color: its colour tag. */
export function FaceGlow({ seed, color }: { seed: string; color?: Color }) {
  const own = useRef<HTMLSpanElement>(null);
  const [hues, setHues] = useState<Two | null>(null);
  const tagged = !!color;
  // Before the first paint, and as the face's picture comes or is another.
  useLayoutEffect(() => {
    const face = tagged ? null : own.current?.closest("[data-glow]")?.querySelector<HTMLElement>("[data-glow-face]");
    if (!face) return;
    let live = true;
    const set = (v: Two | null) => setHues((was) => (was && v && was[0] === v[0] && was[1] === v[1] ? was : v));
    const read = () => {
      const h = huesOfFace(face);
      if (h instanceof Promise) void h.then((v) => live && set(v));
      else set(h);
    };
    read();
    // An image's load does not bubble.
    face.addEventListener("load", read, true);
    return () => {
      live = false;
      face.removeEventListener("load", read, true);
    };
  });
  // A colour changed later glides; the first is there at once.
  useEffect(() => {
    let id = requestAnimationFrame(() => (id = requestAnimationFrame(() => own.current?.setAttribute("data-live", ""))));
    return () => cancelAnimationFrame(id);
  }, []);
  const [a, b] = hues ?? beside(seedHue(seed));
  const style: CSSProperties & Record<`--${string}`, string | number> = color ? { "--glow-tag": colorVar(color) } : { "--glow-h": a, "--glow-i": b };
  return <span ref={own} aria-hidden data-tagged={tagged || undefined} className="face-glow pointer-events-none absolute inset-0" style={style} />;
}
