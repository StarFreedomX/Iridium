// 应用设置 (#console): the desktop app's one page (kumo, 2026-12-22): this computer's use and its
// parts, whom it is given to (roster.tsx), and every setting of the app (options.tsx). Wide, a list
// of pages at the side; narrow or tall (ui.tsx PHONE), the pages one over another. Its foot is the
// web page's own (sidebar.tsx Foot), with this computer in it.
import { Popover } from "@base-ui/react/popover";
import { Bell, BellOff, Boxes, ChevronLeft, ChevronRight, CircleArrowUp, FolderPlus, Globe, Keyboard, Laptop, Link2, LoaderCircle, Monitor, Palette, RefreshCw, Search, ShieldCheck, type LucideIcon } from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { IconKey, PopSurface, Switch, TerminalIcon, Tip, cn, usePhone } from "../ui";
import { WinKeyPair } from "../winkey";
import { ask, clipboardKeys, whenReady } from "./bridge";
import { Line, OPTIONS, WordKey, restartToUpdate, updateWord, type Option, type OptionCtx } from "./options";
import { GiveKey, Places, granted, type Grant } from "./roster";
import { ServerCorner } from "./sideface";
import { defaultPrefs, emptyConsoleState, heldBy, memText, withMod, type ConsoleMods, type ConsolePeer, type ConsoleState, type ModKey, type Roster } from "./state";
import { Lamp, Telemetry, type LampTone } from "./telemetry";
import { useWords, w } from "./words";

const MODS: { k: ModKey; name: string; words: string; icon: (n: number) => ReactNode }[] = [
  { k: "shell", name: "终端与文件", words: "命令 目录 文件夹 电脑名称 以后都允许 权限 shell terminal files folder", icon: (n) => <TerminalIcon size={n} strokeWidth={1.8} /> },
  { k: "icu", name: "Computer Use", words: "辅助功能 授权 屏幕 电脑操作 权限 accessibility screen", icon: (n) => <Monitor size={n} strokeWidth={1.8} /> },
  { k: "agent", name: "Link", words: "Agent 驱动 计算节点 智能体 claude codex agents", icon: () => <Link2 size={28} strokeWidth={2} className="-my-1 -ml-px" /> },
  { k: "web", name: "网页服务", words: "端口 公网 隧道 服务器 port tunnel public web server", icon: (n) => <Globe size={n} strokeWidth={1.8} /> },
];

type Page = "home" | "upd" | "look" | "note" | "keys" | "proc";
type Route = Page | "srvs" | `mod:${ModKey}`;
const NAV: { k: Page; name: string; icon: LucideIcon }[] = [
  { k: "home", name: "计算节点", icon: Laptop },
  { k: "upd", name: "更新", icon: RefreshCw },
  { k: "look", name: "外观", icon: Palette },
  { k: "note", name: "通知与菜单栏", icon: Bell },
  { k: "keys", name: "快捷键", icon: Keyboard },
  { k: "proc", name: "托管服务", icon: Boxes },
];
const isPage = (r: Route): r is Page => NAV.some((n) => n.k === r);
const navName = (k: Page, mac: boolean) => w(k === "note" && !mac ? "通知" : NAV.find((n) => n.k === k)!.name);
const titleOf = (r: Route, mac: boolean) => (r === "srvs" ? w("权限配置") : isPage(r) ? navName(r, mac) : w(MODS.find((m) => `mod:${m.k}` === r)!.name));

const LinkTag = () => <span className="ml-1.5 inline-block rounded-[6px] px-1.5 align-[1px] text-[11px] leading-[18px] font-normal text-ink-3 shadow-[inset_0_0_0_1px_var(--edge)]">{w("Agent 驱动")}</span>;

type App = OptionCtx & {
  roster: Roster;
  rosterError: string;
  shortcutError: boolean;
  /** The card asked for. */
  card: string;
  go: (r: Route, card?: string) => void;
  mod: (k: ModKey, on: boolean) => void;
  shell: (p: Partial<ConsoleMods["shell"]>) => void;
  give: (url: string, on: boolean) => void;
  grant: Grant;
};

const sendMod = (mod: ModKey, p: object) => ask("ir:console:mod:" + JSON.stringify({ mod, ...p }));

function modState(m: ConsoleMods, k: ModKey, st: ConsoleState): [LampTone, string] {
  if (!m[k].on) return ["off", w("关")];
  if (k === "shell") return ["on", m.shell.allRoots ? w("全部文件夹") : w("{n} 个文件夹", { n: m.shell.roots.length })];
  if (k === "icu") return !m.icu.tccOk ? ["need", w("未授权")] : m.icu.activeWindow ? ["on", w("运行中")] : ["sleep", w("休眠")];
  if (k === "agent") return ["on", w("{n} 台", { n: st.peers.filter((p) => p.given && p.online).length })];
  return ["on", m.web.publicUrl ? w("公网") : (m.web.addr?.split(":").at(-1) ?? "")];
}

/** A part's switch: held on by another, lit and still. */
function ModSwitch({ a, k }: { a: App; k: ModKey }) {
  const held = heldBy(a.st.mod, k);
  const name = w(MODS.find((m) => m.k === k)!.name);
  const key = <Switch label={name} on={a.st.mod[k].on} disabled={!!held} onChange={(on) => a.mod(k, on)} />;
  return held ? (
    <Tip label={w("随 {name} 开启", { name: held })}>
      <span className="relative inline-flex">{key}</span>
    </Tip>
  ) : (
    <span className="relative inline-flex">{key}</span>
  );
}

function Mods({ a }: { a: App }) {
  return (
    <section className="grid grid-cols-4 rounded-[18px] p-1.5 shadow-(--shadow-rest) @max-[600px]:grid-cols-2">
      {MODS.map((m) => {
        const on = a.st.mod[m.k].on;
        const [tone, text] = modState(a.st.mod, m.k, a.st);
        return (
          <div key={m.k} className={cn("relative flex min-w-0 flex-col rounded-[13px] px-3 py-2.5 transition-colors duration-(--dur-1)", on ? "text-ink" : "text-ink-3")}>
            <button type="button" aria-label={titleOf(`mod:${m.k}`, a.mac)} onClick={() => a.go(`mod:${m.k}`)} className="g-press absolute inset-0 rounded-[13px] hover:g-picked" />
            <span className="pointer-events-none relative flex h-5 items-center justify-between *:data-key:pointer-events-auto">
              {m.icon(18)}
              <span data-key="" className="inline-flex">
                <ModSwitch a={a} k={m.k} />
              </span>
            </span>
            <span className="pointer-events-none relative mt-2 truncate text-[13.5px] leading-5 font-medium">
              {w(m.name)}
              {m.k === "agent" && <LinkTag />}
            </span>
            <span className="pointer-events-none relative flex h-[18px] items-center gap-1.5 text-xs whitespace-nowrap text-ink-3 tabular-nums">
              <Lamp tone={tone} />
              <span className="truncate">{text}</span>
            </span>
          </div>
        );
      })}
    </section>
  );
}

const alert = (text: string) => (text ? <p role="alert" className="m-0 px-2.5 pb-1 text-xs text-err">{w(text)}</p> : null);

const PlaceList = ({ a }: { a: App }) => <Places st={a.st} roster={a.roster} grant={a.grant} open={a.card} error={alert(a.rosterError)} />;

function Section({ title, end, children }: { title: string; end?: ReactNode; children: ReactNode }) {
  return (
    <section>
      <div className="flex h-9 items-center justify-between pr-1 pl-2.5">
        <h2 className="m-0 text-[13px] font-semibold">{title}</h2>
        {end}
      </div>
      {children}
    </section>
  );
}

/** This computer's name at every server of the rail. */
function NameField({ a }: { a: App }) {
  const name = a.st.peers.find((p) => p.computer)?.computer ?? a.st.host;
  const [draft, setDraft] = useState<string | null>(null);
  const save = () => {
    if (draft !== null && draft.trim() !== name) {
      a.patchPeers({ computer: draft.trim() || a.st.host, nameNote: "" });
      ask("ir:console:every:" + JSON.stringify({ computer: draft.trim() }));
    }
    setDraft(null);
  };
  return (
    <input
      aria-label={w("电脑名称")}
      value={draft ?? name}
      placeholder={a.st.host}
      maxLength={40}
      onChange={(e) => setDraft(e.target.value)}
      onKeyDown={(e) => {
        clipboardKeys(e, setDraft);
        if (e.key === "Enter") e.currentTarget.blur();
        if (e.key === "Escape") (e.stopPropagation(), setDraft(null));
      }}
      onBlur={save}
      autoCapitalize="none"
      autoCorrect="off"
      spellCheck={false}
      className="g-field no-ring h-8 w-44 rounded-md px-2 text-right text-[13px] text-ink select-text"
    />
  );
}

function ModPage({ a, k }: { a: App; k: ModKey }) {
  const { mod, peers } = a.st;
  const held = heldBy(mod, k);
  const note = peers.find((p) => p.nameNote)?.nameNote;
  return (
    <>
      <section>
        <Line label={k === "agent" ? <span className="flex items-center"><Link2 size={24} strokeWidth={2} className="mr-2" />Link<LinkTag /></span> : titleOf(`mod:${k}`, a.mac)}>
          {held && <span>{w("随 {name} 开启", { name: held })}</span>}
          <ModSwitch a={a} k={k} />
        </Line>
        {k === "shell" && (
          <>
            <Line label={w("允许执行命令")}>
              <Switch label={w("允许执行命令")} on={mod.shell.exec || !!held} disabled={!!held} onChange={(exec) => a.shell({ exec })} />
            </Line>
            <Line label={w("开放全部文件夹")}>
              <Switch label={w("开放全部文件夹")} on={mod.shell.allRoots || held === "Link"} disabled={held === "Link" || (mod.shell.allRoots && mod.shell.roots.length === 0)} onChange={(allRoots) => a.shell({ allRoots, roots: [] })} />
            </Line>
            {held !== "Link" && (
              <>
                {mod.shell.roots.map((r) => (
                  <Line key={r} label={<span className="truncate font-mono text-[12.5px]">{r}</span>}>
                    <WordKey
                      label={w("移除")}
                      sure={w("确认移除")}
                      run={() => {
                        const roots = mod.shell.roots.filter((x) => x !== r);
                        a.shell(roots.length ? { roots } : { roots, allRoots: true });
                      }}
                    />
                  </Line>
                ))}
                <Line label={<><FolderPlus size={15} />{w(mod.shell.allRoots ? "仅开放指定文件夹" : "添加文件夹")}</>} onClick={() => ask("ir:console:pickfolder")} />
              </>
            )}
            {peers.length > 0 && (
              <>
                <Line label={w("以后都允许")}>
                  <Switch
                    label={w("以后都允许")}
                    on={peers.every((p) => p.alwaysAllow)}
                    onChange={(alwaysAllow) => {
                      // Turned on, the app asks at this computer first.
                      if (!alwaysAllow) a.patchPeers({ alwaysAllow });
                      ask("ir:console:every:" + JSON.stringify({ alwaysAllow }));
                    }}
                  />
                </Line>
                <Line label={w("电脑名称")} sub={note} bad>
                  <NameField a={a} />
                </Line>
              </>
            )}
          </>
        )}
        {k === "icu" && (
          <>
            {(a.mac || !mod.icu.tccOk) && (
              <Line label={w("辅助功能授权")}>
                <span className={mod.icu.tccOk ? undefined : "text-(--need)"}>{mod.icu.tccOk ? w("已授权") : w("未授权")}</span>
                <WordKey label={w("打开")} run={() => ask("ir:console:tcc")} />
              </Line>
            )}
            <Line label={w("当前状态")}>
              <span className="max-w-60 truncate">{mod.icu.on ? mod.icu.activeWindow || w("休眠") : w("已关闭")}</span>
            </Line>
          </>
        )}
        {k === "web" && mod.web.on && (
          <>
            <Line label={w("地址")}>
              <span className="font-mono text-[12.5px] select-text">{mod.web.addr}</span>
            </Line>
            <Line label={w("公网")} onClick={() => ask("ir:console:public")}>
              <span className="max-w-60 truncate">{mod.web.publicUrl?.replace(/^https?:\/\//, "") || w("关")}</span>
              <ChevronRight size={14} className="text-ink-4" />
            </Line>
          </>
        )}
      </section>
      {k !== "web" && mod[k].on && (
        <Section title={w("权限配置")} end={<GiveKey peers={peers} give={a.give} />}>
          <PlaceList a={a} />
        </Section>
      )}
    </>
  );
}

function Procs({ a }: { a: App }) {
  const procs = a.roster.node.procs ?? [];
  return (
    <section>
      {alert(a.rosterError)}
      {procs.length === 0 && <p className="m-0 px-2.5 py-3 text-[13px] text-ink-3">{w("无托管服务")}</p>}
      {procs.map((p) => {
        const on = p.state === "running" || p.state === "starting";
        const tell = (to: boolean) => ask("ir:console:proc:" + JSON.stringify({ id: p.id, on: to }));
        return (
          <Line key={p.id} label={<><Lamp tone={on ? "on" : "off"} />{p.name}</>}>
            {!!p.port && <span>:{p.port}</span>}
            <span>{on ? `${p.cpu.toFixed(1)}%` : ""}</span>
            <span className="min-w-14 text-right">{on ? memText(p.mem) : w("已停止")}</span>
            {on ? <WordKey key="stop" label={w("停止")} sure={w("确认停止")} run={() => tell(false)} /> : <WordKey key="start" label={w("启动")} run={() => tell(true)} />}
          </Line>
        );
      })}
    </section>
  );
}

function Options({ a, list }: { a: App; list: Option[] }) {
  const shown = list.filter((o) => o.shown?.(a) ?? true);
  return (
    <>
      {shown.map((o) => (
        <Line key={o.name} label={w(o.name)} sub={o.sub?.(a)}>
          {o.control(a)}
        </Line>
      ))}
      {a.shortcutError && shown.some((o) => o.page === "keys") && alert("快捷键已被占用或无法注册")}
    </>
  );
}

function Body({ a, r, phone }: { a: App; r: Route; phone: boolean }) {
  if (r === "home")
    return (
      <>
        <Telemetry st={a.st} />
        <Mods a={a} />
        {phone ? (
          <PhoneRows a={a} />
        ) : (
          <Section title={w("权限配置")} end={<GiveKey peers={a.st.peers} give={a.give} />}>
            <PlaceList a={a} />
          </Section>
        )}
      </>
    );
  if (r === "srvs") return <PlaceList a={a} />;
  if (r === "proc") return <Procs a={a} />;
  if (!isPage(r)) return <ModPage key={r} a={a} k={r.slice(4) as ModKey} />;
  return (
    <section>
      <Options a={a} list={OPTIONS.filter((o) => o.page === r)} />
    </section>
  );
}

/** The pages as rows under the tall layout's first page, each with what it is at now. */
function PhoneRows({ a }: { a: App }) {
  const given = a.st.peers.filter((p) => p.given);
  const running = (a.roster.node.procs ?? []).filter((p) => p.state === "running").length;
  const { theme, dnd, update } = a.prefs;
  const peek: Partial<Record<Page, string>> = {
    upd: updateWord(update),
    look: w(theme === "light" ? "浅色" : theme === "dark" ? "深色" : "跟随系统"),
    note: dnd ? w("勿扰") : "",
    proc: running ? w("{n} 个运行中", { n: running }) : "",
  };
  return (
    <section>
      <Line label={<><ShieldCheck size={17} strokeWidth={1.9} className="mr-1 text-ink-2" />{w("权限配置")}</>} onClick={() => a.go("srvs")}>
        <span className="flex">
          {given.slice(0, 4).map((p, i) => (
            <span key={p.url} className={cn("grid rounded-full shadow-[0_0_0_1.5px_var(--paper)]", i > 0 && "-ml-1.5")}>
              <ServerCorner srv={{ title: p.name, ...(p.face ? { face: p.face } : {}) }} size={20} />
            </span>
          ))}
        </span>
        <span>{given.length || w("未开放")}</span>
        <ChevronRight size={14} className="text-ink-4" />
      </Line>
      {NAV.slice(1).map(({ k, icon: I }) => (
        <Line key={k} label={<><I size={17} strokeWidth={1.9} className="mr-1 text-ink-2" />{navName(k, a.mac)}</>} onClick={() => a.go(k)}>
          {k === "upd" && <UpdateLamp a={a} />}
          <span>{peek[k]}</span>
          <ChevronRight size={14} className="text-ink-4" />
        </Line>
      ))}
    </section>
  );
}

const UpdateLamp = ({ a }: { a: App }) => (a.prefs.update.available ? <Lamp tone="need" /> : a.prefs.update.error ? <Lamp tone="err" /> : null);

function Results({ a, q }: { a: App; q: string }) {
  const find = q.trim().toLowerCase();
  const hit = (...s: (string | undefined)[]) => s.some((x) => x?.toLowerCase().includes(find));
  const options = OPTIONS.filter((o) => (o.shown?.(a) ?? true) && hit(o.name, w(o.name), o.words, NAV.find((n) => n.k === o.page)?.name, navName(o.page, a.mac)));
  const links: { key: string; name: string; to: () => void }[] = [
    ...MODS.filter((m) => hit(m.name, w(m.name), m.words)).map((m) => ({ key: m.k, name: w(m.name), to: () => a.go(`mod:${m.k}`) })),
    ...(hit("权限配置 成员 服务器 members permissions servers") ? [{ key: "srvs", name: w("权限配置"), to: () => a.go("srvs") }] : []),
    ...(hit("托管服务 services", ...(a.roster.node.procs ?? []).map((p) => p.name)) ? [{ key: "proc", name: w("托管服务"), to: () => a.go("proc") }] : []),
    ...a.st.peers.filter((p) => p.given && hit(p.name, p.host)).map((p) => ({ key: p.url, name: w("来自 {name} 的成员", { name: p.name }), to: () => a.go("srvs", p.url) })),
  ];
  if (!options.length && !links.length) return <p className="m-0 py-14 text-center text-[13px] text-ink-3">{w("无结果")}</p>;
  return (
    <>
      {NAV.map((n) => {
        const list = options.filter((o) => o.page === n.k);
        return (
          list.length > 0 && (
            <Section key={n.k} title={navName(n.k, a.mac)}>
              <Options a={a} list={list} />
            </Section>
          )
        );
      })}
      {links.length > 0 && (
        <Section title={w("计算节点")}>
          {links.map((l) => (
            <Line key={l.key} label={l.name} onClick={l.to}>
              <ChevronRight size={14} className="text-ink-4" />
            </Line>
          ))}
        </Section>
      )}
    </>
  );
}

/** The version by this computer's name, once there is a newer one (updatekey.tsx). */
function VersionPill({ a }: { a: App }) {
  const u = a.prefs.update;
  const look = "g-pop flex h-7 shrink-0 items-center gap-1.5 rounded-full bg-ink px-3 text-sm font-medium whitespace-nowrap text-on-ink tabular-nums";
  if (u.updating || (!u.available && typeof u.pct === "number"))
    return (
      <span className={cn(look, "opacity-60")} aria-label={updateWord(u)}>
        {u.updating ? <LoaderCircle size={13} className="animate-spin" /> : <CircleArrowUp size={14} />}
        {typeof u.pct === "number" ? `${u.pct}%` : ""}
      </span>
    );
  if (u.available)
    return (
      <Popover.Root>
        <Popover.Trigger aria-label={w("更新")} className={cn("g-press", look)}>
          <CircleArrowUp size={14} />
          {u.available}
        </Popover.Trigger>
        <PopSurface side="top" align="end" className="w-60 p-1.5 text-sm">
          {[["当前版本", a.st.version], ["新版本", u.available]].map(([k, v]) => (
            <div key={k} className="flex h-9 items-center justify-between px-2">
              <span>{w(k!)}</span>
              <span className="text-ink-3 tabular-nums">{v}</span>
            </div>
          ))}
          <button type="button" onClick={restartToUpdate} className="g-press h-9 w-full rounded-md font-medium hover:g-picked-in">
            {w("更新并重启")}
          </button>
        </PopSurface>
      </Popover.Root>
    );
  if (u.error)
    return (
      <button type="button" title={u.error} onClick={() => a.go("upd")} className="g-pop g-press h-7 shrink-0 rounded-full px-3 text-sm text-err shadow-[inset_0_0_0_1px_var(--edge)]">
        {w("更新失败")}
      </button>
    );
  return null;
}

function Find({ q, setQ, r, big, onBlur }: { q: string; setQ: (q: string) => void; r: React.RefObject<HTMLInputElement | null>; big?: boolean; onBlur?: () => void }) {
  return (
    <label className={cn("g-field flex cursor-text items-center gap-2 px-2.5 text-ink-3", big ? "h-10 flex-1 rounded-full px-3.5" : "h-9 rounded-md")}>
      <Search size={15} aria-hidden className="shrink-0" />
      <input
        ref={r}
        value={q}
        aria-label={w("搜索设置")}
        placeholder={w("搜索设置")}
        onChange={(e) => setQ(e.target.value)}
        onKeyDown={(e) => {
          clipboardKeys(e, setQ);
          if (e.key !== "Escape") return;
          e.stopPropagation();
          setQ("");
          e.currentTarget.blur();
        }}
        onBlur={onBlur}
        autoCapitalize="none"
        autoCorrect="off"
        spellCheck={false}
        className="no-ring min-w-0 flex-1 bg-transparent text-sm text-ink outline-none select-text placeholder:text-ink-3"
      />
    </label>
  );
}

export type SettingsProps = {
  st: ConsoleState | null;
  setSt: (f: (st: ConsoleState) => ConsoleState) => void;
  roster: Roster;
  setRoster: (f: (r: Roster) => Roster) => void;
  rosterError: string;
  shortcutError: boolean;
  clearErrors: () => void;
  /** Asked for by the app: "update", or a server's address (its card). seq: once more. */
  focus: string;
  focusSeq: number;
  chrome: { keys: string; inset: number } | null;
  full: boolean;
};

export function SettingsPage({ st: told, setSt, roster, setRoster, rosterError, shortcutError, clearErrors, focus, focusSeq, chrome, full }: SettingsProps) {
  useWords();
  const phone = usePhone();
  const [nav, setNav] = useState<{ stack: Route[]; dir: "" | "in" | "back" }>({ stack: ["home"], dir: "" });
  const [card, setCard] = useState("");
  const [q, setQ] = useState("");
  const [finding, setFinding] = useState(false);
  const find = useRef<HTMLInputElement>(null);

  useEffect(() => whenReady(() => ask("ir:console:hello")), []);

  const st = told ?? emptyConsoleState();
  const prefs = st.prefs ?? defaultPrefs();
  const mac = st.os === "darwin";
  const r = nav.stack.at(-1)!;
  const base = [...nav.stack].reverse().find(isPage) ?? "home";
  const under = nav.stack.length > 1 || (phone && r !== "home");

  const go = (to: Route, at = "") => {
    setQ("");
    setFinding(false);
    setCard(at);
    setNav((x) => (x.stack.at(-1) === to ? x : { stack: [...x.stack, to], dir: "in" }));
  };
  const pick = (to: Page) => {
    setQ("");
    setCard("");
    setNav({ stack: [to], dir: "" });
  };
  const back = () => {
    setCard("");
    setNav((x) => ({ stack: x.stack.length > 1 ? x.stack.slice(0, -1) : ["home"], dir: "back" }));
  };

  const [seen, setSeen] = useState(0);
  if (focusSeq !== seen) {
    setSeen(focusSeq);
    setQ("");
    setCard(focus === "update" ? "" : focus);
    setNav({ stack: focus === "update" ? ["upd"] : ["home", "srvs"], dir: "" });
  }

  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === "f") {
        e.preventDefault();
        setFinding(true);
        requestAnimationFrame(() => find.current?.focus());
      } else if (e.key === "Escape" && !e.defaultPrevented && !document.querySelector("[data-popup-open]")) {
        if (q) setQ("");
        else if (under) back();
      }
    };
    addEventListener("keydown", key);
    return () => removeEventListener("keydown", key);
  });

  const a: App = {
    st,
    prefs,
    mac,
    roster,
    rosterError,
    shortcutError,
    card,
    go,
    patch: (p) => setSt((x) => ({ ...x, prefs: { ...(x.prefs ?? defaultPrefs()), ...p } })),
    patchPeers: (p: Partial<ConsolePeer>) => setSt((x) => ({ ...x, peers: x.peers.map((y) => ({ ...y, ...p })) })),
    clearShortcutError: clearErrors,
    mod: (k, on) => {
      setSt((x) => ({ ...x, mod: withMod(x.mod, k, on) }));
      sendMod(k, { on });
    },
    shell: (p) => {
      setSt((x) => ({ ...x, mod: { ...x.mod, shell: { ...x.mod.shell, ...p } } }));
      sendMod("shell", p);
    },
    give: (url, given) => {
      setSt((x) => ({ ...x, peers: x.peers.map((y) => (y.url === url ? { ...y, given } : y)) }));
      ask("ir:console:give:" + JSON.stringify({ url, on: given }));
    },
    grant: (url, pc, rows) => {
      clearErrors();
      setRoster((x) => granted(x, url, pc, rows));
      ask("ir:console:grant:" + JSON.stringify({ url, pc, rows }));
    },
  };

  const keys = chrome?.keys ?? "right";
  const winKeys = (keys === "right" || keys === "close") && (
    <WinKeyPair mac={mac} full={full} closeOnly={keys === "close"} ask={(v) => ask("ir:win:" + v)} labels={{ min: w("最小化"), max: w("最大化"), restore: w("还原"), full: w("全屏"), unfull: w("退出全屏"), close: w("关闭") }} />
  );
  const inset = !!chrome?.inset && <span aria-hidden className="shrink-0" style={{ width: chrome.inset }} />;
  const dnd = (
    <IconKey label={w("勿扰模式")} aria-pressed={prefs.dnd} onClick={() => (a.patch({ dnd: !prefs.dnd }), ask("ir:dnd:" + (prefs.dnd ? "off" : "on")))} className={prefs.dnd ? "g-picked text-ink" : undefined}>
      {prefs.dnd ? <BellOff size={16} /> : <Bell size={16} />}
    </IconKey>
  );
  const plus = !q && r === "srvs" && <GiveKey key={focusSeq} peers={st.peers} give={a.give} open={st.peers.some((p) => p.url === card && !p.given)} />;
  const title = q ? w("搜索") : titleOf(r, mac);
  const foot = (
    <div className="flex h-14 shrink-0 items-center gap-1.5 px-2">
      {phone && (finding || q) ? (
        <Find big q={q} setQ={setQ} r={find} onBlur={() => !q && setFinding(false)} />
      ) : (
        <>
          <button type="button" aria-label={w("版本与更新")} onClick={() => (phone ? go("upd") : pick("upd"))} className="g-press flex h-11 min-w-0 flex-1 items-center gap-2.5 rounded-full pr-3 pl-2.5 text-left hover:g-picked">
            <Laptop size={20} strokeWidth={1.7} className="shrink-0 text-ink-2" />
            <span className="truncate text-md">{st.host || "Iridium"}</span>
          </button>
          <VersionPill a={a} />
          {phone && (
            <IconKey
              label={w("搜索设置")}
              onClick={() => {
                setFinding(true);
                requestAnimationFrame(() => find.current?.focus());
              }}
              className="size-10 rounded-full"
            >
              <Search size={17} />
            </IconKey>
          )}
        </>
      )}
    </div>
  );
  const page = (
    <div className="@container no-bar min-h-0 flex-1 overflow-y-auto" key={q ? "q" : nav.stack.join()}>
      <div className={cn("mx-auto flex w-full max-w-[744px] flex-col pb-7", nav.dir && !q && "g-slide", phone ? "gap-4 px-3" : "gap-6 px-6")} data-dir={nav.dir === "back" ? "back" : undefined}>
        {q ? <Results a={a} q={q} /> : <Body a={a} r={r} phone={phone} />}
      </div>
    </div>
  );

  if (phone)
    return (
      <div className="flex h-full flex-col bg-paper text-ink select-none">
        <header data-app-drag className="relative flex h-12 shrink-0 items-center gap-0.5 pr-2 pl-3">
          {inset}
          {under && !q ? (
            <button type="button" aria-label={w("返回")} onClick={back} className="g-press relative z-1 -ml-1.5 flex h-9 items-center gap-0.5 rounded-md pr-2 text-sm text-ink-2 hover:g-picked hover:text-ink">
              <ChevronLeft size={19} />
              {!winKeys && (nav.stack.length > 2 ? titleOf(nav.stack.at(-2)!, mac) : w("应用设置"))}
            </button>
          ) : (
            <h1 className="m-0 px-2 text-sm font-semibold">{w("应用设置")}</h1>
          )}
          {/* Among the window's own keys no room is left for it in the middle. */}
          {under && !q && <h1 className={cn("pointer-events-none m-0 truncate text-[15px] font-semibold", !winKeys && "absolute inset-x-28 text-center")}>{title}</h1>}
          <span className="flex-1" />
          {plus}
          {!under && dnd}
          {winKeys}
        </header>
        {page}
        {foot}
      </div>
    );

  return (
    <div className="flex h-full bg-paper text-ink select-none">
      <aside className="flex w-[292px] shrink-0 flex-col shadow-[0.5px_0_0_var(--edge)] max-[860px]:w-56">
        <header data-app-drag className="flex h-12 shrink-0 items-center gap-2 pr-2 pl-4">
          {inset}
          <span className="min-w-0 flex-1 truncate text-sm font-semibold">{w("应用设置")}</span>
          {dnd}
        </header>
        <div className="px-2 pb-2">
          <Find q={q} setQ={setQ} r={find} />
        </div>
        <nav className="no-bar flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto px-2 py-1">
          {NAV.map(({ k, icon: I }) => {
            const on = !q && base === k;
            return (
              <button key={k} type="button" aria-current={on ? "page" : undefined} onClick={() => pick(k)} className={cn("g-press flex h-9 shrink-0 items-center gap-2.5 rounded-md px-2.5 text-left text-sm", on ? "g-picked font-medium text-ink" : "text-ink-2 hover:g-picked hover:text-ink")}>
                <I size={16} strokeWidth={1.9} className="shrink-0" />
                <span className="min-w-0 flex-1 truncate">{navName(k, mac)}</span>
                {k === "upd" && <UpdateLamp a={a} />}
              </button>
            );
          })}
        </nav>
        {foot}
      </aside>
      <main className="flex min-w-0 flex-1 flex-col">
        <header data-app-drag className="relative flex h-12 shrink-0 items-center">
          <div className="mx-auto flex w-full max-w-[744px] items-center gap-1 px-6">
            {under && !q && (
              <IconKey label={w("返回")} onClick={back} className="-ml-1">
                <ChevronLeft size={18} />
              </IconKey>
            )}
            <h1 className="m-0 min-w-0 flex-1 truncate px-2.5 text-[17px] font-semibold">{title}</h1>
            <span className={winKeys ? "mr-24" : undefined}>{plus}</span>
          </div>
          {winKeys && <span className="absolute right-2">{winKeys}</span>}
        </header>
        {page}
      </main>
    </div>
  );
}
