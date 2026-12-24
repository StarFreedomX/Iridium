// Iridium's own players (kumo, 2026-12-24: not the browser's), one for a sound and one for a video,
// in a message, a file's window and the file browser; docs/前端设计规范.md "音视频播放". No library:
// the browser's element plays, these are its keys.
import { Download, LoaderCircle, Maximize, Minimize, Pause, PictureInPicture2, Play, Volume2, VolumeX } from "lucide-react";
import { useCallback, useEffect, useRef, useState, type ComponentProps, type KeyboardEvent, type PointerEvent } from "react";
import { t } from "../i18n";
import { cn, focusRing, Tip, useMedia } from "../ui";
import { alone, askCopy, clock, leave, leftAt, type Now, soundLeft, soundOf, sourceOf, toggle, useNow } from "./playback";

type Media = { url: string; name: string; onLost?: () => void };

/** The element's faults: what this browser cannot play of the file itself (its coding; a video whose
 *  picture it lacks, which it plays as a sound with no fault said) plays its copy instead, from the
 *  same place; failing on that too, it is said. */
function useFault(el: HTMLMediaElement | null, url: string, onLost?: () => void): [boolean, () => void] {
  const [failed, setFailed] = useState(false);
  const lost = useRef(onLost);
  useEffect(() => void (lost.current = onLost));
  useEffect(() => {
    if (!el) return;
    const copied = () => el.getAttribute("src") === url;
    // Whether it was to play: a fault has stopped it by the time it is heard of here.
    let on = !el.paused;
    const played = () => void (on = true);
    const paused = () => void (on &&= !!el.error);
    const copy = () => {
      const at = el.currentTime;
      el.src = url;
      if (at) el.addEventListener("loadedmetadata", () => void (el.currentTime = at), { once: true });
      if (on) void el.play().catch(() => {});
    };
    const fail = () => {
      if (!el.getAttribute("src")) return;
      if (!copied()) return copy();
      setFailed(true);
      lost.current?.();
    };
    const seen = () => el instanceof HTMLVideoElement && !el.videoWidth && !copied() && copy();
    const told = { play: played, pause: paused, error: fail, loadedmetadata: seen };
    for (const [e, f] of Object.entries(told)) el.addEventListener(e, f);
    return () => {
      for (const [e, f] of Object.entries(told)) el.removeEventListener(e, f);
    };
  }, [el, url]);
  return [failed, useCallback(() => setFailed(false), [])];
}

/** A line to move along: at (0 to 1) is asked again at each frame while live, drawn with no render.
 *  set: moved there, done once let go. */
function Line({ at, live, loaded = 0, set, step, label, text, className }: { at: () => number; live: boolean; loaded?: number; set: (v: number, done: boolean) => void; step: number; label: string; text: (v: number) => string; className?: string }) {
  const box = useRef<HTMLDivElement>(null);
  const line = useRef<HTMLDivElement>(null);
  const done = useRef<HTMLDivElement>(null);
  const knob = useRef<HTMLDivElement>(null);
  const held = useRef<number | undefined>(undefined);
  const draw = useCallback(() => {
    const v = held.current ?? at();
    if (done.current) done.current.style.transform = `translateX(${(v - 1) * 100}%)`;
    if (knob.current) knob.current.style.transform = `translateX(${v * 100}%)`;
    const said = text(v);
    if (box.current && box.current.ariaValueText !== said) box.current.ariaValueText = said;
  }, [at, text]);
  useEffect(() => {
    draw();
    if (!live) return;
    let id = requestAnimationFrame(function next() {
      draw();
      id = requestAnimationFrame(next);
    });
    return () => cancelAnimationFrame(id);
  });
  const to = (e: PointerEvent, last: boolean) => {
    const r = line.current!.getBoundingClientRect();
    const v = Math.min(1, Math.max(0, (e.clientX - r.left) / r.width));
    held.current = last ? undefined : v;
    set(v, last);
    draw();
  };
  const key = (e: KeyboardEvent) => {
    const go = { ArrowLeft: -step, ArrowDown: -step, ArrowRight: step, ArrowUp: step, Home: -1, End: 1 }[e.key];
    if (go === undefined) return;
    e.preventDefault();
    e.stopPropagation();
    set(Math.min(1, Math.max(0, at() + go)), true);
    draw();
  };
  const off = !step;
  const v = Math.round(at() * 100);
  return (
    <div
      ref={box}
      role="slider"
      tabIndex={off ? -1 : 0}
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={v}
      aria-valuetext={text(at())}
      aria-disabled={off || undefined}
      onPointerDown={(e) => {
        if (off || e.button) return;
        e.currentTarget.setPointerCapture(e.pointerId);
        to(e, false);
      }}
      onPointerMove={(e) => held.current !== undefined && to(e, false)}
      onPointerUp={(e) => held.current !== undefined && to(e, true)}
      onPointerCancel={() => ((held.current = undefined), set(at(), true), draw())}
      onKeyDown={off ? undefined : key}
      className={cn("group/line relative flex h-5 touch-none items-center rounded-sm outline-none select-none focus-visible:outline-2 focus-visible:outline-ink-3 pointer-coarse:h-7", !off && "cursor-pointer", className)}
    >
      <div ref={line} className={"relative h-1 w-full overflow-hidden rounded-full bg-fill-2"}>
        <div style={{ transform: `translateX(${(loaded - 1) * 100}%)` }} className="absolute inset-0 bg-ink-4/60 transition-transform duration-(--dur-2) ease-(--ease-out)" />
        <div ref={done} className="absolute inset-0 bg-ink-2" />
      </div>
      <div ref={knob} className="pointer-events-none absolute inset-0 flex items-center">
        <span className={cn("-ml-1.5 size-3 rounded-full bg-ink-2 transition-[opacity,scale] duration-(--dur-1) pointer-fine:not-group-hover/line:not-group-focus-visible/line:scale-50 pointer-fine:not-group-hover/line:not-group-focus-visible/line:opacity-0", off && "opacity-0")} />
      </div>
    </div>
  );
}

/** Its place, moved along; at: where a finger holds it, to say the time there. */
function Place({ el, now, hold, className }: { el: HTMLMediaElement; now: Now; hold: (s: number | undefined) => void; className?: string }) {
  const length = now.length;
  const at = useCallback(() => (length ? Math.min(1, el.currentTime / length) : 0), [el, length]);
  return (
    <Line
      at={at}
      live={now.on && !now.wait}
      loaded={length ? Math.min(1, now.loaded / length) : 0}
      step={length ? Math.min(5, length / 10) / length : 0}
      set={(v, done) => {
        hold(done ? undefined : v * length);
        if (done) el.currentTime = v * length;
      }}
      label={t("play.place")}
      text={(v) => `${clock(v * length)} / ${clock(length)}`}
      className={className}
    />
  );
}

/** 1:12 / 4:50. */
function Clock({ el, now, held }: { el: HTMLMediaElement; now: Now; held?: number }) {
  const [at, setAt] = useState(() => Math.floor(el.currentTime));
  useEffect(() => {
    const tell = () => setAt(Math.floor(el.currentTime));
    tell();
    el.addEventListener("timeupdate", tell);
    el.addEventListener("seeking", tell);
    return () => (el.removeEventListener("timeupdate", tell), el.removeEventListener("seeking", tell));
  }, [el]);
  return (
    <span className="whitespace-nowrap tabular-nums">
      {clock(held ?? at)}
      {now.length > 0 && ` / ${clock(now.length)}`}
    </span>
  );
}

const SPEEDS = [1, 1.25, 1.5, 2, 0.75];
/** A small key at a player's foot. */
function Key({ label, className, ...rest }: ComponentProps<"button"> & { label: string }) {
  return (
    <Tip label={label}>
      <button type="button" aria-label={label} className={cn("g-press grid h-7 min-w-7 shrink-0 place-items-center rounded-md px-1 tabular-nums hover:g-picked hover:text-ink pointer-coarse:h-8 pointer-coarse:min-w-8", className)} {...rest} />
    </Tip>
  );
}

function Speed({ el, now }: { el: HTMLMediaElement; now: Now }) {
  const next = SPEEDS[(SPEEDS.indexOf(now.speed) + 1) % SPEEDS.length]!;
  return (
    <Key label={`${t("play.speed")} ${now.speed}×`} onClick={() => (el.defaultPlaybackRate = el.playbackRate = next)}>
      {now.speed}×
    </Key>
  );
}

/** A mouse's: pressed, mute; the line beside it as it is pointed at. A finger has the phone's own keys. */
function Volume({ el, now }: { el: HTMLMediaElement; now: Now }) {
  const at = useCallback(() => (el.muted ? 0 : el.volume), [el]);
  const mute = now.volume === 0;
  return (
    <span {...focusRing} className="group/volume flex items-center pointer-coarse:hidden">
      <span className="flex w-0 items-center overflow-hidden px-0 transition-[width,padding] duration-(--dur-2) ease-(--ease-out) group-data-in/volume:w-16 group-data-in/volume:px-1.5 group-hover/volume:w-16 group-hover/volume:px-1.5">
        <Line at={at} live={false} step={0.1} set={(v) => ((el.muted = false), (el.volume = v))} label={t("play.volume")} text={(v) => `${Math.round(v * 100)}%`} className="w-full" />
      </span>
      <Key label={t(mute ? "play.unmute" : "play.mute")} onClick={() => (mute ? ((el.muted = false), (el.volume ||= 1)) : (el.muted = true))}>
        {mute ? <VolumeX size={15} /> : <Volume2 size={15} />}
      </Key>
    </span>
  );
}

/** Play and pause in one place; around it, while there is nothing to play yet, a ring that turns. */
function PlayKey({ now, size, className, ...rest }: { now: Now; size: number } & ComponentProps<"button">) {
  return (
    <button type="button" aria-label={t(now.on ? "play.pause" : "play.play")} aria-busy={now.wait || undefined} className={cn("g-press grid shrink-0 place-items-center rounded-full", className)} {...rest}>
      <span className="g-swap place-items-center" data-on={now.on ? "" : undefined}>
        <Play size={size} fill="currentColor" className="translate-x-[6%]" />
        <Pause size={size} fill="currentColor" strokeWidth={0} className="g-swap-on" />
      </span>
      <LoaderCircle aria-hidden strokeWidth={1.25} className={cn("absolute inset-0 size-full opacity-0 transition-opacity duration-(--dur-2)", now.wait && "animate-spin opacity-100 delay-150")} />
    </button>
  );
}

/** What a wait is at: how much of it is here. */
const loading = (now: Now) => `${t("msg.loading")}${now.here ? ` ${now.here}%` : ""}`;

/** A sound: detail (its size) and href (the file, to download) in a message; in a window its name and
 *  download key are in the window's head, bare here, and it stops as the window shuts. */
export function Sound({ url, name, detail, href, onLost }: Media & { detail?: string; href?: string }) {
  const bare = href === undefined;
  const [el] = useState(() => soundOf(url, name));
  const now = useNow(el);
  const [failed, again] = useFault(el, url, onLost);
  const [held, hold] = useState<number>();
  const ready = useCallback(() => {
    if (!el.getAttribute("src")) el.src = sourceOf(el, url, name);
  }, [el, url, name]);
  useEffect(() => {
    const stop = askCopy(url, ready);
    return () => (stop(), soundLeft(url, bare));
  }, [url, ready, bare]);
  const press = () => {
    again();
    ready();
    if (failed) el.load();
    toggle(el);
  };
  return (
    <div role="group" aria-label={name} data-nopick="" className={cn("flex w-full items-center gap-2.5 rounded-lg py-2 pl-2.5 shadow-[0_0_0_0.5px_var(--edge)]", bare ? "max-w-md pr-3" : "max-w-85 pr-1.5")}>
      <PlayKey now={now} size={17} onClick={press} className="relative size-10 bg-fill text-ink hover:bg-fill-2" />
      <div className="min-w-0 flex-1">
        {!bare && <div className="truncate text-sm">{name}</div>}
        <Place el={el} now={now} hold={hold} />
        <div className="-mr-1 flex h-7 items-center gap-0.5 text-xs text-ink-3 pointer-coarse:h-8">
          <Clock el={el} now={now} held={held} />
          <span role="status" className="min-w-0 flex-1 truncate px-1 text-right tabular-nums">
            {failed ? t("play.failed") : now.wait ? loading(now) : detail}
          </span>
          <Speed el={el} now={now} />
          <Volume el={el} now={now} />
        </div>
      </div>
      {!bare && (
        <Tip label={t("msg.download")}>
          <a href={href} download={name} aria-label={t("msg.download")} className="g-press grid size-8 shrink-0 place-items-center rounded-md text-ink-2 hover:g-picked hover:text-ink pointer-coarse:size-10">
            <Download size={16} />
          </a>
        </Tip>
      )}
    </div>
  );
}

/** How long a video's keys stay with nothing moving over it. */
const STAY = 2500;
type Old = HTMLVideoElement & { webkitSupportsFullscreen?: boolean; webkitEnterFullscreen?: () => void };

/** A video, its keys over its foot: there while it stands still or something moves over it. w, h: its
 *  own size, if known: its place is kept. fit: as high as a window lets it. */
export function Video({ url, name, poster, w, h, fit, onLost }: Media & { poster?: string; w?: number; h?: number; fit?: boolean }) {
  const box = useRef<HTMLDivElement>(null);
  const [el, setEl] = useState<HTMLVideoElement | null>(null);
  const now = useNow(el);
  const [failed, again] = useFault(el, url, onLost);
  const [held, hold] = useState<number>();
  const [near, setNear] = useState(false);
  const [full, setFull] = useState(false);
  const coarse = useMedia("(pointer: coarse)");
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

  const ready = useCallback(() => {
    if (el && !el.getAttribute("src")) el.src = sourceOf(el, url, name);
  }, [el, url, name]);
  useEffect(() => {
    if (!el) return;
    const stop = askCopy(url, ready);
    const off = alone(el, name);
    // Come back to: where it was left.
    const back = () => leftAt(url) && !el.currentTime && (el.currentTime = leftAt(url));
    el.addEventListener("loadedmetadata", back);
    return () => {
      stop();
      off();
      el.removeEventListener("loadedmetadata", back);
      leave(url, el.ended ? 0 : el.currentTime);
    };
  }, [el, url, name, ready]);
  useEffect(() => {
    const tell = () => setFull(!!box.current && document.fullscreenElement === box.current);
    document.addEventListener("fullscreenchange", tell);
    return () => (document.removeEventListener("fullscreenchange", tell), clearTimeout(timer.current));
  }, []);

  const stir = (on = true) => {
    clearTimeout(timer.current);
    setNear(on);
    if (on) timer.current = setTimeout(() => setNear(false), STAY);
  };
  const press = () => {
    if (!el) return;
    again();
    ready();
    if (failed) el.load();
    toggle(el);
    stir();
  };
  const canFull = document.fullscreenEnabled || !!(el as Old | null)?.webkitSupportsFullscreen;
  const fill = () => {
    if (document.fullscreenElement) void document.exitFullscreen();
    else if (document.fullscreenEnabled) void box.current?.requestFullscreen();
    else (el as Old).webkitEnterFullscreen?.(); // an iPhone: its own
  };
  const key = (e: KeyboardEvent) => {
    if (!el || e.metaKey || e.ctrlKey || e.altKey) return;
    const on = (e.target as HTMLElement).closest("button");
    const k = e.key.toLowerCase();
    if (k === " " ? on : !["k", "f", "m", "arrowleft", "arrowright"].includes(k)) return void (k === " " && e.stopPropagation());
    e.preventDefault();
    e.stopPropagation();
    if (k === " " || k === "k") press();
    else if (k === "f") canFull && fill();
    else if (k === "m") el.muted = !el.muted;
    else el.currentTime = Math.min(now.length, Math.max(0, el.currentTime + (k === "arrowleft" ? -5 : 5)));
    stir();
  };
  const shown = now.begun && (!now.on || now.wait || near || held !== undefined);
  // The large key: to begin, and a finger's while the keys are there.
  const large = !now.on || now.wait || (coarse && shown);
  // In a window its own shape, known as it loads; in a message its place is kept.
  const ratio = w && h ? w / h : (fit && el?.videoWidth && el.videoWidth / el.videoHeight) || 16 / 9;
  const over = "glass thick text-ink transition-opacity duration-(--dur-2)";
  return (
    <div
      ref={box}
      role="group"
      aria-label={name}
      data-nopick=""
      tabIndex={-1}
      onKeyDown={key}
      onPointerMove={(e) => e.pointerType !== "touch" && stir()}
      onPointerLeave={(e) => e.pointerType !== "touch" && held === undefined && stir(false)}
      className={cn("group/video relative overflow-hidden outline-none", full ? "bg-[black]" : "bg-fill", fit ? "rounded-lg" : "w-full", full && !shown && "cursor-none")}
      style={fit && !full ? { width: `min(100%, 960px, ${76 * ratio}vh)` } : undefined}
    >
      <video
        ref={setEl}
        playsInline
        preload={poster ? "none" : "metadata"}
        poster={poster}
        onClick={() => (coarse && now.begun && now.on ? stir(!shown) : press())}
        style={full ? undefined : { aspectRatio: ratio }}
        className={cn("block w-full", full && "h-full object-contain")}
        aria-label={name}
      />
      {el && (
        <>
          <PlayKey now={now} size={24} onClick={press} inert={!large} className={cn("absolute top-1/2 left-1/2 size-14 -translate-1/2", over, !large && "opacity-0")} />
          {(failed || now.wait) && (
            <span role="status" className={cn("absolute top-[calc(50%+36px)] left-1/2 -translate-x-1/2 rounded-md px-1.5 py-0.5 text-xs whitespace-nowrap tabular-nums", over)}>
              {failed ? t("play.failed") : loading(now)}
            </span>
          )}
          <div inert={!shown} className={cn("@container absolute inset-x-2 bottom-2 mx-auto flex h-9 max-w-160 items-center gap-1 rounded-lg px-1.5 text-xs text-ink-2 pointer-coarse:h-10", over, !shown && "opacity-0", full && "bottom-[max(16px,env(safe-area-inset-bottom))]")}>
            <PlayKey now={now} size={15} onClick={press} className="size-7 hover:g-picked pointer-coarse:size-8 [&>.lucide-loader-circle]:hidden" />
            <Clock el={el} now={now} held={held} />
            <Place el={el} now={now} hold={hold} className="mx-2 min-w-0 flex-1" />
            <Speed el={el} now={now} />
            <Volume el={el} now={now} />
            {document.pictureInPictureEnabled && (
              <Key label={t("play.pip")} onClick={() => void (document.pictureInPictureElement ? document.exitPictureInPicture() : el.requestPictureInPicture()).catch(() => {})} className="@max-[20rem]:hidden">
                <PictureInPicture2 size={15} />
              </Key>
            )}
            {canFull && (
              <Key label={t(full ? "play.small" : "play.full")} onClick={fill}>
                {full ? <Minimize size={15} /> : <Maximize size={15} />}
              </Key>
            )}
          </div>
        </>
      )}
    </div>
  );
}
