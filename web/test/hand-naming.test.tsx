import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { NamePool, Role } from "../src/api/types.gen";
import { choicesQ, HERE } from "../src/chat/choices";
import { Hand, applyDecor, type Card } from "../src/chat/channel/hand";
import { drawHandNick, handNameCandidates, moreNames } from "../src/chat/channel/handname";
import { HandPickChips } from "../src/chat/channel/handpicks";
import { dropPicks, takePicks, toggle, undeal, usePicks } from "../src/chat/channel/picks";
import { t } from "../src/i18n";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

/** Waits for what f says, the page's own timers and promises let through meanwhile. */
const until = (f: () => void) =>
  vi.waitFor(async () => {
    await act(async () => new Promise((r) => setTimeout(r)));
    f();
  }, 10_000);

let host: HTMLDivElement;
let root: Root;

beforeEach(() => {
  localStorage.clear();
  queryClient.clear();
  vi.spyOn(api, "farKindsUsed").mockResolvedValue({});
  vi.spyOn(api, "recentKindsUsed").mockResolvedValue([]);
  vi.spyOn(api, "agentChoices").mockResolvedValue({ models: [], efforts: [] });
  vi.spyOn(api, "namePool").mockResolvedValue(poolOf([]));
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});

afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
  vi.restoreAllMocks();
});

function stubRO(width = 960) {
  const RO = globalThis.ResizeObserver;
  globalThis.ResizeObserver = class {
    cb: ResizeObserverCallback;
    constructor(cb: ResizeObserverCallback) {
      this.cb = cb;
    }
    observe(el: Element) {
      Object.defineProperty(el, "clientWidth", { configurable: true, get: () => width });
      this.cb([], this as unknown as ResizeObserver);
    }
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver;
  return () => {
    globalThis.ResizeObserver = RO;
  };
}

/** A pool of these names (ir utils names), as the server answers it. */
const poolOf = (entries: { name: string; builtin?: boolean; reserved?: string; active?: boolean }[]) =>
  ({ entries, total: entries.length, active: entries.filter((e) => e.active).length, free: entries.filter((e) => !e.active).length }) as unknown as NamePool;

test("drawHandNick: a role's reserved name, else a free name none reserves", () => {
  const pool = poolOf([
    { name: "Aki", builtin: true, reserved: "前端" },
    { name: "Sora", builtin: true, active: true },
    { name: "Mina", builtin: true },
    { name: "Kuro" },
  ]);
  const taken = new Set(["mina"]);
  expect(drawHandNick(pool, taken, "Aki")).toBe("Aki");
  expect(drawHandNick(pool, taken)).toBe("Kuro");
  expect(drawHandNick(poolOf([{ name: "Sora", active: true }]), taken)).toBeUndefined();
});

test("handNameCandidates: none held, none another card reserves; its own name first, then a draw, built-in and added alike", () => {
  const pool = poolOf([
    { name: "Aki", builtin: true, reserved: "前端" },
    { name: "Sora", builtin: true, active: true },
    { name: "Mina", builtin: true },
    { name: "Yuki", builtin: true },
    { name: "Kuro" },
    { name: "Taken", builtin: true },
  ]);
  const names = (own?: string, current?: string, most?: number, seed?: number) => handNameCandidates(pool, own, new Set(["taken"]), current, most, seed).map((e) => e.name);
  const all = names();
  expect(all).not.toContain("Aki");
  expect(all).not.toContain("Sora");
  expect(all).not.toContain("Taken");
  expect(new Set(all)).toEqual(new Set(["Kuro", "Mina", "Yuki"]));
  // The card's own reserved name is its.
  expect(names("aki")).toContain("Aki");
  // Its name now first.
  expect(names(undefined, "Yuki")[0]).toBe("Yuki");
  expect(names(undefined, undefined, 2)).toHaveLength(2);
  // Another seed, another order; the same seed, the same.
  expect(names(undefined, undefined, 24, 7)).toEqual(names(undefined, undefined, 24, 7));
  expect(moreNames(pool, undefined, new Set(), 2)).toBe(true);
  expect(moreNames(pool, undefined, new Set(), 24)).toBe(false);
});

test("deleting a role from a full hand brings the next role into the hand", async () => {
  const restoreRO = stubRO(960);
  try {
    queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, usedToday: 0 });
    queryClient.setQueryData(["apps"], { ownName: "Kumo-2", apps: [{ id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
    queryClient.setQueryData(["agents"], [{ agent: "claude", name: "Claude" }]);
    queryClient.setQueryData(
      ["roles", 0],
      Array.from({ length: 9 }, (_, i) => ({ id: `r${i + 1}`, name: `Role${i + 1}`, agent: "claude", used: 100 - i })),
    );
    setCarried("list", [{ id: "ch-del", title: "", cwd: "/home/kumo/Iridium", updatedAt: 1, agent: "claude", status: "idle", hosted: false, live: false, channel: true } as never]);

    const del = vi.spyOn(api, "deleteRole").mockResolvedValue({ ok: true });

    await act(async () => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <Hand channel="ch-del" show />
        </QueryClientProvider>,
      );
    });

    // Right-click Role1 and confirm two-step deletion.
    const firstPick = host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Claude · Role1"]')!;
    act(() => {
      firstPick.parentElement!.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 120, clientY: 160 }));
    });
    const deleteItem = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((el) => el.textContent?.includes(t("role.delete")))!;
    act(() => deleteItem.click());
    const confirmItem = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((el) => el.textContent?.includes(t("role.deleteSure")))!;
    await act(async () => confirmItem.click());

    expect(del).toHaveBeenCalledWith("r1");
    // Role1 is gone and Role9 entered the 8-card hand.
    const labels = [...host.querySelectorAll<HTMLButtonElement>("[data-card-pick]")].map((b) => b.getAttribute("aria-label"));
    expect(labels).not.toContain("Claude · Role1");
    expect(labels).toContain("Claude · Role9");
  } finally {
    dropPicks("ch-del");
    restoreRO();
  }
});

/** This machine's own page, an admin: the hand of channel ch drawn, its roles roles. */
async function drawHand(ch: string, roles: Role[], pool: NamePool, agents = [{ agent: "claude", name: "Claude" }]) {
  dropPicks(ch);
  queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, usedToday: 0 });
  queryClient.setQueryData(["apps"], { ownName: "Kumo-2", apps: [{ id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
  queryClient.setQueryData(["agents"], agents);
  queryClient.setQueryData(["roles", 0], roles);
  queryClient.setQueryData(["namepool", ""], pool);
  setCarried("list", [{ id: ch, title: "", cwd: "/home/kumo/Iridium", updatedAt: 1, agent: "claude", status: "idle", hosted: false, live: false, channel: true } as never]);
  await act(async () => {
    root.render(
      <QueryClientProvider client={queryClient}>
        <Hand channel={ch} show />
      </QueryClientProvider>,
    );
  });
}
/** A card by its title, or by its label (职位; said after its title: "Claude · Opus"). */
const cardOf = (label: string) => host.querySelector<HTMLButtonElement>(`[data-card-pick][aria-label="${label}"], [data-card-pick][aria-label$=" · ${label}"]`)!;
const nameCards = () => [...host.querySelectorAll<HTMLButtonElement>("[data-name-card]")].map((b) => b.getAttribute("data-name-card"));

test("picking a card gives it a free name at once, its title; the name pressed lists the free names in hand", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-name",
      [
        { id: "r1", name: "Opus", agent: "claude", used: 30 },
        { id: "r2", name: "Fable", agent: "claude", used: 20 },
        { id: "r3", name: "Front", agent: "claude", agentName: "Aki", used: 10 },
      ],
      poolOf([
        { name: "Aki", builtin: true, reserved: "Front" },
        { name: "Sora", builtin: true, active: true },
        { name: "Mina", builtin: true },
        { name: "Yuki" },
      ]),
    );
    const opus = cardOf("Opus");
    act(() => opus.click());
    const pill = opus.parentElement!.querySelector<HTMLButtonElement>("[data-card-name]")!;
    expect(["Mina", "Yuki"]).toContain(pill.textContent?.trim());
    const fable = cardOf("Fable");
    act(() => fable.click());
    const fableNick = fable.parentElement!.querySelector("[data-card-name]")!.textContent!.trim();
    expect(["Mina", "Yuki"]).toContain(fableNick);
    expect(fableNick).not.toBe(pill.textContent?.trim());

    act(() => pill.click());
    // Its own name, none held (Sora), none reserved by another card (Aki), none another card has.
    expect(nameCards()).toEqual([pill.textContent?.trim()]);
    expect(host.querySelector("[data-hand-name-bar]")).not.toBeNull();
    // No generic cards to put on it, no other draw (all shown); pressing the name changed nothing.
    expect(host.querySelector("[data-generic]")).toBeNull();
    expect(pill.textContent?.trim()).toBe(nameCards()[0]);
    expect(host.querySelector("[data-name-more]")).toBeNull();
    act(() => host.querySelector<HTMLButtonElement>("[data-name-back]")!.click());

    // Fable's name let go (its card drawn anew as naming ended): Opus may take it.
    act(() => cardOf("Fable").click());
    act(() => pill.click());
    expect(nameCards()).toContain(fableNick);
    act(() => host.querySelector<HTMLButtonElement>(`[data-name-card="${fableNick}"]`)!.click());
    expect(host.querySelector("[data-hand-name-bar]")).toBeNull();
    const opusPicked = takePicks("ch-name").find((p) => p.role?.name === "Opus")!;
    expect(opusPicked.body.nick).toBe(fableNick);
  } finally {
    dropPicks("ch-name");
    restoreRO();
  }
});

test("a card whose reserved name an agent holds: 已占用, and it cannot be picked or sent", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-held",
      [
        { id: "r1", name: "Front", agent: "claude", agentName: "Sora", used: 30 },
        { id: "r2", name: "Back", agent: "claude", agentName: "Aki", used: 20 },
      ],
      poolOf([
        { name: "Sora", builtin: true, active: true, reserved: "Front" },
        { name: "Aki", builtin: true, reserved: "Back" },
        { name: "Mina", builtin: true },
      ]),
    );
    const front = cardOf("Front");
    expect(front.parentElement!.querySelector("[data-card-held]")?.textContent).toBe(t("hand.taken"));
    expect(front.disabled).toBe(true);
    expect(cardOf("Back").parentElement!.querySelector("[data-card-held]")).toBeNull();
    act(() => front.click());
    expect(front.getAttribute("aria-pressed")).toBe("false");
    expect(front.parentElement!.querySelector("[data-card-held]")?.textContent).toBe(t("hand.taken"));
    expect(front.parentElement!.querySelector("[data-card-name]")).toBeNull();
    act(() => cardOf("Back").click());
    expect(cardOf("Back").parentElement!.querySelector("[data-card-name]")!.textContent?.trim()).toBe("Aki");
    // Only Back is sent, with its own reserved name.
    const picks = takePicks("ch-held");
    expect(picks.map((p) => p.body)).toEqual([expect.objectContaining({ role: "r2", nick: "Aki" })]);
  } finally {
    dropPicks("ch-held");
    restoreRO();
  }
});

test("a card's effort: its own (a role's), else the level last picked for its model", async () => {
  const restoreRO = stubRO(960);
  try {
    const choices = { models: [{ value: "opus", name: "Opus", default: true, efforts: ["low", "high"] }], efforts: ["low", "high"] };
    queryClient.setQueryData(["agent-choices", "claude", ""], choices);
    vi.spyOn(api, "agentChoices").mockResolvedValue(choices as never);
    localStorage.setItem("ir:effort:opus", "high");
    await drawHand("ch-effort", [{ id: "r1", name: "Quick", agent: "claude", model: "opus", effort: "low", persona: "Fast.", used: 30 }], poolOf([]));
    const line = (label: string) => cardOf(label).parentElement!.textContent ?? "";
    expect(line("Quick")).toContain(t("effort.low"));
    expect(line("Quick")).not.toContain(t("effort.high"));
    // The kind's card has none of its own: the one last picked.
    expect(line("Claude")).toContain(t("effort.high"));
    act(() => cardOf("Quick").click());
    expect(takePicks("ch-effort")[0]!.body.effort).toBe("low");
  } finally {
    dropPicks("ch-effort");
    restoreRO();
  }
});

test("HandPickChips supports inline rename and shared ColorDots recoloring", async () => {
  const ch = "ch-chips";
  dropPicks(ch);
  const card: Card = {
    key: "r:1",
    name: "Opus",
    agent: "claude",
    body: { agent: "claude", role: "r1", nick: "Mina", color: "green" },
  };
  toggle(ch, card);

  function Harness() {
    const cards = usePicks(ch);
    return <HandPickChips channel={ch} cards={cards} />;
  }

  try {
    await act(async () => {
      root.render(<Harness />);
    });

    // Click name -> inline input -> rename to Kuro.
    const nameBtn = host.querySelector<HTMLButtonElement>("[data-hand-chip-name]")!;
    expect(nameBtn.textContent).toBe("Mina");
    act(() => nameBtn.click());
    const input = host.querySelector<HTMLInputElement>("[data-hand-chip-input]")!;
    expect(input).not.toBeNull();
    act(() => {
      const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!;
      setter.call(input, "Kuro");
      input.dispatchEvent(new Event("input", { bubbles: true }));
    });
    act(() => {
      input.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
    });
    expect(host.querySelector("[data-hand-chip-name]")?.textContent).toBe("Kuro");

    // Click color dot -> open shared ColorDots popover -> pick blue.
    const colorBtn = host.querySelector<HTMLButtonElement>("[data-hand-chip-color]")!;
    await act(async () => colorBtn.click());
    const blueBtn = document.querySelector<HTMLButtonElement>(`button[title="${t("color.blue")}"]`)!;
    expect(blueBtn).not.toBeNull();
    await act(async () => blueBtn.click());

    const finalPicks = takePicks(ch);
    expect(finalPicks).toHaveLength(1);
    expect(finalPicks[0]!.body.nick).toBe("Kuro");
    expect(finalPicks[0]!.body.color).toBe("blue");
    const decor = { id: "d", name: "", agent: GENERIC, kind: "decor", color: "red" } as Role;
    const dressed = applyDecor(card, finalPicks[0]!, decor);
    expect(dressed.body.color).toBe("blue");
    expect(applyDecor(card, dressed, undefined).body.color).toBe("blue");
  } finally {
    dropPicks(ch);
  }
});

test("a far node's card whose reserved name its agent holds: 已占用 as the hand shows, that node's names asked", async () => {
  const restoreRO = stubRO(960);
  const asked = vi.spyOn(api, "namePool").mockImplementation(async (node?: string) =>
    node === "n1" ? poolOf([{ name: "Nagi", builtin: true, active: true, reserved: "Naimao" }]) : poolOf([{ name: "Mina", builtin: true }]),
  );
  try {
    dropPicks("ch-far-held");
    queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, usedToday: 0 });
    queryClient.setQueryData(["apps"], {
      ownName: "Kumo-2",
      apps: [
        { id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 },
        { id: "n1", name: "starfx", type: "iridium", online: true, far: true, shares: ["agy"], usedToday: 0 },
      ],
      logins: [{ app: "n1", id: "agy", name: "Antigravity", online: true, approvedAt: 1, usedToday: 0 }],
      invites: [],
    });
    queryClient.setQueryData(["agents"], [{ agent: "claude", name: "Claude" }]);
    queryClient.setQueryData(["roles", 0], [{ id: "r-local", name: "LocalRole", agent: "claude", used: 30 }]);
    queryClient.setQueryData(["roles", 0, "at", "n1"], [{ id: "r-far", name: "Naimao", agent: "agy", agentName: "Nagi", used: 40 }]);
    queryClient.setQueryData(["roles", 0, "used", "kinds"], {});
    setCarried("list", [{ id: "ch-far-held", title: "", cwd: "/home/kumo/Iridium", updatedAt: 1, agent: "claude", status: "idle", hosted: false, live: false, channel: true } as never]);
    await act(async () => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <Hand channel="ch-far-held" show />
        </QueryClientProvider>,
      );
    });
    await until(() => {
      const far = cardOf("Naimao");
      expect(far?.parentElement?.querySelector("[data-card-held]")?.textContent).toBe(t("hand.taken"));
    });
    expect(asked).toHaveBeenCalledWith("n1");
  } finally {
    dropPicks("ch-far-held");
    restoreRO();
  }
});


const GENERIC = "" as Role["agent"];
const pillOf = (card: HTMLButtonElement) => card.parentElement!.querySelector<HTMLButtonElement>("[data-card-name]")!;
const rerollOf = (card: HTMLButtonElement) => card.parentElement!.querySelector<HTMLButtonElement>("[data-card-reroll]")!;

test("↻ puts a random generic card with an identity on at once, nothing opened; the name opens the panel, the identity kept", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-reroll",
      [
        { id: "g1", name: "Writer", agent: GENERIC, agentName: "Yuki", color: "#2d7ad8" },
        { id: "g2", name: "Editor", agent: GENERIC, agentName: "Kuro", color: "#1f9d55" },
        { id: "g3", name: "Plain", agent: GENERIC, persona: "No identity." },
        { id: "r1", name: "Opus", agent: "claude", persona: "Plans.", used: 30 },
      ],
      poolOf([{ name: "Yuki", builtin: true, reserved: "Writer" }, { name: "Kuro", builtin: true, reserved: "Editor" }, { name: "Mina", builtin: true }]),
    );
    const kind = cardOf("Claude");
    act(() => kind.click());
    expect(pillOf(kind).textContent?.trim()).toBe("Mina");
    act(() => rerollOf(kind).click());
    expect(host.querySelector("[data-hand-name-bar]")).toBeNull();
    let [card] = takePicksKeep("ch-reroll");
    expect(["g1", "g2"]).toContain(card!.body.role);
    const first = card!.body.role;
    expect(card!.body.nick).toBe(first === "g1" ? "Yuki" : "Kuro");
    expect(card!.body.color).toBe(first === "g1" ? "#2d7ad8" : "#1f9d55");
    expect(pillOf(cardOfPicked()).textContent?.trim()).toBe(card!.body.nick);
    // Again: the other one.
    act(() => rerollOf(cardOfPicked()).click());
    [card] = takePicksKeep("ch-reroll");
    expect(card!.body.role).toBe(first === "g1" ? "g2" : "g1");
    // The name: the panel, the identity as it was.
    const before = JSON.stringify(takePicksKeep("ch-reroll"));
    act(() => pillOf(cardOfPicked()).click());
    expect(host.querySelector("[data-hand-name-bar]")).not.toBeNull();
    expect(JSON.stringify(takePicksKeep("ch-reroll"))).toBe(before);
    // 随机 first and pressed: the generic cards (the one on first, ticked) and the free names.
    expect(host.querySelector('[data-name-tab=""]')!.getAttribute("aria-pressed")).toBe("true");
    const shown = [...host.querySelectorAll<HTMLButtonElement>("[data-generic]")];
    expect(shown[0]!.getAttribute("data-generic")).toBe(card!.body.role);
    expect(shown[0]!.getAttribute("aria-pressed")).toBe("true");
    // A generic card with no reserved name is no identity: not drawn under 随机.
    expect(new Set(shown.map((b) => b.getAttribute("data-generic")))).toEqual(new Set(["g1", "g2"]));
    expect(nameCards()).toEqual(["Mina"]);
    // A name taken: the generic card off.
    act(() => host.querySelector<HTMLButtonElement>('[data-name-card="Mina"]')!.click());
    [card] = takePicksKeep("ch-reroll");
    expect(card!.body.role).toBeUndefined();
    expect(card!.body.nick).toBe("Mina");
    expect(card!.body.color).toBeUndefined();
  } finally {
    dropPicks("ch-reroll");
    restoreRO();
  }
});

/** The cards picked in ch, left picked (without marking the hand as dealt). */
function takePicksKeep(ch: string) {
  const out = takePicks(ch);
  undeal(ch);
  for (const c of out) toggle(ch, c);
  return out;
}
/** The card picked (its pick key pressed). */
const cardOfPicked = () => host.querySelector<HTMLButtonElement>('[data-card-pick][aria-pressed="true"]')!;

test("↻ with no generic card: a free name, keeping the explicit role colour", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-reroll-pool",
      [{ id: "r1", name: "Front", agent: "claude", agentName: "Aki", color: "#c8393e", persona: "Builds pages.", used: 30 }],
      poolOf([{ name: "Aki", builtin: true, reserved: "Front" }, { name: "Mina", builtin: true }, { name: "Yuki", builtin: true }]),
    );
    const front = cardOf("Front");
    act(() => front.click());
    expect(pillOf(front).textContent?.trim()).toBe("Aki");
    expect(takePicksKeep("ch-reroll-pool")[0]!.body.color).toBe("#c8393e");
    act(() => rerollOf(front).click());
    expect(host.querySelector("[data-hand-name-bar]")).toBeNull();
    const [card] = takePicksKeep("ch-reroll-pool");
    expect(["Mina", "Yuki"]).toContain(card!.body.nick);
    expect(card!.body.role).toBe("r1");
    expect(card!.body.color).toBe("#c8393e");
    // Titled the name drawn, its kind under it.
    expect(cardOfPicked().getAttribute("aria-label")).toBe(`${card!.body.nick} · Front`);
    expect(cardOfPicked().parentElement!.querySelector("[data-card-kind]")!.textContent).toContain("Claude");
    expect(pillOf(cardOfPicked()).textContent?.trim()).toBe(card!.body.nick);
  } finally {
    dropPicks("ch-reroll-pool");
    restoreRO();
  }
});

test("a bound role card with a generic card put on: sent with its agent, model, effort, preset and key, role the generic card", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-bound-generic",
      [
        { id: "g1", name: "Writer", agent: GENERIC, agentName: "Yuki", avatar: "/g1.png" },
        { id: "r1", name: "Quick", agent: "claude", agentName: "Aki", model: "haiku", effort: "low", attach: "claude.ultracode", persona: "Fast.", used: 30 },
      ],
      poolOf([{ name: "Yuki", builtin: true, reserved: "Writer" }, { name: "Aki", builtin: true, reserved: "Quick" }]),
    );
    const quick = cardOf("Quick");
    act(() => quick.click());
    act(() => rerollOf(quick).click());
    const [card] = takePicksKeep("ch-bound-generic");
    expect(card!.body).toEqual(expect.objectContaining({ agent: "claude", model: "haiku", effort: "low", attach: "claude.ultracode", role: "g1", nick: "Yuki" }));
    expect(cardOfPicked().getAttribute("aria-label")).toBe("Yuki · Writer");
    // Put on from the panel too: the same; a pool name back, the role's own again.
    act(() => pillOf(cardOfPicked()).click());
    act(() => host.querySelector<HTMLButtonElement>('[data-name-card="Aki"]')!.click());
    const [back] = takePicksKeep("ch-bound-generic");
    expect(back!.body.role).toBe("r1");
    expect(back!.body.agent).toBeUndefined();
    expect(back!.body.nick).toBe("Aki");
    expect(cardOfPicked().getAttribute("aria-label")).toBe("Aki · Quick");
  } finally {
    dropPicks("ch-bound-generic");
    restoreRO();
  }
});

test("the naming panel's tabs: 随机, the folders, 未分组; a folder its cards in hand, its subfolders in the bar, up again; one held 已占用", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-folders",
      [
        { id: "g1", name: "Poppin'Party", agent: GENERIC, agentName: "Kasumi", folder: "BanG Dream/Poppin'Party" },
        { id: "g2", name: "Poppin'Party", agent: GENERIC, agentName: "Tae", folder: "BanG Dream/Poppin'Party" },
        { id: "g3", name: "Roselia", agent: GENERIC, agentName: "Yukina", folder: "BanG Dream" },
        { id: "g4", name: "Loose", agent: GENERIC, agentName: "Nagi" },
        { id: "r1", name: "Opus", agent: "claude", persona: "Plans.", used: 30 },
      ],
      poolOf([
        { name: "Kasumi", builtin: true, reserved: "Poppin'Party" },
        { name: "Tae", builtin: true, reserved: "Poppin'Party", active: true },
        { name: "Yukina", builtin: true, reserved: "Roselia" },
        { name: "Nagi", builtin: true, reserved: "Loose" },
        { name: "Mina", builtin: true },
      ]),
    );
    const kind = cardOf("Claude");
    act(() => kind.click());
    act(() => pillOf(kind).click());
    const tabs = () => [...host.querySelectorAll<HTMLButtonElement>("[data-name-tab]")].map((b) => b.textContent);
    const inHand = () => [...host.querySelectorAll<HTMLButtonElement>("[data-generic]")].map((b) => b.getAttribute("data-generic"));
    expect(tabs()).toEqual([t("hand.random"), "BanG Dream", t("role.folderUngrouped")]);
    act(() => host.querySelector<HTMLButtonElement>('[data-name-tab="BanG Dream"]')!.click());
    expect(inHand()).toEqual(["g1", "g2", "g3"]);
    expect(nameCards()).toEqual([]);
    expect(tabs()).toEqual(["BanG Dream", "Poppin'Party"]);
    expect(host.querySelector("[data-name-up]")).not.toBeNull();
    act(() => host.querySelector<HTMLButtonElement>(`[data-name-tab="BanG Dream/Poppin'Party"]`)!.click());
    expect(inHand()).toEqual(["g1", "g2"]);
    const tae = host.querySelector<HTMLButtonElement>('[data-generic="g2"]')!;
    expect(tae.disabled).toBe(true);
    expect(tae.querySelector("[data-generic-held]")?.textContent).toBe(t("hand.taken"));
    act(() => host.querySelector<HTMLButtonElement>("[data-name-up]")!.click());
    expect(inHand()).toEqual(["g1", "g2", "g3"]);
    act(() => host.querySelector<HTMLButtonElement>("[data-name-up]")!.click());
    expect(tabs()[0]).toBe(t("hand.random"));
    act(() => host.querySelector<HTMLButtonElement>('[data-name-tab="-"]')!.click());
    expect(inHand()).toEqual(["g4"]);
    // A card pressed: put on, the panel closed.
    act(() => host.querySelector<HTMLButtonElement>('[data-generic="g4"]')!.click());
    expect(host.querySelector("[data-hand-name-bar]")).toBeNull();
    const [card] = takePicksKeep("ch-folders");
    expect(card!.body).toEqual(expect.objectContaining({ agent: "claude", role: "g4", nick: "Nagi" }));
  } finally {
    dropPicks("ch-folders");
    restoreRO();
  }
});

test("a card picked can be dressed and undressed beside the hand, its role kept; more are picked behind it, none swapped", async () => {
  const restoreRO = stubRO(1024);
  try {
    const decors: Role[] = Array.from({ length: 8 }, (_, i) => ({
      id: `d${i + 1}`,
      kind: "decor" as const,
      name: "",
      agent: "" as Role["agent"],
      agentName: `Idol${i + 1}`,
      color: "#e22b30",
      folder: "765PRO",
    }));
    const roleCard: Role = { id: "r1", name: "Supervisor", agent: "claude", agentName: "Taro", model: "opus", color: "#014b13", persona: "review" };
    const namelessDecor: Role = { id: "d0", kind: "decor", name: "", agent: "" as Role["agent"], color: "#3366cc", folder: "765PRO" };
    await drawHand(
      "ch-stage",
      [roleCard, namelessDecor, ...decors],
      poolOf([
        { name: "Mina", builtin: true },
        { name: "Yuki", builtin: true },
      ]),
      [{ agent: "claude", name: "Claude" }, { agent: "codex", name: "Codex" }],
    );
    const decorCards = () => [...host.querySelectorAll<HTMLButtonElement>("[data-decor-card]")];
    // None to dress: no decor cards yet.
    expect(decorCards()).toEqual([]);
    act(() => host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Taro · Supervisor"]')!.click());
    const target = () => host.querySelector("[data-stage-target]")!.getAttribute("data-stage-left");
    expect(target()).toBe("role:r1");

    // A nameless decor card keeps the role's reserved agentName while overlaying its colour.
    act(() => [...host.querySelectorAll("button")].find((b) => b.textContent?.trim() === "765PRO")!.click());
    act(() => host.querySelector<HTMLButtonElement>('[data-decor-card="d0"]')!.click());
    expect(takePicksKeep("ch-stage")[0]!.body).toEqual(expect.objectContaining({ role: "r1", decor: "d0", nick: "Taro", color: "#3366cc" }));
    act(() => host.querySelector<HTMLButtonElement>('[data-decor-card="d0"]')!.click());
    expect(takePicksKeep("ch-stage")[0]!.body).toEqual(expect.objectContaining({ role: "r1", nick: "Taro", color: "#014b13" }));

    // A decor card pressed: its look over the role; pressed again, the role's own.
    const chosenId = "d1";
    const chosen = () => host.querySelector<HTMLButtonElement>(`[data-decor-card="${chosenId}"]`)!;
    act(() => chosen().click());
    const [dressed] = takePicksKeep("ch-stage");
    expect(dressed!.body).toEqual(expect.objectContaining({ role: "r1", decor: chosenId, nick: "Idol1", color: "#e22b30" }));
    act(() => chosen().click());
    const [undressed] = takePicksKeep("ch-stage");
    expect(undressed!.body).toEqual(expect.objectContaining({ role: "r1", nick: "Taro", color: "#014b13" }));
    expect(undressed!.body.decor).toBeUndefined();

    // Another picked goes behind the first and is the one dressed now.
    const picked = (key: string) => host.querySelector<HTMLButtonElement>(`[data-stage-left="${key}"] [data-card-pick]`)!;
    const order = () => [...host.querySelectorAll("[data-stage-left]")].map((el) => el.getAttribute("data-stage-left")).slice(0, 2);
    act(() => host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Codex"]')!.click());
    expect(takePicksKeep("ch-stage")).toHaveLength(2);
    expect(order()).toEqual(["role:r1", "kind:codex"]);
    expect(target()).toBe("kind:codex");
    // A picked one pressed is dressed instead, not moved, nor let go (kumo #95).
    act(() => picked("role:r1").click());
    expect(order()).toEqual(["role:r1", "kind:codex"]);
    expect(target()).toBe("role:r1");
    expect(takePicksKeep("ch-stage")).toHaveLength(2);

    // Pressed as the one dressed: let go; the last one gone, so are the decor cards.
    act(() => picked("role:r1").click());
    expect(takePicksKeep("ch-stage")).toHaveLength(1);
    act(() => picked("kind:codex").click());
    expect(takePicksKeep("ch-stage")).toHaveLength(0);
    expect(decorCards()).toEqual([]);
  } finally {
    dropPicks("ch-stage");
    restoreRO();
  }
});

test("a kind's card picked runs its default model, said on it, and keeps it under a decor card; so with no name free", async () => {
  const restoreRO = stubRO(960);
  try {
    const claudeChoices = {
      efforts: ["low", "high"],
      models: [
        { value: "opus", name: "Claude Opus", default: true },
        { value: "sonnet", name: "Claude Sonnet" },
      ],
    };
    vi.spyOn(api, "agentChoices").mockResolvedValue(claudeChoices);
    queryClient.setQueryData(choicesQ("claude", HERE).queryKey, claudeChoices);
    const decor: Role = { id: "d1", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Haruka", color: "#e22b30" };
    // Empty name pool so the picked card starts with no lockedNick.
    await drawHand("ch-unnamed-model", [decor], poolOf([]), [{ agent: "claude", name: "Claude" }]);

    act(() => host.querySelector<HTMLButtonElement>("[data-card-pick]")!.click());
    expect(host.textContent).toContain("Claude Opus");
    act(() => host.querySelector<HTMLButtonElement>('[data-decor-card="d1"]')!.click());
    const [picked] = takePicksKeep("ch-unnamed-model");
    expect(picked!.body).toEqual(expect.objectContaining({ agent: "claude", model: "opus", decor: "d1", nick: "Haruka", color: "#e22b30" }));
    act(() => host.querySelector<HTMLButtonElement>('[data-decor-card="d1"]')!.click());
    const [plain] = takePicksKeep("ch-unnamed-model");
    expect(plain!.body.color).toBeUndefined();
    expect(plain!.body.nick).toBeUndefined();
  } finally {
    dropPicks("ch-unnamed-model");
    restoreRO();
  }
});

test("picking a card with zero decor cards still swaps the picked card to the left front", async () => {
  const restoreRO = stubRO(960);
  try {
    await drawHand(
      "ch-swap-nodecor",
      [],
      poolOf([{ name: "Mina", builtin: true }, { name: "Yuki", builtin: true }]),
      [
        { agent: "claude", name: "Claude" },
        { agent: "codex", name: "Codex" },
        { agent: "pi", name: "pi" },
      ],
    );
    const picks = () => [...host.querySelectorAll<HTMLButtonElement>("[data-card-pick]")];
    expect(picks().map((b) => b.getAttribute("aria-label"))).toEqual(["Claude", "Codex", "pi"]);

    // Click the 3rd card (pi) -> stays in fan mode (no decor cards), swaps pi smoothly to slot 0.
    act(() => host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="pi"]')!.click());
    expect(host.querySelector("[data-hand-mode]")?.getAttribute("data-hand-mode")).toBe("fan");
    expect(picks()[0]!.getAttribute("aria-pressed")).toBe("true");
    expect(picks()[1]!.getAttribute("aria-label")).toBe("Claude");
    expect(picks()[2]!.getAttribute("aria-label")).toBe("Codex");

    // Click Codex (now slot 2) -> swaps Codex smoothly into slot 1 behind pi, keeping slot 0 steady.
    act(() => host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Codex"]')!.click());
    expect(picks()[0]!.getAttribute("aria-pressed")).toBe("true");
    expect(picks()[1]!.getAttribute("aria-pressed")).toBe("true");
    expect(picks()[2]!.getAttribute("aria-label")).toBe("Claude");

    // Unpicking does NOT swap or reshuffle cards: cards stay in their current stable order (kumo #95).
    act(() => picks()[1]!.click());
    expect(picks()[0]!.getAttribute("aria-pressed")).toBe("true");
    expect(picks()[1]!.getAttribute("aria-label")).toBe("Codex");
    expect(picks()[2]!.getAttribute("aria-label")).toBe("Claude");
    act(() => picks()[0]!.click());
    expect(picks().map((b) => b.getAttribute("aria-label"))).toEqual(["pi", "Codex", "Claude"]);
  } finally {
    dropPicks("ch-swap-nodecor");
    restoreRO();
  }
});

test("drilling into detailed agent model selection and picking a model still shows right decor cards (#117)", async () => {
  const restoreRO = stubRO(1024);
  try {
    const codexChoices = {
      efforts: ["low", "high"],
      models: [
        { value: "gpt-6.3-astra", name: "GPT-6.3-Astra", default: true },
        { value: "gpt-6.2-sol", name: "GPT-6.2-Sol" },
      ],
    };
    vi.spyOn(api, "agentChoices").mockResolvedValue(codexChoices);
    queryClient.setQueryData(choicesQ("codex", HERE).queryKey, codexChoices);
    const decors: Role[] = [
      { id: "d1", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Haruka", color: "#e22b30", folder: "765PRO" },
      { id: "d2", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Chihaya", color: "#2743d2", folder: "765PRO" },
    ];
    await drawHand("ch-drill-decor", decors, poolOf([{ name: "Ryoichi", builtin: true }]), [{ agent: "codex", name: "Codex" }]);

    // Drill down to Codex's detailed model cards BEFORE picking anything.
    act(() => host.querySelector<HTMLButtonElement>('[data-drill-agent="codex"]')!.click());
    expect(host.querySelector("[data-hand-drill]")?.getAttribute("data-hand-drill")).toBe("agent");
    // Pick GPT-6.2-Sol directly from the detailed model list -> right decor pane opens immediately.
    const solBtn = host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="GPT-6.2-Sol"]')!;
    expect(solBtn).not.toBeNull();
    act(() => solBtn.click());
    expect(host.querySelector("[data-hand-mode]")?.getAttribute("data-hand-mode")).toBe("stage");
    expect(host.querySelectorAll("[data-hand-right-strip] [data-decor-card]").length).toBe(2);
    // Apply decor card d2 onto GPT-6.2-Sol -> preserves model gpt-6.2-sol!
    act(() => host.querySelector<HTMLButtonElement>('[data-decor-card="d2"]')!.click());
    const [picked] = takePicksKeep("ch-drill-decor");
    expect(picked!.body).toEqual(expect.objectContaining({ agent: "codex", model: "gpt-6.2-sol", decor: "d2", nick: "Chihaya", color: "#2743d2" }));
  } finally {
    dropPicks("ch-drill-decor");
    restoreRO();
  }
});

test("the divider between the hand and its decor cards: dragged or moved by the arrow keys, kept for the next visit, in the middle again by a double press", async () => {
  const restoreRO = stubRO(1000);
  try {
    const decors: Role[] = [
      { id: "d1", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Haruka", color: "#e22b30" },
      { id: "d2", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Chihaya", color: "#2743d2" },
    ];
    const open = async (ch: string) => {
      await drawHand(ch, decors, poolOf([{ name: "Mina", builtin: true }]), [{ agent: "claude", name: "Claude" }]);
      act(() => host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Claude"]')!.click());
    };
    const divider = () => host.querySelector<HTMLElement>('[role="separator"]')!;
    const at = () => Number(divider().getAttribute("aria-valuenow"));
    const pointer = (type: string, clientX: number) => act(() => void divider().dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true, clientX, button: 0 })));
    await open("ch-split-drag");
    const middle = at();
    pointer("pointerdown", 500);
    pointer("pointermove", 620);
    pointer("pointerup", 620);
    const dragged = at();
    expect(dragged).toBeGreaterThan(middle);
    act(() => void divider().dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true, cancelable: true })));
    const left = at();
    expect(left).toBeLessThan(dragged);

    act(() => root.unmount());
    root = createRoot(host);
    await open("ch-split-drag-2");
    expect(at()).toBe(left);
    act(() => void divider().dispatchEvent(new MouseEvent("dblclick", { bubbles: true, cancelable: true })));
    expect(at()).toBe(middle);
  } finally {
    dropPicks("ch-split-drag");
    dropPicks("ch-split-drag-2");
    restoreRO();
  }
});

test("picked with no name free: no colour override, called by its kind on the card and in its chip", async () => {
  const restoreRO = stubRO(960);
  const ch = "ch-empty-pool-copy";
  try {
    await drawHand(ch, [], poolOf([]), [{ agent: "codex", name: "Codex" }]);
    act(() => host.querySelector<HTMLButtonElement>("[data-card-pick]")!.click());
    const [picked] = takePicksKeep(ch);
    expect(picked!.body.color).toBeUndefined();
    expect(host.querySelector("[data-card-name]")?.textContent?.trim()).toBe("Codex");

    const chipHost = document.createElement("div");
    document.body.appendChild(chipHost);
    const chipRoot = createRoot(chipHost);
    try {
      await act(async () => {
        chipRoot.render(<HandPickChips channel={ch} cards={[picked!]} />);
      });
      expect(chipHost.querySelector("[data-hand-chip-name]")?.textContent).toBe("Codex");
    } finally {
      act(() => chipRoot.unmount());
      chipHost.remove();
    }
  } finally {
    dropPicks(ch);
    restoreRO();
  }
});

test("one-way far node whose namePool fails falls back to local pool when drawing identity (#216)", async () => {
  const restoreRO = stubRO(960);
  const ch = "ch-oneway-far-pool";
  vi.spyOn(api, "namePool").mockImplementation(async (node?: string) => {
    if (node === "n-oneway") throw new Error("no such node");
    return poolOf([{ name: "Airi", builtin: true }]);
  });
  try {
    dropPicks(ch);
    queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, usedToday: 0 });
    queryClient.setQueryData(["apps"], {
      ownName: "Kumo-2",
      apps: [
        { id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 },
        { id: "n-oneway", name: "codex-a", type: "iridium", online: true, far: true, shares: ["codex"], usedToday: 0 },
      ],
      logins: [{ app: "n-oneway", id: "codex", name: "Codex", online: true, approvedAt: 1, usedToday: 0 }],
      invites: [],
    });
    queryClient.setQueryData(["roles", 0], []);
    queryClient.setQueryData(["roles", 0, "at", "n-oneway"], []);
    queryClient.setQueryData(["agents"], []);
    queryClient.setQueryData(["roles", 0, "used", "kinds"], {});
    queryClient.setQueryData(["roles", 0, "recent"], []);
    queryClient.setQueryData(["namepool", ""], poolOf([{ name: "Airi", builtin: true }]));
    setCarried("list", [{ id: ch, title: "", cwd: "/home/kumo/Iridium", updatedAt: 1, agent: "codex", status: "idle", hosted: false, live: false, channel: true } as never]);
    await act(async () => {
      root.render(
        <QueryClientProvider client={queryClient}>
          <Hand channel={ch} show />
        </QueryClientProvider>,
      );
    });
    await until(() => expect(host.querySelector("[data-card-pick]")).not.toBeNull());
    act(() => host.querySelector<HTMLButtonElement>("[data-card-pick]")!.click());
    const [picked] = takePicksKeep(ch);
    expect(picked!.body.nick).toBe("Airi");
    expect(picked!.body.color).toBeUndefined();
    expect(host.querySelector("[data-card-name]")?.textContent?.trim()).toBe("Airi");
  } finally {
    dropPicks(ch);
    restoreRO();
  }
});

test("clicking 随机 while already on 随机 reshuffles the right decor deck (#267)", async () => {
  const restoreRO = stubRO(1024);
  const ch = "ch-random-reshuffle";
  try {
    const decors: Role[] = Array.from({ length: 10 }, (_, i) => ({
      id: `d${i + 1}`,
      kind: "decor" as const,
      name: "",
      agent: "" as Role["agent"],
      agentName: `Idol${i + 1}`,
      color: "#e22b30",
    }));
    await drawHand(ch, decors, poolOf([{ name: "Mina", builtin: true }]), [{ agent: "claude", name: "Claude" }]);
    act(() => host.querySelector<HTMLButtonElement>('[data-card-pick][aria-label="Claude"]')!.click());

    const visibleIds = () => [...host.querySelectorAll<HTMLElement>("[data-hand-right-strip] [data-decor-card]")].map((el) => el.getAttribute("data-decor-card"));
    const first = visibleIds();
    expect(first.length).toBeGreaterThan(1);

    const randomBtn = host.querySelector<HTMLButtonElement>('[data-hand-decor-bar] [data-decor-tab=""]')!;
    expect(randomBtn).not.toBeNull();
    act(() => randomBtn.click());
    const second = visibleIds();
    expect(second).toHaveLength(first.length);
    expect(second).not.toEqual(first);
  } finally {
    dropPicks(ch);
    restoreRO();
  }
});
