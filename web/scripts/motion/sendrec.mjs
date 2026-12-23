// sendrec.mjs <deploy dir> <out dir> <desk|phone> <short|long> [tag]: one message sent, every frame after it is drawn.
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { baseOf, chrome, login, swap } from "./serve.mjs";
import puppeteer from "puppeteer-core";
const [dir, outDir, kind, len, tag = "now"] = process.argv.slice(2);
const BASE = baseOf(dir), { cookie, jar } = await login(BASE);
const H = { "content-type": "application/json", "x-requested-with": "XMLHttpRequest", cookie, origin: BASE };
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const sat = async (m, b) => { const r = await fetch(`${BASE}/v1/${m}`, { method: "POST", headers: H, body: JSON.stringify(b) }); const t = await r.text(); if (!r.ok) throw new Error(`${m} ${r.status} ${t}`); return t ? JSON.parse(t) : {}; };
const status = async (id) => (await (await fetch(`${BASE}/v1/internal/sessions/${id}`, { headers: H })).json()).status;
const idle = async (id, still = 1500) => { let since = 0; for (const e = Date.now() + 40000; Date.now() < e; await sleep(100)) { if (!["idle", "waiting"].includes(await status(id).catch(() => ""))) since = 0; else if (!since) since = Date.now(); else if (Date.now() - since > still) return; } throw new Error("not idle"); };
const me = (await (await fetch(`${BASE}/v1/internal/me`, { headers: { cookie: H.cookie } })).json().catch(() => null)); if (process.env.ME) console.log(JSON.stringify(me).slice(0, 600));
H["satori-platform"] = me.app; H["satori-user-id"] = me.login;
const cwd = `${dir}/work/${kind}-${len}-${tag}`; mkdirSync(cwd, { recursive: true });
const ch = await sat("channel.create", { _data: { agent: "claude", cwd: "/@ir/host@Kumo-2" + cwd, text: "hello" } }); await idle(ch.id);
for (let i = 0; i < 2; i++) { await sat("message.create", { channel_id: ch.id, content: `${i}: walk me through it FASTSTREAM` }); await idle(ch.id); }
const phone = kind === "phone", vp = phone ? { width: 390, height: 780, deviceScaleFactor: 2, isMobile: true, hasTouch: true } : { width: 1100, height: 760, deviceScaleFactor: 1 };
const b = await puppeteer.launch({ executablePath: chrome(), headless: "shell", args: ["--disable-features=LocalNetworkAccessChecks", "--no-sandbox", "--mute-audio"] });
await b.setCookie(...jar); const p = await b.newPage(); await p.setViewport(vp); await swap(p, BASE, me.app);
// SLOW=0.1: the page's own clock at a tenth from the key on (frames, timers, animations), so a busy machine draws every one of them.
const K = +process.env.SLOW || 1;
await p.evaluateOnNewDocument((K) => { const now = performance.now.bind(performance), raf = requestAnimationFrame.bind(window), st = setTimeout.bind(window); let b = null; const at = (x) => (b === null ? x : b + (x - b) * K); window.__real = now; window.__slow = () => (b ??= now());
  performance.now = () => at(now()); window.requestAnimationFrame = (f) => raf(() => f(performance.now())); window.setTimeout = (f, ms = 0, ...a) => st(f, b === null ? ms : ms / K, ...a); }, K); p.on("console", (m) => /^(fly|lift)/.test(m.text()) && console.log("LOG", m.text())); const errs = []; p.on("pageerror", (e) => errs.push(e.message));
await p.goto(`${BASE}/?lang=zh#/s/${ch.id}`, { waitUntil: "networkidle2" }); await p.waitForSelector("[role=log] [data-seq]"); await sleep(1200);
const words = process.env.WORDS !== undefined ? process.env.WORDS : len === "short" ? "好的，就按这个来" : "先把滚动和展开收成一套，再把高度交给表来定。\n正文可以申请长高，其余的都不许自己变。\n做完之后逐帧量一遍，三个浏览器都要过，再给我看。";
const ta = await p.$("main textarea, main [contenteditable=true], textarea"); await ta.click();
for (const [i, l] of words.split("\n").entries()) { if (i) { await p.keyboard.down("Shift"); await p.keyboard.press("Enter"); await p.keyboard.up("Shift"); } await p.keyboard.type(l); }
// FILE: a picture with it; QUOTE=1: the last message answered (its blank pressed twice).
if (process.env.FILE) { const up = await p.$("input[type=file]"); await up.uploadFile(process.env.FILE); await p.waitForSelector("[data-attachments] img"); await sleep(1200); }
if (process.env.QUOTE) { const q = await p.evaluate(() => { const r = [...document.querySelectorAll("main [role=log] [data-seq]")].at(-1).getBoundingClientRect(); return { x: r.right - 6, y: r.top + r.height / 2 }; }); await p.mouse.click(q.x, q.y, { count: 2 }); await sleep(500); }
await sleep(400); await idle(ch.id);
if (process.env.STATE) { const q = () => p.evaluate(() => { const l = document.querySelector("main [role=log]") ?? document.querySelector("[role=log]"), r = [...l.querySelectorAll("[data-seq]")].at(-1).getBoundingClientRect(); return { rest: l.style.getPropertyValue("--rest"), lastRowBottom: Math.round(r.bottom), pane: l.clientHeight }; }); console.log("before sending", JSON.stringify(await q())); }
await p.evaluate(() => {
  const w = window, log = document.querySelector("main [role=log]") ?? document.querySelector("[role=log]"), ta = document.querySelector("main textarea") ?? document.querySelector("textarea");
  const before = new Set(log.querySelectorAll("[data-row]")), c = new MessageChannel(); w.__F = [];
  const box = ta.closest("form") ?? ta.parentElement.parentElement; w.__on = true;
  const old = [...log.querySelectorAll("[data-seq]")].at(-1);
  c.port1.onmessage = () => { if (!w.__on) return;
    const bub = [...log.querySelectorAll(".bg-fill")].filter((e) => !w.__was.has(e)).filter((e) => e.getBoundingClientRect().height > 20)[0];
    const chain = (e) => { let o = 1; for (let x = e; x && x !== log; x = x.parentElement) o *= +getComputedStyle(x).opacity; return o; };
    const r = bub?.getBoundingClientRect(), f = box.getBoundingClientRect();
    w.__F.push([+performance.now().toFixed(1), r ? +r.top.toFixed(1) : null, r ? +r.left.toFixed(1) : null, r ? +r.width.toFixed(1) : null, r ? +chain(bub).toFixed(2) : null, +old.getBoundingClientRect().top.toFixed(1), +f.top.toFixed(1), +f.height.toFixed(1), log.querySelectorAll("[data-seq]").length, +log.scrollTop.toFixed(1), log.scrollHeight, log.clientHeight, log.style.paddingBottom, log.style.getPropertyValue("--room") || log.style.getPropertyValue("--rest")]);
  };
  w.__was = new Set(log.querySelectorAll(".bg-fill"));
  (function t() { if (!w.__on) return; c.port2.postMessage(0); requestAnimationFrame(t); })();
});
if (process.env.TRACEW) await p.evaluate(() => void (window.__W = []));
const cdp = await p.createCDPSession(); const shots = []; cdp.on("Page.screencastFrame", (e) => { shots.push([e.metadata.timestamp, e.data]); cdp.send("Page.screencastFrameAck", { sessionId: e.sessionId }).catch(() => {}); });
if (process.env.CAST) await cdp.send("Page.startScreencast", { format: "jpeg", quality: 85, everyNthFrame: 1 });
await sleep(150); if (K < 1) { await cdp.send("Animation.enable"); await cdp.send("Animation.setPlaybackRate", { playbackRate: K }); }
const t0 = await p.evaluate(() => { window.__t0 = null; addEventListener("keydown", (e) => e.key === "Enter" && (window.__slow(), (window.__t0 ??= performance.now())), true); return 0; });
if (phone) { const k = await p.evaluateHandle(() => [...document.querySelectorAll("main button")].find((x) => /发送|Send/.test(x.getAttribute("aria-label") ?? ""))); await p.evaluate((k) => k.addEventListener("click", () => (window.__slow(), (window.__t0 ??= performance.now())), true), k); await k.asElement().tap(); } else await p.keyboard.press("Enter");
await sleep(K < 1 ? 700 / K : 1300);
const { F, t } = await p.evaluate(() => ((window.__on = false), { F: window.__F, t: window.__t0 }));
if (process.env.CAST) { await cdp.send("Page.stopScreencast"); mkdirSync(`${outDir}/${kind}-${len}-${tag}`, { recursive: true }); shots.forEach(([s, d], i) => writeFileSync(`${outDir}/${kind}-${len}-${tag}/${String(i).padStart(3, "0")}.jpg`, Buffer.from(d, "base64"))); writeFileSync(`${outDir}/${kind}-${len}-${tag}/t.json`, JSON.stringify(shots.map((x) => x[0]))); }
writeFileSync(`${outDir}/${kind}-${len}-${tag}.json`, JSON.stringify({ t, F, errs }));
console.log(`== ${kind} ${len} ${tag}: [ms since key, bubble top, left, width, opacity, old last row top, composer top, composer h, rows]`, errs.join("|"));
let prev = ""; for (const f of F.filter((f) => f[0] >= t - 20 && f[0] < t + 900)) { const s = JSON.stringify(f.slice(1)); if (s === prev) continue; prev = s; console.log(Math.round(f[0] - t), s); }
if (process.env.MOVES) console.log(JSON.stringify(await p.evaluate(() => (window.__moves ?? []).slice(-12))));
if (process.env.TRACEW) { const w = await p.evaluate(() => window.__W); for (const x of w.slice(0, +process.env.TRACEW)) console.log("W", x[0] - Math.round(t), JSON.stringify(x.slice(1))); }
await b.close();
