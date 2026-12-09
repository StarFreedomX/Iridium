// A place (a folder at this machine or at another, docs/plan.md "@"): pressed where it is named (a
// card in a chat, the chat's 在哪干活), it is shown in the list: its group opened and scrolled to, as
// a listed group holds it (sidebar.tsx); else the file browser opens there (app.tsx), 在此新建 in it. Nothing is kept.

/** machine: its ID, none for this machine; path: '/'-separated, as the page writes paths. */
export type Place = { machine?: string; path: string };
/** A place the file browser opens at. within: the folder it does not leave (a group's, for a
 *  subfolder made in it), its computer kept; workspace: the group a channel made there goes in. */
export type BrowseAt = Place & { within?: string; workspace?: number };

const opens = new Set<(p: Place) => void>();
const creates = new Set<(p: BrowseAt) => void>();

/** The place shown in the list, or the "+" opened there when no listed group holds it. */
export function openPlace(p: Place): void {
  if (opens.size) opens.forEach((f) => f(p));
  else createAt(p);
}

/** The top "+" opened at the place's machine, in its folder (the file browser; within, kept in it). */
export function createAt(p: BrowseAt): void {
  creates.forEach((f) => f(p));
}

/** The list's: shows a place (openPlace). Returns what stops it. */
export function onOpenPlace(fn: (p: Place) => void): () => void {
  opens.add(fn);
  return () => void opens.delete(fn);
}

/** The top "+"'s: opens at a place (createAt). Returns what stops it. */
export function onCreateAt(fn: (p: BrowseAt) => void): () => void {
  creates.add(fn);
  return () => void creates.delete(fn);
}

// ---- writing a place: "<computer>@<node>:<path>", a computer here "<computer>:", this node's
// host "@:" (internal/place, the same cases) ----

/** This node's host, written alone. */
export const HERE = "@";

/** The host's reserved names (internal/place HostNames): the old form ("host:"), no place now. */
export const HOST_NAMES = ["host", "主机", "本机", "local", "Iridium"];
export const isHostName = (name: string) => HOST_NAMES.some((h) => h.toLowerCase() === name.trim().toLowerCase());

/** s begins with a Windows drive: a single ASCII letter, a colon, then a slash, a backslash or
 *  nothing (C:\x, c:/x, C:); "m:C:/x" is a place at m. */
export const isDrive = (s: string) => /^[A-Za-z]:([/\\]|$)/.test(s);

/** s cut at its first colon into an app's name and the path there; none if it has no prefix: no
 *  colon, nothing before it, a single ASCII letter (a Windows drive), a slash, backslash or leading ~. */
export function splitPlace(s: string): { name: string; path: string } | null {
  const i = s.indexOf(":");
  if (i <= 0) return null;
  const name = s.slice(0, i);
  if (isDrive(s) || /[/\\]/.test(name) || name.startsWith("~")) return null;
  return { name, path: s.slice(i + 1) };
}

/** s resolved: its prefix by lookup (the prefix whole, "pc", "pc@otae", "@otae", to an app's ID),
 *  "@" the host; no prefix, self (the caller's own: none for the host). null: the prefix names no
 *  app, or is the old form of the host ("host:"). */
export function parsePlace(s: string, self: string | undefined, lookup: (name: string) => string | undefined): Place | null {
  const cut = splitPlace(s);
  if (!cut) return self ? { machine: self, path: s } : { path: s };
  if (cut.name.trim() === HERE) return { path: cut.path };
  if (isHostName(cut.name)) return null;
  const id = lookup(cut.name);
  return id === undefined ? null : { machine: id, path: cut.path };
}

/** p written out, always prefixed: its app's name as written ("pc", "pc@otae", "@otae"; its ID if
 *  none), or the host's (host: "@<this node's name>", else "@"). */
export function formatPlace(p: Place, nameOf: (id: string) => string | undefined, host = HERE): string {
  if (!p.machine) return `${host}:${p.path}`;
  return `${nameOf(p.machine) || p.machine}:${p.path}`;
}

/** A path at computer (its ID; none: this node's) as an argument is written: "<ID>:<path>" at a
 *  computer (the server takes an ID as it takes a name), the path alone here (docs/node.md "名字"). */
export const placeArg = (computer: string | undefined, path: string) => (computer ? `${computer}:${path}` : path);

/** A path an answer wrote as a place ("<name>:<path>" at a computer), the path there alone. */
export const placePath = (path: string) => splitPlace(path)?.path ?? path;

/** p as stored (a group's path): "<app ID>:<path with />", the host's its path alone. */
export const placeKey = (p: Place) => (p.machine ? `${p.machine}:${p.path.replaceAll("\\", "/")}` : p.path);

/** The place stored as k. A Windows path here (C:/x) is a path: a drive's letter is no app's ID. */
export function placeFromKey(k: string): Place {
  if (k.startsWith("/") || k.startsWith("~") || isDrive(k)) return { path: k };
  const i = k.indexOf(":");
  return i > 0 ? { machine: k.slice(0, i), path: k.slice(i + 1) } : { path: k };
}
