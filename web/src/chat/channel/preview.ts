import { errText, toast } from "../../toast";
import { isFar } from "../../node";
import type { Card } from "./hand";
import { currentPicks } from "./picks";

export function previewQuery(channel: string, node?: string) {
  const query = new URLSearchParams();
  if (isFar(channel)) query.set("channel", channel);
  if (node) query.set("node", node);
  return query;
}

// Each preview type advances independently, in placement order within a channel.
export function previewQueue(load: (channel: string, card: Card, query: URLSearchParams, signal: AbortSignal, clicked?: Card) => Promise<void>) {
  const tails = new Map<string, Promise<void>>();
  return (channel: string, key: string, reroll = false) => {
    // Keep the choice at click time, including while another card is still loading.
    const clicked = reroll ? currentPicks(channel).find((c) => c.key === key) : undefined;
    const next = (tails.get(channel) ?? Promise.resolve()).then(async () => {
      const card = currentPicks(channel).find((c) => c.key === key);
      if (!card) return;
      try {
        await load(channel, card, previewQuery(channel, card.body.node), AbortSignal.timeout(1500), clicked);
      } catch (e) {
        // Missing initial previews leave assignment to creation.
        if (reroll) toast(errText(e), { error: true });
      }
    });
    tails.set(channel, next);
    void next.finally(() => {
      if (tails.get(channel) === next) tails.delete(channel);
    });
  };
}
