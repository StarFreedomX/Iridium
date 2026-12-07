// Folder groups shared over a Link (docs/link.md "共享"; src/offers.tsx, manage.tsx LinkDetail,
// shared.tsx): the picker in a Link's 共享, none at first, changed at once and put back if
// refused; the same picker on another Iridium's pairing card, sent with the answer; what the other
// Iridium shares here, a block a group, a channel opened, said in from its box.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { App, Me, Need, ServerLink, Session, Shared } from "../src/api/types.gen";
import { ConfirmCard } from "../src/confirms";
import { t } from "../src/i18n";
import { LinkDetail } from "../src/manage";
import { mergeShared, sharedNames } from "../src/sharedq";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const FULL: Me = { id: "k1", name: "kumo", app: "ir_web", login: "k1", web: true, public: true, usedToday: 0 };
const LINK: ServerLink = { id: "l1", name: "Bee", url: "https://bee", app: "ir_bee", connected: true, offered: [{ login: "claude", agent: "claude", state: "ok" }], groups: [] };
const BEE: App = { id: "ir_bee", name: "Bee", type: "iridium", online: true } as App;

const roots: ReturnType<typeof createRoot>[] = [];
async function draw(node: ReactNode): Promise<HTMLDivElement> {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  await act(async () =>
    root.render(
      <QueryClientProvider client={queryClient}>
        <Tooltip.Provider>{node}</Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  return host;
}
const click = async (el: Element | null | undefined) => {
  expect(el).toBeTruthy();
  await act(async () => (el as HTMLElement).click());
};
const keyOf = (el: HTMLElement, words: string) => [...el.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.trim() === words);
// The groups' line (guest.tsx GrantPicker) and its popover's rows, in the page's portal.
const line = (el: HTMLElement) => [...el.querySelectorAll<HTMLButtonElement>("button")].find((b) => b.textContent?.startsWith(t("guest.folders")));
const rows = () => [...document.body.querySelectorAll<HTMLButtonElement>('[role="group"] button[role="checkbox"]')];
const rowOf = (name: string) => rows().find((b) => b.textContent?.includes(name));
const pick = async (el: HTMLElement, names: string[]) => {
  await click(line(el));
  for (const n of names) await click(rowOf(n));
  await click(keyOf(document.body, t("guest.pick")));
};
const sharedKey = (el: HTMLElement) => [...el.querySelectorAll<HTMLButtonElement>("button[aria-expanded]")].find((b) => b.textContent === t("manage.shared"));

beforeEach(() => {
  queryClient.clear();
  localStorage.clear();
  queryClient.setQueryData(["me"], FULL);
  queryClient.setQueryData(["agents"], [{ agent: "claude", modes: [] }]);
  setCarried("list", [{ id: "c1", title: "Alpha", agent: "", cwd: "/w", status: "idle", hosted: false, live: false, updatedAt: 1, channel: true, workspace: 1 } as unknown as Session, { id: "c2", title: "Beta", agent: "", cwd: "/s", status: "idle", hosted: false, live: false, updatedAt: 1, channel: true, workspace: 2 } as unknown as Session]);
  // The folder groups, as the stream carries them: proj and side.
  setCarried("guilds", { guilds: [{ id: 1, name: "proj", path: "/w" }, { id: 2, name: "side", path: "/s" }], folders: [] });
  vi.stubGlobal("fetch", async () => new Response("{}", { status: 404, headers: { "content-type": "application/json" } }));
});
afterEach(() => {
  for (const r of roots.splice(0)) act(() => r.unmount());
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  document.body.innerHTML = "";
});

describe("a Link's 共享", () => {
  test("none shared at first: the groups' line under the kinds, every group offered unchecked; picked, sent at once", async () => {
    const patch = vi.spyOn(api, "patchLink").mockResolvedValue({ ...LINK, groups: [1] });
    const el = await draw(<LinkDetail l={LINK} peer={BEE} theirs={[]} />);
    // Folded away under 共享, as the kinds are.
    expect(sharedKey(el)!.getAttribute("aria-expanded")).toBe("false");
    await click(sharedKey(el));
    expect(line(el)!.textContent).toBe(`${t("guest.folders")}${t("manage.none")}`);
    await click(line(el));
    // Groups alone: no channel by itself.
    expect(rows().map((r) => [r.textContent, r.getAttribute("aria-checked")])).toEqual([["proj", "false"], ["side", "false"]]);
    await click(rowOf("proj"));
    expect(patch).not.toHaveBeenCalled();
    await click(keyOf(document.body, t("guest.pick")));
    expect(patch).toHaveBeenLastCalledWith("l1", { groups: [1] });
    expect(line(el)!.textContent).toBe(`${t("guest.folders")}proj`);
  });

  test("those shared, checked; taken off, sent as none", async () => {
    const patch = vi.spyOn(api, "patchLink").mockResolvedValue({ ...LINK, groups: [] });
    const el = await draw(<LinkDetail l={{ ...LINK, groups: [2] }} peer={BEE} theirs={[]} />);
    await click(sharedKey(el));
    expect(line(el)!.textContent).toBe(`${t("guest.folders")}side`);
    await click(line(el));
    expect(rows().map((r) => r.getAttribute("aria-checked"))).toEqual(["false", "true"]);
    await click(rowOf("side"));
    await click(keyOf(document.body, t("guest.pick")));
    expect(patch).toHaveBeenLastCalledWith("l1", { groups: [] });
  });

  test("refused: put back as it was", async () => {
    vi.spyOn(api, "patchLink").mockRejectedValue(new Error("no"));
    const el = await draw(<LinkDetail l={LINK} peer={BEE} theirs={[]} />);
    await click(sharedKey(el));
    await pick(el, ["side"]);
    expect(line(el)!.textContent).toBe(`${t("guest.folders")}${t("manage.none")}`);
  });

  test("a Link that offers no agent has 共享 all the same", async () => {
    const el = await draw(<LinkDetail l={{ ...LINK, offered: [] }} peer={BEE} theirs={[]} />);
    expect(sharedKey(el)).toBeTruthy();
    await click(sharedKey(el));
    expect(line(el)).toBeTruthy();
  });
});

describe("another Iridium's pairing card", () => {
  const need: Need = { id: "n1", kind: "app_join", name: "east", code: "123456", createdAt: 1, expiresAt: 2, pair: { name: "east", type: "iridium", back: "https://east" } } as Need;

  test("the groups picked go with the answer; none picked, none", async () => {
    const answer = vi.spyOn(api, "answerConfirm").mockResolvedValue({ id: "n1", kind: "app_join", state: "allowed" } as never);
    const el = await draw(<ConfirmCard c={need} at="x" />);
    await pick(el, ["proj"]);
    await click(keyOf(el, t("confirm.allow")));
    expect(answer).toHaveBeenLastCalledWith("n1", true, { offered: [], groups: [1] });
  });
});

describe("what the other Iridium shares here", () => {
  const SHARED: Shared[] = [{ app: "ir_bee", name: "Bee", online: true, groups: [{ id: 7, name: "theirs" }], sessions: [{ id: "far1", title: "Their talk", agent: "claude", cwd: "", status: "idle", hosted: false, live: false, updatedAt: 1, channel: true, workspace: 7 } as Session] }];

  test("a block a group, its channels; one pressed opens its messages; words said there from its box, @ offering who spoke", async () => {
    queryClient.setQueryData(["shared"], SHARED);
    const page = vi.spyOn(api, "sharedPage").mockResolvedValue({ messages: [{ seq: 1, who: "Ann", text: "hello there", at: 1 }, { seq: 2, who: "helper", agent: "claude", text: "**done**", at: 2 }], more: false });
    const say = vi.spyOn(api, "sharedSay").mockResolvedValue({ seq: 3 });
    const el = await draw(<LinkDetail l={LINK} peer={BEE} theirs={[]} />);
    expect(el.textContent).toContain("theirs");
    const row = [...el.querySelectorAll("span")].find((b) => b.textContent === "Their talk");
    await click(row);
    await act(async () => new Promise((r) => setTimeout(r, 0)));
    expect(page).toHaveBeenCalledWith("ir_bee", "far1");
    expect(document.body.textContent).toContain("hello there");
    expect(document.body.textContent).toContain("helper");
    const box = document.body.querySelector<HTMLTextAreaElement>("[role='dialog'] textarea")!;
    expect(box).toBeTruthy();
    // "@he": helper offered; Enter takes it.
    const typeIn = async (v: string) =>
      act(async () => {
        Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!.call(box, v);
        box.setSelectionRange(v.length, v.length);
        box.dispatchEvent(new Event("input", { bubbles: true }));
      });
    await typeIn("@he");
    const options = [...document.body.querySelectorAll('[role="option"]')];
    expect(options.map((o) => o.textContent)).toEqual(["helper"]);
    await act(async () => box.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true })));
    expect(box.value).toBe("@helper ");
    await typeIn("@helper look");
    const calls = page.mock.calls.length;
    await click(document.body.querySelector(`[role='dialog'] button[aria-label="${t("composer.send")}"]`));
    expect(say).toHaveBeenCalledWith("ir_bee", "far1", { text: "@helper look" });
    expect(box.value).toBe("");
    // The newest page read again at once.
    expect(page.mock.calls.length).toBeGreaterThan(calls);
  });

  test("nothing shared: nothing drawn", async () => {
    queryClient.setQueryData(["shared"], []);
    const el = await draw(<LinkDetail l={LINK} peer={BEE} theirs={[]} />);
    expect(el.textContent).not.toContain("theirs");
  });
});

describe("a shared channel's messages", () => {
  const m = (seq: number, who: string, agent?: "claude") => ({ seq, who, text: `#${seq}`, at: seq, ...(agent ? { agent } : {}) });

  test("kept as one, by number: the newer copy of one in both", () => {
    const got = mergeShared([m(1, "Ann"), m(2, "Bo")], [{ ...m(2, "Bo"), text: "again" }, m(3, "Cy")]);
    expect(got.map((x) => x.seq)).toEqual([1, 2, 3]);
    expect(got[1]!.text).toBe("again");
  });

  test("the names @ offers: each once, the latest speaker first, an agent with its kind", () => {
    expect(sharedNames([m(1, "Ann"), m(2, "helper", "claude"), m(3, "Ann"), m(4, "")])).toEqual([{ name: "Ann" }, { name: "helper", agent: "claude" }]);
  });
});
