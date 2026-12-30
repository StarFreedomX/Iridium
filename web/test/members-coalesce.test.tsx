// Coalesced member refetches and double-click optimistic safety (gate.ts, api/query.ts).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, useState } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test, vi } from "vitest";
import { api } from "../src/api/client";
import type { ChannelMembers, Trigger } from "../src/api/types.gen";
import { refreshQuery } from "../src/api/query";
import { patchChannelMember, useMembers } from "../src/chat/channel/gate";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const roots: ReturnType<typeof createRoot>[] = [];
afterEach(() => {
  for (const r of roots.splice(0)) act(() => r.unmount());
  vi.restoreAllMocks();
});

function deferred<T>() {
  let resolve!: (v: T) => void;
  let reject!: (e: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

function makeClient() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  qc.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, public: false, admin: true, bash: true, usedToday: 0 });
  return qc;
}

const membersOf = (channel: string, on: Trigger[], extra: string[] = []): ChannelMembers => ({
  channel,
  joined: true,
  apps: [],
  logins: [],
  members: [
    { member: "home/agent:a", session: "a", nick: "a", agent: "claude", on },
    ...extra.map((id) => ({ member: `home/${id}`, nick: id })),
  ],
});

async function flush(rounds = 4) {
  for (let i = 0; i < rounds; i++) {
    await act(async () => {
      await new Promise((r) => setTimeout(r, 5));
    });
  }
}

test("multiple useMembers subscribers coalesce bursts during initial fetch into one trailing refetch", async () => {
  const qc = makeClient();
  setCarried("channels", 1);
  setCarried("terminals", 1);

  const f1 = deferred<ChannelMembers>();
  const f2 = deferred<ChannelMembers>();
  const f3 = deferred<ChannelMembers>();
  const queue = [f1, f2, f3];
  let calls = 0;
  let inFlight = 0;
  let maxInFlight = 0;
  vi.spyOn(api, "members").mockImplementation(() => {
    const d = queue[calls++];
    inFlight++;
    maxInFlight = Math.max(maxInFlight, inFlight);
    return d!.promise.finally(() => {
      inFlight--;
    });
  });

  let latest: ChannelMembers | undefined;
  let setSig!: (s: string) => void;
  function Viewer({ sig = "" }: { sig?: string }) {
    const m = useMembers("c1", sig);
    if (sig) latest = m;
    return null;
  }
  function Host() {
    const [sig, set] = useState("claude:low:low");
    setSig = set;
    return (
      <QueryClientProvider client={qc}>
        <Viewer />
        <Viewer />
        <Viewer />
        <Viewer sig={sig} />
      </QueryClientProvider>
    );
  }
  const el = document.createElement("div");
  document.body.append(el);
  const root = createRoot(el);
  roots.push(root);
  act(() => root.render(<Host />));
  await flush();
  expect(calls).toBe(1);

  // Burst channel and terminal updates while the initial fetch is still in flight.
  act(() => {
    setCarried("channels", 2);
    setCarried("channels", 3);
    setCarried("terminals", 2);
    setCarried("channels", 4);
    setCarried("terminals", 3);
  });
  await flush();
  expect(calls).toBe(1);

  await act(async () => {
    f1.resolve(membersOf("c1", []));
  });
  await flush(8);
  expect(calls).toBe(2);
  expect(maxInFlight).toBe(1);

  await act(async () => {
    f2.resolve(membersOf("c1", [], ["bob"]));
  });
  await flush(6);
  expect(latest?.members.map((m) => m.member)).toContain("home/bob");

  // Changing sig on the single subscriber that passes it triggers exactly one refetch.
  act(() => setSig("codex:high:high"));
  await flush(6);
  expect(calls).toBe(3);
  await act(async () => {
    f3.resolve(membersOf("c1", [], ["bob"]));
  });
  await flush();
  expect(calls).toBe(3);
});

for (const channel of ["c1", "peer/c1"]) {
  test(`patchChannelMember double-click on ${channel} never snaps back and refetches after the second write`, async () => {
    const qc = makeClient();
    setCarried("channels", 1);
    setCarried("terminals", 1);
    qc.setQueryData(["members", channel], membersOf(channel, []));

    const seenOn: string[] = [];
    function Viewer() {
      const m = useMembers(channel);
      const t = m?.members[0]?.on?.[0]?.text ?? "";
      if (seenOn.at(-1) !== t) seenOn.push(t);
      return null;
    }
    const el = document.createElement("div");
    document.body.append(el);
    const root = createRoot(el);
    roots.push(root);
    act(() =>
      root.render(
        <QueryClientProvider client={qc}>
          <Viewer />
        </QueryClientProvider>,
      ),
    );
    await flush();
    seenOn.length = 0;

    const p1 = deferred<ChannelMembers>();
    const p2 = deferred<ChannelMembers>();
    const g1 = deferred<ChannelMembers>();
    const g2 = deferred<ChannelMembers>();
    const patches = [p1, p2];
    const gets = [g1, g2];
    const events: string[] = [];
    let pCall = 0;
    let gCall = 0;
    vi.spyOn(api, "patchMember").mockImplementation(() => {
      const i = pCall++;
      events.push(`p${i + 1}_start`);
      return patches[i]!.promise;
    });
    vi.spyOn(api, "members").mockImplementation(() => {
      const i = gCall++;
      events.push(`g${i + 1}_start`);
      return gets[i]!.promise;
    });

    act(() => patchChannelMember(qc, channel, "home/agent:a", { on: [{ text: "first" }] }));
    await act(async () => {
      p1.resolve(membersOf(channel, [{ text: "first" }]));
    });
    await flush(6);
    expect(gCall).toBe(1);

    // Second click lands while g1 (stale GET returning "first") is still in flight.
    act(() => patchChannelMember(qc, channel, "home/agent:a", { on: [{ text: "second" }] }));
    await flush();
    expect(qc.getQueryData<ChannelMembers>(["members", channel])?.members[0]?.on?.[0]?.text).toBe("second");

    await act(async () => {
      events.push("p2_done");
      p2.resolve(membersOf(channel, [{ text: "second" }]));
    });
    await flush(4);
    await act(async () => {
      g1.resolve(membersOf(channel, [{ text: "first" }]));
    });
    await flush(8);
    expect(gCall).toBe(2);
    expect(events.indexOf("g2_start")).toBeGreaterThan(events.indexOf("p2_done"));
    expect(qc.getQueryData<ChannelMembers>(["members", channel])?.members[0]?.on?.[0]?.text).toBe("second");

    await act(async () => {
      g2.resolve(membersOf(channel, [{ text: "second" }]));
    });
    await flush(6);
    expect(qc.getQueryData<ChannelMembers>(["members", channel])?.members[0]?.on?.[0]?.text).toBe("second");
    // After the second click, "first" must never reappear.
    const secondIdx = seenOn.indexOf("second");
    expect(secondIdx).toBeGreaterThanOrEqual(0);
    expect(seenOn.slice(secondIdx)).not.toContain("first");
  });
}

test("switching back to a channel after changes reads members once whether cache is stale or fresh", async () => {
  for (const ageMs of [60_000, 100]) {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 5_000 } } });
    qc.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, public: false, admin: true, bash: true, usedToday: 0 });
    setCarried("channels", 1);
    setCarried("terminals", 1);
    const calls: string[] = [];
    vi.spyOn(api, "members").mockImplementation(async (id) => {
      calls.push(id);
      await new Promise((r) => setTimeout(r, 8));
      return membersOf(id, []);
    });
    let go!: (id: string) => void;
    function Viewer({ id }: { id: string }) {
      useMembers(id);
      useMembers(id);
      return null;
    }
    function Host() {
      const [id, set] = useState("c1");
      go = set;
      return (
        <QueryClientProvider client={qc}>
          <Viewer key={id} id={id} />
        </QueryClientProvider>
      );
    }
    const el = document.createElement("div");
    document.body.append(el);
    const root = createRoot(el);
    roots.push(root);
    act(() => root.render(<Host />));
    await flush(6);
    act(() => go("c2"));
    await flush(6);
    act(() => setCarried("channels", 2));
    await flush(6);
    const baseNow = Date.now();
    const nowSpy = vi.spyOn(Date, "now").mockImplementation(() => baseNow + ageMs);
    calls.length = 0;
    act(() => go("c1"));
    await flush(10);
    expect(calls.filter((x) => x === "c1")).toHaveLength(1);
    nowSpy.mockRestore();
    vi.restoreAllMocks();
  }
});

test("refreshQuery abandons a hung fetch after maxWait so subsequent updates refetch", async () => {
  const qc = makeClient();
  let calls = 0;
  vi.spyOn(api, "members").mockImplementation(async (id) => {
    calls++;
    if (calls === 2) return new Promise<ChannelMembers>(() => {});
    return membersOf(id, [], calls >= 3 ? ["recovered"] : []);
  });
  let latest: ChannelMembers | undefined;
  function Viewer() {
    latest = useMembers("s1");
    return null;
  }
  const el = document.createElement("div");
  document.body.append(el);
  const root = createRoot(el);
  roots.push(root);
  act(() =>
    root.render(
      <QueryClientProvider client={qc}>
        <Viewer />
      </QueryClientProvider>,
    ),
  );
  await flush(6);
  expect(calls).toBe(1);

  // Second fetch hangs indefinitely; after maxWait (30ms) the next refresh cancels it and recovers.
  await refreshQuery(qc, ["members", "s1"], 30);
  expect(calls).toBe(2);
  await refreshQuery(qc, ["members", "s1"], 30);
  await flush(6);
  expect(calls).toBe(3);
  expect(latest?.members.map((m) => m.member)).toContain("home/recovered");
});
