// The conversation's heights and places, scene by scene, every painted frame (docs/动画.md 验收):
//   node web/scripts/motion/lab/run.mjs <deploy dir> [scene ...]
// This: the browser, the throwaway's API, the probe in the page, what the frames say. Scenes: scenes.mjs.
// Real words: <dir>/real.json, by seed.py. DIST: a build of web/ of its own. ENGINE: chromium, webkit, firefox.
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { brotliDecompressSync } from "node:zlib";
import { createRequire } from "node:module";
import { baseOf, chrome, login } from "../serve.mjs";

const pw = createRequire(process.env.PLAYWRIGHT ?? import.meta.url)("playwright-core");
export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const MIME = { js: "text/javascript", css: "text/css", html: "text/html", svg: "image/svg+xml", woff2: "font/woff2", png: "image/png", wasm: "application/wasm", webmanifest: "application/manifest+json" };

/** In the page: what every frame shows. */
function probe() {
  const w = window, ids = new WeakMap();
  let n = 0;
  const idOf = (e) => ids.get(e) ?? (ids.set(e, ++n), n);
  const r1 = (x) => Math.round(x * 10) / 10;
  const log = () => document.querySelector("main [role=log]");
  // px el is drawn off its place, on its way there (slide.ts): played by the browser, so it is no jump
  // however few frames the page's own thread got to look at. By the way's own clock where one plays: at
  // its end WebKit tells the page a transform from midway, till the page's thread has seen it end, while
  // what it draws is at its place (its layers looked at, a Mac, 2026-12-24). stale: how much of what a
  // rect says is that.
  let ways = new Map();
  const wayOf = (a) => {
    const t = a.currentTime, end = a.effect.getTiming().duration, px = (k) => +(k.transform?.match(/translateY\((-?[\d.e-]+)px\)/)?.[1] ?? 0);
    if (typeof t !== "number" || t >= end) return 0;
    const K = a.effect.getKeyframes(), i = Math.max(1, K.findIndex((k) => k.computedOffset > t / end)), p = K[i - 1], q = K[i];
    return px(p) + ((px(q) - px(p)) * (t / end - p.computedOffset)) / (q.computedOffset - p.computedOffset || 1);
  };
  const moves = (K) => K.length > 1 && K.every((k) => /^(none|translateY\([^)]*\))$/.test(k.transform ?? ""));
  const shift = (el, top) => {
    let y = 0, stale = 0;
    for (let x = el; x && x !== top; x = x.parentElement) {
      const t = getComputedStyle(x).transform, m = t === "none" ? 0 : new DOMMatrixReadOnly(t).m42, real = ways.get(x) ?? m;
      y += real;
      stale += m - real;
    }
    return [r1(y), Math.abs(stale) < 1 ? 0 : stale];
  };
  const P = (w.__lab = { on: false, F: [], marks: [] });
  const look = () => {
    const e = log();
    if (!P.on || !e) return;
    ways = new Map();
    for (const a of document.getAnimations()) if (typeof a.startTime === "number" && a.constructor === Animation && e.contains(a.effect?.target) && moves(a.effect.getKeyframes())) ways.set(a.effect.target, wayOf(a));
    const p = e.getBoundingClientRect(), stack = document.querySelector("[data-chat-composer-stack]")?.getBoundingClientRect();
    const f = { t: r1(document.timeline.currentTime ?? performance.now()), log: idOf(e), st: r1(e.scrollTop), sh: e.scrollHeight, ch: e.clientHeight, pb: parseFloat(e.style.paddingBottom) || 0, room: r1(e.querySelector("[data-room]").getBoundingClientRect().height), top: r1(p.top), foot: r1(stack ? stack.top : p.bottom), G: [], M: [] };
    for (const g of e.querySelectorAll("[data-group], [data-column] > [data-box]")) {
      const b = g.getBoundingClientRect();
      if (b.bottom < p.top - 400 || b.top > p.bottom + 400) continue;
      const inner = g.firstElementChild, ih = inner ? inner.getBoundingClientRect().height : -1;
      f.G.push([g.dataset.group ?? "row" + idOf(g), r1(b.top - shift(g, e)[1]), r1(b.height), r1(ih), g.className.includes("g-depart") ? 1 : 0]);
      if (!inner) continue;
      // Each thing with a place of its own: a message's words, what is over and under them, a head.
      // Down to where el is drawn, by its own clip and those of the boxes it is in (slide.ts masks).
      const edgeOf = (el) => {
        let y = Infinity;
        for (let x = el; x && x !== e; x = x.parentElement) {
          const c = getComputedStyle(x).clipPath.match(/^inset\(\S+ \S+ (-?[\d.]+)px/);
          if (c) y = Math.min(y, x.getBoundingClientRect().bottom - c[1]);
        }
        return y;
      };
      const put = (k, el) => {
        const q = el.getBoundingClientRect();
        // A box of parts, or taller than two panes: it goes part by part (engine.ts look).
        if ((el.hasAttribute("data-parts") || q.height > p.height * 2) && el.firstElementChild) return void [...el.children].forEach((x, i) => put(i ? k + "." + i : k, x));
        if (!q.height || !q.width || q.bottom < p.top - 200 || q.top > p.bottom + 200 || getComputedStyle(el).position === "absolute") return;
        const [on, stale] = shift(el, e);
        f.M.push([k, r1(q.top - stale), r1(q.height), on, Math.max(0, r1(q.bottom - edgeOf(el)))]);
      };
      for (const m of inner.querySelectorAll("[data-seq], [data-bubble-bg], .msg-head")) {
        if (m.matches(".msg-head")) put("h" + idOf(m), m);
        else if (!m.dataset.seq) m.closest("[data-seq]") || getComputedStyle(m).visibility === "hidden" || put("b" + idOf(m), m.parentElement);
        else if (m.matches(".group\\/line")) for (const c of m.children) put("#" + m.dataset.seq + (c.querySelector(":scope [data-said]") || c.matches("[data-said]") ? "" : ":" + idOf(c)), c);
        else for (const [i, c] of [...(m.querySelector(".msg-col")?.children ?? [m])].entries()) c.matches(".msg-head") || put("#" + m.dataset.seq + (i > 1 ? "." + i : ""), c);
      }
    }
    P.F.push(f);
  };
  // The last thing in the frame before it is painted: an observer made anew each frame is told after all
  // others there are, the page's own that put its places right too. A task after the frame may wait
  // behind others on a busy page, and saw what they had changed and never was painted.
  let last;
  (function tick() {
    last?.disconnect();
    if (P.on) (last = new ResizeObserver(look)).observe(document.documentElement);
    requestAnimationFrame(tick);
  })();
  w.__labStart = () => ((P.F = []), (P.marks = []), (P.m0 = (w.__moves ?? []).length), (P.on = true));
  w.__labMark = (x) => P.on && P.marks.push([r1(performance.now()), x]);
  w.__labStop = () => ((P.on = false), { F: P.F, marks: P.marks, moves: (w.__moves ?? []).slice(P.m0) });
}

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

/** What the frames say. mode: "end" (follows: nothing seen goes down), "hold" (read further up:
 *  nothing seen moves), "free" (only jumps, blanks and overlaps are looked at). */
export function judge({ F: all, marks, moves }, { mode = "end", foot = 20 } = {}) {
  // Looked at with a draw between the frame and the look: a row grown whose box is not told yet. Never
  // painted (the box is told before the next frame is): but twice in a row it was.
  const odd = (f) => f.G.some(([, , h, ih, gone]) => !gone && ih >= 0 && Math.abs(ih - h) > 1);
  const F = all.filter((f, i) => !odd(f) || (all[i + 1] && odd(all[i + 1])));
  const bad = [], heights = [], t0 = F[0]?.t ?? 0, at = (f) => Math.round(f.t - t0);
  const add = (kind, f, px, what) => bad.push({ kind, t: at(f), px: Math.round(px * 10) / 10, what });
  const seen = (f, top, h) => top + h > f.top + 48 && top < f.foot;
  // How far each thing seen went, frame by frame.
  const D = [];
  for (let i = 1; i < F.length; i++) {
    const a = F[i - 1], b = F[i];
    if (a.log !== b.log) { D.push(null); continue; }
    const was = new Map(a.M.map((m) => [m[0], m])), d = [];
    for (const m of b.M) {
      const p = was.get(m[0]);
      if (!p) continue;
      if (seen(a, p[1], p[2]) || seen(b, m[1], m[2])) d.push([m[0], m[1] - p[1], m[2] - p[2], m[1], m[2], m[1] - m[3] - p[1]]);
      if (Math.abs(m[2] - p[2]) > 0.6) heights.push([at(b), m[0], p[2], m[2]]);
    }
    D.push({ d, dt: b.t - a.t });
  }
  // The turn over, the room under its last words is given up, and all goes down by it.
  const given = moves.filter((m) => m.why === "give").map((m) => (m.t ?? m.at ?? 0) - t0);
  let down = 0, worst = 0;
  for (let i = 0; i < D.length; i++) {
    if (!D[i]) continue;
    const f = F[i + 1];
    let snap = null;
    // The most of a way that is gone in the time between two looks (slide.ts rising, sending).
    const part = Math.min(1, (D[i].dt + 17) * 0.0125);
    for (const [k, d, , top, , to] of D[i].d) {
      // On its way to its place (to: how far off that was at the look before); else it stands.
      const past = d - Math.min(Math.max(d, Math.min(0, to * part)), Math.max(0, to * part));
      if (Math.abs(past) > 6 && (!snap || Math.abs(past) > Math.abs(snap[1]))) snap = [k, past, top];
    }
    if (snap && mode !== "scroll") add("jump", f, snap[1], `${snap[0]} at ${snap[2]} dt ${Math.round(D[i].dt)}`);
    // Under a wheel all goes alike: what does not grew or shrank under the eyes.
    if (mode === "scroll" && D[i].d.length > 1) {
      const by = D[i].d.map((x) => x[1]).sort((a, b) => a - b), mid = by[by.length >> 1], odd = D[i].d.reduce((m, x) => (Math.abs(x[1] - mid) > Math.abs(m[1] - mid) ? x : m));
      if (Math.abs(odd[1] - mid) > 1.5) add("uneven", f, odd[1] - mid, `${odd[0]} at ${odd[3]}`);
    }
    if (mode === "end") for (const [k, d] of D[i].d) if (d > 1.5 && !given.some((t) => at(f) >= t && at(f) < t + 500 + D[i].dt)) (down++, d > worst && ((worst = d), bad.push({ kind: "down", t: at(f), px: d, what: k })));
  }
  if (mode === "hold") {
    const first = new Map();
    for (const f of F) for (const m of f.M) if (seen(f, m[1], m[2]) && !first.has(m[0])) first.set(m[0], m[1]);
    let most = null;
    for (const f of F) for (const m of f.M) if (first.has(m[0]) && seen(f, m[1], m[2])) {
      const d = m[1] - first.get(m[0]);
      if (Math.abs(d) > 1.5 && (!most || Math.abs(d) > Math.abs(most[1]))) most = [f, d, m[0]];
    }
    if (most) add("drift", most[0], most[1], most[2]);
  }
  // Up, down and up again, each by more than 3px, however smooth each of them is.
  if (mode === "end") {
    const way = new Map();
    for (const f of F) for (const m of f.M) {
      if (!seen(f, m[1], m[2])) continue;
      const w = way.get(m[0]) ?? way.set(m[0], { y: m[1], dir: 0, turns: 0, first: 0 }).get(m[0]), d = m[1] - w.y;
      if (w.dir * d >= 0 && w.dir) w.y = m[1];
      else if (Math.abs(d) > 3) {
        if (w.dir && ++w.turns === 1) w.first = at(f);
        Object.assign(w, { dir: Math.sign(d), y: m[1], last: at(f) });
      }
    }
    for (const [k, w] of way) if (w.turns > 2) bad.push({ kind: "to and fro", t: w.first, px: w.turns, what: `${k} till ${w.last}` });
  }
  let most = { px: 0 };
  let blank = 0, hole = 0, over = 0, cut = 0;
  for (const f of F) {
    for (const [k, top, h, ih, gone] of f.G) {
      if (gone || !seen(f, top, h)) continue;
      if (ih < 0 && h > 30 && ++hole === 1) add("hole", f, h, k);
      if (ih >= 0 && Math.abs(ih - h) > 1 && ++cut === 1) add("cut", f, h - ih, k);
    }
    const g = f.G.filter((x) => x[2] > 0 && !x[4]);
    for (let i = 1; i < g.length; i++) if (g[i - 1][1] + g[i - 1][2] > g[i][1] + 1.5 && seen(f, g[i][1], g[i][2]) && ++over === 1) add("overlap", f, g[i - 1][1] + g[i - 1][2] - g[i][1], `${g[i - 1][0]} over ${g[i][0]}`);
    // What is seen of one thing over the next: words on words.
    const m = f.M.filter((a) => a[4] < a[2]);
    for (const a of m) for (const b of m) {
      // Laid out one in the other, or beside it: no matter.
      if (a[1] - a[3] + a[2] > b[1] - b[3] + 1 || b[1] - b[3] < a[1] - a[3]) continue;
      const px = Math.min(a[1] + a[2] - a[4], b[1] + b[2]) - Math.max(b[1], a[1]);
      if (px > 3 && px > most.px && b[1] < f.foot && a[1] + a[2] - a[4] > f.top) most = { px, f, what: `${a[0]} on ${b[0]}` };
    }
    const last = g.at(-1);
    if (last) blank = Math.max(blank, f.foot - (last[1] + last[2]));
  }
  if (most.px) add("words on words", most.f, most.px, most.what);
  const z = F.at(-1);
  if (z) {
    const left = z.sh - z.ch - z.st, last = z.G.filter((x) => x[2] > 0 && !x[4]).at(-1), gap = last ? z.foot - (last[1] + last[2]) : 0;
    if (mode === "end" && left > 2) add("not at end", z, left, "");
    if (mode === "end" && gap > foot + 12 && z.sh > z.ch) add("blank left", z, gap, `room ${z.room}`);
  }
  const long = Math.max(0, ...D.map((x) => x?.dt ?? 0));
  return { frames: F.length, bad, worstDown: Math.round(worst * 10) / 10, blank: Math.round(blank), heights, longest: Math.round(long), marks: marks.map(([t, x]) => [Math.round(t - t0), x]), moves: moves.map((m) => [Math.round((m.t ?? m.at ?? 0) - t0), m.who, m.why, m.dy ?? "", m.note ?? ""]) };
}
