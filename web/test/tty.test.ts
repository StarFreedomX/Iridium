// The terminal an ir sh step names, how a terminal stands in a word, the window's row of tabs (tty/open.ts).
import { expect, test, vi } from "vitest";
import { api } from "../src/api/client";
import type { App, Me, Term } from "../src/api/types.gen";
import { closeTab, hideTerm, isTab, mayShell, openTermAt, pickTerm, showTerm, tabFrom, termNamed, termState } from "../src/tty/open";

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

test("the window's tabs: the pinned, and an agent's other terminal only as it was opened on", async () => {
  const list: Term[] = [
    { id: "t-aa01", cols: 80, rows: 24, started: 1, pinned: true }, // a person's shell
    { id: "t-aa02", cols: 200, rows: 50, started: 2, line: "make", session: "s1", pinned: true }, // ir sh --pin
    { id: "t-aa03", cols: 200, rows: 50, started: 3, line: "ls", session: "s1" },
    { id: "t-aa04", cols: 200, rows: 50, started: 4, line: "pwd", session: "s1" },
  ];
  const tabs = () => list.filter((x) => isTab(x, tabFrom())).map((x) => x.id);
  expect(tabs()).toEqual(["t-aa01", "t-aa02"]);
  vi.spyOn(api, "terms").mockResolvedValue(list);
  // From an ir sh step's key: that one too, not the agent's others.
  showTerm("t-aa03");
  await vi.waitFor(() => expect(tabFrom()).toBe("t-aa03"));
  expect(tabs()).toEqual(["t-aa01", "t-aa02", "t-aa03"]);
  pickTerm("t-aa01");
  expect(tabs()).toEqual(["t-aa01", "t-aa02", "t-aa03"]);
  // Its × or the window shut: gone from the row.
  closeTab(list[2]!);
  expect(tabs()).toEqual(["t-aa01", "t-aa02"]);
  showTerm("t-aa04");
  await vi.waitFor(() => expect(tabFrom()).toBe("t-aa04"));
  hideTerm();
  expect(tabs()).toEqual(["t-aa01", "t-aa02"]);
  vi.restoreAllMocks();
});

test("a pinned tab's × unpins it", () => {
  const pin = vi.spyOn(api, "termPin").mockResolvedValue({ id: "t-aa01", cols: 80, rows: 24, started: 1 });
  closeTab({ id: "t-aa01", cols: 80, rows: 24, started: 1, pinned: true });
  expect(pin).toHaveBeenCalledWith("t-aa01", false);
  vi.restoreAllMocks();
});

test("the home's terminal key goes to the latest shell running here, a new one only with none", async () => {
  const made = vi.spyOn(api, "termNew").mockResolvedValue({ id: "t-0009", cols: 100, rows: 30, started: 9 });
  const at = (list: Term[]) => vi.spyOn(api, "terms").mockResolvedValue(list);
  at([
    { id: "t-0001", cols: 80, rows: 24, started: 1, pinned: true },
    { id: "t-0002", cols: 80, rows: 24, started: 2, pinned: true },
    { id: "t-0003", cols: 80, rows: 24, started: 3, line: "ls", pinned: true },
    { id: "t-0004", cols: 80, rows: 24, started: 4, computer: "pc", pinned: true },
    { id: "t-0005", cols: 80, rows: 24, started: 5, ended: 6, pinned: true },
    { id: "t-0006", cols: 80, rows: 24, started: 6 }, // unpinned: its tab closed
  ]);
  await openTermAt("");
  expect(made).not.toHaveBeenCalled();
  at([{ id: "t-0005", cols: 80, rows: 24, started: 5, ended: 6 }]);
  await openTermAt("");
  expect(made).toHaveBeenCalledTimes(1);
  hideTerm();
  vi.restoreAllMocks();
});
