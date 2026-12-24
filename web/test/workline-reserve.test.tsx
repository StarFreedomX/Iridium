// Work spans from the first screen and the device cache.
import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { knowMe, queryClient } from "../src/api/client";
import { channelLog, onChannelLog } from "../src/chat/channel/log";
import { collectSpans, resetSpans, restoreSpans, seedSpans, spanBlocks, spanWhole } from "../src/chat/spans";
import { WorkLine } from "../src/chat/work";
import { chatOf, firstScreen } from "../src/chats";

const LOCAL_ME = { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, public: false, admin: true, bash: true, usedToday: 0 };

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const roots: ReturnType<typeof createRoot>[] = [];

function draw(node: ReactNode): HTMLDivElement {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  act(() => root.render(<QueryClientProvider client={queryClient}>{node}</QueryClientProvider>));
  return host;
}

beforeEach(() => {
  localStorage.clear();
  queryClient.setQueryData(["me"], LOCAL_ME);
  knowMe({ id: "home/o1", app: "home", login: "o1" });
});

afterEach(() => {
  for (const r of roots.splice(0)) act(() => r.unmount());
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  localStorage.clear();
  queryClient.removeQueries({ queryKey: ["record-block"] });
  act(() => resetSpans());
  document.body.innerHTML = "";
});

test("a plain reply has no work steps, and one whose steps came with the first screen has them in its first draw", async () => {
  let release!: () => void;
  const gate = new Promise<void>((r) => {
    release = r;
  });
  vi.stubGlobal("fetch", async () => {
    await gate;
    return new Response(JSON.stringify({ data: [], _data: { start: 4, end: 10, more: false } }), { headers: { "content-type": "application/json" } });
  });

  const plainHost = draw(<WorkLine channel="c-plain" n={2} session="s-plain" span={{ from: 4, to: 10 }} may />);
  expect(plainHost.querySelector("button")).toBeNull();
  release();
  await vi.waitFor(() => expect(spanWhole("s-plain", 4)).toBe(true), { timeout: 10_000 });
  await act(async () => {});
  expect(plainHost.querySelector("button")).toBeNull();

  seedSpans([
    {
      session: "other/s-far",
      from: 10,
      to: 20,
      brief: true,
      blocks: [{ at: "12.0", kind: "tool", id: "t1", name: "Read", input: `{"file_path":"/x.go"}` }],
    },
  ]);
  const seededHost = draw(<WorkLine channel="c-far" n={3} session="other/s-far" span={{ from: 10, to: 20 }} may />);
  expect(seededHost.querySelector("button")!.textContent).toContain("x.go");
});

test("a reply known to have no steps is known so after a reload", async () => {
  seedSpans([{ session: "s-zero", from: 4, to: 8, brief: true, blocks: [] }]);
  const kept = collectSpans([{ author: { kind: "agent", session: "s-zero" }, src: { session: "s-zero", from: 4 } }]);
  expect(kept).toHaveLength(1);
  expect(kept[0]).toMatchObject({ session: "s-zero", from: 4, to: 8, whole: true, blocks: [] });

  act(() => resetSpans());
  expect(spanWhole("s-zero", 4)).toBe(false);
  expect(restoreSpans(kept)).toBe(true);
  expect(spanWhole("s-zero", 4)).toBe(true);
  expect(spanBlocks("s-zero", 4)).toEqual([]);
});

test("the first screen's messages come with their steps, not before them", async () => {
  const chId = "s-first-order";
  const block = (at: string, kind: string, text: string, time: number) => ({ id: at, content: `<iridium:${kind}>${text}</iridium:${kind}>`, created_at: time });
  vi.stubGlobal("fetch", async (url: string) => {
    if (url.endsWith(`/sessions/${chId}/first`)) {
      return new Response(
        JSON.stringify({
          session: { id: chId, agent: "claude", cwd: "/a", status: "idle", asks: [], tasks: [], queue: [], end: 9, proc: 1 },
          members: { channel: chId, multi: false, joined: true, members: [] },
          reads: { channel: chId, end: 2, readers: [] },
          log: {
            data: [{ id: "2", content: "done", created_at: 300, user: { id: "home/agent:s2", name: "b" }, _data: { session: "s2", from: 4, to: 8 } }],
            _data: { start: 1, end: 2, more: false },
          },
          work: [
            { session: "s2", from: 4, to: 8, brief: true, data: [block("5.0", "thinking", "hm", 250)] },
            { session: "s2", from: 0, to: 4, brief: true, data: [] },
          ],
        }),
        { status: 200, headers: { "content-type": "application/json" } },
      );
    }
    throw new Error(`unexpected fetch: ${url}`);
  });

  const { log } = channelLog(chId);
  const steps: unknown[] = [];
  const off = onChannelLog((id) => void (id === chId && log.msgs.length && steps.push([spanBlocks("s2", 4)?.length, spanWhole("s2", 0)])));
  const chat = chatOf(chId);
  chat.log.back = false;
  await firstScreen(chId, chat);
  off();
  expect(log.msgs).not.toEqual([]);
  expect(steps[0]).toEqual([1, true]);
});
