import { isFar } from "../../node";
import type { Card } from "./hand";
import { currentPicks } from "./picks";

// Each preview type advances independently, in placement order within a channel.
export function previewQueue(load: (channel: string, card: Card, query: URLSearchParams, signal: AbortSignal) => Promise<void>) {
  const tails = new Map<string, Promise<void>>();
  return (channel: string, key: string) => {
    const next = (tails.get(channel) ?? Promise.resolve()).then(async () => {
      const card = currentPicks(channel).find((c) => c.key === key);
      if (!card) return;
      const query = new URLSearchParams();
      if (isFar(channel)) query.set("channel", channel);
      if (card.body.node) query.set("node", card.body.node);
      try {
        await load(channel, card, query, AbortSignal.timeout(1500));
      } catch {
        // Older peers, unavailable nodes and timeouts leave assignment to creation.
      }
    });
    tails.set(channel, next);
    void next.finally(() => {
      if (tails.get(channel) === next) tails.delete(channel);
    });
  };
}
