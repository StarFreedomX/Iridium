// A message of yours given to agents none has taken yet (it waits in a queue) has a small key at
// its mark's place, which takes it back (said.tsx WithdrawKey; kumo, 2026-12-06): it fades in as
// it starts to wait and out as it is taken, the bubble never moving; a command waiting for its
// agent (Pending) has it where the clock was.
import { expect, test } from "vitest";
import { commandDone, QUEUE_LAG, type Sent } from "../src/chats";
import { waitingSeqs } from "../src/chat/channel/lib";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

test("which messages of a channel wait: in any of its agents' queues, a command none", () => {
  const q = (id: string, channel?: string, seq?: number) => ({ id, text: "x", from: "Ann", at: 0, ...(channel ? { channel } : {}), ...(seq ? { seq } : {}) });
  // Message 3 waits for two agents, 5 for one; a command of c, and 4 of another channel, are none of it.
  expect(waitingSeqs("c", [[q("a", "c", 5), q("b", "c", 3)], undefined, [q("d", "c", 3), q("e", "c"), q("f", "o", 4), q("g")]])).toBe("3,5");
  // Taken by the last agent that had it: no longer.
  expect(waitingSeqs("c", [[q("a", "c", 5)], [], []])).toBe("5");
  expect(waitingSeqs("c", [[], undefined])).toBe("");
});

// A command sent from a channel's composer never becomes a message of it: its bubble goes once
// done with (chats.ts commandDone), fading where it stood (log.ts leave, motion.css g-depart).
test("a command's bubble is done with as its agent takes it, or as it is answered", () => {
  const sent = (p: Partial<Sent> = {}): Sent => ({ key: "k", from: 0, text: "/compact", files: [], input: "i1", to: "s1", at: 1000, ...p });
  // Not a command, not answered, failed: never.
  expect(commandDone(sent({ to: undefined }), false, 9e9)).toBe(false);
  expect(commandDone(sent({ at: undefined }), false, 9e9)).toBe(false);
  expect(commandDone(sent({ failed: "no" }), false, 9e9)).toBe(false);
  // Answered as run at once: done.
  expect(commandDone(sent({ queued: false }), false, 1000)).toBe(true);
  // Kept for the turn's end: not while it waits there, nor before the state has had time to show it.
  const kept = sent({ queued: true });
  expect(commandDone(kept, false, 1500)).toBe(false);
  expect(commandDone(kept, true, 1600)).toBe(false);
  expect(kept.waited).toBe(true);
  // Gone from the queue once seen there (taken, or taken back elsewhere): done.
  expect(commandDone(kept, false, 1700)).toBe(true);
  // Never seen in the queue: done once QUEUE_LAG has gone by.
  expect(commandDone(sent({ queued: true }), false, 1000 + QUEUE_LAG + 1)).toBe(true);
});
