// The faces' shape (kumo, 2026-12-08): in 外观, 频道头像 and 用户头像, each 圆形 or 方形 (a
// rounded square), kept on this device as the other looks are, round unless chosen. Put on the
// root as data-face-channel / data-face-user (styles.css --face-c, --face-u), read by every face
// through rounded-face; nothing is drawn anew as it turns over, the faces glide to the new shape.
import { useSyncExternalStore } from "react";
import { keep, kept } from "./ui";

export type FaceClass = "user" | "channel";
export type FaceShape = "round" | "square";
export const FACE_CLASSES: FaceClass[] = ["channel", "user"];

const key = (c: FaceClass) => `face-shape:${c}`;
const subs = new Set<() => void>();
const attr = (c: FaceClass) => (c === "user" ? "faceUser" : "faceChannel");

/** A class's shape, as kept here. */
export const faceShape = (c: FaceClass): FaceShape => (kept(key(c)) === "square" ? "square" : "round");

const show = (c: FaceClass, s: FaceShape) => {
  const d = document.documentElement.dataset;
  if (s === "square") d[attr(c)] = "square";
  else delete d[attr(c)];
};

let moving: ReturnType<typeof setTimeout> | undefined;
/** Sets a class's shape and keeps it (round: nothing kept); the faces glide to it. */
export function setFaceShape(c: FaceClass, s: FaceShape) {
  if (faceShape(c) === s) return;
  keep(key(c), s === "square" ? s : null);
  const root = document.documentElement;
  root.dataset.faceMoving = "";
  clearTimeout(moving);
  moving = setTimeout(() => delete root.dataset.faceMoving, 300);
  show(c, s);
  for (const f of subs) f();
}

/** A class's shape, as the settings show it. */
export const useFaceShape = (c: FaceClass) =>
  useSyncExternalStore(
    (f) => (subs.add(f), () => subs.delete(f)),
    () => faceShape(c),
    () => "round" as FaceShape,
  );

/** The root as kept, at the page's start. */
export const restoreFaceShapes = () => FACE_CLASSES.forEach((c) => show(c, faceShape(c)));
