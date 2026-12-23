// behind.mjs <deploy dir>: a channel an agent worked in while another was open, then gone to: every row that grows, shrinks, comes or goes after its first frame. RUN=1: still at work then.
import { mkdirSync } from "node:fs"; import { baseOf, chrome, login, swap } from "./serve.mjs"; import puppeteer from "puppeteer-core";
const [dir] = process.argv.slice(2); const BASE = baseOf(dir), { cookie, jar } = await login(BASE), sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const me = await (await fetch(`${BASE}/v1/internal/me`, { headers: { cookie } })).json();
const H = { "content-type": "application/json", "x-requested-with": "XMLHttpRequest", cookie, origin: BASE, "satori-platform": me.app, "satori-user-id": me.login };
const node = (await (await fetch(`${BASE}/v1/internal/nodes`, { headers: H })).json()).find((n) => n.kind === "self").name;
const post = async (m, b) => { const r = await fetch(`${BASE}/v1/${m}`, { method: "POST", headers: H, body: JSON.stringify(b) }), t = await r.text(); if (!r.ok) throw new Error(`${m} ${r.status} ${t.slice(0, 200)}`); return t ? JSON.parse(t) : {}; };
const working = async (id) => (await (await fetch(`${BASE}/v1/internal/channels/${id}/members`, { headers: H })).json()).members.some((m) => m.session && !["idle", "waiting"].includes(m.status));
const idle = async (id) => { await sleep(250); for (let n = 0, e = Date.now() + 25000; Date.now() < e && n < 4; await sleep(80)) n = (await working(id)) ? 0 : n + 1; };
const say = (id, content) => post("message.create", { channel_id: id, content });
const make = async (k) => { const cwd = `${dir}/work/behind-${process.pid}-${k}`; mkdirSync(cwd, { recursive: true }); const c = await post("channel.create", { _data: { agent: "claude", cwd: `/@ir/host@${node}${cwd}`, text: `hello ${k}` } }); await idle(c.id); return c.id; };
const [A, B] = [await make("a"), await make("b")]; await say(A, "one FASTSTREAM"); await idle(A);
const b = await puppeteer.launch({ executablePath: chrome(), headless: "shell", args: ["--no-sandbox", "--disable-features=LocalNetworkAccessChecks"] }); await b.setCookie(...jar);
const p = await b.newPage(); await p.setViewport({ width: 1200, height: 860 }); await swap(p, BASE, me.app); const go = (id) => p.evaluate((id) => (location.hash = `#/s/${id}`), id);
await p.goto(`${BASE}/?lang=zh#/s/${A}`, { waitUntil: "domcontentloaded" }); await p.waitForSelector("[role=log] [data-seq]"); await sleep(2000); await go(B); await sleep(1500);
for (const w of ["two FASTSTREAM", "three PICTURE", "four FASTSTREAM"]) { await say(A, w); await idle(A); }
if (process.env.RUN) { await say(A, "five STREAM"); await sleep(1500); } else await sleep(2500);
const frames = await p.evaluate(async (a, b) => { const go = performance.now(), out = []; location.hash = `#/s/${a}`; let drawn = false;
  while (performance.now() - go < 2500) { await new Promise(requestAnimationFrame); const log = document.querySelector("main [role=log]"); if (!log) continue; const rows = Object.fromEntries([...log.querySelectorAll("[data-seq]")].map((e) => [e.dataset.seq, Math.round(e.getBoundingClientRect().height)])); drawn ||= Object.keys(rows).length > b; if (drawn) out.push([Math.round(performance.now() - go), rows, Math.round(log.scrollHeight)]); } return out; }, A, await p.evaluate(() => document.querySelectorAll("main [role=log] [data-seq]").length));
console.log(`drawn ${frames[0]?.[0]} ms after the press, ${frames[0]?.[2]} px`); let n = 0;
// Rows far above are let go when idle (lazyrows.tsx): only the lowest of those drawn first count.
const seen = Object.keys(frames[0]?.[1] ?? {}).slice(-8), last = seen.at(-1);
for (let i = 1; i < frames.length; i++) { const [t, now] = frames[i], was = frames[i - 1][1]; for (const k of new Set([...seen, ...Object.keys(now)])) if (+k >= +seen[0] && !(process.env.RUN && +k >= +last) && now[k] !== was[k]) (n++, console.log(`${String(t).padStart(6)} #${k} ${was[k] ?? "none"} → ${now[k] ?? "none"}`)); }
console.log(n ? `${n} changes` : "nothing changed"); await b.close(); process.exit(n ? 1 : 0);
