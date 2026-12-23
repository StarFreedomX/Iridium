// A pair of logins with different GitHub accounts (kumo #277): its confirmation cannot be given
// till one is chosen; with the same account, or one alone, nothing is asked.
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { BindGitHub, Need } from "../src/api/types.gen";
import { ConfirmCard } from "../src/confirms";
import { t } from "../src/i18n";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const need = { id: "bind:a:k", kind: "link_bind", name: "kumo", createdAt: 1, bind: { there: "a/k", name: "kumo", node: "A", tier: "Admin", here: "b/k", hereName: "kumo", hereNode: "B", hereTier: "Admin", changes: [] } } as unknown as Need;
const git = (member: string, login: string, id: number) => ({ member, name: "kumo", login, id, at: 1 });

beforeEach(() => queryClient.clear());
afterEach(() => (vi.restoreAllMocks(), (document.body.innerHTML = "")));

/** Waits for what f says, the page's own timers and promises let through meanwhile. */
const until = (f: () => void) =>
  vi.waitFor(async () => {
    await act(async () => new Promise((r) => setTimeout(r)));
    f();
  }, 10_000);

async function draw(gits: BindGitHub) {
  vi.spyOn(api, "bindGitHubs").mockResolvedValue(gits as never);
  const answer = vi.spyOn(api, "answerConfirm").mockResolvedValue({ id: need.id, kind: need.kind, name: "", state: "allowed" } as never);
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  await act(async () =>
    root.render(
      <QueryClientProvider client={queryClient}>
        <ConfirmCard c={need} at="x" />
      </QueryClientProvider>,
    ),
  );
  const yes = [...host.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent === t("bind.confirm"))!;
  return { host, yes, answer };
}

test("two that differ: one is chosen first, and sent", async () => {
  const { host, yes, answer } = await draw({ here: git("b/k", "octo-b", 2), there: git("a/k", "octo-a", 1) });
  await until(() => expect(host.querySelector('[role="radio"]')).not.toBeNull());
  expect(yes.disabled).toBe(true);
  await act(async () => host.querySelector<HTMLElement>('[role="radio"][aria-label="@octo-a"]')!.click());
  expect(yes.disabled).toBe(false);
  await act(async () => yes.click());
  expect(answer).toHaveBeenCalledWith(need.id, true, { githubNode: "a" });
});

test("the same account, or one alone: nothing to choose", async () => {
  for (const gits of [{ here: git("b/k", "octo", 1), there: git("a/k", "octo", 1) }, { here: git("b/k", "octo", 1) }] as BindGitHub[]) {
    queryClient.clear();
    const { host, yes, answer } = await draw(gits);
    await until(() => expect(yes.disabled).toBe(false)); // the accounts read
    expect(host.querySelector('[role="radio"]')).toBeNull();
    await act(async () => yes.click());
    expect(answer).toHaveBeenLastCalledWith(need.id, true, undefined);
    document.body.innerHTML = "";
  }
});
