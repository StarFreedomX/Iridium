// A message sent (docs/动画.md 发送): what was in the composer is the message. Its words and pictures
// leave from where they stood there and land on the message's own pixels, the ground coming in under
// the words on the way; the conversation goes up on the same clock and curve (slide.ts). All of it is
// played by the browser: a page busy meanwhile does not hold it up. The curves and the time are those
// of Telegram's send transition.
//
// lift, as it is sent: copies of what stood in the composer, there till the message's row is drawn.
// fly, as that row is drawn: the way from there.
import { motion, pushIn, reduced } from "../../motion";
import { engineOf } from "./engine";
import { DOWN, type Slide } from "./slide";

/** The ground comes in over the first of these, ms; the face, the name and what the composer shows
 *  when empty over the second, once the words are out of their way. */
const GROUND = 100;
const REST = [120, 270] as const;
/** Lifted, and no row drawn for it (refused before it was sent): the copies go. */
const LOST = 600;
const UP = `cubic-bezier(${DOWN})`, ACROSS = "cubic-bezier(.23,1,.32,1)";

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
  Object.assign(el.style, { position: "fixed", left: "0", top: "0", zIndex: "60", pointerEvents: "none" });
  el.append(...inside);
  document.body.append(el);
  return el;
}
const box = (inside: Node) => {
  const el = document.createElement("div");
  el.append(inside);
  return el;
};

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

const BUBBLE = ":has(> [data-bubble-bg])", PICTURE = "[data-picture]";

/** From where it stood in the composer to where to is (in row, drawn anew as the server answers):
 *  el over the page at that place, what is in it across. start: where it stands at first, from the
 *  place's corner. landed: as it is there. */
function go(slide: Slide, el: HTMLElement, across: HTMLElement, to: () => Element | null | undefined, start: Point, landed: () => void) {
  const guest = {
    aim() {
      const at = to(), r = at?.getBoundingClientRect();
      if (!r?.width) return slide.drop(el), guest.land();
      el.style.left = r.left + "px";
      el.style.top = r.top - slide.off(at!) + "px";
    },
    land() {
      el.remove();
      landed();
    },
  };
  guest.aim();
  slide.put(el, start.y - parseFloat(el.style.top), guest);
  across.animate([{ transform: `translateX(${start.x - parseFloat(el.style.left)}px)` }, { transform: "none" }], { duration: motion.send(), easing: ACROSS }).addEventListener("finish", () => {
    if (el.isConnected) slide.drop(el), guest.land();
  });
}

function wordsGo(slide: Slide, row: HTMLElement, from: NonNullable<Held["words"]>, landed: () => void) {
  const bubble = row.querySelector<HTMLElement>(BUBBLE)!, body = bubble.querySelector(".chat-body-text")!, to = letter(body, from.last)!;
  const b = bubble.getBoundingClientRect(), copy = bubble.cloneNode(true) as HTMLElement;
  const cs = getComputedStyle(body);
  Object.assign(copy.style, { width: b.width + "px", maxWidth: "none", font: cs.font, lineHeight: cs.lineHeight, color: cs.color });
  const across = box(copy), el = layer(across);
  // Over the pictures it crosses: it is read all the way.
  el.style.zIndex = "61";
  const ground = copy.querySelector<HTMLElement>("[data-bubble-bg]")!, quote = ground.nextElementSibling;
  const fade = (x: Element, way: [number, number]) => x.animate({ opacity: way }, { duration: GROUND, fill: "both" });
  fade(ground, [0, 1]);
  if (quote?.matches("[data-nopick]")) fade(quote, [0, 1]);
  // Its last lines were seen, or its first ones are all that is drawn: the two are not letter on
  // letter all through, so one goes as the other comes.
  if (from.last) (fade(copy, [0, 1]), fade(from.el, [1, 0]));
  else from.el.remove();
  // Where the bubble stands for its letter to be on the composer's.
  go(slide, el, across, () => row.querySelector(BUBBLE), { x: from.at.x - (to.x - b.left), y: from.at.y - (to.y - b.top) }, () => (from.el.remove(), landed()));
}

function pictureGo(slide: Slide, row: HTMLElement, i: number, from: Held["pictures"][number], landed: () => void) {
  const at = () => row.querySelectorAll<HTMLElement>(PICTURE)[i], to = at()!.getBoundingClientRect();
  const img = document.createElement("img");
  img.src = from.src;
  Object.assign(img.style, { display: "block", width: to.width + "px", height: to.height + "px", objectFit: "cover", borderRadius: "8px", transformOrigin: "0 0" });
  const across = box(img), el = layer(across);
  img.animate([{ transform: `scale(${from.box.width / to.width}, ${from.box.height / to.height})` }, { transform: "none" }], { duration: motion.send(), easing: UP });
  go(slide, el, across, at, { x: from.box.left, y: from.box.top }, landed);
}

/** The sent message's row as it is first drawn. */
export function fly(row: HTMLElement) {
  const engine = engineOf(row), from = held;
  if (from) clearTimeout(from.timer);
  held = null;
  const lost = () => from?.words?.el.remove();
  if (!engine || reduced()) return void (lost(), pushIn(row));
  engine.sent = {
    from: from?.from ?? null,
    lost,
    go(slide) {
      // Taller than most of the pane: read from its top, it comes with the conversation.
      const bubble = row.querySelector<HTMLElement>(BUBBLE), body = bubble?.querySelector(".chat-body-text");
      const words = from?.words && body && letter(body, from.words.last) && bubble!.offsetHeight <= engine.pane.clientHeight * 0.6 ? from.words : undefined;
      const places = row.querySelectorAll<HTMLElement>(PICTURE);
      const pictures = (from?.pictures ?? []).map((p, i) => [p, i] as const).filter(([p, i]) => p.box.width && places[i]?.offsetWidth);
      if (!words) lost();
      // Nothing of it was in the composer (an answer pressed): it comes in where it is.
      if (!words && !pictures.length) return pushIn(row);
      row.dataset.flying = [words && "words", pictures.length && "pictures"].filter(Boolean).join(" ");
      let left = pictures.length + (words ? 1 : 0);
      const landed = () => void (--left || delete row.dataset.flying);
      const [start, end] = REST.map((t) => t / motion.send());
      row.animate([{ "--flown": 0 }, { "--flown": 0, offset: start }, { "--flown": 1, offset: end }, { "--flown": 1 }], motion.send());
      from!.empty?.querySelector("[data-composer-listeners]")?.animate([{ opacity: 0 }, { opacity: 0, offset: start }, { opacity: 1, offset: end }, { opacity: 1 }], motion.send());
      if (words) wordsGo(slide, row, words, landed);
      for (const [p, i] of pictures) pictureGo(slide, row, i, p, landed);
    },
  };
}
