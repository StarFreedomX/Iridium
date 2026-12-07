// The roles' page (roleboard.tsx; kumo, 2026-12-08: the role cards out of the settings, a large
// page of their own): whether it is open, and what it shows: "" the cards, a role's id that role
// whole to edit, "new:<agent>" a new one of that kind. Only this is in the page's first load (the
// route reaches it: openSettings("roles")); the page's code comes once idle or as a key to it is
// pointed at (roles.tsx rolesBoardAhead).
import { useSyncExternalStore } from "react";

let open = false;
let at = "";
const subs = new Set<() => void>();
const tell = () => subs.forEach((f) => f());

/** The page opened at a role (its id), a new one of a kind ("new:<agent>"), or the cards (none). */
export function openRoles(to = "") {
  if (open && at === to) return;
  open = true;
  at = to;
  tell();
}
export function closeRoles() {
  if (!open) return;
  open = false;
  tell();
}
/** What the open page shows: "" the cards; a role's id; "new:<agent>". Kept as it shuts, so it
 *  does not change while it goes. */
export function showRole(to: string) {
  if (at === to) return;
  at = to;
  tell();
}
const sub = (f: () => void) => (subs.add(f), () => void subs.delete(f));
export const useRolesOpen = () => useSyncExternalStore(sub, () => open);
export const useRoleShown = () => useSyncExternalStore(sub, () => at);
export const roleShown = () => at;
