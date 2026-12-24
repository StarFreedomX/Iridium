// tape.mjs <channel id> <tape> <seconds>: a real channel as a page of it would hear it, taken down over this
// computer's socket, as ir (docs/动画.md 验收). It reads only, and does not say that it looks. play.mjs plays it.
// tape.mjs --more <tape> <misses.json>: what the page asked for and the tape had not, read and put to it.
// A tape is people's words: never into the repository, nor to a computer that is not theirs.
// <tape>: {ch, seconds, node, reads: {"GET /v1/…": [{t, status, type, b64}]}, wire: [[ms, signal], …]}.
// Beside it asks.json: what every page asks as it opens, and the states it watches; found by --more. And
// pics.json: what is the same each time (…?v=), read once for all tapes.
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import http from "node:http";
import { createRequire } from "node:module";
import { homedir } from "node:os";
import { dirname } from "node:path";

const { WebSocket } = createRequire(new URL("../../../package.json", import.meta.url))("ws");
const more = process.argv[2] === "--more", [ch, file, secs] = more ? [, process.argv[3]] : process.argv.slice(2);
const sock = process.env.IRIDIUM_SOCKET ?? `${process.env.XDG_RUNTIME_DIR ?? homedir() + "/.local/state"}/iridium/ir.sock`;
const as = process.env.IRIDIUM_SESSION ? { "x-iridium-agent": "1", "x-iridium-session": process.env.IRIDIUM_SESSION } : {};
const known = `${dirname(file)}/asks.json`, asks = existsSync(known) ? JSON.parse(readFileSync(known, "utf8")) : { reads: [], keys: [] };

const read = (key, head) => new Promise((ok) => {
  const [method, path, body] = key.split(" ", 2).concat(key.split(" ").slice(2).join(" "));
  const r = http.request({ socketPath: sock, method, path, headers: { ...(body ? { "content-type": "application/json" } : {}), "x-requested-with": "XMLHttpRequest", ...head, ...as, host: "ir" } }, (a) => {
    const parts = [];
    a.on("data", (d) => parts.push(d)).on("end", () => ok({ status: a.statusCode, type: a.headers["content-type"] ?? "", b64: Buffer.concat(parts).toString("base64") }));
  });
  r.on("error", (e) => ok({ status: 502, type: "text/plain", b64: Buffer.from(e.message).toString("base64") }));
  r.end(body || undefined);
});
const me = JSON.parse(Buffer.from((await read("GET /v1/internal/me")).b64, "base64")), head = { "satori-platform": me.app, "satori-user-id": me.login };
const kept = `${dirname(file)}/pics.json`, pics = existsSync(kept) ? JSON.parse(readFileSync(kept, "utf8")) : {}, same = (k) => /[?&]v=/.test(k);
/** All of keys, a few at a time, into reads: what is said first, that the rest is of the same moment. */
async function all(keys, reads, t) {
  const left = keys.filter((k) => !(pics[k] && (reads[k] = [{ ...pics[k], t: 0 }]))).sort((a, b) => b.includes("message.list") - a.includes("message.list"));
  await Promise.all(Array.from({ length: 8 }, async () => {
    for (let k; (k = left.shift()); ) {
      const at = t(), got = await read(k, head);
      (reads[k] ??= []).push({ t: at, ...got });
      if (same(k) && got.status < 300) pics[k] = got;
    }
  }));
  writeFileSync(kept, JSON.stringify(pics), { mode: 0o600 });
}

/** Asked by every page, not for what was said just then. */
const always = (k) => !/internal\/block\.|"next"/.test(k) && (k.includes("{ch}") || !/\/first$|message\.list|member\.list/.test(k));

if (more) {
  const tape = JSON.parse(readFileSync(file, "utf8")), { misses: lacked, keys, opening } = JSON.parse(readFileSync(process.argv[4], "utf8")), here = (k) => k.replaceAll(tape.ch, "{ch}");
  // Messages read now would be told of what was said after it: those the stream has.
  const misses = lacked.filter((k) => !k.startsWith("POST /v1/message.list "));
  await all(misses, tape.reads, () => 0);
  writeFileSync(file, JSON.stringify(tape));
  writeFileSync(known, JSON.stringify({ reads: [...new Set([...asks.reads, ...opening.map(here).filter(always)])], keys: [...new Set([...asks.keys, ...keys.map(here)])] }));
  console.log(`${misses.length} more read, ${misses.filter((k) => tape.reads[k].at(-1).status >= 400).length} of them refused`);
} else {
  const t0 = Date.now(), t = () => Date.now() - t0, reads = {}, wire = [];
  const up = new WebSocket(`ws+unix://${sock}:/v1/events`, { headers: as });
  up.on("open", () => up.send(JSON.stringify({ op: 3, body: { _watch: asks.keys.map((k) => k.replaceAll("{ch}", ch)).filter((k) => !k.startsWith("viewers:")), _live: true, _rows: true } })));
  up.on("message", (m) => wire.push([t(), m.toString()]));
  up.on("close", () => console.error("the stream closed"));
  const beat = setInterval(() => up.readyState === 1 && up.send('{"op":1}'), 10_000);
  await all(asks.reads.map((k) => k.replaceAll("{ch}", ch)), reads, t);
  await new Promise((r) => setTimeout(r, Math.max(0, +secs * 1000 - t())));
  clearInterval(beat);
  up.removeAllListeners("close");
  up.close();
  writeFileSync(file, JSON.stringify({ ch, seconds: +secs, node: me.node, at: t0, reads, wire }), { mode: 0o600 });
  console.log(`${wire.length} signals, ${wire.filter(([, m]) => m.startsWith('{"op":0')).length} of them said or written, ${Object.keys(reads).length} reads`);
}
process.exit(0);
