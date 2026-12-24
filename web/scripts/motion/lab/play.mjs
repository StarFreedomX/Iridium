// play.mjs <tape> <dist> <out.json> [end|up|phone]: a tape (tape.mjs) played as it went to a page of its own,
// every painted frame of it written to out.json for judge (judge.mjs). Needs nothing but Node: run it where there
// is a processor to spare. On a Mac in a window off the screen, by play.swift (its WebKit is the app's); elsewhere
// by Playwright. MISSES: where to write what was asked for and not on the tape; SECONDS: no more of it than that.
import { execFileSync, spawn } from "node:child_process";
import { randomUUID } from "node:crypto";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import http from "node:http";
import { brotliDecompressSync } from "node:zlib";
import { probe } from "./probe.mjs";

const [file, dist, out, look = "end"] = process.argv.slice(2), tape = JSON.parse(readFileSync(file, "utf8")), secs = Math.min(tape.seconds, +(process.env.SECONDS ?? 1e9));
/** How it is looked at. up: read that far over the newest. */
const LOOKS = { end: { w: 1280, h: 860 }, up: { w: 1280, h: 860, up: 900 }, phone: { w: 390, h: 780 } };
const { w, h, up } = LOOKS[look];
const MIME = { js: "text/javascript", css: "text/css", html: "text/html; charset=utf-8", svg: "image/svg+xml", woff2: "font/woff2", png: "image/png", wasm: "application/wasm", webmanifest: "application/manifest+json" };
const pass = randomUUID(), misses = new Set(), opening = new Set(), keys = new Set(), rec = { F: [], marks: [], moves: [], errors: [] };
let t0 = 0, over;
const done = new Promise((r) => (over = r));

/** In the page, before all of its own: its event stream is the tape's; its frames are sent out as they come. */
function stage({ secs, up }) {
  addEventListener("error", (e) => void fetch("/_lab/error", { method: "POST", body: String(e.message) }));
  window.WebSocket = class extends EventTarget {
    static OPEN = 1; static CLOSED = 3; static CONNECTING = 0; static CLOSING = 2;
    readyState = 0;
    constructor() { super(); void this.run(); }
    tell(type, more = {}) { const e = Object.assign(new Event(type), more); this["on" + type]?.(e); this.dispatchEvent(e); }
    async run() {
      const r = (await fetch("/_lab/wire")).body.getReader(), dec = new TextDecoder();
      this.readyState = 1;
      this.tell("open");
      for (let rest = ""; ; ) {
        const { value, done } = await r.read();
        if (done) break;
        const lines = (rest + dec.decode(value, { stream: true })).split("\n");
        rest = lines.pop();
        for (const l of lines) this.readyState === 1 && this.tell("message", { data: l });
      }
    }
    send(m) { const j = JSON.parse(m); if (j.op === 1) setTimeout(() => this.tell("message", { data: '{"op":2,"body":{}}' }), 30); else void fetch("/_lab/sent", { method: "POST", body: m }); }
    close() { this.readyState = 3; }
  };
  const wait = (ms) => new Promise((r) => setTimeout(r, ms));
  addEventListener("load", async () => {
    while (!document.querySelector("main [role=log] [data-seq]")) await wait(100);
    await wait(3000);
    const log = document.querySelector("main [role=log]");
    if (up) {
      log.dispatchEvent(new WheelEvent("wheel", { deltaY: -up, bubbles: true, cancelable: true }));
      log.scrollTop -= up;
      await wait(1500);
    }
    void fetch("/_lab/ready", { method: "POST", body: performance.now() });
    window.__labStart();
    for (let end = performance.now() + secs * 1000, t = performance.now(); performance.now() < end; ) {
      await wait(10_000);
      const F = window.__lab.F.splice(0), moves = window.__moves.filter((m) => m.t > t);
      t = moves.at(-1)?.t ?? t;
      await fetch("/_lab/frames", { method: "POST", body: JSON.stringify({ F, moves }) });
    }
    void fetch("/_lab/over", { method: "POST" });
  });
}

const body = (q) => new Promise((ok) => { const parts = []; q.on("data", (d) => parts.push(d)).on("end", () => ok(Buffer.concat(parts).toString())); });
const server = http.createServer(async (q, a) => {
  const send = (status, type, b) => (a.writeHead(status, { "content-type": type }), a.end(b)), u = new URL(q.url, "http://x"), p = u.pathname === "/" ? "/index.html" : u.pathname;
  if (u.searchParams.get("pass") === pass) return a.writeHead(302, { "set-cookie": `lab=${pass}; HttpOnly; Path=/`, location: `/?lang=zh#/s/${tape.ch}` }), a.end();
  if (!q.headers.cookie?.includes(pass)) return send(403, "text/plain", "");
  if (p === "/_lab/wire") {
    a.writeHead(200, { "content-type": "text/plain" });
    t0 ||= Date.now();
    for (const [t, m] of tape.wire) {
      const left = t0 + t - Date.now();
      if (left > 4) await new Promise((r) => setTimeout(r, left));
      if (a.destroyed) return;
      // The words said while it was away come by the reads: it opens the stream once.
      a.write(m + "\n");
    }
    return;
  }
  if (p.startsWith("/_lab/")) {
    const b = await body(q);
    if (p === "/_lab/sent") for (const k of (JSON.parse(b).body?._watch ?? JSON.parse(b).body?.keys ?? [])) keys.add(k);
    if (p === "/_lab/error") rec.errors.push(b);
    // at: from the page's clock to the tape's.
    if (p === "/_lab/ready") (rec.ready = Date.now() - t0), (rec.at = rec.ready - +b), (rec.cpu = -cpu());
    if (p === "/_lab/frames") { const g = JSON.parse(b); rec.F.push(...g.F); rec.moves.push(...g.moves); }
    if (p === "/_lab/over") (rec.cpu += cpu()), over();
    return send(200, "application/json", "{}");
  }
  if (/^\/(v1|_ir)\//.test(p)) {
    const b = await body(q), key = `${q.method} ${q.url}${b ? " " + b : ""}`, had = tape.reads[key];
    if (q.method !== "GET" && !/^\/v1\/(meta|[a-z.]+\.(get|list)|internal\/block\.(get|list))$/.test(p)) return send(200, "application/json", "{}");
    if (!rec.ready) opening.add(key);
    if (!had) return misses.add(key), send(404, "application/json", '{"code":"not_on_tape"}');
    const x = had.findLast((y) => y.t <= Date.now() - t0) ?? had[0];
    return send(x.status, x.type, Buffer.from(x.b64, "base64"));
  }
  const br = !existsSync(dist + p);
  if (br && !existsSync(dist + p + ".br")) return send(404, "text/plain", "");
  let f = br ? brotliDecompressSync(readFileSync(dist + p + ".br")) : readFileSync(dist + p);
  if (p === "/index.html") f = f.toString().replace("<head>", `<head><meta name="ir-node" content="${tape.node}"><script>(${probe})();(${stage})(${JSON.stringify({ secs, up })})</script>`);
  send(200, MIME[p.split(".").at(-1)] ?? "application/octet-stream", f);
}).listen(0, "127.0.0.1");
await new Promise((r) => server.on("listening", r));
const url = `http://127.0.0.1:${server.address().port}/?pass=${pass}`, limit = setTimeout(over, (secs + (process.env.MISSES ? 15 : 60)) * 1000);
let close = () => {}, web = 0;
/** s of processor time the page's process has had (a Mac). */
const cpu = () => (web ? execFileSync("ps", ["-o", "cputime=", "-p", String(web)]).toString().trim().split(":").reduce((s, x) => s * 60 + +x, 0) : 0);
if (process.platform === "darwin") {
  const v = spawn(new URL("play", import.meta.url).pathname, [url, w, h].map(String), { stdio: ["ignore", "pipe", "inherit"] });
  v.stdout.on("data", (d) => (web = +d));
  close = () => v.kill();
} else {
  const { chromium, webkit } = (await import("node:module")).createRequire(process.env.PLAYWRIGHT)("playwright-core");
  const b = await (process.env.ENGINE === "chromium" ? chromium : webkit).launch(), g = await b.newPage({ viewport: { width: w, height: h } });
  void g.goto(url).catch(() => {});
  close = () => b.close();
}
await done;
clearTimeout(limit);
await close();
writeFileSync(out, JSON.stringify(rec), { mode: 0o600 });
if (process.env.MISSES) writeFileSync(process.env.MISSES, JSON.stringify({ misses: [...misses], keys: [...keys], opening: [...opening] }), { mode: 0o600 });
console.log(`${look}: ready after ${rec.ready ?? "never"} ms, ${rec.F.length} frames, ${rec.cpu ? `${((rec.cpu / secs) * 100).toFixed(1)}% of a core, ` : ""}${misses.size} reads not on the tape${rec.errors.length ? ", PAGE " + rec.errors[0] : ""}`);
process.exit(0);
