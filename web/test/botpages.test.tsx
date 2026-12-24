// The settings' Bot pages (kumo, 2026-12-24): a Bot is made as a login is, with no TOKEN; its 接入
// gives it one, shown once; a program that asks is given one nothing has connected to yet, or a new
// one named on its card.
import { notifyManager, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, knowMe, queryClient } from "../src/api/client";
import type { App, Apps, Me, Need, Session } from "../src/api/types.gen";
import { ConfirmCard } from "../src/confirms";
import { t } from "../src/i18n";
import { SettingsWindow } from "../src/manage";
import { showSecret } from "../src/secrets";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const ME: Me = { id: "home/k1", name: "kumo", app: "home", node: "home", login: "k1", local: true, public: false, admin: true, bash: true, usedToday: 0 };
const bot = (id: string, more: Partial<App> = {}): App => ({ id: `bot:${id}`, name: id, type: "bot", online: false, usedToday: 0, createdAt: 1, owner: { id: "k1", name: "kumo" }, ...more });

let list: Apps;
const set = (...bots: App[]) => {
  list = { apps: [{ id: "home", name: "ir_web", web: true, online: true, usedToday: 0 }, ...bots], logins: [{ app: "home", id: "k1", name: "kumo", online: true, approvedAt: 1, usedToday: 0 }], invites: [], links: [] };
  queryClient.setQueryData(["apps"], list);
};
/** The page's channels, by title: 11a5c50f-0, 21a5c50f-0 … */
const listed = (...titles: string[]) => setCarried("list", titles.map((title, i) => ({ id: `${i + 1}1a5c50f-0`, title, channel: true, grantable: true, agent: "claude", updatedAt: 1 }) as unknown as Session));
const roots: Root[] = [];
const draw = async (node: ReactNode) => {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  await act(async () => root.render(<QueryClientProvider client={queryClient}>{node}</QueryClientProvider>));
  return host;
};
const click = (el: Element | null | undefined) => act(async () => void (el as HTMLElement).click());
const key = (el: ParentNode, text: string) => [...el.querySelectorAll<HTMLElement>("button")].find((b) => b.textContent?.trim() === text || b.getAttribute("aria-label") === text);
const card = (el: ParentNode, name: string) => el.querySelector<HTMLElement>(`[aria-label="${name}"]`)!;
const type = (el: HTMLInputElement, text: string) =>
  act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(el, text);
    el.dispatchEvent(new Event("input", { bubbles: true }));
  });

beforeEach(() => {
  notifyManager.setScheduler(queueMicrotask);
  knowMe(ME);
  queryClient.setQueryData(["me"], ME);
  vi.spyOn(api, "apps").mockImplementation(async () => list);
});
afterEach(async () => {
  for (const r of roots.splice(0)) await act(async () => r.unmount());
  showSecret(null);
  setCarried("list", undefined);
  queryClient.clear();
  vi.restoreAllMocks();
  notifyManager.setScheduler((f) => setTimeout(f, 0));
  document.body.innerHTML = "";
});

test("a Bot made, given a TOKEN shown once, and disconnected again", async () => {
  set(bot("old", { hasToken: true, online: true }));
  const make = vi.spyOn(api, "makeBot").mockImplementation(async (name) => {
    const a = bot("new", { name, createdAt: 2 });
    set(...list.apps.filter((x) => x.type === "bot"), a);
    return a;
  });
  const token = vi.spyOn(api, "botToken").mockImplementation(async (id) => {
    set(...list.apps.filter((x) => x.type === "bot").map((a) => (a.id === id ? { ...a, hasToken: true } : a)));
    return { token: `ir_${token.mock.calls.length}` };
  });
  const drop = vi.spyOn(api, "dropBotToken").mockImplementation(async (id) => {
    const b = { ...list.apps.find((a) => a.id === id)!, hasToken: false };
    set(...list.apps.filter((x) => x.type === "bot" && x.id !== id), b);
    return b;
  });
  const el = await draw(<SettingsWindow fullPage tab="bots" theme="auto" setTheme={() => {}} />);

  // Made by a name: no TOKEN asked for, its card open in the list.
  await click([...el.querySelectorAll('[data-flip="item:bot-add"], button')].find((b) => b.textContent?.includes(t("bot.newTitle"))));
  const name = el.querySelector<HTMLInputElement>(`input[aria-label="${t("term.name")}"]`)!;
  expect(key(el, t("manage.create"))!.hasAttribute("disabled")).toBe(true);
  await type(name, " 春香 ");
  await act(async () => el.querySelector("form")!.requestSubmit());
  expect(make).toHaveBeenCalledWith("春香", {});
  expect(token).not.toHaveBeenCalled();
  const made = card(el, "春香");
  expect(made.textContent).toContain(t("bot.join") + t("bot.joinUnset"));

  // 接入: its first TOKEN made as it opens.
  await click([...made.querySelectorAll("button")].find((b) => b.textContent?.startsWith(t("bot.join"))));
  expect(token).toHaveBeenCalledWith("bot:new");
  expect(el.querySelector("[data-secret]")!.textContent).toBe("ir_1");
  expect(el.textContent).toContain(t("manage.once"));
  // The program connected: told in place, the TOKEN still there.
  await act(async () => set(bot("old", { hasToken: true }), bot("new", { name: "春香", createdAt: 2, hasToken: true, online: true })));
  expect(el.textContent).toContain(t("bot.online"));
  expect(el.querySelector("[data-secret]")).not.toBeNull();

  // Left and opened again: hidden, none made anew but by its key, pressed twice.
  await click(key(el, t("nav.back")));
  await click([...card(el, "春香").querySelectorAll("button")].find((b) => b.textContent?.startsWith(t("bot.join"))));
  expect(el.querySelector("[data-secret]")).toBeNull();
  expect(el.textContent).toContain(t("manage.linkHidden"));
  expect(token).toHaveBeenCalledTimes(1);
  await click(key(el, t("manage.renewToken")));
  await click(key(el, t("manage.renewSure")));
  expect(el.querySelector("[data-secret]")!.textContent).toBe("ir_2");

  // 取消接入: the Bot stays, unset.
  await click(key(el, t("bot.unjoin")));
  await click(key(el, t("bot.unjoinSure")));
  expect(drop).toHaveBeenCalledWith("bot:new");
  expect(card(el, "春香").textContent).toContain(t("bot.join") + t("bot.joinUnset"));
});

const asks = (id: string, pair: Record<string, unknown> = {}): Need => ({ id, kind: "app_join", name: "koishi", asker: "koishi", at: 0, expiresAt: 0, code: "4827", pair: { name: "koishi", program: "koishi", ...pair } }) as unknown as Need;
const nameField = (el: ParentNode) => el.querySelector<HTMLInputElement>(`input[aria-label="${t("term.name")}"]`);

test("a program that asks, with no Bot free: a new one by the name it asked, named and allowed in place", async () => {
  const answer = vi.spyOn(api, "answerConfirm").mockResolvedValue({ state: "done", name: "koishi" } as never);
  set(bot("busy", { hasToken: true, lastSeenAt: 5 }));
  const el = await draw(<ConfirmCard c={asks("n1")} at="x" />);
  expect(el.textContent).toContain(t("confirm.pairCode", { code: "4827" }));
  expect(key(el, t("confirm.toBot"))).toBeUndefined();
  expect(nameField(el)!.value).toBe("koishi");
  const allow = key(el, t("confirm.allow"))!;
  expect(allow.hasAttribute("disabled")).toBe(false);
  await type(nameField(el)!, " ");
  expect(allow.hasAttribute("disabled")).toBe(true);
  await type(nameField(el)!, " 春香 ");
  await click(allow);
  expect(answer).toHaveBeenCalledWith("n1", true, { make: "春香", channels: [] });
});

test("a program that asks as a Bot nothing has connected to yet is given it, its TOKEN made or not, in the channel it asked for", async () => {
  const answer = vi.spyOn(api, "answerConfirm").mockResolvedValue({ state: "done", name: "koishi" } as never);
  listed("春香语音指令", "other");
  set(bot("newest", { createdAt: 3 }), bot("koishi", { hasToken: true }), bot("busy", { createdAt: 9, hasToken: true, lastSeenAt: 5 }));
  const el = await draw(<ConfirmCard c={asks("n1", { channel: "11a5" })} at="x" />);
  expect(key(el, t("confirm.toBot"))!.textContent).toContain("koishi");
  expect(nameField(el)).toBeNull();
  expect(el.textContent).toContain(t("confirm.intoChannels") + "春香语音指令");
  await click(key(el, t("confirm.allow")));
  expect(answer).toHaveBeenCalledWith("n1", true, { bot: "bot:koishi", channels: ["11a5c50f-0"] });

  // ir bot new: a new one, whatever is free.
  const made = await draw(<ConfirmCard c={asks("n2", { make: true })} at="x" />);
  expect(key(made, t("confirm.toBot"))!.textContent).toContain(t("bot.newTitle"));
  expect(nameField(made)!.value).toBe("koishi");
});

test("a Bot in no channel is put in one from its own card", async () => {
  const add = vi.spyOn(api, "addPerson").mockResolvedValue({} as never);
  listed("春香语音指令");
  set(bot("koishi"));
  const el = await draw(<SettingsWindow fullPage tab="bots" theme="auto" setTheme={() => {}} />);
  await click(card(el, "koishi").querySelector("[aria-expanded]") ?? card(el, "koishi"));
  const line = [...el.querySelectorAll("button")].find((b) => b.textContent === t("bot.channels") + t("manage.none"))!;
  await click(line);
  await click([...document.querySelectorAll("[role=checkbox]")].find((b) => b.textContent === "春香语音指令"));
  await click(key(document, t("guest.pick")));
  expect(add).toHaveBeenCalledWith("11a5c50f-0", expect.stringContaining("bot:koishi"));
});
