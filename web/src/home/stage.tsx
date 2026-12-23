// The page's side of the home's stage (stage-engine.ts draws it and moves what is on it): the canvas, the
// hand on it, the pictures of the faces that walk there. A press on a face takes it in hand; elsewhere on
// the page, held, it gathers a wave, the longer the stronger, let go as the hand is (kumo, 2026-12-22).
import { useEffect, useRef, useState } from "react";
import { craft, type Craft, type Planet } from "../../../internal/webapp/web/planet.js";
import { useFaceSrc } from "../chat/channel/face";
import { AGAIN_AFTER, opened } from "../stream";
import { onTint, tintNow } from "../tint";
import { Avatar, Logo, PHONE } from "../ui";
import { waveTint } from "../wavehue";
import { SIZE, nearBall, type Walker } from "./balls";
import type { Said, Tell } from "./stage-engine";
import { loadPictureFromSrc, pictureOf } from "./worn";

/** Never the stage's: keys, fields, the phone's foot and its sheet's pull. */
const TAKEN = "button, a, input, textarea, select, [role=button], [data-sheet-pull], [data-home-bar], [data-app-drag]";

/** The one stage, made once and kept while the page is open (kumo, 2026-12-23): gone from the home page and
 *  come back, the line and those on it are where they were. pics: the faces' pictures, drawn once. */
let only: Craft<Said, Tell> | null = null;
let stood = "", turns = 0;
/** Off the page a minute, or the page out of sight ten, its pixels are let go, those on it kept: a canvas as
 *  large as the window holds 130 MB in WebKit as long as it has a size, drawn or not (measured, macOS 27). */
const LET_GO = 60_000;
let resting: ReturnType<typeof setTimeout> | undefined, small = false;
const rest = (ms: number) => {
  clearTimeout(resting);
  resting = setTimeout(() => ((stood = ""), (small = true), only?.tell({ size: [1, 1, 1] })), ms);
};
export const pics = new Map<string, { pic: ImageBitmap; bare: boolean }>();
const wanted = new Set<string>();
/** Made ahead (main.tsx): its script read, its shaders worked out. */
export function warmStage() {
  if ((only && !only.lost) || typeof ResizeObserver === "undefined") return;
  only?.end();
  stood = "";
  wanted.clear();
  only = craft<Said, Tell>({
    className: "home-stage",
    worker: () => new Worker(new URL("./stage-engine.ts", import.meta.url), { type: "module", name: "stage" }),
    engine: () => import("./stage-engine"),
  });
  only.tell({ on: false });
}

export type Stage = {
  /** Done once it is drawn here, or cannot be. */
  ready: Promise<void>;
  tell: (m: Tell) => void;
  /** Whether a face is under that press. */
  hit: (e: { clientX: number; clientY: number }) => boolean;
  /** One off the planet and in that pointer's hand. */
  take: (w: Walker, clientX: number, clientY: number, pointerId: number) => void;
  close: () => void;
};

export function mountStage(host: HTMLElement, { planet, onStick, onWant, onNear, onNone }: {
  planet: () => Planet | null;
  onStick: (key: string, clientX: number, clientY: number) => void;
  onWant: (key: string) => void;
  /** A face is by the hand, or one is in it: the line's readout of a day gives way. */
  onNear: (near: boolean) => void;
  /** Nothing can be drawn here: the page draws the line. */
  onNone: () => void;
}): Stage {
  let has: Craft<Said, Tell>, stand = "", turn = 0, done: () => void, paused = false;
  const ready = new Promise<void>((r) => (done = r));
  // How it stands, for another to take its place (the graphics card let go of it).
  const kept: Tell = {};
  let balls: NonNullable<Said["at"]> = [], since = 0, mouse: { x: number; y: number } | null = null, near = false;
  let hand: { id: number; key?: string; touch: boolean; trail: { t: number; x: number; y: number }[] } | null = null;

  const look = () => {
    const is = !!hand || (!!mouse && nearBall(balls, mouse.x, mouse.y));
    if (is !== near) onNear((near = is));
  };
  const say = (m: Said) => {
    if (m.lost) return void (document.hidden || take());
    if (m.none) return (has.canvas.remove(), onNone(), done());
    if (m.drawn && m.drawn === turn) ((has.canvas.style.opacity = ""), done());
    if (m.want) (wanted.add(m.want), onWant(m.want));
    if (m.at) ((balls = m.at), (since = performance.now()), look());
    if (m.stick) {
      const r = host.getBoundingClientRect();
      onStick(m.stick.key, r.left + m.stick.x, r.top + m.stick.y);
    }
  };
  const tell = (m: Tell) => {
    // Its box is the last it needs to be drawn right here.
    if (m.box && !turn) m = { ...m, turn: (turn = ++turns) };
    const { size, box, days, pool, away, ink, dark, calm, busy, on, planet } = m;
    for (const [k, v] of Object.entries({ size, box, days, pool, away, ink, dark, calm, busy, on, planet })) if (v !== undefined) Object.assign(kept, { [k]: v });
    has.tell(m);
  };
  const place = () => {
    const { width, height } = host.getBoundingClientRect();
    return `${width} ${height} ${document.documentElement.dataset.theme}`;
  };
  const take = () => {
    clearTimeout(resting);
    small = false;
    warmStage();
    has = only!;
    has.hear = say;
    // As it was left, in a page as large: seen at once; else as it is drawn.
    has.canvas.style.opacity = stood === place() ? "" : "0";
    host.prepend(has.canvas);
    turn = 0;
    if (has.none) say({ none: true });
    else {
      if (kept.size) tell(kept);
      for (const k of wanted) if (!pics.has(k)) onWant(k);
    }
  };
  take();

  const fit = () => {
    const { width, height } = host.getBoundingClientRect();
    if (width && height) (tell({ size: [width, height, Math.min(2, devicePixelRatio || 1)] }), (stand = place()));
  };
  const ro = new ResizeObserver(fit);
  ro.observe(host);
  fit();

  // --- its colours: as the page has them, looked at anew as they drift (wavehue.ts) ---
  const probe = document.createElement("span");
  probe.hidden = true;
  probe.dataset.tintSurface = "";
  const offWave = waveTint(probe);
  for (const c of ["--wave-a", "--wave-b", "--ground,var(--paper)"]) probe.appendChild(document.createElement("i")).style.color = `var(${c})`;
  host.append(probe);
  const root = document.documentElement, night = matchMedia("(prefers-color-scheme: dark)"), quiet = matchMedia("(prefers-reduced-motion: reduce)");
  let inks = "", turning: ReturnType<typeof setInterval> | undefined;
  const ink = () => {
    const [a, b, paper] = [...probe.children].map((e) => getComputedStyle(e).color) as [string, string, string], all = `${a}${b}${paper}`;
    if (all === inks) return;
    inks = all;
    tell({ ink: { a, b, paper }, dark: root.dataset.theme ? root.dataset.theme === "dark" : night.matches });
  };
  const seen = () => {
    const on = !document.hidden && !paused;
    document.hidden ? rest(LET_GO * 10) : clearTimeout(resting);
    if (on && (has.lost || small)) take();
    tell({ on });
    clearInterval(turning);
    if (on && tintNow() === "wave") turning = setInterval(ink, 1000);
    if (on) ink();
  };
  const calm = () => tell({ calm: quiet.matches });
  document.addEventListener("visibilitychange", seen);
  night.addEventListener("change", ink);
  quiet.addEventListener("change", calm);
  const offTint = onTint(() => requestAnimationFrame(seen));
  const mo = new MutationObserver(ink);
  mo.observe(root, { attributes: true, attributeFilter: ["data-theme", "data-tint"] });
  // The pane's own ground, a pack's (packs.tsx useGround).
  const pane = host.closest("main");
  if (pane) mo.observe(pane, { attributes: true, attributeFilter: ["style", "class"] });
  (calm(), seen());

  // --- the hand ---
  // Where it is in the window: looked at as a hand comes, not at each of its moves.
  let rect = host.getBoundingClientRect();
  const enter = () => (rect = host.getBoundingClientRect());
  const at = (e: { clientX: number; clientY: number }) => [e.clientX - rect.left, e.clientY - rect.top] as const;
  // Where the faces are by now, from where they were told to be.
  const under = (e: { clientX: number; clientY: number }, reach = SIZE / 2 + 5) => {
    const [x, y] = at(e), dt = Math.min(0.08, (performance.now() - since) / 1000);
    let best: string | undefined, least = reach;
    for (const b of balls) {
      const d = b.had ? Math.hypot(b.x + b.vx * dt - x, b.y + b.vy * dt - SIZE / 2 - y) : 1e9;
      if (d < least) ((least = d), (best = b.key));
    }
    return best;
  };
  const down = (e: PointerEvent) => {
    if (hand || (e.pointerType === "mouse" && e.button !== 0) || (e.target as Element | null)?.closest?.(TAKEN)) return;
    enter();
    const touch = e.pointerType !== "mouse", key = under(e, SIZE / 2 + (touch ? 10 : 5)), [x, y] = at(e);
    if (!key && planet()?.hit(e)) return;
    e.preventDefault();
    getSelection()?.removeAllRanges();
    hand = { id: e.pointerId, key, touch, trail: [{ t: e.timeStamp, x, y }] };
    try {
      host.setPointerCapture(e.pointerId);
    } catch {
      /* gone already */
    }
    if (key && !touch) host.style.cursor = "grabbing";
    const big = touch || host.hasAttribute("data-upright") || matchMedia(PHONE).matches;
    tell(key ? { grab: { key, x, y, touch } } : { press: { x, y, big } });
    look();
  };
  const move = (e: PointerEvent) => {
    if (e.pointerType === "mouse") {
      const [x, y] = at(e);
      mouse = { x, y };
      look();
    }
    if (!hand || e.pointerId !== hand.id) return;
    const [x, y] = at(e);
    hand.trail.push({ t: e.timeStamp, x, y });
    while (hand.trail.length > 2 && e.timeStamp - hand.trail[0]!.t > 90) hand.trail.shift();
    tell({ move: { x, y } });
  };
  const up = (e: PointerEvent) => {
    if (!hand || e.pointerId !== hand.id) return;
    const h = hand, a = h.trail[0]!, z = h.trail.at(-1)!, ms = z.t - a.t, flick = h.key && ms > 8 && e.timeStamp - z.t < 70;
    hand = null;
    if (!h.touch) host.style.cursor = "";
    if (h.key) tell({ drop: { vx: flick ? ((z.x - a.x) / ms) * 1000 : 0, vy: flick ? ((z.y - a.y) / ms) * 1000 : 0 } });
    else tell({ free: e.type === "pointerup" });
    look();
  };
  const away = () => ((mouse = null), look());
  // A finger on it is the stage's: no scroll, no drawer, no menu held out.
  const touch = (e: TouchEvent) => {
    if (hand && e.cancelable) (e.preventDefault(), e.stopPropagation());
  };
  const menu = (e: Event) => {
    if (hand?.touch) e.preventDefault();
  };
  host.addEventListener("pointerdown", down);
  host.addEventListener("pointermove", move);
  host.addEventListener("pointerup", up);
  host.addEventListener("pointercancel", up);
  host.addEventListener("pointerenter", enter);
  host.addEventListener("pointerleave", away);
  host.addEventListener("touchmove", touch, { passive: false });
  host.addEventListener("contextmenu", menu);

  return {
    ready,
    tell: (m) => {
      if (m.on === undefined) return tell(m);
      paused = !m.on;
      seen();
    },
    hit: (e) => !!under(e),
    take: (who, clientX, clientY, id) => {
      enter();
      const [x, y] = at({ clientX, clientY }), touch = mouse === null;
      hand = { id, key: who.key, touch, trail: [{ t: performance.now(), x, y }] };
      try {
        host.setPointerCapture(id);
      } catch {
        /* gone already */
      }
      tell({ unwear: { who: { key: who.key, pic: who.pic, custom: who.custom, person: who.person }, x, y, held: true, touch } });
      look();
    },
    close: () => {
      host.removeEventListener("pointerdown", down);
      host.removeEventListener("pointermove", move);
      host.removeEventListener("pointerup", up);
      host.removeEventListener("pointercancel", up);
      host.removeEventListener("pointerenter", enter);
      host.removeEventListener("pointerleave", away);
      host.removeEventListener("touchmove", touch);
      host.removeEventListener("contextmenu", menu);
      document.removeEventListener("visibilitychange", seen);
      night.removeEventListener("change", ink);
      quiet.removeEventListener("change", calm);
      offTint?.();
      offWave?.();
      clearInterval(turning);
      mo.disconnect();
      ro.disconnect();
      stood = stand;
      tell({ on: false });
      has.hear = null;
      has.canvas.remove();
      probe.remove();
      rest(LET_GO);
    },
  };
}

/** The faces asked for, drawn once out of sight for their pictures; the stage draws those. */
export function Wardrobe({ walkers, onPic }: { walkers: Walker[]; onPic: (w: Walker, pic: ImageBitmap, bare: boolean) => void }) {
  return (
    <div aria-hidden className="pointer-events-none absolute top-0 left-0 size-0 overflow-hidden opacity-0">
      {walkers.map((w) => (
        <Hanger key={w.key} w={w} onPic={onPic} />
      ))}
    </div>
  );
}

function Hanger({ w, onPic }: { w: Walker; onPic: (w: Walker, pic: ImageBitmap, bare: boolean) => void }) {
  const el = useRef<HTMLSpanElement>(null), told = useRef(onPic), [had, setHad] = useState(false);
  told.current = onPic;
  const sessionSrc = useFaceSrc(w.session ?? "");
  const hasOwnUrl = Boolean(w.avatar || w.session);
  const src = w.avatar || (w.session ? sessionSrc : "");
  const bare = !hasOwnUrl && !w.person && !!w.agent;
  // A glyph face (an emoji on a pale ground, its version "g…") closer, so no pale ground rims it (kumo, 2026-12-08).
  const glyph = /^p:g/.test(w.pic);
  useEffect(() => {
    let on = true, t: ReturnType<typeof setTimeout> | undefined;
    if (hasOwnUrl) {
      if (!src) return;
      let waiting = false, misses = 0;
      const run = async () => {
        waiting = false;
        clearTimeout(t);
        const res = await loadPictureFromSrc(src, glyph);
        if (!on) {
          if (res.status === "ok") res.pic.close?.();
          return;
        }
        if (res.status === "ok") {
          opened.delete(onOpen);
          told.current(w, res.pic, false);
          return;
        }
        if (res.status === "blocked") {
          opened.delete(onOpen);
          return;
        }
        waiting = true;
        const after = AGAIN_AFTER[misses++];
        if (after !== undefined) t = setTimeout(() => void run(), after);
      };
      const onOpen = () => {
        if (!on || !waiting) return;
        misses = 0;
        void run();
      };
      opened.add(onOpen);
      void run();
      return () => {
        on = false;
        clearTimeout(t);
        opened.delete(onOpen);
      };
    }
    let tries = 0;
    const take = async () => {
      const img = el.current?.querySelector("img");
      if (img && !img.complete) await img.decode().catch(() => {});
      const pic = on && el.current ? await pictureOf(el.current, bare) : null;
      if (!on) return;
      if (pic) return (told.current(w, pic, bare), setHad(true));
      if (++tries < 6) t = setTimeout(() => void take(), 300 * tries);
    };
    void take();
    return () => {
      on = false;
      clearTimeout(t);
    };
  }, [w.key, hasOwnUrl, src]);
  if (hasOwnUrl || had) return null;
  return (
    <span ref={el} className="block" style={{ width: SIZE, height: SIZE }}>
      {bare ? <Logo agent={w.agent!} size={SIZE} /> : <Avatar name={w.name} pattern={w.pattern} size={SIZE} />}
    </span>
  );
}
