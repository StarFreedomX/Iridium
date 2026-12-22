// The page's side of the planet (planet-engine.js draws it): where it stands, which one, the eight dots
// that switch it, and the hand on it. The gate pages and the starting page take this file as it is
// (/_ir/planet.js); web/ bundles it (web/src/planet.tsx).

export const PLANETS = ["mercury", "venus", "earth", "mars", "jupiter", "saturn", "uranus", "neptune"];
const NAMES = { zh: ["水星", "金星", "地球", "火星", "木星", "土星", "天王星", "海王星"], en: ["Mercury", "Venus", "Earth", "Mars", "Jupiter", "Saturn", "Uranus", "Neptune"] };
// A little larger or smaller than each other, not to scale (kumo, 2026-12-22).
const SIZE = { mercury: 0.82, venus: 0.95, earth: 0.97, mars: 0.87, jupiter: 1.13, saturn: 0.86, uranus: 1.03, neptune: 1.01 };
const DOTS = [[8, "#b9b4ae", "#8d8781"], [11, "#f0d9ae", "#cfa66a"], [11.5, "#86c0ea", "#3f7fb5"], [9, "#e2a07e", "#b5603f"], [18, "#e9d2b4", "#b98d65"], [15.5, "#efdcae", "#c5a466"], [13.5, "#bfe6e6", "#7cbcc4"], [13, "#8fb0ee", "#4a6bc2"]];
const KEY = "ir-planet";
const TAKEN = "button, a, input, textarea, select, form, label, [role=button], [role=dialog], [data-walker], [data-app-drag]";

/** This tab's planet: one at random as it is opened, the same on every page it goes to after. */
export function current() {
  let n = null;
  try { n = sessionStorage.getItem(KEY); } catch { /* storage unavailable */ }
  if (PLANETS.includes(n)) return n;
  return keep(PLANETS[Math.floor(Math.random() * PLANETS.length)]);
}
function keep(n) {
  try { sessionStorage.setItem(KEY, n); } catch { /* storage unavailable */ }
  return n;
}

// Its few styles go with it, so the gate pages, the starting page and the app have the same.
const CSS = `
.ir-planet { position: absolute; display: block; pointer-events: none; user-select: none; -webkit-user-select: none; }
.ir-planets { display: flex; align-items: center; }
.ir-planets button { display: grid; place-items: center; width: 26px; height: 30px; padding: 0; border: 0; border-radius: 10px; background: none; cursor: pointer; outline: none; opacity: .6; transition: opacity .18s, background-color .18s, box-shadow .18s; }
.ir-planets button:hover { opacity: 1; }
.ir-planets button[aria-pressed=true] { opacity: 1; background: var(--picked); box-shadow: var(--picked-shadow); }
.ir-planets button:focus-visible { box-shadow: 0 0 0 2px color-mix(in oklch, currentColor 35%, transparent); }
.ir-planets i { position: relative; display: block; border-radius: 50%; }
.ir-planets i > i { position: absolute; left: -28%; right: -28%; top: 32%; height: 36%; border: 1.3px solid; transform: rotate(-20deg); }
@media (max-width: 600px) { .ir-planets button { width: 22px; height: 34px; } }
@media (pointer: coarse) and (min-width: 601px) { .ir-planets button { width: 30px; height: 36px; } }`;
function style() {
  if (document.adoptedStyleSheets.some((s) => s.irPlanet)) return;
  const s = new CSSStyleSheet();
  s.irPlanet = true;
  s.replaceSync(CSS);
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, s];
}

/** A planet's place: its middle and size, and its belt's. */
export function placed(name, cx, cy, r, { belt = 1.46, flat = 0.42, tilt = -0.3, tile = 0.092, least = 12 } = {}) {
  const R = r * SIZE[name];
  return { cx, cy, r: R, rx: R * (name === "uranus" ? Math.min(belt, 1.32) : belt), ry: R * flat, tilt: name === "uranus" ? tilt - 0.8 : name === "saturn" ? Math.min(-0.2, tilt - 0.05) : tilt, u: Math.max(least, r * tile) };
}

/** What of it is under (x, y), of its own box: its "ball", its "belt", or null. */
export function under(name, p, x, y) {
  const dx = x - p.cx, dy = y - p.cy, ct = Math.cos(p.tilt), st = Math.sin(p.tilt), X = dx * ct + dy * st, Y = -dx * st + dy * ct;
  const on = Math.hypot(dx, dy) < p.r, sat = name === "saturn", n = sat ? Math.hypot(X / p.r, Y / (p.r * 0.41)) : Math.hypot(X / p.rx, Y / p.ry);
  // The belt's room, a finger's at the least; its far half is behind the ball.
  const room = sat ? 0 : Math.max(p.u * 1.9, 16) / Math.min(p.rx, Math.hypot(p.rx * Y / p.ry, p.ry * X / p.rx) || p.ry);
  const belt = sat ? n > 1.16 && n < 2.02 : Math.abs(n - 1) < Math.min(0.42, room);
  if (belt && !(on && Y < 0)) return "belt";
  return on ? "ball" : null;
}

/** Puts the planet in `host`. `layout(w, h)` says where: {box: [x, y, w, h] of the canvas in the host,
 *  places: one a planet, in the box, move: where one goes as another comes}. `worker()` a new worker of
 *  the engine, `engine()` the engine itself (where a worker cannot draw). `hand`: what the pointer is
 *  followed on; `blocked(e)`: where it is another's. `stuck`: faces that were on it before. */
export function mount(host, { layout, worker, engine, enter = true, hand = host, busy, onLift, onStuck, onOff, blocked, stuck }) {
  style();
  const still = matchMedia("(prefers-reduced-motion: reduce)"), night = matchMedia("(prefers-color-scheme: dark)"), root = document.documentElement;
  const dark = () => (root.dataset.theme ? root.dataset.theme === "dark" : night.matches);
  let name = current(), canvas, send, gone = false, at = null, queue = [], drawn = false, paused = false;
  const say = (m) => {
    if (gone) return;
    if (m.none) return inPage();
    if (m.drawn) drawn = true;
    if (m.stuck) onStuck?.(m.stuck);
    if (m.off) onOff?.(m.off);
    if (m.lift) lift(m);
  };
  const fresh = () => {
    canvas?.remove();
    canvas = document.createElement("canvas");
    canvas.className = "ir-planet";
    canvas.setAttribute("aria-hidden", "true");
    host.prepend(canvas);
    fit(true);
  };
  const first = () => ({ ...at, name, dark: dark(), still: still.matches, on: !document.hidden && !paused, restore: stuck?.() });
  let w;
  const inPage = async () => {
    w?.terminate();
    w = null;
    const { run } = await engine();
    if (gone) return;
    fresh();
    const tell = run(canvas, say);
    if (!tell) return canvas.remove(); // no WebGL 2 here: the page alone
    ((send = tell), tell(first()));
    for (const m of queue.splice(0)) tell(m);
  };
  const fit = (quiet) => {
    const b = host.getBoundingClientRect();
    if (!b.width || !b.height) return;
    const l = layout(b.width, b.height), [x, y, cw, ch] = l.box;
    if (canvas) Object.assign(canvas.style, { left: `${x}px`, top: `${y}px`, width: `${cw}px`, height: `${ch}px` });
    at = { size: [cw, ch, Math.min(2, devicePixelRatio || 1)], places: l.places, move: { ...l.move, enter }, box: l.box };
    if (!quiet) tell({ size: at.size, places: at.places, move: at.move });
  };
  const tell = (m) => (send ? send(m) : queue.push(m));
  fresh();
  if (typeof canvas.transferControlToOffscreen === "function") {
    try {
      w = worker();
      w.onmessage = (e) => say(e.data);
      w.onerror = () => !drawn && inPage();
      const off = canvas.transferControlToOffscreen();
      w.postMessage({ canvas: off, ...first() }, [off]);
      send = (m) => w?.postMessage(m);
    } catch { inPage(); }
  } else inPage();

  // --- the hand ---
  const spot = (e) => {
    const r = canvas.getBoundingClientRect();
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
    const what = hit(e);
    if (!what) return;
    const [x, y] = spot(e);
    held = { id: e.pointerId, x: e.clientX, y: e.clientY, moved: false };
    e.preventDefault(); // taken: no other's press (the home page's ripple)
    tell({ grab: { what, x, y, t: e.timeStamp } });
  };
  const over = (e) => {
    if (!held) {
      if (e.pointerType === "mouse") hand.style.cursor = hit(e) ? "grab" : "";
      return;
    }
    if (e.pointerId !== held.id) return;
    if (!held.moved && Math.hypot(e.clientX - held.x, e.clientY - held.y) > 5) {
      held.moved = true;
      hand.style.cursor = "grabbing";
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
    hand.style.cursor = "";
    tell({ drop: { t: e.timeStamp } });
  };
  // A finger on it turns it, never the page.
  const touch = (e) => { if (held && e.cancelable) (e.preventDefault(), e.stopPropagation()); };
  const lift = (m) => {
    if (!held || !onLift) return;
    const r = canvas.getBoundingClientRect(), id = held.id;
    if (onLift(m.lift, r.left + m.x, r.top + m.y, id)) ((held = null), tell({ drop: { t: performance.now() } }), tell({ peel: { key: m.lift } }));
  };
  hand.addEventListener("pointerdown", down);
  hand.addEventListener("pointermove", over);
  hand.addEventListener("pointerup", up);
  hand.addEventListener("pointercancel", up);
  hand.addEventListener("touchmove", touch, { passive: false });
  const seen = () => tell({ on: !document.hidden && !paused });
  document.addEventListener("visibilitychange", seen);
  const calm = () => tell({ still: still.matches });
  still.addEventListener("change", calm);
  const shade = () => tell({ dark: dark() });
  night.addEventListener("change", shade);
  const mo = new MutationObserver(shade);
  mo.observe(root, { attributes: true, attributeFilter: ["data-theme"] });
  const ro = new ResizeObserver(() => fit());
  ro.observe(host);

  const subs = new Set();
  return {
    get name() { return name; },
    get moved() { return !!held?.moved; },
    set(n) {
      if (n === name) return;
      name = keep(n);
      tell({ name });
      subs.forEach((f) => f());
    },
    onName(f) { return subs.add(f), () => subs.delete(f); },
    layout() { fit(); },
    /** Stands still while something covers it. */
    pause(on) { ((paused = on), seen()); },
    /** Whether a point of the window is on its ball, a little in from the edge. */
    over(x, y) {
      if (!drawn || !at) return false;
      const [a, b] = spot({ clientX: x, clientY: y }), p = at.places[name];
      return Math.hypot(a - p.cx, b - p.cy) < p.r * 0.97;
    },
    /** A picture (an ImageBitmap) put on it at a point of the window, as large as it is in the hand. */
    stick(key, pic, x, y, size) {
      const r = canvas.getBoundingClientRect();
      tell({ stick: { key, pic, x: x - r.left, y: y - r.top, size } });
    },
    peel(key) { tell({ peel: { key } }); },
    close() {
      gone = true;
      hand.removeEventListener("pointerdown", down);
      hand.removeEventListener("pointermove", over);
      hand.removeEventListener("pointerup", up);
      hand.removeEventListener("pointercancel", up);
      hand.removeEventListener("touchmove", touch);
      document.removeEventListener("visibilitychange", seen);
      still.removeEventListener("change", calm);
      night.removeEventListener("change", shade);
      mo.disconnect();
      ro.disconnect();
      w ? w.terminate() : send?.({ on: false });
      canvas.remove();
    },
  };
}

/** The eight dots, which one it is lifted as the sidebar's chosen row; pressed, the planet changes. */
export function dots(host, planet, zh) {
  const names = NAMES[zh ? "zh" : "en"];
  host.classList.add("ir-planets");
  host.setAttribute("role", "group");
  host.setAttribute("aria-label", zh ? "星球" : "Planet");
  const keys = PLANETS.map((n, i) => {
    const b = document.createElement("button"), d = document.createElement("i"), [s, a, z] = DOTS[i];
    b.type = "button";
    b.title = names[i];
    b.setAttribute("aria-label", names[i]);
    Object.assign(d.style, { width: `${s}px`, height: `${s}px`, background: `linear-gradient(135deg, ${a}, ${z})` });
    if (n === "saturn") d.append(document.createElement("i")), (d.firstChild.style.borderColor = z);
    b.append(d);
    b.addEventListener("click", () => planet.set(n));
    return b;
  });
  const draw = () => keys.forEach((b, i) => b.setAttribute("aria-pressed", String(PLANETS[i] === planet.name)));
  host.replaceChildren(...keys);
  draw();
  return planet.onName(draw);
}

/** Beside a form: the planet at the left, its left part past the edge; on a phone above it, the lower
 *  the taller the screen (the forms' own room: gate.css .shell, web/src/planetpage.tsx). */
export function beside(w, h) {
  const phone = w < 720, r = phone ? Math.min(w * 0.31, h * 0.17) : Math.min(h * 0.37, w * 0.25), cx = phone ? w * 0.56 : w * 0.16, cy = phone ? 62 + Math.max(0, (h - 640) * 0.3) + r : h * 0.56;
  const places = Object.fromEntries(PLANETS.map((n) => [n, placed(n, cx, cy, r)]));
  const cw = phone ? w : Math.min(w, Math.max(...PLANETS.map((n) => cx + places[n].r * (n === "saturn" ? 2 : 1.55))) + 24), far = -(cx + r * 2.3);
  return { box: [0, 0, cw, phone ? Math.min(h, cy + r * 1.35) : h], places, move: { gone: [far, -h * 0.34], away: [far, h * 0.34], seq: false } };
}

/** Alone in the middle, a light running round its belt: the update's page. */
export function centred(w, h) {
  const r = Math.min(h * 0.2, w * 0.24);
  const places = Object.fromEntries(PLANETS.map((n) => [n, placed(n, w / 2, h * 0.45, r, { flat: 0.44, tilt: -0.2, tile: 0.13, least: 7 })]));
  return { box: [0, 0, w, h], places, move: { gone: [-w * 0.8, 0], away: [w * 0.8, 0], seq: false, sweep: true } };
}

/** Whether something held still long enough: a hand wavers and drifts (a finger more than a mouse), so
 *  what counts as still is a circle that follows it slowly; out of it, the count starts anew. */
export function dwell(reach, ms = 3000) {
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
