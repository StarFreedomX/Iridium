import { get } from "./api/client";
import type { NamePreview } from "./api/types.gen";
import type { Card } from "./chat/channel/hand";
import { currentPicks, patchPick } from "./chat/channel/picks";
import { previewQueue } from "./chat/channel/preview";

const sameName = (a: string | undefined, b: string) => a?.toLowerCase() === b.toLowerCase();

export const enqueueNamePreview = previewQueue(async (channel, card, query, signal, clicked) => {
  if (!clicked && card.body.previewNick) return;
  const exclude = currentPicks(channel)
    .filter((c) => !!clicked || c.key !== card.key)
    .flatMap((c) => [c.body.nick, c.body.previewNick])
    .filter(Boolean);
  if (exclude.length) query.set("exclude", exclude.join(","));
  const { name } = await get<NamePreview>(`/v1/internal/name-preview${query.size ? "?" + query : ""}`, { signal });
  if (!name) return;
  // Someone may have typed this name after the request left.
  const latest = currentPicks(channel);
  if (clicked && latest.find((c) => c.key === card.key)?.body.nick !== clicked.body.nick) return;
  if (latest.some((c) => c.key !== card.key && sameName(c.body.nick, name))) {
    enqueueNamePreview(channel, card.key, !!clicked);
    return;
  }
  patchPick(channel, card.key, { previewNick: name, ...(clicked ? { nick: undefined } : {}) });
});

export function setHandNick(channel: string, key: string, nick: string) {
  patchPick(channel, key, { nick: nick || undefined });
  if (!nick) return;
  for (const c of currentPicks(channel)) {
    // A hidden preview can become visible again when its override is cleared.
    if (c.key !== key && sameName(c.body.previewNick, nick)) {
      patchPick(channel, c.key, { previewNick: undefined });
      enqueueNamePreview(channel, c.key);
    }
  }
}

// An explicit choice takes precedence even if a replacement preview is still pending.
export function withHandNames(cards: Card[]): Card[] {
  const manual = new Set(cards.map((c) => c.body.nick?.toLowerCase()).filter(Boolean));
  return cards.map((c) => {
    const { previewNick, ...body } = c.body;
    return previewNick && !body.nick && !manual.has(previewNick.toLowerCase()) ? c : { ...c, body };
  });
}

export const handName = (card: Card) => card.body.nick || card.body.previewNick || card.name;
