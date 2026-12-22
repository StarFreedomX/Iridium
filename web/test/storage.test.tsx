import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import type { Apps } from "../src/api/types.gen";
import * as client from "../src/api/client";
import { queryClient } from "../src/api/client";
import { setLang, t } from "../src/i18n";
import { StorageRows, type Report } from "../src/storage";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

function Block({ title, children }: { title?: ReactNode; children: ReactNode }) {
  return (
    <section>
      {title && <h2>{title}</h2>}
      {children}
    </section>
  );
}

const makeReport = (label: string): Report => ({
  plan: `plan-${label}`,
  agent: "",
  days: 30,
  keep: 3,
  at: 1_760_000_000_000,
  autoGcAt: 1_760_000_000_000,
  autoVacuum: true,
  mounts: [
    { mount: "/", totalBytes: 100 * 1024 ** 3, freeBytes: 40 * 1024 ** 3, usedPct: 60 },
    { mount: "/data", totalBytes: 100 * 1024 ** 3, freeBytes: 9 * 1024 ** 3, usedPct: 91 },
    { mount: "/tmp", totalBytes: 16 * 1024 ** 3, freeBytes: 512 * 1024 ** 2, usedPct: 96 },
  ],
  records: { claude: 1024, codex: 0, pi: 0, dsh: 0, agy: 2048, opencode: 0 },
  database: 16 * 1024 ** 2,
  freelist: 1024 ** 2,
  totalReclaimable: 12 * 1024 ** 2,
  output: 0,
  active: { count: 1, bytes: 4096 },
  archived: { count: 2, bytes: 8192 },
  eligible: { count: 0, bytes: 0 },
  holdOnly: 0,
  queue: [
    { id: "disk:tmp_orphans", tier: "safe", scope: "disk", count: 3, bytes: 4 * 1024 ** 2 },
    { id: "disk:worktrees_merged", tier: "caution", scope: "disk", count: 1, bytes: 8 * 1024 ** 2 },
  ],
});

const localOnlyApps: Apps = {
  ownName: "Kumo-2",
  apps: [{ id: "host", name: "Iridium", host: true, online: true }],
  logins: [],
} as unknown as Apps;

const roots: ReturnType<typeof createRoot>[] = [];

beforeEach(() => {
  setLang("zh");
  localStorage.clear();
  queryClient.clear();
});

afterEach(() => {
  act(() => roots.splice(0).forEach((r) => r.unmount()));
  document.body.innerHTML = "";
  queryClient.clear();
  vi.restoreAllMocks();
});

async function flush() {
  for (let i = 0; i < 4; i++) {
    await act(async () => {
      await new Promise((r) => setTimeout(r, 0));
    });
  }
}

function mount(apps: Apps) {
  queryClient.setQueryData(["apps"], apps);
  queryClient.setQueryData(["agents"], [{ agent: "claude", name: "Claude" }, { agent: "agy", name: "Antigravity" }]);
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  act(() => {
    root.render(
      <QueryClientProvider client={queryClient}>
        <StorageRows Block={Block} />
      </QueryClientProvider>,
    );
  });
}

test("renders mount warning indicators and new queue items", async () => {
  vi.spyOn(client, "get").mockImplementation(async (p: string) => {
    if (p === "/v1/internal/storage") return makeReport("local") as never;
    throw new Error("unexpected GET " + p);
  });
  mount(localOnlyApps);
  await flush();

  expect(document.querySelector('[data-mount="/"]')?.getAttribute("data-mount-level")).toBe("ok");
  expect(document.querySelector('[data-mount="/data"]')?.getAttribute("data-mount-level")).toBe("warn");
  expect(document.querySelector('[data-mount="/tmp"]')?.getAttribute("data-mount-level")).toBe("danger");

  const text = document.body.textContent ?? "";
  expect(text).toContain(t("space.q.tmp_orphans"));
  expect(text).toContain(t("space.q.worktrees_merged"));
  expect(text).toContain(t("space.autoGcIncremental"));
});
