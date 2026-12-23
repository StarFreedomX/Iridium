import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, test, vi } from "vitest";
import { ProgramRow, useAddonCheck, usePrograms } from "../src/programrow";
import { programsQ, type Program } from "../src/programs";
import * as toastMod from "../src/toast";

function Rows() {
  const rows = usePrograms(true);
  useAddonCheck(rows);
  return rows?.map((row) => <ProgramRow row={row} key={row.agent} />);
}

test("an accepted job replaces only its own stale result before the next poll", async () => {
  const qc = new QueryClient();
  const row: Program = { agent: "pi", source: "npm", path: "/bin/pi", version: "1.2.0", latest: "1.2.0",
    busy: 0, idle: 1, actions: ["upgrade", "uninstall"], log: ["registry", "done"] };
  const other = { ...row, agent: "codex" };
  qc.setQueryData(programsQ.queryKey, [row, other]);
  function deferred() {
    let resolve!: (response: Response) => void;
    const promise = new Promise<Response>((done) => { resolve = done; });
    return { promise, resolve };
  }
  const post = deferred();
  const poll = deferred();
  const job = { ...row, running: "check", idle: 0, log: undefined };
  const fetch = vi.fn().mockReturnValueOnce(post.promise).mockReturnValueOnce(poll.promise);
  vi.stubGlobal("fetch", fetch);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  const host = document.createElement("div");
  const root = createRoot(host);
  try {
    act(() => root.render(<QueryClientProvider client={qc}><Rows /></QueryClientProvider>));
    act(() => host.querySelector("button")!.click());
    expect(host.querySelector('[role="status"]')?.textContent).toBeTruthy();
    await act(async () => post.resolve(Response.json(job, { status: 202 })));
    expect(fetch).toHaveBeenCalledTimes(2);
    expect(qc.getQueryData(programsQ.queryKey)).toEqual([{ ...job, idle: 1 }, other]);
    await act(async () => poll.resolve(Response.json([row, other])));
    expect(qc.getQueryData(programsQ.queryKey)).toEqual([row, other]);
  } finally {
    act(() => root.unmount());
    qc.clear();
    vi.unstubAllGlobals();
  }
});

test("useAddonCheck waits for detect, checks npm addons once per open, silences errors, and rechecks after install", async () => {
  const qc = new QueryClient();
  const toastSpy = vi.spyOn(toastMod, "toast");
  const posts: unknown[] = [];
  let failCheck = false;
  let job = false; // another's job under way at pi
  const fetch = vi.fn(async (_url: string, init?: RequestInit) => {
    const body = init?.body ? JSON.parse(String(init.body)) : undefined;
    if (init?.method === "POST") {
      posts.push(body);
      if (job) return Response.json({ code: "busy", error: "operation in progress" }, { status: 409 });
      if (failCheck) return Response.json({ code: "update_failed", error: "registry down" }, { status: 502 });
      const rows = qc.getQueryData<Program[]>(programsQ.queryKey) ?? [];
      const cur = rows.find((r) => r.agent === body.agent)!;
      return Response.json({
        ...cur,
        addons: cur.addons?.map((a) => a.id === body.addon ? { ...a, newer: "0.2.0" } : a),
      });
    }
    const rows = qc.getQueryData<Program[]>(programsQ.queryKey) ?? [];
    return Response.json(rows.map((r) => (r.agent === "pi" && job ? { ...r, running: "check" } : r)));
  });
  vi.stubGlobal("fetch", fetch);
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);

  const piDetecting: Program = {
    agent: "pi", source: "npm", path: "/bin/pi", version: "1.2.0", busy: 0, idle: 1, actions: ["upgrade"], running: "detect",
    addons: [{ id: "usage", package: "pi-usage-for-iridium", installed: true, version: "0.1.0" }],
  };
  const dshExternal: Program = {
    agent: "dsh", source: "npm", path: "/bin/dsh", version: "0.3.0", busy: 0, idle: 0, actions: ["upgrade"],
    addons: [{ id: "usage", package: "dsh-usage-for-iridium", other: "~/local/dsh", version: "0.1.0" }],
  };
  const host = document.createElement("div");
  let root = createRoot(host);
  const flush = () => act(async () => {
    await new Promise((r) => setTimeout(r, 0));
    await new Promise((r) => setTimeout(r, 0));
  });
  try {
    // Wait while detect is running; external addon is skipped.
    qc.setQueryData(programsQ.queryKey, [piDetecting, dshExternal]);
    act(() => root.render(<QueryClientProvider client={qc}><Rows /></QueryClientProvider>));
    await flush();
    expect(posts).toEqual([]);

    // Detect finishes: sends addon-check once for pi only.
    const piReady: Program = { ...piDetecting, running: undefined };
    await act(async () => { qc.setQueryData(programsQ.queryKey, [piReady, dshExternal]); });
    await flush();
    expect(posts).toEqual([{ agent: "pi", action: "addon-check", addon: "usage" }]);
    expect(host.textContent).toContain("0.1.0");
    expect(host.textContent).toContain("0.2.0");

    // Polling with a new array reference does not re-check.
    await act(async () => {
      const cur = qc.getQueryData<Program[]>(programsQ.queryKey)!;
      qc.setQueryData(programsQ.queryKey, cur.map((r) => ({ ...r })));
    });
    await flush();
    expect(posts).toHaveLength(1);

    // Click upgrade once even with idle > 0: sends addon-upgrade directly (no second confirm).
    const upgradeBtn = Array.from(host.querySelectorAll("button")).find((b) => b.textContent === "升级" || b.textContent === "Upgrade")!;
    expect(upgradeBtn).toBeTruthy();
    await act(async () => { upgradeBtn.click(); });
    expect(posts[1]).toEqual({ agent: "pi", action: "addon-upgrade", addon: "usage" });

    // Reopening the page checks again; failure does not toast.
    act(() => root.unmount());
    failCheck = true;
    posts.length = 0;
    qc.setQueryData(programsQ.queryKey, [piReady, dshExternal]);
    root = createRoot(host);
    act(() => root.render(<QueryClientProvider client={qc}><Rows /></QueryClientProvider>));
    await flush();
    expect(posts).toEqual([{ agent: "pi", action: "addon-check", addon: "usage" }]);
    expect(toastSpy).not.toHaveBeenCalled();

    // Addon installed while page is open triggers one check.
    failCheck = false;
    posts.length = 0;
    const dshUninstalled: Program = {
      ...dshExternal,
      addons: [{ id: "usage", package: "dsh-usage-for-iridium", installed: false }],
    };
    const dshInstalled: Program = {
      ...dshExternal,
      addons: [{ id: "usage", package: "dsh-usage-for-iridium", installed: true, version: "0.1.0" }],
    };
    await act(async () => { qc.setQueryData(programsQ.queryKey, [piReady, dshUninstalled]); });
    await flush();
    expect(posts).toEqual([]);
    await act(async () => { qc.setQueryData(programsQ.queryKey, [piReady, dshInstalled]); });
    await flush();
    expect(posts).toEqual([{ agent: "dsh", action: "addon-check", addon: "usage" }]);

    // Refused for a job under way: asked again once that is over.
    act(() => root.unmount());
    job = true;
    posts.length = 0;
    qc.setQueryData(programsQ.queryKey, [piReady, dshExternal]);
    root = createRoot(host);
    act(() => root.render(<QueryClientProvider client={qc}><Rows /></QueryClientProvider>));
    await flush();
    await flush();
    expect(posts).toHaveLength(1);
    job = false;
    await act(async () => { qc.setQueryData(programsQ.queryKey, [piReady, dshExternal]); });
    await flush();
    expect(posts).toHaveLength(2);
    expect(toastSpy).not.toHaveBeenCalled();
  } finally {
    act(() => root.unmount());
    toastSpy.mockRestore();
    qc.clear();
    vi.unstubAllGlobals();
  }
});
