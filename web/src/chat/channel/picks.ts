// The empty channel's cards picked (hand.tsx), a channel's each: what the composer's send takes,
// let go as an agent is brought in by the + (invite.tsx useAdd).
import { useSyncExternalStore } from "react";
import type { NewMember } from "../../api/types.gen";
import type { Card } from "./hand";

// The cards picked, a channel's each; what the composer's send takes.
const picks = new Map<string, Card[]>();
const focused = new Map<string, string>();
const subs = new Set<() => void>();
const tell = () => subs.forEach((f) => f());
const NONE: Card[] = [];
const sub = (f: () => void) => (subs.add(f), () => void subs.delete(f));

/** The cards picked in channel ch. */
export const usePicks = (ch: string) => useSyncExternalStore(sub, () => currentPicks(ch));
export const currentPicks = (ch: string): readonly Card[] => picks.get(ch) ?? NONE;

/** The currently focused picked card key in channel ch (target of the library choices). */
export const useFocusPick = (ch: string) => useSyncExternalStore(sub, () => focused.get(ch) ?? "");

export function setFocusPick(ch: string, key: string) {
  if (focused.get(ch) === key) return;
  if (key) focused.set(ch, key);
  else focused.delete(ch);
  tell();
}

/** Apply an edit to the latest draft. A late response cannot restore a removed card. */
export function patchPick(ch: string, key: string, patch: Partial<NewMember>) {
  const cards = picks.get(ch);
  if (!cards?.some((c) => c.key === key)) return;
  picks.set(
    ch,
    cards.map((c) => (c.key === key ? { ...c, body: { ...c.body, ...patch } } : c)),
  );
  tell();
}

/** The cards picked in ch let go: an agent brought in by the + while they were (the hand goes
 *  with it), they are not the composer's to send. */
export function dropPicks(ch: string) {
  const a = picks.delete(ch);
  const b = focused.delete(ch);
  if (a || b) tell();
}

export function placeCard(ch: string, c: Card) {
  picks.set(ch, [...(picks.get(ch) ?? []), c]);
  tell();
}

export function removeCard(ch: string, key: string) {
  picks.set(
    ch,
    (picks.get(ch) ?? []).filter((c) => c.key !== key),
  );
  if (focused.get(ch) === key) focused.delete(ch);
  tell();
}

export function moveCard(ch: string, key: string, target: number) {
  const rows = [...(picks.get(ch) ?? [])];
  const index = rows.findIndex((c) => c.key === key);
  if (index < 0 || index === target) return;
  const [card] = rows.splice(index, 1);
  rows.splice(target, 0, card!);
  picks.set(ch, rows);
  tell();
}

// The channels whose cards were just played: the hand goes at once (not when the first agent is
// in); played in vain (refused), it comes back.
const dealt = new Set<string>();
export const useDealt = (ch: string) => useSyncExternalStore(sub, () => dealt.has(ch));
export function undeal(ch: string, refused: Card[] = []) {
  if (!dealt.delete(ch)) return;
  if (refused.length) picks.set(ch, refused);
  tell();
}

/** The cards picked in ch, taken as the composer sends: none picked after, the hand going. */
export function takePicks(ch: string): Card[] {
  const out = picks.get(ch) ?? [];
  if (out.length) {
    picks.delete(ch);
    focused.delete(ch);
    dealt.add(ch);
    tell();
  }
  return out;
}
