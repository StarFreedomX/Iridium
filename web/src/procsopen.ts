// Open/close, focus, and drag state for the global Managed Processes floating panel (procs.tsx).
import { queryOptions } from "@tanstack/react-query";
import { useSyncExternalStore } from "react";
import { api, queryClient } from "./api/client";
import { PROC_DROP } from "./chat/refs";

export type DraggedProc = { id: string; name: string };

let opened = false;
let focusID: string | null = null;
let dragging: DraggedProc | null = null;

const subs = new Set<() => void>();
const dragSubs = new Set<() => void>();
const notify = () => subs.forEach((f) => f());
const notifyDrag = () => dragSubs.forEach((f) => f());

export const procsQ = queryOptions({
  queryKey: ["procs"],
  queryFn: () => api.procs(true),
  staleTime: 5000,
});

export const loadProcsWindow = () => import("./procs");

let warmPart: (() => Promise<unknown>) | null = null;
/** Register the synchronous part() loader from app.tsx so procsAhead() warms it directly. */
export function registerProcsLoader(load: () => Promise<unknown>) {
  warmPart = load;
}

export function procsAhead() {
  void (warmPart ? warmPart() : loadProcsWindow()).catch(() => {});
  void queryClient.prefetchQuery(procsQ).catch(() => {});
}

export function openProcs() {
  procsAhead();
  if (!opened) {
    opened = true;
    notify();
  }
}

/** Open Managed Processes directly to a specific container's workbench (e.g. clicking an ir:proc/<id> link). */
export function openProc(id: string) {
  procsAhead();
  focusID = id;
  opened = true;
  notify();
}

export function consumeProcFocus(): string | null {
  const cur = focusID;
  if (cur !== null) {
    focusID = null;
    notify();
  }
  return cur;
}

export function closeProcs() {
  if (opened || focusID !== null) {
    opened = false;
    focusID = null;
    notify();
  }
}

export function toggleProcs() {
  if (opened) closeProcs();
  else openProcs();
}

export const useProcsOpen = () =>
  useSyncExternalStore(
    (f) => (subs.add(f), () => void subs.delete(f)),
    () => opened,
    () => false,
  );

export const useProcFocus = () =>
  useSyncExternalStore(
    (f) => (subs.add(f), () => void subs.delete(f)),
    () => focusID,
    () => null,
  );

export function setProcDragging(p: DraggedProc | null) {
  if (dragging?.id === p?.id && dragging?.name === p?.name) return;
  dragging = p;
  notifyDrag();
}

export const useProcDragging = () =>
  useSyncExternalStore(
    (f) => (dragSubs.add(f), () => void dragSubs.delete(f)),
    () => dragging,
    () => null,
  );

/** Hand a managed process to the currently visible chat pane (same path as drag-and-drop). */
export function handProcToChat(p: DraggedProc): boolean {
  const el = document.querySelector("[data-chat-pane]");
  if (!el) return false;
  const ev = new CustomEvent<DraggedProc>(PROC_DROP, { detail: p, bubbles: true, cancelable: true });
  el.dispatchEvent(ev);
  return ev.defaultPrevented;
}
