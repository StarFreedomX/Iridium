// A message sent (docs/动画.md 发送): what was in the composer is the message. Its words and pictures
// leave from where they stood there and land on the message's own pixels, the ground coming in under
// the words on the way; the conversation goes up on the same clock and curve (engine.ts fly). The
// curves and the time are those of Telegram's send transition.
//
// lift, as it is sent: copies of what stood in the composer, there till the message's row is drawn.
// fly, as that row is drawn: the way from there. The row is looked at again each frame: the server's
// answer draws another bubble in it.
import { motion, pushIn, reduced } from "../../motion";
import { engineOf } from "./engine";

/** The ground comes in over the first of these, ms; the face, the name and what the composer shows
 *  when empty over the second, once the words are out of their way. */
const GROUND = 100;
const REST = [120, 150] as const;
/** Lifted, and no row drawn for it (refused before it was sent): the copies go. */
const LOST = 600;

const bezier = (x1: number, y1: number, x2: number, y2: number) => (x: number) => {
  if (x <= 0) return 0;
  if (x >= 1) return 1;
  const at = (p: number, q: number, t: number) => 3 * p * t * (1 - t) ** 2 + 3 * q * t * t * (1 - t) + t ** 3;
  let a = 0, b = 1;
  for (let i = 0; i < 24; i++) at(x1, x2, (a + b) / 2) < x ? (a = (a + b) / 2) : (b = (a + b) / 2);
  return at(y1, y2, (a + b) / 2);
};
const down = bezier(0.1992, 0.0106, 0.2792, 0.9103), across = bezier(0.23, 1, 0.32, 1);
const over = (ms: number, from: number, long: number) => Math.min(1, Math.max(0, (ms - from) / long));

type Point = { x: number; y: number };
/** Where a text's first letter (or last) is. */
function letter(root: Element, last = false): Point | null {
  const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  let at: Text | undefined;
  for (let n = walk.nextNode() as Text | null; n && (last || !at); n = walk.nextNode() as Text | null) if (n.data.trim()) at = n;
  if (!at) return null;
  const i = last ? at.data.trimEnd().length - 1 : at.data.search(/\S/), r = document.createRange();
  r.setStart(at, i);
  r.setEnd(at, i + 1);
  const q = r.getBoundingClientRect();
  return { x: q.left, y: q.top };
}
/** What flies is drawn over the page, in the chat's own type. */
function layer(...inside: Node[]) {
  const el = document.createElement("div");
  el.className = "chat-scope";
  el.setAttribute("aria-hidden", "true");
  Object.assign(el.style, { position: "fixed", left: "0", top: "0", zIndex: "60", pointerEvents: "none", willChange: "transform" });
  el.append(...inside);
  document.body.append(el);
  return el;
}

/** words: the copy that stands in the composer, and its first letter, or, where the box was scrolled
 *  down to its end, its last. */
type Held = { from: number | null; words?: { el: HTMLElement; at: Point; last: boolean }; pictures: { src: string; box: DOMRect }[]; empty: Element | null; timer: ReturnType<typeof setTimeout> };
let held: Held | null = null;
const drop = () => {
  if (!held) return;
  clearTimeout(held.timer);
  held.words?.el.remove();
  held = null;
};

/** As a message is sent, all of it still in the composer (shell). */
export function lift(shell: HTMLElement | null) {
  drop();
  if (!shell || reduced()) return;
  const box = shell.querySelector<HTMLTextAreaElement>("textarea[data-draft]");
  const log = engineOf(shell.closest("[data-chat-pane]")?.querySelector('[role="log"]'));
  const pictures = [...shell.querySelectorAll<HTMLImageElement>("[data-attachments] img")].map((i) => ({ src: i.currentSrc || i.src, box: i.getBoundingClientRect() }));
  held = { from: log ? log.pane.scrollTop : null, pictures, empty: shell, timer: setTimeout(drop, LOST) };
  if (!box?.value.trim() || !box.offsetParent) return;
  const r = box.getBoundingClientRect(), cs = getComputedStyle(box), text = document.createElement("div");
  text.textContent = box.value.trimEnd();
  for (const k of ["font", "letterSpacing", "lineHeight", "padding", "overflowWrap", "wordBreak", "color"] as const) text.style[k] = cs[k];
  Object.assign(text.style, { width: box.clientWidth + "px", boxSizing: "border-box", whiteSpace: "pre-wrap", marginTop: -box.scrollTop + "px" });
  const el = layer(text);
  Object.assign(el.style, { left: r.left + "px", top: r.top + "px", height: r.height + "px", overflow: "clip" });
  const last = box.scrollTop > 1, at = letter(text, last);
  if (at) held.words = { el, at, last };
  else el.remove();
}

/** One thing on its way: at t of it. */
type Part = (t: number) => void;
const BUBBLE = ":has(> [data-bubble-bg])", PICTURE = "[data-picture]";

function wordsFly(row: HTMLElement, from: NonNullable<Held["words"]>, tall: number): Part | undefined {
  const bubble = row.querySelector<HTMLElement>(BUBBLE), body = bubble?.querySelector(".chat-body-text") ?? null, to = body && letter(body, from.last);
  // Taller than most of the pane: read from its top, it comes with the conversation.
  if (!bubble || !to || bubble.offsetHeight > tall * 0.6) return void from.el.remove();
  const b = bubble.getBoundingClientRect(), copy = bubble.cloneNode(true) as HTMLElement;
  const cs = getComputedStyle(body!);
  Object.assign(copy.style, { width: b.width + "px", maxWidth: "none", font: cs.font, lineHeight: cs.lineHeight, color: cs.color });
  const el = layer(copy);
  // Over the pictures it crosses: it is read all the way.
  el.style.zIndex = "61";
  const ground = copy.querySelector<HTMLElement>("[data-bubble-bg]")!, quote = ground.nextElementSibling?.matches("[data-nopick]") ? (ground.nextElementSibling as HTMLElement) : null;
  // Where the bubble stands for its letter to be on the composer's.
  const x0 = from.at.x - (to.x - b.left), y0 = from.at.y - (to.y - b.top);
  let dx = 0, dy = 0;
  // Its last lines were seen, or its first ones are all that is drawn: the two are not letter on
  // letter all through, so one goes as the other comes.
  if (!from.last) from.el.remove();
  row.dataset.flying = [row.dataset.flying, "words"].filter(Boolean).join(" ");
  return (t) => {
    const r = row.querySelector(BUBBLE)?.getBoundingClientRect(), in_ = over(t * motion.send(), 0, GROUND);
    if (!r || t >= 1) return void (el.remove(), from.el.remove());
    if (!t) (dx = x0 - r.left), (dy = y0 - r.top);
    el.style.transform = `translate(${r.left + dx * (1 - across(t))}px, ${r.top + dy * (1 - down(t))}px)`;
    ground.style.opacity = String(in_);
    if (quote) quote.style.opacity = String(in_);
    if (from.last) (el.style.opacity = String(in_)), (from.el.style.opacity = String(1 - in_));
  };
}

function pictureFly(row: HTMLElement, i: number, from: Held["pictures"][number]): Part | undefined {
  const at = () => row.querySelectorAll<HTMLElement>(PICTURE)[i]?.getBoundingClientRect();
  const to = at();
  if (!to?.width || !from.box.width) return;
  const img = document.createElement("img");
  img.src = from.src;
  Object.assign(img.style, { display: "block", width: to.width + "px", height: to.height + "px", objectFit: "cover", borderRadius: "8px" });
  const el = layer(img);
  el.style.transformOrigin = "0 0";
  let dx = 0, dy = 0;
  return (t) => {
    const r = at();
    if (!r || t >= 1) return void el.remove();
    if (!t) (dx = from.box.left - r.left), (dy = from.box.top - r.top);
    const left = 1 - down(t), size = (was: number, is: number) => 1 + (was / is - 1) * left;
    el.style.transform = `translate(${r.left + dx * (1 - across(t))}px, ${r.top + dy * left}px) scale(${size(from.box.width, r.width)}, ${size(from.box.height, r.height)})`;
  };
}

/** The sent message's row as it is first drawn. */
export function fly(row: HTMLElement) {
  const engine = engineOf(row), from = held;
  if (from) clearTimeout(from.timer);
  held = null;
  if (!engine || reduced()) return void (from?.words?.el.remove(), pushIn(row));
  const parts: Part[] = [];
  const add = (p: Part | undefined) => p && parts.push(p);
  if (from?.words) add(wordsFly(row, from.words, engine.pane.clientHeight));
  const pictures = from?.pictures.map((p, i) => pictureFly(row, i, p)).filter((p) => p !== undefined) ?? [];
  if (pictures.length) row.dataset.flying = [row.dataset.flying, "pictures"].filter(Boolean).join(" ");
  parts.push(...pictures);
  // Nothing of it was in the composer (an answer pressed): it comes in where it is.
  if (!parts.length) pushIn(row);
  else row.style.setProperty("--flown", "0");
  const shell = from?.empty;
  engine.fly({
    ms: motion.send(),
    ease: down,
    from: from?.from ?? null,
    draw: (t) => {
      for (const p of parts) p(t);
      if (!parts.length) return;
      const rest = t < 1 ? String(over(t * motion.send(), ...REST)) : "";
      row.style.setProperty("--flown", rest);
      const empty = shell?.querySelector<HTMLElement>("[data-composer-listeners]");
      if (empty) empty.style.opacity = rest;
      if (t >= 1) (delete row.dataset.flying, row.style.removeProperty("--flown"));
    },
  });
}
