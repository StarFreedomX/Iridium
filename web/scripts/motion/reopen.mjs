// reopen.mjs <deploy dir> <channel>: opened fresh, left and come back to, left scrolled up, reloaded: the blank under the last row and the way to the end, once drawn and a moment later.
import { baseOf, chrome, login, swap } from "./serve.mjs"; import puppeteer from "puppeteer-core";
const [dir, id, shot] = process.argv.slice(2); const BASE = baseOf(dir), { cookie, jar } = await login(BASE);
const me = await (await fetch(`${BASE}/v1/internal/me`, { headers: { cookie } })).json(), sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const b = await puppeteer.launch({ executablePath: chrome(), headless: "shell", args: ["--no-sandbox", "--disable-features=LocalNetworkAccessChecks"] }); await b.setCookie(...jar);
for (const vp of [{ width: 1100, height: 760 }, { width: 390, height: 780, isMobile: true, hasTouch: true }]) {
  const p = await b.newPage(); await p.setViewport(vp); await swap(p, BASE, me.app);
  const look = () => p.evaluate(() => { const l = document.querySelector("main [role=log]") ?? document.querySelector("[role=log]"), r = [...l.querySelectorAll("[data-seq]")].at(-1)?.getBoundingClientRect(), pb = parseFloat(l.style.paddingBottom) || 0; return [Math.round(l.getBoundingClientRect().bottom - pb - (r?.bottom ?? 0)), Math.round(l.scrollHeight - l.clientHeight - l.scrollTop)]; }).catch(() => null);
  const say = async (n) => { const seen = []; for (const w of [250, 400, 1200]) { await sleep(w); seen.push(await look()); } console.log(`${vp.width} ${n}: [blank, px to the end]`, JSON.stringify(seen)); };
  const go = (h) => p.evaluate((h) => (location.hash = h), h);
  await p.goto(`${BASE}/?lang=zh#/s/${id}`, { waitUntil: "domcontentloaded" }); await p.waitForSelector("[role=log] [data-seq]"); await say("opened fresh"); if (shot && vp.width > 400) await p.screenshot({ path: shot });
  await go("#/"); await sleep(500); await go(`#/s/${id}`); await say("come back to");
  await p.evaluate(() => { const l = document.querySelector("main [role=log]") ?? document.querySelector("[role=log]"); l.dispatchEvent(new WheelEvent("wheel", { deltaY: -1500, bubbles: true })); l.scrollTop -= 1500; }); await sleep(400); console.log("   scrolled up:", JSON.stringify(await look())); await go("#/"); await sleep(500); await go(`#/s/${id}`); await say("come back to, left scrolled up");
  await p.reload({ waitUntil: "domcontentloaded" }); await p.waitForSelector("[role=log] [data-seq]"); await say("reloaded"); await p.close();
}
await b.close();
