// The settings route stays "roles". Each editor targets a library and card ID.
import { useSyncExternalStore } from "react";
import { openSettings } from "./route";

let at = "";
const subs = new Set<() => void>();
const opens = new Set<() => void>();
const tell = () => subs.forEach((f) => f());

/** Jump to the library, optionally straight to a card. */
export function openRoles(to = "") {
  if (at !== to) {
    at = to;
    tell();
  }
  opens.forEach((f) => f());
  openSettings("roles");
}

/** "" opens the libraries. Otherwise use "templates:<id>" or "appearances:<id>". */
export function showRole(to: string) {
  if (at === to) return;
  at = to;
  tell();
}

/** Notifies an already-mounted SettingsWindow to switch its active tab to "roles". */
export const onRolesOpen = (f: () => void) => (opens.add(f), () => void opens.delete(f));
const sub = (f: () => void) => (subs.add(f), () => void subs.delete(f));
export const useRoleShown = () => useSyncExternalStore(sub, () => at);
export const roleShown = () => at;
