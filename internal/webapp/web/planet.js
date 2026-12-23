// The page's side of the planet (planet-engine.js draws it): where it stands, which one, the eight dots
// that switch it, and the hand on it. The gate pages and the starting page take this file as it is
// (/_ir/planet.js); web/ bundles it (web/src/planet.tsx).

export const PLANETS = ["mercury", "venus", "earth", "mars", "jupiter", "saturn", "uranus", "neptune"];
const NAMES = { zh: ["水星", "金星", "地球", "火星", "木星", "土星", "天王星", "海王星"], en: ["Mercury", "Venus", "Earth", "Mars", "Jupiter", "Saturn", "Uranus", "Neptune"] };
// A little larger or smaller than each other, not to scale (kumo, 2026-12-22).
const SIZE = { mercury: 0.82, venus: 0.95, earth: 0.97, mars: 0.87, jupiter: 1.13, saturn: 0.86, uranus: 1.03, neptune: 1.01 };
const DOTS = [[8, "#b9b4ae", "#8d8781"], [11, "#f0d9ae", "#cfa66a"], [11.5, "#86c0ea", "#3f7fb5"], [9, "#e2a07e", "#b5603f"], [18, "#e9d2b4", "#b98d65"], [15.5, "#efdcae", "#c5a466"], [13.5, "#bfe6e6", "#7cbcc4"], [13, "#8fb0ee", "#4a6bc2"]];
const KEY = "ir-planet", SINCE = "ir-planet-since", DRAWN = "ir-planet-drawn";
const TAKEN = "button, a, input, textarea, select, form, label, [role=button], [role=dialog], [data-app-drag]";

/** This tab's planet: one at random as it is opened, the same on every page it goes to after. */
export function current() {
  let n = null;
  try { n = sessionStorage.getItem(KEY); } catch { /* storage unavailable */ }
  if (PLANETS.includes(n)) return n;
  return keep(PLANETS[Math.floor(Math.random() * PLANETS.length)]);
}
function keep(n) {
  try { sessionStorage.setItem(KEY, n); sessionStorage.setItem(SINCE, String(Date.now() / 1000)); } catch { /* storage unavailable */ }
  return n;
}
/** Since when it turns (s): its best side is to the front as it is chosen, and the next page goes on from there. */
function since() {
  let t = 0;
  try { t = Number(sessionStorage.getItem(SINCE)); } catch { /* storage unavailable */ }
  return t || Date.now() / 1000;
}

/** Whether this tab ever drew one: then the graphics card, refusing now, will not always. */
function drew(now) {
  try { return now ? (sessionStorage.setItem(DRAWN, "1"), true) : !!sessionStorage.getItem(DRAWN); } catch { return !!now; }
}

// Its few styles go with it, so the gate pages, the starting page and the app have the same.
const CSS = `
.ir-planet { position: absolute; display: block; pointer-events: none; user-select: none; -webkit-user-select: none; transition: opacity .28s ease; }
.ir-planets { --row: 24px; --more: 10px; display: flex; align-items: center; touch-action: none; }
.ir-planets button { display: grid; place-items: center; --k: 0; flex: none; width: calc(var(--row) + var(--more) * var(--k)); height: 30px; padding: 0; border: 0; border-radius: 10px; background: none; cursor: pointer; outline: none; opacity: calc(.6 + .4 * var(--k)); transition: width .32s cubic-bezier(.3, 1.2, .5, 1), opacity .18s; }
.ir-planets button:hover { opacity: 1; }
.ir-planets button[aria-pressed=true] { --k: 1; }
.ir-planets button > i { transform: scale(calc(1 + (var(--big) - 1) * var(--k))); }
/* Under a hand each is as large as it is near to it, at once. */
.ir-planets.drawn button { opacity: calc(.6 + .4 * var(--k)); cursor: grabbing; }
.ir-planets.drawn button, .ir-planets.drawn button > i { transition: none; }
.ir-planets button:focus-visible { box-shadow: 0 0 0 2px color-mix(in oklch, currentColor 35%, transparent); }
.ir-planets i { position: relative; display: block; border-radius: 50%; }
.ir-planets button > i { transition: transform .32s cubic-bezier(.3, 1.5, .5, 1); }
@media (prefers-reduced-motion: reduce) { .ir-planets button, .ir-planets button > i { transition: none; } }
.ir-planets i > i { position: absolute; left: -28%; right: -28%; top: 32%; height: 36%; border: 1.3px solid; transform: rotate(-20deg); }
.ir-wait { display: flex; align-items: center; justify-content: center; gap: 7px; height: 44px; }
.ir-wait > i { display: block; width: calc(11px * var(--size)); height: calc(11px * var(--size)); border-radius: 32%; background: linear-gradient(135deg, var(--light), currentColor); opacity: .32; animation: 1.9s ease-in-out infinite; animation-name: ir-wait, ir-wait-turn; }
@keyframes ir-wait {
  0%, 64%, 100% { translate: 0 0; scale: 1; opacity: .32; }
  21% { translate: 0 -13px; scale: 1.28; opacity: 1; }
  46% { translate: 0 2px; scale: .97; opacity: .5; }
}
/* Once right round, its light where it was: nothing to set back as it lies again. */
@keyframes ir-wait-turn { 0% { rotate: 0deg; } 50%, 100% { rotate: 360deg; } }
@media (prefers-reduced-motion: reduce) { .ir-wait > i { animation-name: ir-wait-still; } @keyframes ir-wait-still { 0%, 62%, 100% { opacity: .32; } 20% { opacity: 1; } } }
@media (max-width: 600px) { .ir-planets { --row: 22px; } .ir-planets button { height: 44px; } }
@media (pointer: coarse) and (min-width: 601px) { .ir-planets { --row: 30px; --more: 8px; } .ir-planets button { height: 44px; } }`;
function style() {
  if (document.adoptedStyleSheets.some((s) => s.irPlanet)) return;
  const s = new CSSStyleSheet();
  s.irPlanet = true;
  s.replaceSync(CSS);
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, s];
}

// Iridium's electrons, shell by shell from the innermost (kumo, 2026-12-22: the planet its nucleus, no line
// drawn for their ways): how many, how far out (in the planet's size), how far it is open to us and turned,
// its pace. Saturn's own ring lies where the fourth does: there that one stands across it.
const SHELLS = [[2, 1.25, 0.48, 0.89, 1.88], [8, 1.45, 0.335, -0.68, 1.56], [18, 1.68, 0.296, 0.96, 1.25], [32, 1.93, 0.352, 0, 1], [15, 2.14, 0.257, -0.78, 0.84], [2, 2.3, 0.218, 0.54, 0.69]];
/** How far they go from its middle, in the size asked for (`r`). */
export const REACH = 2.45;

/** A planet's place: its middle and size, and its electrons'. The larger the planet the wider they go, half as much.
 *  `fan`: how far the shells stand apart, less where there is no height for them. */
export function placed(name, cx, cy, r, tilt = -0.3, fan = 1) {
  const R = r * SIZE[name], q = (r + R) / 2, sat = name === "saturn", t = name === "uranus" ? tilt - 0.8 : sat ? Math.min(-0.2, tilt - 0.05) : tilt, u = Math.max(5.5, q * 0.086);
  return { cx, cy, r: R, tilt: t, rings: SHELLS.map(([n, d, open, turn, spin]) => ({ n, rx: q * d, ry: q * d * open, open, tilt: tilt + (sat && !turn ? 1.5 : turn) * fan, spin, u })) };
}

/** What of it is under (x, y), of its own box: its "ball", its "belt" (what goes round it; `ring`: which,
 *  as the engine counts them), or null. */
export function under(name, p, x, y) {
  const dx = x - p.cx, dy = y - p.cy, on = Math.hypot(dx, dy) < p.r, sat = name === "saturn";
  let best = null;
  const all = sat ? [{ rx: p.r * 1.52, ry: p.r * 0.62, tilt: p.tilt, u: p.r * 0.25 }, ...p.rings] : p.rings;
  all.forEach((g, ring) => {
    const ct = Math.cos(g.tilt), st = Math.sin(g.tilt), X = dx * ct + dy * st, Y = -dx * st + dy * ct, a = Math.atan2(Y / g.ry, X / g.rx);
    const off = Math.hypot(X - Math.cos(a) * g.rx, Y - Math.sin(a) * g.ry);
    // A finger's room at the least; the far half is behind the ball. Over the ball a tile alone, near enough.
    if (off < (on ? g.u * 0.75 : Math.max(g.u * 1.3, 15)) && !(on && Y < 0) && !(on && g.n < 18) && off < (best?.off ?? 1e9)) best = { what: "belt", ring, off };
  });
  return best ?? (on ? { what: "ball" } : null);
}

// A Mac's WebKit (the desktop app there, Safari) hands the page each frame a worker draws by way of several copies
// of the canvas: the home page's two, drawn by workers, held 325 MB and a third of a core in the graphics process,
// drawn in the page 121 MB and a tenth (measured, macOS 27).
const HERE = /^Apple/.test(navigator.vendor) && /^Mac/.test(navigator.platform) && !navigator.maxTouchPoints;

/** An engine and the canvas it draws on: in a worker of its own, in the page on a Mac's WebKit and where a worker
 *  cannot draw. What it is told before it is up is kept, to be told again to the one that takes its place. `canvas`
 *  changes as that comes. */
export function craft({ className, worker, engine }) {
  let w, send, up = false, over = false, log = [];
  const made = () => {
    const c = document.createElement("canvas");
    c.className = className;
    c.setAttribute("aria-hidden", "true");
    c.style.cssText = me.canvas?.style.cssText ?? "";
    me.canvas?.replaceWith(c);
    return (me.canvas = c);
  };
  const say = (m) => {
    if (over) return;
    if (m.none) return void inPage();
    if (m.up) return void ((up = true), (log = []));
    // The graphics card let go of it (a phone's page long out of sight): another in its place.
    if (m.lost) return void ((me.lost = true), me.hear?.({ lost: true }));
    me.hear?.(m);
  };
  const inPage = async () => {
    const given = !!w;
    w?.terminate();
    w = send = null;
    const { run } = await engine();
    if (over) return;
    const tell = run(given ? made() : me.canvas, (m) => queueMicrotask(() => say(m)));
    if (!tell) return void ((me.none = true), me.hear?.({ none: true }));
    // As a worker is told: what is said is a copy of its own, what it says comes after.
    send = (m) => tell(structuredClone(m));
    for (const m of log.splice(0)) send(m);
    up = true;
  };
  const me = {
    canvas: null,
    /** What hears it: who has it now. */
    hear: null,
    lost: false,
    /** Its pixels were let go: to be told its size, and drawn, again. */
    small: false,
    /** Where in the window it was as another page took it. */
    spot: null,
    /** Nothing can be drawn here. */
    none: false,
    tell(m) {
      if (!up) log.push(m);
      send?.(m);
    },
    end() {
      over = true;
      w ? w.terminate() : send?.({ on: false });
      me.canvas.remove();
    },
  };
  made();
  if (!HERE && typeof me.canvas.transferControlToOffscreen === "function") {
    try {
      w = worker();
      w.onmessage = (e) => say(e.data);
      w.onerror = () => !up && inPage();
      const off = me.canvas.transferControlToOffscreen();
      w.postMessage({ canvas: off }, [off]);
      send = (m) => w?.postMessage(m);
    } catch { inPage(); }
  } else inPage();
  return me;
}

// One planet in a page, made once and never let go (kumo, 2026-12-23: prepared ahead, nothing made as it is
// to be seen): where several pages want it, the one on top has it, and gives it back as it closes.
let only = null, turns = 0, refused = 0;
const pages = [];
const night = () => matchMedia("(prefers-color-scheme: dark)"), quiet = () => matchMedia("(prefers-reduced-motion: reduce)");
const isDark = () => (document.documentElement.dataset.theme ? document.documentElement.dataset.theme === "dark" : night().matches);
/** Makes it ahead of its page: its scripts read, its shaders and this tab's planet worked out. */
export function warm(of) {
  if (only && !only.lost) return;
  only?.end();
  only = craft({ className: "ir-planet", ...of });
  small();
}
// How it waits for a page: this tab's planet worked out, on a canvas of no size to speak of.
function small() {
  const name = current(), at = { size: [48, 48, 1], places: Object.fromEntries(PLANETS.map((n) => [n, placed(n, 24, 24, 9)])), move: { rx: 0, ry: 0 } };
  only.tell({ ...at, name, since: since(), dark: isDark(), still: quiet().matches, on: false, anew: true });
}
// On no page a minute, or the page out of sight ten, its pixels are let go: a canvas holds several pictures
// of its size in WebKit as long as it has one, drawn or not.
const LET_GO = 60_000;
let resting;
const rest = (ms) => {
  clearTimeout(resting);
  resting = setTimeout(() => ((only.key = null), (only.small = true), small()), ms);
};

// How long it waits to ask the graphics card again, each time.
const AGAIN = [300, 700, 1500, 3000, 6000, 12000];

/** Puts the planet in `host`. `layout(w, h)` says where: {box: [x, y, w, h] of the canvas in the host,
 *  places: one a planet, in the box, move: the wheel they ride as one is changed for another, its middle
 *  under the planet's: rx half its width, ry its height}. `worker()` a new worker of
 *  the engine, `engine()` the engine itself (where a worker cannot draw). `level`: which page is over which.
 *  `hand`: what the pointer is followed on; `blocked(e)`: where another's is under the hand. `stuck`: faces
 *  that were on it before. */
export function mount(host, { layout, worker, engine, level = 1, hand = host, busy, onLift, onStuck, onOff, blocked, stuck }) {
  style();
  const still = quiet(), nights = night(), root = document.documentElement;
  let name = current(), has = null, base, copy, done, at = null, corner = [0, 0], drawn = false, paused = false, turn = 0;
  const say = (m) => {
    if (m.lost) return void (document.hidden || take());
    if (m.none) {
      done();
      if (!drew() || refused === AGAIN.length) return void (base?.remove(), (base = null)); // no WebGL 2 here: the page alone
      // Taken from it as the page grew, and none given a moment after (a phone's): the plain ball, and asked again.
      has.lost = true;
      setTimeout(() => has?.lost && !document.hidden && take(), AGAIN[refused++]);
      return;
    }
    if (m.drawn === turn && !drawn) ((drawn = true), (refused = 0), drew(true), shown());
    if (m.stuck) onStuck?.(m.stuck);
    if (m.off) onOff?.(m.off);
    if (m.lift) lift(m);
  };
  const ready = new Promise((r) => { done = r; });
  // Made only now, until the graphics card has it: a plain ball where it will be, in its colours.
  const ground = () => {
    const p = at?.places[name], c = DOTS[PLANETS.indexOf(name)];
    if (base && p) Object.assign(base.style, { left: `${at.box[0] + p.cx - p.r}px`, top: `${at.box[1] + p.cy - p.r}px`, width: `${p.r * 2}px`, height: `${p.r * 2}px`, borderRadius: "50%", background: `radial-gradient(circle at 36% 30%, ${c[1]}, ${c[2]} 85%)` });
  };
  const shown = () => {
    const c = has.canvas, was = copy, wide = Math.round(at.size[0] * at.size[2]);
    copy = null;
    // Drawn is not yet on the page: till the picture there is as large as asked, it is the last page's, pulled to this size.
    const see = (left) => {
      if (has?.canvas !== c) return void (was?.remove(), done()); // another page's already
      if (left && c.width !== wide) return void requestAnimationFrame(() => see(left - 1));
      ((c.style.opacity = ""), done());
      was?.remove();
      if (was) (getComputedStyle(c).opacity, (c.style.transition = ""));
    };
    see(30);
    const b = base;
    base = null;
    if (b) setTimeout(() => b.remove(), 400);
  };
  const first = () => ({ size: at.size, places: at.places, move: at.move, name, since: since(), dark: isDark(), still: still.matches, on: !document.hidden && !paused, restore: stuck?.() ?? [], anew: true, from: came(), turn: (turn = ++turns) });
  // Where it stood in the page it comes straight from, as this one's box has it: it goes on from there.
  const came = () => {
    const f = has.spot;
    has.spot = null;
    return f && !still.matches ? { ...f, box: undefined, cx: f.cx - corner[0] - at.box[0], cy: f.cy - corner[1] - at.box[1] } : undefined;
  };
  // This page has it from now on.
  const take = () => {
    clearTimeout(resting);
    const fresh = !only || only.lost;
    if (fresh) warm({ worker, engine });
    has = only;
    has.hear = say;
    drawn = false;
    has.small = false;
    fit(true);
    // As it stands from the last time, in the same place: seen at once; else when it is drawn there.
    const key = at && JSON.stringify([at.box, at.places[name], isDark()]);
    has.canvas.style.opacity = key === has.key ? "" : "0";
    // Straight from another page: a picture of it stays where it was till it is drawn here, and goes on from there.
    copy?.remove();
    copy = null;
    if (has.spot && at) {
      const [x, y, w, h] = has.spot.box;
      has.canvas.style.transition = "none";
      copy = Object.assign(document.createElement("canvas"), { className: "ir-planet", ariaHidden: "true", width: has.canvas.width, height: has.canvas.height });
      Object.assign(copy.style, { left: `${x - corner[0]}px`, top: `${y - corner[1]}px`, width: `${w}px`, height: `${h}px`, transition: "none" });
      // Drawn in the page, a canvas has nothing to copy once it was shown, till it is drawn again.
      tell({ again: true });
      copy.getContext("2d").drawImage(has.canvas, 0, 0);
      host.prepend(copy);
    }
    host.prepend(has.canvas);
    if (fresh && !base) ((base = Object.assign(document.createElement("div"), { className: "ir-planet", ariaHidden: "true" })), has.canvas.before(base), ground());
    if (has.none) say({ none: true });
    else if (at) tell(first());
  };
  const fit = (quietly) => {
    const b = host.getBoundingClientRect(), had = !!at;
    if (!b.width || !b.height) return;
    corner = [b.left, b.top];
    const l = layout(b.width, b.height), [x, y, cw, ch] = l.box;
    if (has) Object.assign(has.canvas.style, { left: `${x}px`, top: `${y}px`, width: `${cw}px`, height: `${ch}px` });
    at = { size: [cw, ch, Math.min(2, devicePixelRatio || 1)], places: l.places, move: l.move, box: l.box };
    ground();
    if (!quietly) tell(had ? { size: at.size, places: at.places, move: at.move } : first());
  };
  const tell = (m) => has?.tell(m);
  const page = {
    level,
    /** On top again. */
    back() {
      const n = current();
      if (n !== name) ((name = n), subs.forEach((f) => f()));
      take();
    },
    /** Another is over it. */
    yield() {
      const p = drawn && at?.places[name];
      if (at) has.key = JSON.stringify([at.box, at.places[name], isDark()]);
      if (p) has.spot = { ...p, box: [at.box[0] + corner[0], at.box[1] + corner[1], at.box[2], at.box[3]], cx: p.cx + at.box[0] + corner[0], cy: p.cy + at.box[1] + corner[1] };
      tell({ on: false });
      ((has = null), (drawn = false));
    },
  };
  const subs = new Set();
  {
    const was = pages.at(-1), i = pages.findIndex((p) => p.level > level);
    i < 0 ? pages.push(page) : pages.splice(i, 0, page);
    if (i < 0) (was?.yield(), take());
  }

  // --- the hand ---
  const spot = (e) => {
    const r = has.canvas.getBoundingClientRect();
    return [e.clientX - r.left, e.clientY - r.top];
  };
  const hit = (e) => {
    if (!drawn || !at || e.target?.closest?.(TAKEN) || blocked?.(e)) return null;
    const [x, y] = spot(e);
    return x < 0 || y < 0 || x > at.size[0] || y > at.size[1] ? null : under(name, at.places[name], x, y);
  };
  let held = null;
  const down = (e) => {
    if (held || e.defaultPrevented || (e.pointerType === "mouse" && e.button !== 0)) return;
    const at = hit(e);
    if (!at) return;
    const [x, y] = spot(e);
    held = { id: e.pointerId, x: e.clientX, y: e.clientY, moved: false };
    e.preventDefault(); // taken: no other's press (the home page's ripple)
    tell({ grab: { what: at.what, ring: at.ring, x, y, t: e.timeStamp } });
  };
  const over = (e) => {
    if (!held) {
      if (e.pointerType === "mouse" && !e.buttons) hand.style.cursor = hit(e) || blocked?.(e) ? "grab" : "";
      return;
    }
    if (e.pointerId !== held.id) return;
    if (!held.moved && Math.hypot(e.clientX - held.x, e.clientY - held.y) > 5) {
      held.moved = true;
      if (e.pointerType === "mouse") hand.style.cursor = "grabbing";
      busy?.(true);
      try { hand.setPointerCapture(e.pointerId); } catch { /* gone already */ }
    }
    for (const c of e.getCoalescedEvents?.().length ? e.getCoalescedEvents() : [e]) {
      const [x, y] = spot(c);
      tell({ drag: { x, y, t: c.timeStamp } });
    }
  };
  const up = (e) => {
    if (!held || e.pointerId !== held.id) return;
    if (held.moved) busy?.(false);
    held = null;
    if (e.pointerType === "mouse") hand.style.cursor = "";
    tell({ drop: { t: e.timeStamp } });
  };
  // A finger on it turns it, never the page.
  const touch = (e) => { if (held && e.cancelable) (e.preventDefault(), e.stopPropagation()); };
  const lift = (m) => {
    if (!held || !onLift) return;
    const r = has.canvas.getBoundingClientRect(), id = held.id;
    if (onLift(m.lift, r.left + m.x, r.top + m.y, id)) ((held = null), tell({ drop: { t: performance.now() } }), tell({ peel: { key: m.lift } }));
  };
  hand.addEventListener("pointerdown", down);
  hand.addEventListener("pointermove", over);
  hand.addEventListener("pointerup", up);
  hand.addEventListener("pointercancel", up);
  hand.addEventListener("touchmove", touch, { passive: false });
  const seen = () => {
    document.hidden ? rest(LET_GO * 10) : clearTimeout(resting);
    if ((has?.lost || has?.small) && !document.hidden) take();
    else tell({ on: !document.hidden && !paused });
  };
  document.addEventListener("visibilitychange", seen);
  const calm = () => tell({ still: still.matches });
  still.addEventListener("change", calm);
  const shade = () => tell({ dark: isDark() });
  nights.addEventListener("change", shade);
  const mo = new MutationObserver(shade);
  mo.observe(root, { attributes: true, attributeFilter: ["data-theme"] });
  const ro = new ResizeObserver(() => fit());
  ro.observe(host);

  return {
    get name() { return name; },
    /** Done once it is drawn, or cannot be. */
    ready,
    get moved() { return !!held?.moved; },
    set(n) {
      if (n === name) return;
      name = keep(n);
      tell({ name, since: since() });
      ground();
      subs.forEach((f) => f());
    },
    /** The dots under a hand: how far along the eight it is (1.4: Venus going, Earth coming), back as well as on;
     *  let go, the one it stops at and how many a second it was going by. */
    scrub(at) { tell({ scrub: { at } }); },
    settle(to, v) {
      tell({ settle: { to, v } });
      if (PLANETS[to] === name) return;
      name = keep(PLANETS[to]);
      ground();
      subs.forEach((f) => f());
    },
    onName(f) { return subs.add(f), () => subs.delete(f); },
    layout() { fit(); },
    /** Stands still while something covers it. */
    pause(on) { ((paused = on), seen()); },
    /** Whether a press there is its own. */
    hit(e) { return !!hit(e); },
    /** Where its ball is, in the host. */
    spot() {
      const p = at?.places[name];
      return p ? { x: at.box[0] + p.cx, y: at.box[1] + p.cy, r: p.r } : null;
    },
    /** Whether a point of the window is on its ball, a little in from the edge. */
    over(x, y) {
      if (!drawn || !at) return false;
      const [a, b] = spot({ clientX: x, clientY: y }), p = at.places[name];
      return Math.hypot(a - p.cx, b - p.cy) < p.r * 0.97;
    },
    /** A picture (an ImageBitmap) put on it at a point of the window, as large as it is in the hand. */
    stick(key, pic, x, y, size) {
      if (!has) return;
      const r = has.canvas.getBoundingClientRect();
      tell({ stick: { key, pic, x: x - r.left, y: y - r.top, size } });
    },
    peel(key) { tell({ peel: { key } }); },
    close() {
      hand.removeEventListener("pointerdown", down);
      hand.removeEventListener("pointermove", over);
      hand.removeEventListener("pointerup", up);
      hand.removeEventListener("pointercancel", up);
      hand.removeEventListener("touchmove", touch);
      document.removeEventListener("visibilitychange", seen);
      still.removeEventListener("change", calm);
      nights.removeEventListener("change", shade);
      mo.disconnect();
      ro.disconnect();
      base?.remove();
      copy?.remove();
      pages.splice(pages.indexOf(page), 1);
      if (!has) return;
      page.yield();
      only.hear = null;
      const next = pages.at(-1);
      if (next) return next.back();
      only.spot = null;
      only.canvas.remove();
      rest(LET_GO);
    },
  };
}

/** The eight dots, the one it is the largest (kumo, 2026-12-22: no frame round it); pressed, the planet changes;
 *  drawn along, by a finger or the mouse, the planets go by with the hand, and the nearest stays (kumo, 2026-12-23). */
export function dots(host, planet, zh) {
  const names = NAMES[zh ? "zh" : "en"], last = PLANETS.length - 1;
  let held = null, moved = false;
  host.classList.add("ir-planets");
  host.setAttribute("role", "group");
  host.setAttribute("aria-label", zh ? "星球" : "Planet");
  const keys = PLANETS.map((n, i) => {
    const b = document.createElement("button"), d = document.createElement("i"), [s, a, z] = DOTS[i];
    b.type = "button";
    b.title = names[i];
    b.setAttribute("aria-label", names[i]);
    Object.assign(d.style, { width: `${s}px`, height: `${s}px`, background: `linear-gradient(135deg, ${a}, ${z})` });
    d.style.setProperty("--big", String(Math.max(1.3, 22 / s)));
    if (n === "saturn") d.append(document.createElement("i")), (d.firstChild.style.borderColor = z);
    b.append(d);
    b.addEventListener("click", (e) => (moved && e.detail) || planet.set(n));
    return b;
  });
  const draw = () => keys.forEach((b, i) => b.setAttribute("aria-pressed", String(PLANETS[i] === planet.name)));
  host.replaceChildren(...keys);
  draw();
  // The largest's middle is where the hand is: all but one are `row` wide, and what is more goes over with it.
  const where = (x) => {
    const at = (x - held.left - held.big / 2) / held.row, past = at < 0 ? at : Math.max(0, at - last);
    return at - past + 0.35 * Math.tanh(past);
  };
  const down = (e) => {
    if (held || (e.pointerType === "mouse" && e.button !== 0)) return;
    moved = false;
    // Their widths as they are at rest: pressed while they still go over, they are in between.
    const b = host.getBoundingClientRect(), s = getComputedStyle(host), [row, more] = ["--row", "--more"].map((k) => parseFloat(s.getPropertyValue(k))), k = b.width / (row * keys.length + more);
    held = { id: e.pointerId, x: e.clientX, left: b.left, row: row * k, big: (row + more) * k, trail: [] };
  };
  const over = (e) => {
    if (e.pointerId !== held?.id) return;
    if (!moved) {
      if (Math.abs(e.clientX - held.x) < 4) return;
      moved = true;
      host.classList.add("drawn");
      try { host.setPointerCapture(e.pointerId); } catch { /* gone already */ }
    }
    const at = where(e.clientX);
    held.trail.push({ t: e.timeStamp, at });
    if (held.trail.length > 24) held.trail.shift();
    keys.forEach((b, i) => b.style.setProperty("--k", String(Math.max(0, 1 - Math.abs(Math.max(0, Math.min(last, at)) - i)))));
    planet.scrub(at);
  };
  const up = (e) => {
    if (e.pointerId !== held?.id) return;
    const { trail } = held;
    held = null;
    if (!moved) return;
    const near = trail.filter((k) => e.timeStamp - k.t < 90), end = trail.at(-1), v = near.length > 1 ? (end.at - near[0].at) / (Math.max(12, end.t - near[0].t) / 1000) : 0;
    host.classList.remove("drawn");
    for (const b of keys) b.style.removeProperty("--k");
    planet.settle(Math.max(0, Math.min(last, Math.round(end.at + Math.max(-0.6, Math.min(0.6, v * 0.12))))), v);
  };
  // A finger on them draws them, never the page.
  const touch = (e) => { if (held && e.cancelable) (e.preventDefault(), e.stopPropagation()); };
  // The pointer taken away by the system. A dot's own, a finger's first, goes as the row takes it: not that.
  const lost = (e) => { if (e.target === host) up(e); };
  const hears = { pointerdown: down, pointermove: over, pointerup: up, pointercancel: up, lostpointercapture: lost, touchmove: touch };
  for (const [k, f] of Object.entries(hears)) host.addEventListener(k, f, { passive: false });
  const off = planet.onName(draw);
  return () => {
    off();
    for (const [k, f] of Object.entries(hears)) host.removeEventListener(k, f);
    // Taken away under the hand: the wheel is not left where it was drawn to.
    if (held && moved) up({ pointerId: held.id, timeStamp: Infinity });
  };
}

/** What is waited for, in no words (kumo, 2026-12-23): a row of the planet's tiles a wave runs along, each turning
 *  over as it is lifted. `said`: what it is, for one who hears the page. */
export function waiting(host, said, planet) {
  style();
  host.classList.add("ir-wait");
  host.setAttribute("role", "status");
  host.setAttribute("aria-label", said);
  host.replaceChildren(...Array.from({ length: 9 }, (_, i) => {
    const e = document.createElement("i");
    e.style.animationDelay = `${i * 0.11 - 2}s`;
    e.style.setProperty("--size", String(1 - Math.abs(i - 4) * 0.09));
    return e;
  }));
  const draw = () => {
    const [, a, z] = DOTS[PLANETS.indexOf(planet?.name ?? current())];
    ((host.style.color = z), host.style.setProperty("--light", a));
  };
  draw();
  return planet?.onName(draw);
}

/** Beside a form: the planet at the left, whole (kumo, 2026-12-22); on a phone above it, the lower the
 *  taller the screen (the forms' own room: gate.css .shell, web/src/planet.tsx PlanetPage). */
export function beside(w, h) {
  const phone = w < 720;
  // What goes round it keeps to the page, and clear of the form (its left edge: 76.5% - 160).
  const cx = phone ? w * 0.5 : (w * 0.765 - 160) * 0.5, r = phone ? Math.min(w * 0.2, h * 0.1) : Math.min(h * 0.245, cx / (REACH * 1.02));
  const cy = phone ? 62 + Math.max(0, (h - 640) * 0.3) + Math.min(w * 0.31, h * 0.17) : h * 0.53;
  const places = Object.fromEntries(PLANETS.map((n) => [n, placed(n, cx, cy, r)]));
  // A wide page's go down past its foot; a phone's, the form under them, past its sides.
  return { box: [0, 0, w, phone ? Math.min(h, cy + r * (REACH * 1.07 + 0.9)) : h], places, move: phone ? { rx: w / 2 + r * REACH, ry: r * 0.9 } : { rx: r * 1.95, ry: h - cy + r * REACH } };
}

/** Alone in the middle, a light running round with its electrons: the update's page. */
export function centred(w, h) {
  const r = Math.min(h * 0.165, w * 0.195);
  const places = Object.fromEntries(PLANETS.map((n) => [n, placed(n, w / 2, h * 0.43, r, -0.2)]));
  return { box: [0, 0, w, h], places, move: { rx: r * 2.1, ry: h * 0.57 + r * REACH, sweep: true } };
}

/** Whether something held still long enough: a hand wavers and drifts (a finger more than a mouse), so
 *  what counts as still is a circle that follows it slowly; out of it, the count starts anew. */
export function dwell(reach, ms = 1500) {
  let a = null;
  return {
    /** How far the count is, 0 to 1, with it at (x, y) at t; `on`: over the planet. */
    at(x, y, t, on) {
      if (!on) return (a = null), 0;
      if (!a || Math.hypot(x - a.x, y - a.y) > reach) a = { x, y, since: t, t };
      const k = Math.min(1, (t - a.t) / 700);
      ((a.x += (x - a.x) * k), (a.y += (y - a.y) * k), (a.t = t));
      return Math.min(1, (t - a.since) / ms);
    },
  };
}
