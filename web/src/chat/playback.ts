// What plays, apart from what draws it (player.tsx): the bytes a file plays from, one sound at a
// time, and a sound that goes on while its message is scrolled out of the page.
//
// A file's address asks for its copy made to be played (?preview=media): a video's smaller one, a
// raw recording's. The copy takes the server a while the first time, and nothing comes till it is
// whole. So a player asks ahead, as it is drawn, whether it is there (a HEAD, which begins it), and
// till then plays the file itself, by its ranges: it starts at once and loads as it plays. An element
// keeps the address it began with: the two are different bytes.
import { useEffect, useState } from "react";
import { onMove, route } from "../route";

const COPY = /([?&])preview=media(&|$)/;
/** The file itself, of the address asking for its copy. */
export const itself = (url: string) => url.replace(COPY, (_, a: string, b: string) => (b ? a : "")).replace(/\?$/, "");

const there = new Set<string>();
/** The types some browsers do not play, by a name's end; the rest every one does. */
const SOME: Record<string, string> = { mov: "video/quicktime", mkv: "video/x-matroska", avi: "video/x-msvideo", "3gp": "video/3gpp", aif: "audio/aiff", aiff: "audio/aiff" };
/** What el plays url from now: its copy once there, till then the file itself if it plays here (one
 *  that does not waits for its copy). */
export function sourceOf(el: HTMLMediaElement, url: string, name: string) {
  if (there.has(url)) return url;
  const some = SOME[/\.(\w+)$/.exec(name.toLowerCase())?.[1] ?? ""];
  return some && !el.canPlayType(some) ? url : itself(url);
}

/** Asks whether url's copy is there, again a few times while it is being made; told is called at the
 *  first answer. Returns what stops it. */
export function askCopy(url: string, told?: () => void): () => void {
  if (there.has(url) || itself(url) === url) return (told?.(), () => {});
  const c = new AbortController();
  let timer: ReturnType<typeof setTimeout>;
  const ask = async (wait: number) => {
    const r = await fetch(url, { method: "HEAD", signal: c.signal }).catch(() => undefined);
    if (r?.status === 200) there.add(url);
    if (c.signal.aborted) return;
    told?.();
    if (r?.status === 202 && wait <= 32_000) timer = setTimeout(() => void ask(wait * 2), wait);
  };
  void ask(2_000);
  return () => (c.abort(), clearTimeout(timer));
}

/** One plays at a time; the system's own keys (a lock screen's) say its name. */
let playing: HTMLMediaElement | undefined;
export function alone(el: HTMLMediaElement, name: string) {
  const play = () => {
    if (playing !== el) playing?.pause();
    playing = el;
    if ("mediaSession" in navigator) navigator.mediaSession.metadata = new MediaMetadata({ title: name });
  };
  el.addEventListener("play", play);
  return () => el.removeEventListener("play", play);
}

/** Plays el, or stops it. A play cut short (its address changed, stopped at once) is no fault. */
export const toggle = (el: HTMLMediaElement) => (el.paused ? void el.play().catch(() => {}) : el.pause());

/** Where a video was left: scrolled far off, it is drawn anew when come back to. */
const left = new Map<string, number>();
export const leftAt = (url: string) => left.get(url) ?? 0;
export const leave = (url: string, at: number) => void (at ? left.set(url, at) : left.delete(url));

/** The sounds of the conversation, by address: not in the page, so a row scrolled far off (taken out
 *  of it, lazyrows.tsx) does not stop its own. Another conversation opened stops them; the last few
 *  keep their place. */
const sounds = new Map<string, HTMLAudioElement>();
const KEPT = 4;
export function soundOf(url: string, name: string): HTMLAudioElement {
  let el = sounds.get(url);
  if (!el) {
    el = new Audio();
    el.preload = "metadata";
    alone(el, name);
    sounds.set(url, el);
  }
  return el;
}
/** Its row is gone: kept if it plays or stopped on its way, the oldest stopped of too many dropped. */
export function soundLeft(url: string, stop: boolean) {
  const el = sounds.get(url);
  if (!el) return;
  if (stop) el.pause();
  const drop = (u: string, e: HTMLAudioElement) => (sounds.delete(u), e.removeAttribute("src"), e.load());
  if (el.paused && !el.currentTime) return drop(url, el);
  const idle = [...sounds].filter(([, e]) => e.paused && e.currentTime);
  for (const [u, e] of idle.slice(0, Math.max(0, idle.length - KEPT))) drop(u, e);
}
const chatNow = () => {
  const r = route();
  return r.name === "chat" ? r.id : r.name === "home" ? "" : undefined; // a window over it: still there
};
let chat = chatNow();
onMove(() => {
  const now = chatNow();
  if (now === undefined || now === chat) return;
  chat = now;
  for (const el of sounds.values()) el.pause();
});

/** What a player draws of its element, told by its events. */
export type Now = {
  /** It plays, or is to as soon as it can. */
  on: boolean;
  /** To play, and nothing to play yet. */
  wait: boolean;
  /** Played, or moved to a place, before. */
  begun: boolean;
  /** 0: not known yet. */
  length: number;
  /** Loaded up to here from where it is. */
  loaded: number;
  /** How much of it all is loaded, in hundredths. */
  here: number;
  volume: number;
  speed: number;
};
const NEW: Now = { on: false, wait: false, begun: false, length: 0, loaded: 0, here: 0, volume: 1, speed: 1 };
const TOLD = ["play", "pause", "playing", "waiting", "canplay", "seeking", "seeked", "ended", "durationchange", "progress", "volumechange", "ratechange", "emptied", "loadeddata", "error"];

function read(el: HTMLMediaElement): Now {
  const at = el.currentTime;
  const length = Number.isFinite(el.duration) ? el.duration : 0;
  let loaded = 0;
  let here = 0;
  for (let i = 0; i < el.buffered.length; i++) {
    here += el.buffered.end(i) - el.buffered.start(i);
    if (el.buffered.start(i) <= at + 0.5) loaded = el.buffered.end(i);
  }
  const on = !el.paused && !el.ended && !el.error; // WebKit leaves one that failed "playing"
  return {
    on,
    wait: on && el.readyState < HTMLMediaElement.HAVE_FUTURE_DATA,
    begun: on || at > 0,
    length,
    loaded: Math.max(loaded, at),
    here: length ? Math.min(100, Math.round((100 * here) / length)) : 0,
    volume: el.muted ? 0 : el.volume,
    speed: el.playbackRate,
  };
}

export function useNow(el: HTMLMediaElement | null): Now {
  const [now, setNow] = useState(() => (el ? read(el) : NEW));
  useEffect(() => {
    if (!el) return;
    const tell = () => setNow((was) => ((n) => ((Object.keys(n) as (keyof Now)[]).every((k) => n[k] === was[k]) ? was : n))(read(el)));
    tell();
    TOLD.forEach((e) => el.addEventListener(e, tell));
    return () => TOLD.forEach((e) => el.removeEventListener(e, tell));
  }, [el]);
  // To play, its time standing: WebKit says it plays while it still gathers enough to.
  const [still, setStill] = useState(false);
  useEffect(() => {
    if (!el || !now.on) return;
    let at = -1;
    const id = setInterval(() => (setStill(el.currentTime === at), (at = el.currentTime)), 300);
    return () => (clearInterval(id), setStill(false));
  }, [el, now.on]);
  return still && now.on ? { ...now, wait: true } : now;
}

/** 4:50, 1:02:03. */
export function clock(s: number) {
  const n = Math.floor(s);
  const two = (x: number) => String(x).padStart(2, "0");
  return n >= 3600 ? `${Math.floor(n / 3600)}:${two(Math.floor(n / 60) % 60)}:${two(n % 60)}` : `${Math.floor(n / 60)}:${two(n % 60)}`;
}
