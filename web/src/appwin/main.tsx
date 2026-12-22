// The desktop app's own page (app/, docs/app.md "登录"): built apart (vite.app.config.ts) into
// app/assets/ui, with the web app's own parts and look.
import { StrictMode, useLayoutEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { textPaste } from "../editmenu";
import { FieldMenu } from "../fieldmenu";
import "../styles.css";
import { AskPanel } from "./ask";
import { followTheme, onAnswer } from "./bridge";
import Detail from "./detail";
import { Hub } from "./hub";
import { Login } from "./login";
import { Notice } from "./notice";
import { SettingsPage } from "./settings";
import { emptyConsoleState, type ConsoleState, type Roster } from "./state";
import { takeAppLang, useWords, w } from "./words";

addEventListener("contextmenu", (e) => {
  if (!(e.target as Element).closest?.("input,textarea,[contenteditable]")) e.preventDefault();
});

function AppEditMenu() {
  useWords();
  return (
    <FieldMenu
      labels={{ cut: w("剪切"), copy: w("复制"), paste: w("粘贴"), selectAll: w("全选") }}
      readClipboard={() => textPaste(true)}
      onError={() => {}}
    />
  );
}

type HomeMode = "console" | "add" | "who";

function initialHomeMode(): HomeMode {
  const h = location.hash.replace(/^#/, "");
  if (h === "console") return "console";
  if (h === "who") return "who";
  return "add";
}

/** The main window's home pane: Login (who/add) or 应用设置 (#console), which keep what the app has
 *  told them from one to the other. */
export function HomeRoot({ initialMode }: { initialMode?: HomeMode } = {}) {
  const [mode, setMode] = useState<HomeMode>(() => initialMode ?? initialHomeMode());
  const [consoleData, setConsoleData] = useState<ConsoleState | null>(null);
  const [roster, setRoster] = useState<Roster>({ places: null, node: { groups: null, procs: null } });
  const [rosterError, setRosterError] = useState("");
  const [focus, setFocus] = useState({ at: "", seq: 0 });
  const [shortcutError, setShortcutError] = useState<boolean>(false);
  const [chrome, setChrome] = useState<{ keys: string; inset: number } | null>(null);
  const [full, setFull] = useState(false);

  // Subscribe before Login or SettingsPage sends its greeting from a passive effect.
  useLayoutEffect(() => {
    const onHash = () => setMode(initialHomeMode());
    window.addEventListener("hashchange", onHash);
    const stop = onAnswer((d) => {
      followTheme(d);
      if (typeof d.lang === "string") takeAppLang(d.lang);
      if (typeof d.max === "boolean") setFull(d.max);
      const ch = d.chrome as { keys?: unknown; inset?: unknown } | undefined;
      if (ch && typeof ch === "object") {
        setChrome({
          keys: typeof ch.keys === "string" ? ch.keys : "right",
          inset: typeof ch.inset === "number" ? ch.inset : 0,
        });
      }
      if (d.console && typeof d.console === "object") {
        const next = d.console as ConsoleState;
        setConsoleData(next);
        if (next.theme) followTheme({ theme: next.theme });
        if (typeof next.lang === "string") takeAppLang(next.lang);
      }
      if (d.roster && typeof d.roster === "object") setRoster(d.roster as Roster);
      if (typeof d.rosterError === "string") setRosterError(d.rosterError);
      if (d.shortcutError) {
        setShortcutError(true);
      }
      if (typeof d.focusServer === "string" && d.focusServer) {
        const at = d.focusServer;
        setFocus((x) => ({ at, seq: x.seq + 1 }));
      }
      if (d.view === "console" || d.view === "who" || d.view === "add") {
        setMode(d.view);
      }
    });
    return () => {
      window.removeEventListener("hashchange", onHash);
      stop();
    };
  }, []);

  useLayoutEffect(() => {
    if (location.hash !== "#" + mode) history.replaceState(null, "", "#" + mode);
  }, [mode]);

  // Asked for once: not again as the page is come back to.
  if (mode !== "console" && focus.at) setFocus({ at: "", seq: 0 });
  if (mode === "console")
    return (
      <SettingsPage
        st={consoleData}
        setSt={(f) => setConsoleData((x) => f(x ?? emptyConsoleState()))}
        roster={roster}
        setRoster={setRoster}
        rosterError={rosterError}
        shortcutError={shortcutError}
        clearErrors={() => (setRosterError(""), setShortcutError(false))}
        focus={focus.at}
        focusSeq={focus.seq}
        chrome={chrome}
        full={full}
      />
    );
  return <Login initialView={mode} />;
}

const rootEl = typeof document !== "undefined" ? document.getElementById("root") : null;
if (rootEl) {
  createRoot(rootEl).render(
    <StrictMode>
      <AppEditMenu />
      {location.hash === "#ask" ? (
        <AskPanel />
      ) : location.hash === "#notice" ? (
        <Notice />
      ) : location.hash === "#detail" ? (
        <Detail />
      ) : location.hash === "#hub" || location.hash.startsWith("#hub:") ? (
        <Hub />
      ) : (
        <HomeRoot />
      )}
    </StrictMode>,
  );
}
