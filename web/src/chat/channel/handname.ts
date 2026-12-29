// Pure helpers for the empty channel's names (hand.tsx): the name a card is given as it is picked,
// and the names it may take in hand, from the pool (ir utils names: the built-in names and the
// ones added). A name held by an agent now, or reserved by another role card, is none of them.
import type { NamePool, NamePoolEntry, Role } from "../../api/types.gen";

const norm = (s?: string) => (s ?? "").trim().toLowerCase();

/** name is held by an agent now. */
export const nameHeld = (pool: NamePool | undefined, name?: string) => !!name && !!pool?.entries.some((e) => e.active && norm(e.name) === norm(name));

/** The names free for a card: none held, none another card reserves (own: the card's own
 *  reserved name, its), none taken by another card picked. */
function freeNames(pool: NamePool | undefined, own: string | undefined, taken: ReadonlySet<string>): NamePoolEntry[] {
  return (pool?.entries ?? []).filter((e) => !e.active && (!e.reserved || norm(e.name) === norm(own)) && !taken.has(norm(e.name)));
}

/** A role keeps its reserved name. Otherwise draw from names no card reserves or holds. */
export function drawHandNick(pool: NamePool | undefined, taken: ReadonlySet<string>, reserved?: string): string | undefined {
  const own = reserved?.trim();
  if (own) return own;
  const free = freeNames(pool, undefined, taken);
  return free.length ? free[Math.floor(Math.random() * free.length)]!.name : undefined;
}

/** A string's hash, seeded: the order a draw of names is shown in. */
function hash(s: string, seed: number): number {
  let h = 2166136261 ^ seed;
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619);
  return h >>> 0;
}

/** The names a card may take in hand, at most most: its name now first (current), then the rest
 *  in an order seed gives (another seed, another draw). own: the card's own reserved name; taken:
 *  the other picked cards' names (any case). */
export function handNameCandidates(pool: NamePool | undefined, own: string | undefined, taken: ReadonlySet<string>, current?: string, most = 24, seed = 0): NamePoolEntry[] {
  const free = freeNames(pool, own, taken);
  const now = free.filter((e) => norm(e.name) === norm(current));
  const rest = free.filter((e) => !now.includes(e)).sort((a, b) => hash(a.name, seed) - hash(b.name, seed));
  return [...now, ...rest].slice(0, most);
}

/** More free names there are than most: another draw of them may be asked for. */
export const moreNames = (pool: NamePool | undefined, own: string | undefined, taken: ReadonlySet<string>, most = 24) => freeNames(pool, own, taken).length > most;

/** A generic card has an identity of its own to put on a card: a reserved name; one without is
 *  no identity (kumo, 2026-12-15 #275). */
export const hasIdentity = (g: Role) => !!g.agentName?.trim();

/** list in the order seed gives (another seed, another order; the same, the same). */
export const seeded = <T,>(list: readonly T[], key: (x: T) => string, seed: number) => [...list].sort((a, b) => hash(key(a), seed) - hash(key(b), seed));

/** One of list at random, none where it is empty. */
export const anyOf = <T,>(list: readonly T[]): T | undefined => list[Math.floor(Math.random() * list.length)];

/** Random draw of decor cards for the right half of the split hand: currently applied decor first
 *  (if any), then available (unheld) decors in seeded random order up to count, plus whether more
 *  decors exist for shuffling. */
export function drawDecorCards(
  decors: readonly Role[],
  isHeld: (d: Role) => boolean,
  currentId: string | undefined,
  count: number,
  seed: number,
): { items: Role[]; more: boolean } {
  const current = currentId ? decors.find((d) => d.id === currentId) : undefined;
  const available = decors.filter((d) => d.id !== current?.id && !isHeld(d));
  const ordered = seeded(available, (d) => d.id, seed);
  const head = current ? [current] : [];
  const items = [...head, ...ordered].slice(0, count);
  return { items, more: head.length + ordered.length > items.length };
}
