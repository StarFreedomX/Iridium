// @vitest-environment happy-dom
// A member given a Harness has the host's shell and files, and manages nothing of this Iridium: its
// page asks nothing the server gives an admin alone (kumo, 2026-12-23: refused all day, "it needs
// Member, you act here as Member").
import { act } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { Me } from "../src/api/types.gen";
import { adminBash, canUseHost, readsNames } from "../src/data";
import { useQuota } from "../src/quota";

const MEMBER = { id: "home/m1", name: "m", app: "home", node: "home", login: "m1", web: true, bash: true, guilds: [1], public: true, usedToday: 0 } as Me;
const ADMIN = { ...MEMBER, admin: true, all: true } as Me;

afterEach(() => {
  vi.restoreAllMocks();
  queryClient.clear();
});

test("a member is no admin", () => {
  expect([adminBash(MEMBER), canUseHost(MEMBER), readsNames(MEMBER)]).toEqual([false, true, false]);
  expect([adminBash(ADMIN), canUseHost(ADMIN), readsNames(ADMIN)]).toEqual([true, true, true]);
});

test.each([[MEMBER, false], [ADMIN, true]])("the accounts' quota is asked for an admin alone", async (me, asked) => {
  const quota = vi.spyOn(api, "quota").mockResolvedValue({ agents: [] } as never);
  vi.spyOn(api, "me").mockResolvedValue(me);
  queryClient.setQueryData(["me"], me);
  const Shown = () => (useQuota(), null);
  const root = createRoot(document.createElement("div"));
  await act(async () => root.render(<QueryClientProvider client={queryClient}><Shown /></QueryClientProvider>));
  expect(quota.mock.calls.length > 0).toBe(asked);
  await act(async () => root.unmount());
});
