// What is under a finger moves with it, a frame at a time: what else draws by itself (the home's planet
// and stage, the drifting colour) stands still meanwhile, and the phone's frames are the sheet's.
import { useSyncExternalStore } from "react";
import { motion } from "./motion";

let held = false;
let timer: ReturnType<typeof setTimeout> | undefined;
const subs = new Set<() => void>();
const set = (on: boolean) => {
  if (held === on) return;
  held = on;
  subs.forEach((f) => f());
};

/** A sheet or a window taken in hand (true), or let go: it glides to its place yet. */
export function inHand(on: boolean) {
  clearTimeout(timer);
  if (on) set(true);
  else timer = setTimeout(() => set(false), motion.dur(3) + 60);
}
export const isInHand = () => held;
export const useInHand = () => useSyncExternalStore((f) => (subs.add(f), () => void subs.delete(f)), isInHand, () => false);
