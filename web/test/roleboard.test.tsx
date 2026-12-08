// The roles' page (src/roleboard.tsx; docs/前端设计规范.md "角色页"): a block a kind of agent, its
// roles' cards and a + card; a card pressed, the role whole (its model, effort, colour); a new
// one's name filled in; openSettings("roles") opens it.
import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { AgentChoices, AgentInfo, Role } from "../src/api/types.gen";
import { setLang, t } from "../src/i18n";
import { board, freeName, RoleBoard } from "../src/roleboard";
import { picked } from "../src/roles";
import { closeRoles, roleShown, showRole, useRolesOpen } from "../src/rolesopen";
import { openSettings } from "../src/route";

/** This machine's own page, logged in as a person (docs/node.md "本机"). */
const LOCAL_ME = { id: "o1", name: "kumo", app: "ir_web", login: "o1", local: true, public: false, usedToday: 0 };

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

const roles: Role[] = [
  { id: "r1", name: "Tester", agent: "claude", persona: "# 测试员\n先跑一遍。", memories: 3 },
  { id: "r2", name: "Reviewer", agent: "claude" },
  { id: "r3", name: "Planner", agent: "codex" },
];
const agents = [
  { agent: "claude", name: "Claude" },
  { agent: "codex", name: "Codex" },
  { agent: "agy", name: "Antigravity", missing: true },
] as AgentInfo[];

beforeEach(() => {
  setLang("zh");
  queryClient.clear();
  queryClient.setQueryData(["me"], LOCAL_ME);
  queryClient.setQueryData(["roles", 0], roles);
  queryClient.setQueryData(["agents"], agents);
  showRole("");
});
afterEach(() => {
  vi.restoreAllMocks();
  for (const r of roots.splice(0)) act(() => r.unmount());
  document.body.innerHTML = "";
  closeRoles();
});

test("a group a kind this Iridium has, the first with roles open: its roles' cards and a + card last", () => {
  const host = draw(<RoleBoard />);
  const blocks = [...host.querySelectorAll("section")];
  expect(blocks.map((b) => b.getAttribute("aria-label"))).toEqual(["Claude", "Codex"]);
  const keys = [...blocks[0]!.querySelectorAll("button")].map((b) => b.textContent ?? "");
  expect(keys).toHaveLength(3);
  expect(keys[0]).toContain("Tester");
  expect(keys[0]).toContain("测试员");
  expect(keys[1]).toContain("Reviewer");
  expect(keys[2]).toContain(t("role.new"));
});

test("a card pressed: the role whole, its name typed in place, its memory, 删除角色; back to the cards", () => {
  const host = draw(<RoleBoard />);
  act(() => host.querySelector("section button")!.dispatchEvent(new MouseEvent("click", { bubbles: true })));
  expect(roleShown()).toBe("r1");
  expect(host.querySelector<HTMLInputElement>(`input[aria-label="${t("profile.name")}"]`)!.value).toBe("Tester");
  expect(host.textContent).toContain(t("profile.memory"));
  expect(host.textContent).toContain(t("role.delete"));
  expect(host.querySelector(`[aria-label="${t("role.colourAuto")}"]`)).not.toBeNull();
  // A face is a picture or none (kumo, 2026-12-08): no emoji, no colour for it.
  expect(host.querySelector(`[aria-label="${t("profile.upload")}"]`)).not.toBeNull();
  expect(host.textContent).not.toContain("🙂");
  expect(host.querySelector("section")).toBeNull();
  act(() => showRole(""));
  expect(host.querySelectorAll("section")).toHaveLength(2);
});

test("a deck pressed opens its group; then its + card: a new role of its kind", () => {
  const host = draw(<RoleBoard />);
  const codex = () => [...host.querySelectorAll("section")][1]!;
  const keys = () => codex().querySelectorAll("button");
  // Stacked: its name a key, its cards open it rather than a role.
  expect(codex().querySelector("button[aria-expanded]")).not.toBeNull();
  act(() => keys()[keys().length - 1]!.dispatchEvent(new MouseEvent("click", { bubbles: true })));
  expect(roleShown()).toBe("");
  expect(codex().querySelector("button[aria-expanded]")).toBeNull();
  act(() => keys()[keys().length - 1]!.dispatchEvent(new MouseEvent("click", { bubbles: true })));
  expect(roleShown()).toBe("new:codex");
  expect(host.textContent).toContain(t("role.create"));
});

test("openSettings(\"roles\") opens the roles' page, not the settings", () => {
  let open = false;
  function Probe() {
    open = useRolesOpen();
    return null;
  }
  draw(<Probe />);
  act(() => openSettings("roles"));
  expect(open).toBe(true);
  expect(location.hash).not.toContain("settings");
});

test("a new role's name: its agent's, then -2, -3, whatever the case", () => {
  expect(freeName("claude", [])).toBe("Claude");
  expect(freeName("claude", [{ name: "claude" }, { name: "Claude-2" }])).toBe("Claude-3");
  expect(freeName("dsh", [])).toMatch(/^[A-Za-z0-9_-]+$/);
});

test("a start as a role: its own effort, unless another is picked or another model", () => {
  const r: Role = { id: "r", name: "Q", agent: "claude", model: "haiku", effort: "low" };
  expect(picked(r).effort).toBe("low");
  expect(picked(r, { effort: "high" }).effort).toBe("high");
  expect(picked(r, { model: "opus" }).effort).toBeUndefined();
});

// The start picker's parts (chat/channel/pick.tsx useDraft), each on the role's page: the model
// menu, the effort slider with the key it starts with at its right (UltraCode), dsh's modes; each
// only where the agent or its model has it.
const claudeChoices: AgentChoices = {
  models: [
    { value: "opus", name: "Opus", default: true, efforts: ["low", "medium", "high"] },
    { value: "haiku", name: "Haiku", noEffort: true },
  ],
  efforts: ["low", "medium", "high"],
  attached: [{ place: "effort", from: "ir", content: { "": '<button id="claude.ultracode" type="action">UltraCode</button>' } }],
};
const dshChoices: AgentChoices = {
  models: [{ value: "flash", name: "Flash", default: true }],
  efforts: [],
  presets: { presets: [{ id: "standard" }, { id: "ptc" }], default: "standard" },
};
function choices() {
  queryClient.setQueryData(["agent-choices", "claude", ""], claudeChoices);
  queryClient.setQueryData(["agent-choices", "dsh", ""], dshChoices);
  vi.spyOn(api, "agentChoices").mockImplementation(async (a) => (a === "dsh" ? dshChoices : claudeChoices) as never);
}
const press = (el: Element) => act(() => el.dispatchEvent(new MouseEvent("click", { bubbles: true })));
const shown = (el: Element | null) => !!el && !el.closest("[inert]");

test("a role's page: the start picker's parts, its key pressed saved as the role's", async () => {
  choices();
  const patched = vi.spyOn(api, "patchRole").mockImplementation(async (id, p) => ({ ...roles[0]!, ...p, id }) as Role);
  const host = draw(<RoleBoard />);
  act(() => showRole("r1"));
  expect(host.querySelector(`button[aria-label="${t("composer.model")}"]`)!.textContent).toContain("Opus");
  expect(shown(host.querySelector(".effort-slider"))).toBe(true);
  const key = host.querySelector<HTMLButtonElement>('button[aria-label="UltraCode"]')!;
  expect(key.getAttribute("aria-pressed")).toBe("false");
  // No modes: not dsh.
  expect(host.textContent).not.toContain(t("composer.preset"));
  await act(async () => key.click());
  expect(patched).toHaveBeenCalledWith("r1", { attach: "claude.ultracode" });
});

test("a role with its key on: pressed, and its mark on its card", () => {
  choices();
  queryClient.setQueryData(["roles", 0], [{ ...roles[0]!, attach: "claude.ultracode", effort: "high" }, ...roles.slice(1)]);
  const host = draw(<RoleBoard />);
  expect(host.querySelector("section button [title=UltraCode]")).not.toBeNull();
  act(() => showRole("r1"));
  expect(host.querySelector('button[aria-label="UltraCode"]')!.getAttribute("aria-pressed")).toBe("true");
});

test("a model with no levels: no slider, the key alone", () => {
  choices();
  queryClient.setQueryData(["roles", 0], [{ ...roles[0]!, model: "haiku" }]);
  const host = draw(<RoleBoard />);
  act(() => showRole("r1"));
  expect(host.querySelector(".effort-slider")).toBeNull();
  expect(shown(host.querySelector('button[aria-label="UltraCode"]'))).toBe(true);
});

test("a dsh role: its modes, the default saved as none; no slider, no key", async () => {
  choices();
  queryClient.setQueryData(["roles", 0], [{ id: "d1", name: "Fish", agent: "dsh", preset: "ptc" }]);
  queryClient.setQueryData(["agents"], [{ agent: "dsh", name: "DeepSeek" }]);
  const patched = vi.spyOn(api, "patchRole").mockImplementation(async (id, p) => ({ id, name: "Fish", agent: "dsh", ...p }) as Role);
  const host = draw(<RoleBoard />);
  act(() => showRole("d1"));
  expect(host.querySelector(".effort-slider")).toBeNull();
  expect(host.querySelector('button[aria-label="UltraCode"]')).toBeNull();
  const modes = [...host.querySelectorAll<HTMLButtonElement>("button[aria-pressed]")].filter((b) => /标准|PTC|standard|ptc/i.test(b.textContent ?? ""));
  expect(modes).toHaveLength(2);
  expect(modes[1]!.getAttribute("aria-pressed")).toBe("true");
  await act(async () => modes[0]!.click());
  expect(patched).toHaveBeenCalledWith("d1", { preset: "" });
});

test("a new role: what its parts pick is what it is made with", async () => {
  choices();
  const made = vi.spyOn(api, "newRole").mockImplementation(async (r) => ({ ...r, id: "n1" }) as Role);
  const host = draw(<RoleBoard />);
  act(() => showRole("new:claude"));
  press(host.querySelector('button[aria-label="UltraCode"]')!);
  const create = [...host.querySelectorAll("button")].find((b) => b.textContent === t("role.create"))!;
  await act(async () => create.click());
  expect(made).toHaveBeenCalledWith(expect.objectContaining({ agent: "claude", attach: "claude.ultracode" }));
});

// The role's effort, saved as the slider is let go of: one refused, the slider back where the role
// is.
const thumb = (host: Element) => host.querySelector<HTMLInputElement>('.effort-slider input[type="range"]')!;
const key = (el: Element, k: string) => act(() => void el.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true })));

test("a role's effort refused: the slider back at the role's", async () => {
  choices();
  queryClient.setQueryData(["roles", 0], [{ ...roles[0]!, effort: "low" }, ...roles.slice(1)]);
  const patched = vi.spyOn(api, "patchRole").mockRejectedValue(new Error("no"));
  const host = draw(<RoleBoard />);
  act(() => showRole("r1"));
  expect(thumb(host).getAttribute("aria-valuetext")).toBe(t("effort.low"));
  key(thumb(host), "ArrowRight");
  await act(async () => {});
  expect(patched).toHaveBeenCalledWith("r1", { effort: "medium" });
  expect(thumb(host).getAttribute("aria-valuetext")).toBe(t("effort.low"));
});

test("the strip: the open group in two rows, the others decks; as wide whichever is open", () => {
  const m = { w: 100, h: 140, gap: 10, apart: 40, label: 30, fan: 8, pad: 20 };
  const a = board([5, 3, 1], 0, m);
  // Open: top, bottom, then the next column.
  expect([a.card(0, 0), a.card(0, 1), a.card(0, 2)].map((c) => [c.x, c.y])).toEqual([
    [20, 30],
    [20, 180],
    [130, 30],
  ]);
  // A deck: its top card straight, the next under it a little out and turned, its + card not seen.
  expect(a.card(1, 0)).toMatchObject({ r: 0, hidden: false });
  expect(a.card(1, 1).x).toBeGreaterThan(a.card(1, 0).x);
  expect(a.card(1, 2).hidden).toBe(true);
  // A group with no role: its + card on top of its deck.
  expect(a.card(2, 0)).toMatchObject({ hidden: false, r: 0 });
  expect(board([5, 3, 1], 1, m).width).toBe(a.width);
  expect(a.height).toBe(30 + 2 * 140 + 10);
});
