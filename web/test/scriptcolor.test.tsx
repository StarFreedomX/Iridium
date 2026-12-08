// A script's colour (kumo, 2026-12-08): the six dots at the foot of its face's menu, as an agent's
// and a folder's (colors.tsx TagDots); one pressed sets it (PATCH …/scripts/{name}), drawn at once;
// a stroke over its name on its card, its card's band its colour.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test } from "vitest";
import type { App, Login, Me, Script } from "../src/api/types.gen";
import { ScriptMenu, ScriptPop } from "../src/chat/channel/script";
import { t } from "../src/i18n";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const ME: Me = { id: "o1", name: "kumo", app: "ir_web", login: "o1", local: true, public: false, usedToday: 0 };
const APPS: App[] = [{ id: "ir_web", name: "ir_web", online: true, usedToday: 0, web: true }];
const by = { member: "o1", name: "kumo", at: 1 };
const watch = (color?: Script["color"]): Script => ({ channel: "c1", name: "watch", run: "true", on: [{ command: "watch" }], enabled: true, made: by, changed: by, ...(color ? { color } : {}) });

let client: QueryClient;
let sent: { url: string; method: string; body: string }[];
let fetched: typeof fetch;
const roots: ReturnType<typeof createRoot>[] = [];
beforeEach(() => {
  sent = [];
  fetched = globalThis.fetch;
  globalThis.fetch = (async (u: RequestInfo | URL, init?: RequestInit) => {
    const body = String(init?.body ?? "");
    sent.push({ url: String(u), method: init?.method ?? "GET", body });
    if (init?.method === "PATCH") return new Response(JSON.stringify(watch(JSON.parse(body).color || undefined)), { status: 200, headers: { "Content-Type": "application/json" } });
    return new Response("{}", { status: 404 });
  }) as typeof fetch;
  client = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity } } });
  client.setQueryData(["me"], ME);
  client.setQueryData(["apps"], { apps: APPS, logins: [] as Login[], invites: [] });
  client.setQueryData(["members", "c1"], { channel: "c1", joined: true, members: [] });
  client.setQueryData(["scripts", "c1"], [watch("purple")]);
  client.setQueryData(["scriptRuns", "c1", "watch"], []);
});
afterEach(async () => {
  for (const r of roots.splice(0)) await act(async () => r.unmount());
  client.clear();
  globalThis.fetch = fetched;
  document.body.innerHTML = "";
});
async function draw(node: ReactNode) {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  await act(async () =>
    root.render(
      <QueryClientProvider client={client}>
        <Tooltip.Provider>{node}</Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  await act(async () => new Promise((r) => setTimeout(r, 30)));
}
const stroke = (name: string) => {
  const m = [...document.querySelectorAll<HTMLElement>(".tag-mark")].find((x) => x.textContent === name);
  if (!m) return undefined;
  return m.hasAttribute("data-on") ? (/--tag-(\w+)/.exec(m.style.getPropertyValue("--mark"))?.[1] ?? "?") : "";
};

describe("a script's colour", () => {
  test("its menu ends with the six dots, its own checked; one pressed sets it, drawn at once", async () => {
    await draw(<ScriptMenu channel="c1" name="watch" at={{ x: 10, y: 10 }} close={() => {}} open={() => {}} />);
    const group = document.querySelector(`[role="group"][aria-label="${t("color.tags")}"]`);
    expect(group).not.toBeNull();
    const keys = [...group!.querySelectorAll<HTMLElement>("[role='menuitem']")];
    expect(keys.length).toBe(6);
    expect(keys[5]!.getAttribute("aria-label")).toBe(t("color.off", { color: t("color.purple") }));
    await act(async () => keys[3]!.click());
    expect(client.getQueryData<Script[]>(["scripts", "c1"])?.[0]?.color).toBe("green");
    await act(async () => new Promise((r) => setTimeout(r, 30)));
    const patch = sent.find((s) => s.method === "PATCH");
    expect(patch?.url).toContain("/v1/internal/channels/c1/scripts/watch");
    expect(JSON.parse(patch!.body)).toEqual({ color: "green" });
  });

  test("its card: the stroke over its name, the band its colour", async () => {
    await draw(<ScriptPop channel="c1" anchor={{ current: document.body }} page={{ k: "card", name: "watch" }} done={() => {}} />);
    expect(stroke("watch")).toBe("purple");
    const band = [...document.querySelectorAll<HTMLElement>("[aria-hidden]")].find((x) => x.style.getPropertyValue("--band"));
    expect(band?.style.getPropertyValue("--band")).toContain("--tag-purple");
  });
});
