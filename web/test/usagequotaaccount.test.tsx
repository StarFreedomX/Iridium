// The usage window's 额度 (usagequota.tsx) lists the windows of each agent's account logged in to
// alone (kumo, 2026-12-09: Antigravity's four accounts were sixteen rows), the server giving that
// one: each window a row, named without its account.
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test } from "vitest";
import type { AgentQuota, PeerQuota } from "../src/api/types.gen";
import { t } from "../src/i18n";
import { UsageQuota } from "../src/usagequota";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const roots: ReturnType<typeof createRoot>[] = [];
afterEach(() => {
  act(() => roots.splice(0).forEach((r) => r.unmount()));
  document.body.innerHTML = "";
});

test("one account's windows, no account in their names", () => {
  const qs: AgentQuota[] = [
    {
      agent: "agy",
      account: "b@example.com",
      windows: [
        { group: "session", model: "Claude · GPT", percent: 10 },
        { group: "weekly", model: "Claude · GPT", percent: 20 },
        { group: "session", model: "Gemini", percent: 30 },
        { group: "weekly", model: "Gemini", percent: 40 },
      ],
      at: 1,
      live: true,
    },
  ];
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  act(() => root.render(<UsageQuota qs={qs} hour={undefined} week={undefined} hidden={new Set()} order={[]} color={() => undefined} name={(id) => id} />));
  const rows = [...host.querySelectorAll("[role=meter]")].map((m) => m.getAttribute("aria-label"));
  expect(rows).toEqual([
    `Claude · GPT ${t("quota.session")}`,
    `Claude · GPT ${t("quota.weekly")}`,
    `Gemini ${t("quota.session")}`,
    `Gemini ${t("quota.weekly")}`,
  ]);
  expect(host.textContent).not.toMatch(/账号|Account|example/);
});

test("multi-server quotas group local and linked peers separately and respect hidden harnesses", () => {
  const qs: AgentQuota[] = [
    { agent: "claude", windows: [{ group: "session", percent: 45 }], at: 1, live: true },
  ];
  const peers: PeerQuota[] = [
    {
      id: "peer-gserv",
      name: "StarFX-GServ",
      at: 2,
      agents: [
        { agent: "agy", windows: [{ group: "session", model: "Gemini", percent: 20 }], at: 2, live: true },
        { agent: "codex", windows: [{ group: "weekly", percent: 85 }], at: 2, live: true },
      ],
    },
  ];
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  act(() =>
    root.render(
      <UsageQuota
        qs={qs}
        hour={undefined}
        week={undefined}
        hidden={new Set(["codex"])}
        order={[]}
        color={() => undefined}
        name={(id) => id}
        selfName="Otae-1"
        peers={peers}
        peerMeta={(id) => (id === "peer-gserv" ? { stale: "12:40 缓存" } : undefined)}
      />,
    ),
  );
  expect(host.textContent).toContain("Otae-1");
  expect(host.textContent).toContain("StarFX-GServ");
  expect(host.textContent).toContain("12:40 缓存");
  const rows = [...host.querySelectorAll("[role=meter]")].map((m) => m.getAttribute("aria-label"));
  expect(rows).toEqual([`Claude ${t("quota.session")}`, `Gemini ${t("quota.session")}`]);
});
