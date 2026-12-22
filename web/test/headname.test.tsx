// What a message's head says its agent runs as (chat/channel/page.tsx): what it runs as now; that
// not known just now (its kind's name alone), what the message says it ran as, a name shorter than
// the kind's too ("DeepSeek-V4-Pro" by "DeepSeek Harness").
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, test } from "vitest";
import { msgOf, type AgentRow } from "../src/chat/channel/lib";
import { GroupView } from "../src/chat/channel/page";
import { grouped, ordered } from "../src/chat/channel/rows";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

async function head(ran: string, now: string) {
  const m = msgOf({ id: "1", content: "hi", user: { id: "home/agent:s1", name: "", is_bot: true, _data: { agent: "dsh", runs: ran } }, member: { nick: "Mio" }, created_at: 1, _data: { kind: "reply", session: "s1" } } as never)!;
  const agents = [{ session: "s1", member: "home/agent:s1", agent: "dsh", nick: "Mio", name: now, status: "idle", on: [] }] as AgentRow[];
  const host = document.body.appendChild(document.createElement("div"));
  const root = createRoot(host);
  await act(async () =>
    root.render(
      <QueryClientProvider client={new QueryClient()}>
        <GroupView g={grouped(ordered([m], new Map(), []), () => false)[0]!} channel="c1" agents={agents} who={() => ({ mine: false, who: { kind: "you", name: "k", device: "none" } }) as never} record={() => {}} call={() => {}} may quoted={() => undefined} bars={() => null} />
      </QueryClientProvider>,
    ),
  );
  const said = host.querySelector("[data-lead] > span.text-ink-4")?.textContent;
  await act(async () => root.unmount());
  host.remove();
  return said;
}

test("as it runs now, else as it ran when it said so", async () => {
  expect(await head("DeepSeek-V4-Pro", "DeepSeek-V4.1-Flash High")).toBe("DeepSeek-V4.1-Flash High");
  expect(await head("DeepSeek-V4-Pro", "DeepSeek Harness")).toBe("DeepSeek-V4-Pro");
  expect(await head("DeepSeek Harness", "DeepSeek Harness")).toBe("DeepSeek Harness");
});
