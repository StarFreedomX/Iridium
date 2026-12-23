// What the recorders here share. chrome: the browser. login: a person of the test daemon, the same
// each run (docs/node.md "本机"), its cookies as a header and as the browser takes them. swap: the page of a build of its own (DIST), the throwaway instance behind it: only what the browser loads as the page is swapped.
import { execSync } from "node:child_process";
import { readFileSync, existsSync } from "node:fs"; import { brotliDecompressSync } from "node:zlib";
const type = { js: "text/javascript", css: "text/css", html: "text/html; charset=utf-8", svg: "image/svg+xml", woff2: "font/woff2", wasm: "application/wasm", webmanifest: "application/manifest+json", png: "image/png" };
export const chrome = () => process.env.CHROME ?? execSync("find ~/.cache/ms-playwright -path '*chromium_headless_shell*' -type f -perm -u+x -name '*headless*shell*' | sort | tail -1").toString().trim();
export const baseOf = (dir) => readFileSync(`${dir}/env`, "utf8").match(/IRIDIUM_TEST_BASE=['"]?([^'"\n]+)/)[1].replace(/\/$/, "");
export async function login(base) {
  const r = await fetch(`${base}/v1/internal/local/login`, { method: "POST", headers: { "content-type": "application/json", "x-requested-with": "XMLHttpRequest" }, body: JSON.stringify({ name: "motion" }) });
  if (!r.ok) throw new Error(`login: ${r.status} ${await r.text()}`);
  const pairs = r.headers.getSetCookie().map((c) => c.split(";")[0]);
  return { cookie: pairs.join("; "), jar: pairs.map((c) => ({ name: c.slice(0, c.indexOf("=")), value: c.slice(c.indexOf("=") + 1), domain: new URL(base).hostname, path: "/" })) };
}
export async function swap(page, base, node) { const dist = process.env.DIST; if (!dist) return; await page.setRequestInterception(true);
  page.on("request", (r) => { const u = new URL(r.url()), path = u.pathname === "/" ? "/index.html" : u.pathname; if (r.method() !== "GET" || u.origin !== base || /^\/(v1|_ir)\//.test(path) || !(existsSync(dist + path) || existsSync(dist + path + ".br"))) return r.continue();
    let body = existsSync(dist + path) ? readFileSync(dist + path) : brotliDecompressSync(readFileSync(dist + path + ".br")); if (path === "/index.html") body = body.toString().replace("<head>", `<head><meta name="ir-node" content="${node}">`); r.respond({ status: 200, contentType: type[path.split(".").at(-1)] ?? "application/octet-stream", body }); }); }
