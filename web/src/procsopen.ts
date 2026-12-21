// Open/close state and ahead-of-time prefetching for the global Managed Processes window (procs.tsx).
import { queryOptions } from "@tanstack/react-query";
import { useSyncExternalStore } from "react";
import { api, queryClient } from "./api/client";

let opened = false;
const subs = new Set<() => void>();
const notify = () => subs.forEach((f) => f());

export const procsQ = queryOptions({
  queryKey: ["procs"],
  queryFn: () => api.procs(true),
  staleTime: 1500,
});

export const loadProcsWindow = () => import("./procs");

export function procsAhead() {
  void loadProcsWindow().catch(() => {});
  void queryClient.prefetchQuery(procsQ).catch(() => {});
}

export function openProcs() {
  procsAhead();
  if (!opened) {
    opened = true;
    notify();
  }
}

export function closeProcs() {
  if (opened) {
    opened = false;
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
