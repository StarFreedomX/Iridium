// A banner with no background of its own (kumo, 2026-11-16: not a grey strip): the face itself,
// drawn large and out of focus behind it, so the banner takes the face's colours. One
// implementation for the profile card and the role card.
import type { ReactNode } from "react";

/** A hue (OKLCH degrees) a string hashes to (FNV-1a), the same on every device. */
function hueOf(seed: string): number {
  let h = 0x811c9dc5;
  for (let i = 0; i < seed.length; i++) h = Math.imul(h ^ seed.charCodeAt(i), 0x01000193);
  return (h >>> 0) % 360;
}

/** Fills its parent (which is `relative overflow-hidden`) with children, a face, blurred and
 *  enlarged; a light wash over it keeps what stands on the banner readable in both themes.
 *  Never the page's own ground (kumo, 2026-12-08: no plain white or black band): under the face a
 *  soft colour its seed hashes to, the face over it multiplied (light) or screened (dark), so a
 *  white or a black face lets that colour through and a coloured one keeps its own. No children:
 *  the colour alone (a command's card, its face of no colour). */
export function FaceGlow({ seed, children }: { seed: string; children?: ReactNode }) {
  const h = hueOf(seed);
  return (
    <span aria-hidden className="pointer-events-none absolute inset-0 overflow-hidden bg-(--band) [--band:oklch(0.93_0.04_var(--h))] dark:[--band:oklch(0.3_0.05_var(--h))]" style={{ ["--h" as string]: h }}>
      {children && <span className="absolute top-1/2 left-1/2 grid -translate-x-1/2 -translate-y-1/2 scale-[9] place-items-center opacity-90 mix-blend-multiply blur-[5px] saturate-[1.6] dark:mix-blend-screen">{children}</span>}
      <span className="absolute inset-0 bg-linear-to-b from-transparent to-(--paper) opacity-35" />
    </span>
  );
}
