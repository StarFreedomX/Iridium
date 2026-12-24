// The conversation's heights and places, scene by scene, every painted frame (docs/动画.md 验收):
//   node web/scripts/motion/lab/run.mjs <deploy dir> [scene ...]
// This: the browser, the throwaway's API, the probe in the page, what the frames say. Scenes: scenes.mjs.
// Real words: <dir>/real.json, by seed.py. DIST: a build of web/ of its own. ENGINE: chromium, webkit, firefox.
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { brotliDecompressSync } from "node:zlib";
import { createRequire } from "node:module";
import { baseOf, chrome, login } from "../serve.mjs";
import { probe } from "./probe.mjs";

const pw = createRequire(process.env.PLAYWRIGHT ?? import.meta.url)("playwright-core");
export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const MIME = { js: "text/javascript", css: "text/css", html: "text/html", svg: "image/svg+xml", woff2: "font/woff2", png: "image/png", wasm: "application/wasm", webmanifest: "application/manifest+json" };

export async function lab(dir) {
  const BASE = baseOf(dir), real = JSON.parse(readFileSync(`${dir}/real.json`, "utf8")), engine = process.env.ENGINE ?? "chromium", dist = process.env.DIST;
  const person = async (name) => {
    const r = await fetch(`${BASE}/v1/internal/local/login`, { method: "POST", headers: { "content-type": "application/json", "x-requested-with": "XMLHttpRequest" }, body: JSON.stringify({ name }) });
    const cookie = r.headers.getSetCookie().map((c) => c.split(";")[0]).join("; "), me = await (await fetch(`${BASE}/v1/internal/me`, { headers: { cookie } })).json();
    return { "content-type": "application/json", "x-requested-with": "XMLHttpRequest", origin: BASE, cookie, "satori-platform": me.app, "satori-user-id": me.login };
  };
  const { jar } = await login(BASE), H = { me: await person("motion"), peer: await person("peer") };
  const call = async (path, body, by = "me", method = "POST") => {
    const r = await fetch(`${BASE}/v1/${path}`, { method, headers: H[by], ...(method === "GET" ? {} : { body: JSON.stringify(body ?? {}) }) }), t = await r.text();
    if (!r.ok) throw new Error(`${path}: ${r.status} ${t.slice(0, 200)}`);
    return t ? JSON.parse(t) : {};
  };
  const browser = await pw[engine].launch({ headless: true, ...(engine === "chromium" ? { executablePath: chrome(), args: ["--no-sandbox", "--mute-audio", "--disable-features=LocalNetworkAccessChecks"] } : {}) });
  const node = real.node;
  mkdirSync(`${dir}/scripts`, { recursive: true });
  let scriptN = 0;

  /** A page of its own on channel k (real.json). phone: a phone's. */
  async function open(k, { width = 1100, height = 860, phone = false, dpr = 1, lag = 30 } = {}) {
    const ctx = await browser.newContext({ viewport: phone ? { width: 390, height: 780 } : { width, height }, deviceScaleFactor: phone ? 2 : dpr, ...(phone && engine !== "firefox" ? { isMobile: true, hasTouch: true } : {}) });
    await ctx.addCookies(jar.map((c) => ({ name: c.name, value: c.value, url: BASE, httpOnly: true, sameSite: "Lax" })));
    const page = await ctx.newPage(), errors = [];
    page.on("pageerror", (e) => errors.push(e.message.slice(0, 200)));
    await page.addInitScript(probe);
    if (dist)
      await page.route(BASE + "/**", async (r) => {
        const f = new URL(r.request().url()).pathname, p = f === "/" ? "/index.html" : f;
        if (r.request().method() !== "GET" || /^\/(v1|_ir)\//.test(p) || !(existsSync(dist + p) || existsSync(dist + p + ".br"))) return r.continue();
        let body = existsSync(dist + p) ? readFileSync(dist + p) : brotliDecompressSync(readFileSync(dist + p + ".br"));
        if (p === "/index.html") body = body.toString().replace("<head>", `<head><meta name="ir-node" content="${node}">`);
        return r.fulfill({ body, contentType: MIME[p.split(".").at(-1)] ?? "application/octet-stream" });
      });
    if (engine === "chromium" && lag) {
      const c = await ctx.newCDPSession(page);
      await c.send("Network.enable");
      await c.send("Network.emulateNetworkConditions", { offline: false, latency: lag, downloadThroughput: -1, uploadThroughput: -1 });
    }
    const ch = real.channels[k], s = {
      page, errors, id: ch.id, nicks: ch.nicks, k,
      async goto(k2 = k) {
        await page.goto(`${BASE}/?lang=zh#/s/${real.channels[k2].id}`, { waitUntil: "domcontentloaded" });
        await page.waitForSelector("main [role=log] [data-seq]");
        await sleep(1500);
      },
      go: (k2) => page.evaluate((id) => {
        const a = document.querySelector(`[data-id="${id}"] a, a[href*="${id}"], [data-id="${id}"]`);
        a ? a.click() : (location.hash = "#/s/" + id);
      }, real.channels[k2].id),
      say: (text, by = "me", more = {}, k2 = k) => call("message.create", { channel_id: real.channels[k2].id, content: esc(text), ...more }, by),
      raw: (body, by = "me") => call("message.create", { channel_id: ch.id, ...body }, by),
      call,
      /** Agent i plays steps (testagent SCRIPT); by: whose words call it. */
      play: async (i, steps, by = "peer", k2 = k) => {
        const f = `${dir}/scripts/${process.pid}-${++scriptN}.json`;
        writeFileSync(f, JSON.stringify(steps));
        return call("message.create", { channel_id: real.channels[k2].id, content: `<at name="${real.channels[k2].nicks[i]}"/> ${f} SCRIPT` }, by);
      },
      idle: async (ms = 40000, k2 = k) => {
        for (let still = 0, end = Date.now() + ms; Date.now() < end && still < 5; await sleep(120)) {
          const m = await call(`internal/channels/${real.channels[k2].id}/members`, undefined, "me", "GET").catch(() => null);
          still = m && !m.members.some((x) => x.session && !["idle", "waiting"].includes(x.status)) ? still + 1 : 0;
        }
      },
      type: async (text) => {
        await page.click("main textarea");
        for (const [i, l] of text.split("\n").entries()) {
          if (i) await page.keyboard.press("Shift+Enter");
          if (l) await page.keyboard.insertText(l);
        }
      },
      send: async (text) => (await s.type(text), await sleep(60), await s.mark("send"), phone ? await page.tap('main button[aria-label*="发送"]') : await page.keyboard.press("Enter")),
      wheel: async (dy) => {
        const b = await page.locator("main [role=log]").boundingBox();
        await page.mouse.move(b.x + b.width / 2, b.y + 300);
        await page.mouse.wheel(0, dy);
      },
      mark: (x) => page.evaluate((x) => window.__labMark(x), x),
      /** Records while f runs, then till all is still. */
      rec: async (f, { after = 1500 } = {}) => {
        await page.evaluate(() => window.__labStart());
        await sleep(80);
        await f();
        await sleep(after);
        return page.evaluate(() => window.__labStop());
      },
      close: () => ctx.close(),
    };
    return s;
  }
  return { open, real, pick: (kind, i = 0) => real.picks[kind][i % real.picks[kind].length].replaceAll(/<at\b[^>]*>/g, ""), close: () => browser.close(), base: BASE, dir, call };
}
const esc = (t) => t;
