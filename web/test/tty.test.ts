// The terminal an ir sh step names, how a terminal stands in a word, the window's row of tabs (tty/open.ts).
import { expect, test, vi } from "vitest";
import { api } from "../src/api/client";
import type { App, Me, Term } from "../src/api/types.gen";
import { dropTab, hideTerm, mayShell, openTermAt, pickTerm, termNamed, termState } from "../src/tty/open";

test("an ir sh step names the terminal it reads, types into, or left running", () => {
  expect(termNamed("ir sh t-3f9a")).toBe("t-3f9a");
  expect(termNamed("cd x && ir sh t-00ff -- yes")).toBe("t-00ff");
  expect(termNamed("ir sh mac -- npm init", "name: \n[still running: t-12ab. `ir sh t-12ab` reads its screen]")).toBe("t-12ab");
  expect(termNamed("ir sh mac -- ls", "a\nb")).toBeUndefined();
  expect(termNamed("ir sh t-xyz1")).toBeUndefined();
  expect(termNamed("echo t-3f9a")).toBeUndefined();
});

test("how a terminal stands", () => {
  const x = { id: "t-1", cols: 80, rows: 24, started: 1 };
  expect(termState(x)).toBe("Running");
  expect(termState({ ...x, ended: 2, exit: 0 })).toBe("Exit 0");
  expect(termState({ ...x, ended: 2, signal: "HUP" })).toBe("Ended (HUP)");
  expect(termState({ ...x, ended: 2 })).toBe("Ended");
});

test("who may open a shell where", () => {
  const me = (m: Partial<Me>) => m as Me;
  const pc = (os: string, more: Partial<App> = {}) => ({ id: "pc", name: "pc", online: true, owner: { id: "kumo" }, computer: { os, shell: true }, ...more }) as unknown as App;
  const host = { id: "local", name: "Iridium", host: true, online: true, computer: { os: "linux" } } as unknown as App;
  // Iridium's own: as the server says (Me.shell), whatever else me is.
  expect(mayShell(host, me({ local: true, login: "o1", shell: true }))).toBe(true);
  expect(mayShell(host, me({ web: true, login: "kumo", shell: true }))).toBe(true);
  expect(mayShell(host, me({ web: true, login: "kumo" }))).toBe(false);
  expect(mayShell(host, me({ web: true, login: "g", guest: true }))).toBe(false);
  expect(mayShell(host, undefined)).toBe(false);
  // Another computer: its owner, connected, command lines on, not Windows.
  expect(mayShell(pc("darwin"), me({ web: true, login: "kumo" }))).toBe(true);
  expect(mayShell(pc("darwin"), me({ web: true, login: "other" }))).toBe(false);
  expect(mayShell(pc("darwin", { online: false }), me({ web: true, login: "kumo" }))).toBe(false);
  expect(mayShell(pc("windows"), me({ web: true, login: "kumo" }))).toBe(false);
  expect(mayShell(pc("linux", { computer: { os: "linux", shell: false } } as Partial<App>), me({ web: true, login: "kumo" }))).toBe(false);
});

test("a tab taken out of the window's row comes back as its terminal is shown", () => {
  const out = () => JSON.parse(localStorage.getItem("tty:out") ?? "[]") as string[];
  dropTab("t-aa01");
  dropTab("t-aa02");
  expect(out()).toEqual(["t-aa01", "t-aa02"]);
  pickTerm("t-aa01");
  expect(out()).toEqual(["t-aa02"]);
  pickTerm("t-aa02");
  expect(localStorage.getItem("tty:out")).toBeNull();
  hideTerm();
});

test("the home's terminal key goes to the latest shell running here, a new one only with none", async () => {
  const made = vi.spyOn(api, "termNew").mockResolvedValue({ id: "t-0009", cols: 100, rows: 30, started: 9 });
  const at = (list: Term[]) => vi.spyOn(api, "terms").mockResolvedValue(list);
  at([
    { id: "t-0001", cols: 80, rows: 24, started: 1 },
    { id: "t-0002", cols: 80, rows: 24, started: 2 },
    { id: "t-0003", cols: 80, rows: 24, started: 3, line: "ls" },
    { id: "t-0004", cols: 80, rows: 24, started: 4, computer: "pc" },
    { id: "t-0005", cols: 80, rows: 24, started: 5, ended: 6 },
  ]);
  await openTermAt("");
  expect(made).not.toHaveBeenCalled();
  at([{ id: "t-0005", cols: 80, rows: 24, started: 5, ended: 6 }]);
  await openTermAt("");
  expect(made).toHaveBeenCalledTimes(1);
  hideTerm();
  vi.restoreAllMocks();
});
