// How the effort slider's fill moves (chat/effort.tsx; chat/liquidpaint.ts draws it): an ordinary one,
// always just to the knob (kumo, 2026-12-23: no liquid drawn out after it). The knob is under the
// finger that holds it and glides to its stop let go, no bounce. The colours in the fill drift along
// it, a little faster the higher the level. Moving, it is drawn at the screen's rate; at rest thirty
// times a second; the page's styles are never worked out for it.
import { givePainter, inks, lch, takePainter, type Lch } from "./liquidpaint";

/** The knob's glide to its stop, a spring damped just so that it never goes past: there in some 200 ms. */
const GLIDE = 26;
/** The colours' pace, px a second, at the lowest level and what the highest adds. */
const PACE = 8, FASTER = 14;

export type Flowing = {
  /** The knob is to go to `to`, or is held at `held` (0..1 of its way). */
  aim(to: number, held: number | null): void;
  stop(): void;
};

/** Runs the fill in tube with knob over it. tube carries 通用渐变 (its color and border colour are
 *  --wave-a and --wave-b: motion.css .effort-tube). still: a screenshot is taken, all goes where it is
 *  to be at once. With no WebGL2, or its context lost, the tube is data-flat: its gradient alone. */
export function flowIn(tube: HTMLElement, knob: HTMLElement, start: number, still: boolean): Flowing {
  const p = takePainter();
  if (p) tube.prepend(p.canvas);
  else tube.dataset.flat = "";
  let to = start, held: number | null = null;
  // Where the knob is and the level its colours are at, 0..1; how far they have drifted (px), the time (s).
  let at = start, speed = 0, level = start, flow = (performance.now() / 100) % 6000, time = flow / 10;
  let width = 0, height = 0;
  let then = 0, frame = 0, later: ReturnType<typeof setTimeout> | undefined;
  let looked = -Infinity, seen = "", a: Lch = [0, 0, 0], b = a;

  const draw = (now: number) => {
    if (!width) return;
    const x = at * (width - height);
    knob.style.transform = `translateX(${x.toFixed(2)}px)`;
    if (!p) return;
    if (p.lost()) return void (tube.dataset.flat = "");
    if (now - looked > 300) {
      looked = now;
      const s = getComputedStyle(tube), all = `${s.color}|${s.borderTopColor}`;
      if (all !== seen) ((seen = all), ([a, b] = all.split("|").map(lch) as [Lch, Lch]));
    }
    p.paint({ width, height, end: x + height / 2, flow, time, level, inks: inks(a, b, level) });
  };
  const tick = (now: number) => {
    const dt = Math.min(0.05, Math.max(0, now - then) / 1000);
    then = now;
    if (held !== null) ((at = held), (speed = 0));
    else {
      const off = at - to, by = (speed + GLIDE * off) * dt, left = Math.exp(-GLIDE * dt);
      ((at = to + (off + by) * left), (speed = (speed - GLIDE * by) * left));
    }
    level += (to - level) * (1 - Math.exp(-dt * 7));
    flow += (PACE + FASTER * level) * dt;
    time += (0.6 + 0.5 * level) * dt;
    const quiet = held === null && Math.abs(at - to) < 2e-4 && Math.abs(speed) < 0.01;
    if (quiet) ((at = to), (speed = 0));
    draw(now);
    if (!quiet) frame = requestAnimationFrame(tick);
    else if (p) later = setTimeout(() => (frame = requestAnimationFrame(tick)), 24);
  };
  const go = () => {
    cancelAnimationFrame(frame);
    clearTimeout(later);
    // Its first step is one frame's, not all since the last of the slow frames at rest.
    if (performance.now() - then > 20) then = performance.now() - 8;
    if (!still) frame = requestAnimationFrame(tick);
    else ((at = level = to), draw(performance.now()));
  };
  // Measured as it is laid out, before it is first seen, and drawn then at once.
  const ro = new ResizeObserver(() => {
    ((width = tube.clientWidth), (height = tube.clientHeight));
    draw(performance.now());
  });
  ro.observe(tube);
  go();
  return {
    aim(t, h) {
      if (t === to && h === held) return;
      ((to = t), (held = h));
      go();
    },
    stop() {
      cancelAnimationFrame(frame);
      clearTimeout(later);
      ro.disconnect();
      if (p) givePainter(p);
    },
  };
}
