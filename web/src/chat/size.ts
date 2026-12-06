// The conversation's type sizes (PR #132, Sakayorilove, 2026-12-06): the sender's name and the
// words, each set apart in px, on this browser (localStorage), from 设置 and the manage page's
// Iridium row. The face follows the name's size, the lines the words'; folds and the rows'
// kept heights are measured again at a new size (longwords.tsx, lazyrows.tsx). Unset, they are the
// page's own: text-xs (11.5 on 16) and text-md (15 on 23), a 28px face.
import { useSyncExternalStore } from "react";
import { keep, kept } from "../ui";

export const chatSizeLimits = {
  sender: { initial: 11.5, min: 8, max: 48 },
  body: { initial: 15, min: 10, max: 64 },
};

export type ChatSizeKind = keyof typeof chatSizeLimits;
const key = (kind: ChatSizeKind) => `chat-size-px:${kind}`;

function valid(kind: ChatSizeKind, value: number) {
  const { min, max } = chatSizeLimits[kind];
  return Number.isFinite(value) && value >= min && value <= max;
}

function read(kind: ChatSizeKind) {
  const value = Number(kept(key(kind)));
  return valid(kind, value) ? value : chatSizeLimits[kind].initial;
}

let sizes = { sender: read("sender"), body: read("body") };
const listeners = new Set<() => void>();
const subscribe = (fn: () => void) => (listeners.add(fn), () => void listeners.delete(fn));
/** The words' line at size px: 23 at 15. */
export const chatBodyLine = (size: number) => Math.round(size * 1.5);

/** The sizes as CSS variables on the page (styles.css .chat-sender-name, .chat-body-text): at
 *  start (main.tsx) and at each change. */
export function applyChatSizes() {
  const root = document.documentElement;
  const { sender, body } = sizes;
  root.style.setProperty("--chat-name-size", `${sender}px`);
  root.style.setProperty("--chat-name-line", `${Math.round(sender * 1.4)}px`);
  root.style.setProperty("--chat-body-size", `${body}px`);
  root.style.setProperty("--chat-body-line", `${chatBodyLine(body)}px`);
}

/** Sets one size and keeps it; one out of its limits is not taken. */
export function setChatSize(kind: ChatSizeKind, value: number) {
  if (!valid(kind, value) || sizes[kind] === value) return;
  sizes = { ...sizes, [kind]: value };
  keep(key(kind), String(value));
  applyChatSizes();
  for (const fn of listeners) fn();
}

/** Both sizes, a new object at each change (what measured heights are kept against). */
export const useChatSizes = () => useSyncExternalStore(subscribe, () => sizes);
/** A sender's face, px: 28 at the name's own size, as the name grows, 20 to 64. */
export const chatFace = (sender: number) => Math.max(20, Math.min(64, Math.round((sender * 28) / chatSizeLimits.sender.initial)));
export const useChatFace = () => useSyncExternalStore(subscribe, () => chatFace(sizes.sender));
/** An agent's logo in a face that size: 16 in 28. */
export const chatLogoSize = (face: number) => Math.round(face * 0.57);
