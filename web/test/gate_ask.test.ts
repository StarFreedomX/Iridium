import { readFileSync } from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { afterEach, expect, it, vi } from "vitest";

const web = path.resolve(import.meta.dirname, "../../internal/webapp/web");
const until = (f: () => void) => vi.waitFor(f, 10_000);
const ends: (() => void)[] = [];
afterEach(() => ends.splice(0).forEach((f) => f()));

/** The login page as it is served, over a server that answers by path; store: this browser's. */
function open(store: Map<string, string>, answer: (path: string, body: any) => [number, unknown]) {
  const doc = document.implementation.createHTMLDocument("gate");
  doc.body.innerHTML = readFileSync(path.join(web, "gate.html"), "utf8").replace(/^[\s\S]*<body>|<\/body>[\s\S]*$/g, "");
  let ready = () => {};
  doc.addEventListener = ((type: string, fn: () => void) => type === "DOMContentLoaded" && (ready = fn)) as unknown as typeof doc.addEventListener;
  const replace = vi.fn(), assign = vi.fn();
  const timers = new Set<ReturnType<typeof setTimeout>>();
  const none = { getItem: () => null, setItem() {}, removeItem() {} };
  const box: Record<string, unknown> = {
    document: doc, navigator: { language: "zh-CN" }, history: { replaceState() {} },
    location: { origin: "https://ir.example.com", host: "ir.example.com", pathname: "/_ir/login", search: "", hash: "", assign, replace },
    fetch: async (p: string, o: RequestInit) => {
      const [status, data] = answer(p, o.body ? JSON.parse(String(o.body)) : undefined);
      return new Response(JSON.stringify(data), { status });
    },
    indexedDB: { open: () => { throw new Error("none"); } },
    crypto: { getRandomValues: (a: Uint8Array) => a.fill(7), subtle: { digest: async () => new ArrayBuffer(32) } },
    PublicKeyCredential: function () {}, URL, URLSearchParams, TextEncoder, btoa, atob, Intl,
    // Nothing waits: the next poll is at once.
    setTimeout: (f: () => void) => { const id = setTimeout(f, 0); timers.add(id); return id; },
    clearTimeout, addEventListener() {}, sessionStorage: none, performance,
    localStorage: { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => store.set(k, v), removeItem: (k: string) => store.delete(k) },
  };
  box.window = box;
  vm.runInNewContext(readFileSync(path.join(web, "gate.js"), "utf8"), box);
  ready();
  ends.push(() => { box.setTimeout = () => 0; timers.forEach(clearTimeout); });
  const $ = (id: string) => doc.getElementById(id) as HTMLInputElement;
  return { $, replace, assign, type: (v: string) => { $("link").value = v; $("link").oninput!(new Event("input") as InputEvent); $("link-form").onsubmit!(new Event("submit", { cancelable: true }) as SubmitEvent); } };
}

it("applies for a login by name, waits on once opened again, and is in as it is allowed", async () => {
  const store = new Map<string, string>();
  let state = "pending", denied = 0;
  const started: any[] = [];
  const server = (p: string, b: any): [number, unknown] => {
    if (p === "/_ir/api/session") return [200, { authenticated: false, passkey: true, setup: false }];
    if (p === "/_ir/api/app/start" && b.ask) {
      started.push(b);
      return b.ask.name === "kumo" ? [409, { nameError: "taken" }] : [200, { id: "a1", code: "4821", asked: true }];
    }
    if (p === "/_ir/api/app/poll" && b.id === "a1") return [200, { status: state, ticket: state === "allowed" ? "t1" : undefined }];
    if (p === "/_ir/api/app/close") return denied++, [200, { ok: true }];
    if (p === "/_ir/api/app/finish") return b.ticket === "t1" ? [200, { device: "d1" }] : [403, {}];
    return [404, {}];
  };

  // Nobody has logged in here: 申请账号 first.
  let page = open(store, server);
  await until(() => expect(page.$("tab-ask").getAttribute("aria-selected")).toBe("true"));
  page.type("https://ir.example.com/settings");
  expect(page.$("status").textContent).toBe("不是邀请链接");
  page.type("https://other.example/_ir/join#abcdef0123456789abcdef");
  expect(page.assign).toHaveBeenCalledWith("https://other.example/_ir/join#abcdef0123456789abcdef");
  expect(started).toHaveLength(0);
  page.type("kumo");
  await until(() => expect(page.$("status").textContent).toBe("已被占用"));
  await until(() => expect(page.$("link-go").disabled).toBe(false));
  page.type("ran");
  await until(() => expect(page.$("ask-code").textContent).toBe("4821"));
  expect(started.at(-1)).toMatchObject({ device: true, ask: { name: "ran", way: "use" } });
  expect(page.$("link-form").hidden).toBe(true);

  // Turned down: the name there to apply again.
  state = "denied";
  await until(() => expect(page.$("status").textContent).toBe("申请已拒绝"));
  expect([page.$("link-form").hidden, page.$("link").value, denied, store.has("ir-ask")]).toEqual([false, "ran", 1, false]);

  state = "pending";
  page.type("ran");
  await until(() => expect(store.has("ir-ask")).toBe(true));
  state = "allowed";
  page = open(store, server);
  await until(() => expect(page.replace).toHaveBeenCalledWith("/"));
  expect(store.has("ir-ask")).toBe(false);

  // One who has logged in here starts at 登录.
  page = open(store, server);
  await until(() => expect(page.$("tab-login").getAttribute("aria-selected")).toBe("true"));
  expect([page.$("login").hidden, page.$("link-form").hidden]).toEqual([false, true]);
});
