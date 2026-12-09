// 快捷引用 (kumo, 2026-12-08): one switch in 设置 › 外观, this browser's, on unless turned off, for
// answering a message without its menu (chat/reply-lib.ts): a double click beside its words, and
// in the phone's layout a swipe to the left. Off, neither quotes; the menu's 引用 stays.
import { useSyncExternalStore } from "react";
import { keep, kept } from "./ui";

const KEY = "quick-quote";
const subs = new Set<() => void>();

/** Whether a double click or a swipe quotes a message here. */
export const quickQuoteOn = () => kept(KEY) !== "0";
/** Turns 快捷引用 on or off here, kept (on: nothing kept). */
export function setQuickQuote(on: boolean) {
  keep(KEY, on ? null : "0");
  for (const f of subs) f();
}
/** 快捷引用 as the switch (and a message) sees it. */
export const useQuickQuote = () =>
  useSyncExternalStore(
    (f) => (subs.add(f), () => subs.delete(f)),
    quickQuoteOn,
    () => true,
  );
