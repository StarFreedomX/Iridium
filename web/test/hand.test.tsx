import { QueryClientProvider } from "@tanstack/react-query";
import { Tooltip } from "@base-ui/react/tooltip";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, test, vi, onTestFinished } from "vitest";
import { api, queryClient as qc } from "../src/api/client";
import { t } from "../src/i18n";
import { choicesQ } from "../src/chat/choices";
import { Hand, deckOf, inviteOnly, membersOf, type Card } from "../src/chat/channel/hand";
import { dropPicks, takePicks, undeal } from "../src/chat/channel/picks";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

async function mountHand(fetchPreview: (url: URL, signal?: AbortSignal | null) => Promise<Response>) {
  qc.clear();
  localStorage.clear();
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  const requests = vi.spyOn(globalThis, "fetch").mockImplementation((url, init) => fetchPreview(new URL(String(url), "http://test"), init?.signal));
  const choices = { models: [{ value: "opus", name: "Opus", default: true, efforts: ["low", "high"] }], efforts: ["low", "high"] };
  qc.setQueryData(["me"], { id: "home/o1", node: "home", admin: true, bash: true, all: true });
  qc.setQueryData(["apps"], {
    apps: [
      { id: "prompt", name: "Writing", far: true, shares: ["claude"], type: "iridium", online: true, linkGrant: { guilds: [1] } },
      { id: "looks", name: "Art", type: "iridium", online: true, linkGrant: { all: true } },
    ],
    logins: [{ app: "prompt", id: "claude", name: "Claude", approvedAt: 1 }],
  });
  qc.setQueryData(["agents"], [{ agent: "claude", name: "Claude" }]);
  qc.setQueryData(choicesQ("claude", { channel: "c1" }).queryKey, choices);
  qc.setQueryData(choicesQ("claude", { node: "prompt", login: "claude" }).queryKey, choices);
  qc.setQueryData(["members", "c1"], { channel: "c1", me: "home/o1", members: [] });
  qc.setQueryData(["templates", 0, "", ""], [{ id: "t", name: "Review", persona: "Check" }]);
  qc.setQueryData(["appearances", 0, "", ""], [{ id: "a", name: "Cake" }]);
  // The same IDs can exist in several libraries, even across different types.
  qc.setQueryData(["templates", 0, "prompt", ""], [{ id: "t", name: "Remote review", persona: "Check the work" }]);
  qc.setQueryData(["appearances", 0, "prompt", ""], []);
  qc.setQueryData(["templates", 0, "looks", ""], []);
  qc.setQueryData(["appearances", 0, "looks", ""], [{ id: "a", name: "Remote cake", avatar: "/remote.png" }]);
  qc.setQueryData(["modeluses", 0, ""], []);
  vi.spyOn(api, "agentChoices").mockResolvedValue(choices);
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      disconnect() {}
    },
  );
  const el = (selector: string, index = 0) => host.querySelectorAll<HTMLElement>(selector)[index]!;
  const slide = (selector: string, key: string) =>
    act(() => {
      el(selector + ' [role="slider"]').dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
    });
  const swipe = (target: HTMLElement, x: number, y: number) =>
    act(() => {
      for (const type of ["pointerdown", "pointermove", "pointerup"]) {
        const start = type === "pointerdown";
        target.dispatchEvent(new MouseEvent(type, { bubbles: true, button: 0, clientX: start ? 0 : x, clientY: start ? 0 : y }));
      }
    });
  onTestFinished(async () => {
    await act(async () => root.unmount());
    dropPicks("c1");
    undeal("c1");
    host.remove();
    qc.clear();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });
  await act(async () =>
    root.render(
      <QueryClientProvider client={qc}>
        <Tooltip.Provider>
          <Hand channel="c1" show />
        </Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  const rename = (index: number, nick: string) => {
    act(() => el(`[data-placed-card] button[title="${t("hand.rename")}"]`, index).click());
    const name = el("[data-placed-card] input") as HTMLInputElement;
    act(() => {
      name.value = nick;
      name.blur();
    });
  };
  const send = () => {
    let cards: Card[] = [];
    act(() => {
      cards = takePicks("c1");
    });
    return membersOf("c1", cards);
  };
  return { el, slide, swipe, rename, send, requests };
}

test("copies of a model keep independent edits when the peer has no preview endpoints", async () => {
  const { el, slide, swipe, rename, send, requests } = await mountHand(async () => new Response("{}", { status: 404 }));
  slide("[data-model-source]", "End");
  await act(async () => el("[data-card-pick]").click());
  slide("[data-placed-card]", "Home");
  rename(0, "Mina");
  act(() => el("[data-agent-pick]").click());
  act(() => el('[data-card-option="t"][data-source="prompt"]').click());
  act(() => el('[data-craft-tab="appearance"]').click());
  swipe(el('[data-card-option="a"][data-source="looks"]'), 0, -80);
  expect(el("[data-placed-card]").textContent).toContain("Remote review");
  expect(el("[data-placed-card] img").getAttribute("src")).toBe("/remote.png");
  expect(el('[data-card-option="a"][data-source=""]').getAttribute("aria-pressed")).toBe("false");
  act(() => el("[data-craft-back]").click());
  swipe(el("[data-card-pick]"), 0, -80);
  swipe(el("[data-agent-pick]"), 200, 0);
  act(() => el("[data-card-pick]").click());
  swipe(el("[data-agent-pick]", 2), 0, 80);
  await act(async () => {});
  const [first, second, ...rest] = send();
  for (const body of [first, second]) {
    expect(body).not.toHaveProperty("previewNick");
    expect(body).not.toHaveProperty("previewColor");
  }
  expect(rest).toEqual([]);
  expect(first).toMatchObject({ model: "opus", effort: "high", on: [{ message: { from: ["home/o1"] } }] });
  expect(first?.template).toBeUndefined();
  expect(first?.appearance).toBeUndefined();
  expect(second).toMatchObject({ model: "opus", effort: "low", template: "t", templateNode: "prompt", appearance: "a", appearanceNode: "looks", on: [] });
  expect(first?.nick).toBeUndefined();
  expect(second?.nick).toBe("Mina");
  expect(requests.mock.calls.some(([url]) => String(url).includes("/internal/utils/names"))).toBe(false);
});

test("a timed-out peer releases both previews for the next card", async () => {
  const slow = new AbortController();
  const { el, send } = await mountHand(async (url, signal) => {
    if (url.searchParams.get("node") === "prompt" && !url.searchParams.has("channel")) {
      return new Promise((_, reject) => signal?.addEventListener("abort", () => reject(signal.reason)));
    }
    return Response.json(url.pathname.endsWith("name-preview") ? { name: "Sakura" } : { color: "#dd8267" });
  });
  const deadline = vi.spyOn(AbortSignal, "timeout").mockReturnValue(slow.signal);
  await act(async () => {
    el('[data-card-pick][aria-label*="Writing"]').click();
    el("[data-card-pick]").click();
  });
  deadline.mockRestore();
  await act(async () => slow.abort(new DOMException("", "TimeoutError")));
  expect(el("[data-placed-card]", 1).textContent).toContain("Sakura");
  const [first, second] = send();
  expect(first).toMatchObject({ node: "prompt" });
  expect(first).not.toHaveProperty("previewNick");
  expect(first).not.toHaveProperty("previewColor");
  expect(second).toMatchObject({ previewNick: "Sakura", previewColor: "#dd8267" });
});

test.each(["visible", "pending", "immediate send"])("a typed name takes priority over a preview (%s)", async (state) => {
  let release!: () => void;
  const pending = new Promise<void>((resolve) => {
    release = resolve;
  });
  const { el, slide, rename, send } = await mountHand(async (url) => {
    if (url.pathname.endsWith("color-preview")) return Response.json({ color: url.searchParams.has("used") ? "#dd8267" : "#449c89" });
    const excluded = url.searchParams.get("exclude")?.toLowerCase().split(",") ?? [];
    if (state === "pending" && !excluded.length) await pending;
    return Response.json({ name: ["Haruka", "Mio", "Hina"].find((n) => !excluded.includes(n.toLowerCase())) });
  });
  await act(async () => {
    el("[data-card-pick]").click();
    el("[data-card-pick]").click();
  });
  if (state !== "pending") expect(el("[data-placed-card]").textContent).toContain("Haruka");
  slide("[data-placed-card]", "End");
  rename(1, "HARUKA");
  expect(el("[data-placed-card]").textContent).not.toContain("Haruka");
  if (state !== "immediate send") await act(async () => release());
  const [first, second] = send();
  expect(first).toMatchObject({ effort: "high", previewColor: "#449c89" });
  if (state === "immediate send") expect(first).not.toHaveProperty("previewNick");
  else expect(["Mio", "Hina"]).toContain(first?.previewNick);
  expect(second).toMatchObject({ nick: "HARUKA", previewColor: "#dd8267" });
  expect(second).not.toHaveProperty("previewNick");
});

test("rerolls keep the other choice, a manual tag replaces its preview and blocks near colours on the next card", async () => {
  const { el, send, rename } = await mountHand(async (url) => {
    if (url.pathname.endsWith("/name-preview")) {
      const held = url.searchParams.get("exclude")?.split(",") ?? [];
      return Response.json({ name: ["Hina", "Mio", "Aoi"].find((n) => !held.includes(n)) });
    }
    const used = url.searchParams.get("used")?.split(",") ?? [];
    return Response.json({ color: ["#336699", "#ee403d", "#12aa44"].find((c) => !used.includes(c)) });
  });
  const click = async (el: HTMLElement) => act(async () => el.click());
  const dot = (i: number) => el(`[data-placed-card] [aria-label="${t("color.tags")}"]`, i);
  const pick = (label: string) => document.querySelector<HTMLButtonElement>(`[role="group"] [aria-label="${label}"]`)!;
  await click(el("[data-card-pick]"));
  rename(0, "Rin");
  await click(el(`[aria-label="${t("hand.reroll")}"]`));
  expect(el("[data-placed-card]").textContent).toContain("Mio");
  await click(dot(0));
  await click(pick(t("color.random")));
  await click(el("[data-card-pick]"));
  await click(dot(1));
  expect(pick(t("color.tagged", { color: t("color.red") })).disabled).toBe(true);
  await click(pick(t("color.tagged", { color: t("color.blue") })));
  const [a, b] = send();
  expect(a).toMatchObject({ previewNick: "Mio", previewColor: "#ee403d" });
  expect(a?.nick).toBeUndefined();
  expect(b?.color).toBe("blue");
  expect(b).not.toHaveProperty("previewColor");
});

test("the first successful invitation wakes on the creator's words after a refusal", async () => {
  const ch = "first-join";
  const empty = { channel: ch, me: "home/o1", joined: true, members: [], apps: [], logins: [] };
  qc.setQueryData(["members", ch], empty);
  const cards: Card[] = ["A", "B", "C"].map((nick) => ({ key: nick, name: "Opus", agent: "claude", levels: [], body: { agent: "claude", nick } }));
  const invite = vi
    .spyOn(api, "addMember")
    .mockRejectedValueOnce(new Error("A refused"))
    .mockResolvedValue({ ...empty, members: [{ member: "home/agent:b", session: "b" }] });
  try {
    await inviteOnly(ch, cards);
    expect(invite.mock.calls.map(([, m]) => [m.nick, m.on])).toEqual([
      ["A", [{ message: { from: ["home/o1"] } }]],
      ["B", [{ message: { from: ["home/o1"] } }]],
      ["C", []],
    ]);
  } finally {
    invite.mockRestore();
    qc.clear();
  }
});

test("the deck compresses before it scrolls and leaves room for the focused card", () => {
  const width = 164;
  const area = 860;
  const pair = deckOf(2, area, width, false);
  const group = deckOf(6, area, width, false);
  const crowded = deckOf(16, area, width, false);
  expect(pair.step).toBeLessThan(width);
  expect(group.step).toBeLessThan(pair.step);
  expect(group.overflow).toBe(false);
  expect(crowded.step).toBeLessThan(group.step);
  expect(crowded.overflow).toBe(true);
  expect(deckOf(24, area, width, false).step).toBe(crowded.step);

  const opened = deckOf(6, area, width, false, 2);
  expect(opened.slotX(1)).toBeLessThan(group.slotX(1));
  expect(opened.slotX(3)).toBeGreaterThan(group.slotX(3));
  expect(opened.slotX(3) - opened.slotX(2)).toBeGreaterThanOrEqual(width);
});
