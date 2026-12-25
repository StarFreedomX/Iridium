// Appearance packs (docs/packs.md): the packs of this Iridium and who has which on are carried
// (the state "packs"; those of linked Iridiums' people too, "<node>/<id>"); here, what each place is drawn with. A place takes the first pack that has
// something for it, the topmost first; its picture and its colour each their own. Others' packs
// are seen on them (frame, bubble, brow), the rest is one's own screen's. A place turned off on this
// device is drawn as without packs, others' too.
//
// Every picture is a background of a class in packs.css, its light and dark addresses both given and
// the one the theme draws fetched alone: turning the theme over draws nothing again. Kept for good
// under its version, as a face is. Still: nothing here runs per frame but what falls (transforms).
import { memo, useEffect, type CSSProperties, type ReactNode } from "react";
import type { Color, Pack, Packs } from "./api/types.gen";
import { useMe } from "./data";
import { deviceSetting } from "./devicesetting";
import { useCarried } from "./store";
import { overTint } from "./tint";
import { around, cn } from "./ui";
import "./packs.css";

/** The places, as a pack's slots name them (internal/packs). */
export const PLACES = ["frame", "bubble", "brow", "channel", "side", "settings", "trim", "fall", "accent"] as const;
export type Place = (typeof PLACES)[number];

/** A picture by theme: its address in each. */
type Img = { day: string; night: string };
type Look = { img?: Img; color?: string; right?: Img; up?: boolean };

/** The names each place's picture may have, the first found drawn. */
const FROM: Record<Exclude<Place, "accent">, string[]> = {
  frame: ["frame"],
  bubble: ["bubble", "mini"],
  brow: ["brow", "scene"],
  channel: ["channel", "scene"],
  side: ["side", "scene"],
  settings: ["settings", "brow", "scene"],
  trim: ["left"],
  fall: ["fall", "mini"],
};

export const fileURL = (p: Pack, file: string) => `/v1/internal/packs/${p.id}/${p.files[file]}`;
function img(p: Pack, file: string): Img | undefined {
  if (!p.files) return;
  const day = p.files[file] ? file : p.files[`${file}-dark`] ? `${file}-dark` : "";
  if (!day) return;
  return { day: fileURL(p, day), night: fileURL(p, p.files[`${file}-dark`] ? `${file}-dark` : day) };
}
const imgOf = (p: Pack, files: string[]) => {
  for (const f of files) {
    const i = img(p, f);
    if (i) return i;
  }
  return undefined;
};

/** What packs (the topmost first) give place; undefined: nothing. */
export function lookOf(packs: readonly Pack[], place: Place): Look | undefined {
  const color = packs.find((p) => p.colors?.[place])?.colors?.[place];
  if (place === "accent") return color ? { color } : undefined;
  for (const p of packs) {
    const i = imgOf(p, FROM[place]);
    // The composer's two sides are of one pack: one it has not stays bare.
    const right = place === "trim" ? img(p, "right") : undefined;
    if (i || right) return { ...(i && { img: i }), ...(right && { right }), ...(color && { color }), ...(place === "fall" && p.drift === "up" && { up: true }) };
  }
  return color ? { color } : undefined;
}

// Worked out once for each state that comes and each one drawn: a list of faces asks at every draw.
const looks = new WeakMap<Packs, Map<string, Look | undefined>>();
function lookFor(s: Packs, who: string, place: Place): Look | undefined {
  const worn = s?.worn?.[who];
  if (!Array.isArray(worn) || !worn.length) return;
  let at = looks.get(s);
  if (!at) looks.set(s, (at = new Map()));
  const key = `${place} ${who}`;
  if (!at.has(key)) {
    const all = [...(Array.isArray(s.packs) ? s.packs : []), ...(Array.isArray(s.far) ? s.far : [])];
    at.set(key, lookOf(worn.flatMap((id) => all.find((p) => p.id === id) ?? []), place));
  }
  return at.get(key);
}

/** The places off on this device, by spaces. */
const off = deviceSetting<string>("packs:off", (v) => v ?? "", "");
const isOff = (all: string, p: Place) => all.split(" ").includes(p);
export const usePlacesOff = () => {
  const all = off.use();
  return (p: Place) => isOff(all, p);
};
export const setPlace = (p: Place, on: boolean) => off.set([...off.now().split(" ").filter((x) => x && x !== p), ...(on ? [] : [p])].join(" "));

/** What who (a person's or an agent's ID) has at place; none for one of no packs, or it off here. */
export function useLook(who: string | undefined, place: Place): Look | undefined {
  const s = useCarried<Packs>("packs");
  const all = off.use();
  return s && who && !isOff(all, place) ? lookFor(s, who, place) : undefined;
}
/** One's own, on one's own screen: this Iridium's, whichever server's settings are open. */
export function useMyLook(place: Place): Look | undefined {
  const s = useCarried<Packs>("packs", true);
  const all = off.use();
  const me = useMe().data?.id;
  return s && me && !isOff(all, place) ? lookFor(s, me, place) : undefined;
}

type Vars = CSSProperties & Record<`--${string}`, string>;
const art = (l?: Look, i = l?.img): Vars => ({ ...(i && { "--pack-day": `url("${i.day}")`, "--pack-night": `url("${i.night}")` }), ...(l?.color && { "--pack-c": l.color }) });

/** Faces smaller than this have no frame: it could not be made out. */
const FRAMED = 24;
/** The frame round who's face of size across, over it; its parent is positioned and as large as the face. */
export function PackFrame({ who, size }: { who?: string; size: number }) {
  const l = useLook(size >= FRAMED ? who : undefined, "frame");
  return l?.img ? <span aria-hidden className="pack-art pack-frame" style={art(l)} /> : null;
}

around.Face = PackFrame;

/** who's bubble: its ground's colour, over the grey, and a sticker at its corner away from the face
 *  (still: none while a mark is there). Its parent is positioned; className: the ground's corners. */
export function PackBubble({ who, left, still, className }: { who?: string; left?: boolean; still?: boolean; className?: string }) {
  const l = useLook(who, "bubble");
  if (!l) return null;
  return (
    <>
      {l.color && <span aria-hidden className={cn("pack-bubble absolute inset-0", className)} style={art({ color: l.color })} />}
      {l.img && !still && <span aria-hidden data-left={left || undefined} className="pack-art pack-sticker" style={art({ img: l.img })} />}
    </>
  );
}

/** The colour of a part of the page, on it: its own ground, and what fades out over it (--ground,
 *  packs.css). on: whether it has a ground at all. */
export function useGround(at: "channel" | "side" | "settings", on = true): { className?: string; style?: CSSProperties } {
  const color = useMyLook(at)?.color;
  return on && color ? { className: "pack-ground", style: art({ color }) } : {};
}

/** The scene behind a part of the page: under all in its parent, which is positioned and isolated
 *  (isolate). */
export function PackScene({ at, look }: { at: "brow" | "channel" | "side" | "settings"; look?: Look }) {
  return look?.img ? <span aria-hidden data-at={at} className="pack-art pack-scene" style={art({ img: look.img })} /> : null;
}
export const MyScene = memo(function MyScene({ at }: { at: "channel" | "side" | "settings" }) {
  return <PackScene at={at} look={useMyLook(at)} />;
});

/** A pack in a list: its first picture, on its colour. */
export function PackThumb({ pack }: { pack: Pack }) {
  const looks = (["frame", "brow", "channel", "side", "settings", "fall", "trim", "bubble", "accent"] as const).flatMap((x) => lookOf([pack], x) ?? []);
  const color = looks.find((l) => l.color)?.color;
  const i = looks.find((l) => l.img)?.img;
  return (
    <span aria-hidden className="g-disc relative isolate size-9 overflow-hidden rounded-md">
      {color && <span className="pack-bubble absolute inset-0" style={art({ color })} />}
      {i && <span className="pack-art pack-thumb" style={art({ img: i })} />}
    </span>
  );
}

const FALLING = 12;
/** Where each falls, how large, how long and from when: the same each time, so nothing is redrawn. */
const FALLS = Array.from({ length: FALLING }, (_, i) => {
  const r = (n: number) => ((Math.sin((i + 1) * n) * 43758.5453) % 1 + 1) % 1;
  const long = 7 + r(3.1) * 6;
  return { w: 9 + r(12.9) * 8, x: r(78.2) * 96, long, from: -r(37.7) * long, dx: r(5.3) * 70 - 20, turn: r(9.7) * 300 };
});

/** The composer's trim and what falls over it; instead: what is there where no pack has either. */
export function PackComposer({ children }: { children: ReactNode }) {
  const trim = useMyLook("trim");
  const fall = useMyLook("fall");
  if (!trim && !fall) return <>{children}</>;
  return (
    <>
      {fall?.img && (
        <span aria-hidden data-up={fall.up || undefined} className="pack-sky">
          {FALLS.map((f, i) => (
            <i key={i} className="pack-art" style={{ ...art({ img: fall.img! }), width: f.w, height: f.w, left: `${f.x}%`, animationDuration: `${f.long}s`, animationDelay: `${f.from}s`, "--pack-x": `${f.dx}px`, "--pack-r": `${fall.up ? 0 : f.turn}deg` } as Vars} />
          ))}
        </span>
      )}
      {trim?.img && <span aria-hidden className="pack-art pack-trim" style={art(trim)} />}
      {trim?.right && <span aria-hidden data-right="" className="pack-art pack-trim" style={art(trim, trim.right)} />}
    </>
  );
}

/** One's packs' colour in place of 颜色 (tint.ts), as long as this is mounted. */
export function PackAccent() {
  const c = useMyLook("accent")?.color;
  useEffect(() => {
    overTint(c as Color | undefined);
    return () => overTint();
  }, [c]);
  return null;
}
