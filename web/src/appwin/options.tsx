// Every setting of 应用设置, in one list: its page, its name and its control. The pages of both
// layouts read it (settings.tsx).
import { Check, LoaderCircle, Minus, Plus } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { Segmented } from "../segmented";
import { COLORS, colorVar, inkOn } from "../tagcolor";
import { IconKey, Switch, cn } from "../ui";
import { ask, followTheme } from "./bridge";
import type { ConsolePrefs, ConsoleShortcuts, ConsoleState } from "./state";
import { Lamp } from "./telemetry";
import { takeAppLang, w } from "./words";

/** What a control reads and changes. patch: shown at once; the app's answer follows. */
export type OptionCtx = {
  st: ConsoleState;
  prefs: ConsolePrefs;
  mac: boolean;
  patch: (p: Partial<ConsolePrefs>) => void;
  patchPeers: (p: Partial<ConsoleState["peers"][number]>) => void;
  clearShortcutError: () => void;
};

const PRESET_LABEL: Record<string, string> = {
  red: "红",
  orange: "橙",
  yellow: "黄",
  green: "绿",
  blue: "蓝",
  purple: "紫",
};

const TINT_WAVE_BG =
  "conic-gradient(oklch(0.76 0.08 200), oklch(0.76 0.08 238), oklch(0.76 0.08 285), oklch(0.76 0.08 335), oklch(0.76 0.08 50), oklch(0.76 0.08 200))";

const TINT_INK_BG = "linear-gradient(135deg, var(--ink) 50%, var(--paper) 50%)";

/** A line of a page: its name, its control. One pressed is a key whole. */
export function Line({ label, sub, bad, onClick, children }: { label: ReactNode; sub?: ReactNode; bad?: boolean; onClick?: () => void; children?: ReactNode }) {
  const body = (
    <>
      <span className="flex min-w-0 flex-col">
        <span className={cn("min-w-0 text-[14px] leading-5 text-ink", typeof label !== "string" && "flex items-center gap-2")}>{label}</span>
        {sub && <span className={cn("truncate text-xs", bad ? "text-err" : "text-ink-3")}>{sub}</span>}
      </span>
      <span className="flex min-w-0 shrink-0 items-center gap-2 text-[13px] text-ink-3 tabular-nums">{children}</span>
    </>
  );
  const look = "flex min-h-11 w-full items-center justify-between gap-4 rounded-md px-2.5 py-1 text-left";
  return onClick ? (
    <button type="button" onClick={onClick} className={cn("g-press hover:g-picked", look)}>
      {body}
    </button>
  ) : (
    <div className={look}>{body}</div>
  );
}

export function WordKey({ label, sure, run, danger }: { label: string; sure?: string; run: () => void; danger?: boolean }) {
  const [armed, setArmed] = useState(false);
  useEffect(() => {
    if (!armed) return;
    const t = setTimeout(() => setArmed(false), 4000);
    return () => clearTimeout(t);
  }, [armed]);
  return (
    <button
      type="button"
      onClick={() => (sure && !armed ? setArmed(true) : (setArmed(false), run()))}
      onBlur={() => setArmed(false)}
      className={cn(
        "g-press h-7 rounded-md px-2.5 text-[13px] whitespace-nowrap",
        danger || armed ? "text-err hover:g-picked" : "text-ink-2 hover:g-picked hover:text-ink",
      )}
    >
      {armed ? sure : label}
    </button>
  );
}

type LeadOption = { key: string; label: string; fill: string; ink: string };

function ColorDotRow({
  label,
  value,
  leads,
  onChange,
  onPreview,
}: {
  label: string;
  value: string;
  leads: LeadOption[];
  onChange: (val: string) => void;
  onPreview?: (hex: string) => void;
}) {
  const custom = /^#[0-9a-f]{6}$/i.test(value) ? value : "";
  const dotCls =
    "group relative grid size-7 place-items-center rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ink/20 @max-[600px]:w-6";

  return (
    <div role="group" aria-label={label} className="flex items-center gap-1 @max-[600px]:gap-0">
      {leads.map((it) => {
        const selected = value === it.key || (it.key === "ink" && value === "");
        return (
          <button
            key={it.key}
            type="button"
            title={it.label}
            aria-label={it.label}
            aria-pressed={selected}
            onClick={() => onChange(it.key)}
            className={dotCls}
          >
            <span
              aria-hidden
              className={cn(
                "grid size-[18px] place-items-center rounded-full shadow-[inset_0_0_0_0.5px_var(--edge)] transition-transform duration-(--dur-1) group-hover:scale-110",
                selected && "outline-[1.5px] outline-offset-2 outline-ink",
              )}
              style={{ background: it.fill, color: it.ink }}
            >
              {selected && <Check size={11} strokeWidth={3.2} />}
            </span>
          </button>
        );
      })}
      {COLORS.map((c) => {
        const selected = value === c;
        const name = w(PRESET_LABEL[c] ?? c);
        const fill = colorVar(c);
        return (
          <button
            key={c}
            type="button"
            title={name}
            aria-label={name}
            aria-pressed={selected}
            onClick={() => onChange(selected ? (leads[0]?.key ?? "") : c)}
            className={dotCls}
          >
            <span
              aria-hidden
              className={cn(
                "grid size-[18px] place-items-center rounded-full transition-transform duration-(--dur-1) group-hover:scale-110",
                selected && "outline-[1.5px] outline-offset-2 outline-ink",
              )}
              style={{ background: fill, color: inkOn(c) }}
            >
              {selected && <Check size={11} strokeWidth={3.2} />}
            </span>
          </button>
        );
      })}
      <label title={w("自定义颜色")} className={cn(dotCls, "cursor-pointer")}>
        <input
          type="color"
          aria-label={w("自定义颜色")}
          value={custom || "#3b82f6"}
          onInput={(e) => onPreview?.(e.currentTarget.value)}
          onChange={(e) => {
            const hex = e.currentTarget.value;
            onPreview?.("");
            onChange(hex);
          }}
          onBlur={() => onPreview?.("")}
          className="sr-only"
        />
        <span
          aria-hidden
          className={cn(
            "grid size-[18px] place-items-center rounded-full shadow-[inset_0_0_0_0.5px_var(--edge)] transition-transform duration-(--dur-1) group-hover:scale-110",
            custom && "outline-[1.5px] outline-offset-2 outline-ink",
          )}
          style={{ background: custom || TINT_WAVE_BG, color: custom ? inkOn(custom) : "white" }}
        >
          {custom && <Check size={11} strokeWidth={3.2} />}
        </span>
      </label>
    </div>
  );
}

function chordLabel(chord: string, mac: boolean): string {
  const keys: Record<string, string> = {
    Up: "↑",
    Down: "↓",
    Left: "←",
    Right: "→",
    Plus: "+",
    ...(mac ? { Ctrl: "⌃", Alt: "⌥", Shift: "⇧", Cmd: "⌘" } : { Cmd: "Super" }),
  };
  return chord
    .split("+")
    .map((k) => keys[k] ?? k)
    .join(mac ? "" : "+");
}

function chordFromEvent(e: KeyboardEvent): string {
  const mods: string[] = [];
  if (e.ctrlKey) mods.push("Ctrl");
  if (e.altKey) mods.push("Alt");
  if (e.shiftKey) mods.push("Shift");
  if (e.metaKey) mods.push("Cmd");
  if (["Control", "Alt", "AltGraph", "Shift", "Meta", "OS", "Dead", "Process", "Unidentified"].includes(e.key)) {
    return "";
  }
  let key = e.key.replace(/^Arrow/, "");
  if (/^Key[A-Z]$/.test(e.code)) key = e.code.slice(3);
  else if (/^Digit[0-9]$/.test(e.code)) key = e.code.slice(5);
  else if (key === " ") key = "Space";
  else if (key === "+") key = "Plus";
  else if (key.length === 1) key = key.toUpperCase();
  return [...mods, key].join("+");
}

const CHORD: Record<"global" | "previous" | "next", string> = { global: "全局唤起窗口", previous: "上一台服务器", next: "下一台服务器" };

/** A shortcut: pressed, the next keys are it. The app's own menu takes some before the page
 *  (ir-key-record, sent to data-key-record). */
function ChordKey({ name, c }: { name: keyof typeof CHORD; c: OptionCtx }) {
  const [on, setOn] = useState(false);
  const ref = useRef<HTMLButtonElement>(null);
  const value = c.prefs.shortcuts[name];
  const save = (v: string) => saveShortcut(c, name, v);
  useEffect(() => {
    const node = ref.current;
    if (!node || !on) return;
    const take = (chord: string) => {
      if (chord === "Escape") return setOn(false);
      if (name === "global" && (chord === "Backspace" || chord === "Delete")) save("");
      else if (chord.includes("+") || /^F\d{1,2}$/.test(chord)) save(chord);
      else return;
      setOn(false);
    };
    const told = (e: Event) => take((e as CustomEvent<string>).detail);
    const key = (e: KeyboardEvent) => {
      const chord = e.isComposing ? "" : chordFromEvent(e);
      if (!chord) return;
      e.preventDefault();
      e.stopPropagation();
      take(chord);
    };
    node.addEventListener("ir-key-record", told);
    node.addEventListener("keydown", key);
    return () => (node.removeEventListener("ir-key-record", told), node.removeEventListener("keydown", key));
  });
  return (
    <>
      {name === "global" && value && <WordKey label={w("清除")} run={() => save("")} />}
      <button
        ref={ref}
        type="button"
        aria-label={w(CHORD[name])}
        data-key-record={on ? "" : undefined}
        onClick={() => (c.clearShortcutError(), setOn(true))}
        onBlur={() => setOn(false)}
        className={cn("g-press inline-flex h-7 items-center rounded-md px-2.5 text-[13px]", on ? "g-picked text-ink ring-1 ring-ink" : value ? "g-tag text-ink hover:g-picked" : "g-tag text-ink-3 hover:g-picked hover:text-ink")}
      >
        {on ? w("按下快捷键") : value ? chordLabel(value, c.mac) : w("未设置")}
      </button>
    </>
  );
}

function saveShortcut(c: OptionCtx, key: keyof ConsoleShortcuts, value: string) {
  c.clearShortcutError();
  c.patch({ shortcuts: { ...c.prefs.shortcuts, [key]: value } });
  ask("ir:shortcuts:" + JSON.stringify({ key, value }));
}

/** What the update is at now, in words. */
export function updateWord(u: ConsolePrefs["update"]): string {
  if (u.updating) return typeof u.pct === "number" ? w("更新中 {n}%", { n: u.pct }) : w("更新中");
  if (u.available) return w("可更新");
  if (typeof u.pct === "number") return w("下载中 {n}%", { n: u.pct });
  return u.error ? w("更新失败") : (u.notice && w(u.notice)) || "";
}

/** The key that updates: a phone's opens the new package, for the person to install. */
export const updateDo = (st: ConsoleState) => w(st.os === "android" ? "下载更新" : "更新并重启");
export const restartToUpdate = () => ask("ir:update:restart");

function UpdateControl({ c }: { c: OptionCtx }) {
  const u = c.prefs.update;
  const [checking, setChecking] = useState(false);
  useEffect(() => setChecking(false), [u.available, u.pct, u.error, u.notice, u.updating]);
  const check = () => (setChecking(true), ask("ir:update"));
  if (checking || u.updating)
    return (
      <span className="inline-flex items-center gap-1.5">
        <LoaderCircle size={13} aria-hidden className="animate-spin" />
        {checking ? w("检查中") : updateWord(u)}
      </span>
    );
  if (u.available)
    return (
      <>
        <span>{u.available}</span>
        <WordKey label={updateDo(c.st)} run={restartToUpdate} />
      </>
    );
  if (typeof u.pct === "number") return <span>{updateWord(u)}</span>;
  return (
    <>
      {updateWord(u) && <span className={u.error ? "text-err" : undefined}>{updateWord(u)}</span>}
      <WordKey label={u.error ? w("重试") : w("检查更新")} run={check} />
    </>
  );
}

/** Whether the system lets the app, and the key to where that is set. */
export function Granted({ ok, run }: { ok: boolean; run: () => void }) {
  return (
    <>
      <span className={cn("flex items-center gap-1.5", !ok && "text-(--need)")}>
        <Lamp tone={ok ? "on" : "need"} />
        {w(ok ? "已授权" : "未授权")}
      </span>
      {ok ? (
        <WordKey label={w("打开")} run={run} />
      ) : (
        <button type="button" onClick={run} className="g-press g-picked h-7.5 rounded-md px-3.5 text-[13px] font-medium text-ink">
          {w("授权")}
        </button>
      )}
    </>
  );
}

type Pick = [value: string, label: string];
function Choice({ label, value, set, items }: { label: string; value: string; set: (v: string) => void; items: Pick[] }) {
  return <Segmented label={w(label)} value={value} onChange={set} items={items.map(([v, l]) => ({ v, label: w(l), icon: <span className="text-xs whitespace-nowrap">{w(l)}</span> }))} />;
}

export type OptionPage = "look" | "note" | "keys" | "upd";
export type Option = {
  page: OptionPage;
  name: string;
  sub?: (c: OptionCtx) => string | undefined;
  shown?: (c: OptionCtx) => boolean;
  control: (c: OptionCtx) => ReactNode;
};

/** A choice of the app's own: pref its name in ConsolePrefs, verb the app's (ir:<verb>:<value>). */
const choice = (page: OptionPage, name: string, pref: "theme" | "railAt" | "railTilt" | "lang" | "menuBarBadge", verb: string, items: Pick[], also?: (v: string) => void): Option => ({
  page,
  name,
  control: (c) => (
    <Choice
      label={name}
      value={c.prefs[pref]}
      set={(v) => {
        also?.(v);
        c.patch({ [pref]: v });
        ask(`ir:${verb}:${v}`);
      }}
      items={items}
    />
  ),
});

const flip = (page: OptionPage, name: string, pref: "fun" | "dnd" | "menuBarIcon", tell: (on: boolean) => string): Option => ({
  page,
  name,
  control: (c) => <Switch label={w(name)} on={!!c.prefs[pref]} onChange={(on) => (c.patch({ [pref]: on }), ask(tell(on)))} />,
});

const tint = (name: string, pref: "tint" | "railTint" | "faceRim", verb: string, preview?: string): Option => ({
  page: "look",
  name,
  control: (c) => (
    <ColorDotRow
      label={w(name)}
      value={c.prefs[pref] || (pref === "tint" ? "ink" : pref === "railTint" ? "wave" : "")}
      leads={
        pref === "faceRim"
          ? [{ key: "", label: w("默认"), fill: TINT_INK_BG, ink: "var(--on-ink)" }]
          : [
              { key: "ink", label: w("黑白"), fill: TINT_INK_BG, ink: "var(--on-ink)" },
              { key: "wave", label: w("流动"), fill: TINT_WAVE_BG, ink: "white" },
            ]
      }
      onChange={(v) => (c.patch({ [pref]: v }), ask(`ir:${verb}:${v}`))}
      {...(preview ? { onPreview: (hex: string) => void ask(`ir:preview:${preview}:${hex}`) } : {})}
    />
  ),
});

/** One for every server of the rail (console.go consoleEvery). */
const remind = (name: string, key: "approval" | "mention", items: Pick[]): Option => {
  const field = key === "approval" ? "approvalReminder" : "mentionReminder";
  return {
    page: "note",
    name,
    shown: (c) => c.st.peers.length > 0,
    control: (c) => (
      <Choice
        label={name}
        value={c.st.peers[0]?.[field] ?? items[0]![0]}
        set={(v) => {
          c.patchPeers({ [field]: v });
          ask("ir:console:every:" + JSON.stringify({ [key]: v }));
        }}
        items={items}
      />
    ),
  };
};

const chord = (name: keyof typeof CHORD): Option => ({ page: "keys", name: CHORD[name], control: (c) => <ChordKey name={name} c={c} /> });
const onMac = (o: Option): Option => ({ ...o, shown: (c) => c.mac });
const onComputer = (o: Option): Option => ({ ...o, shown: (c) => c.st.os !== "android" });

export const OPTIONS: Option[] = [
  choice("look", "外观主题", "theme", "theme", [["auto", "跟随系统"], ["light", "浅色"], ["dark", "深色"]], (v) => followTheme({ theme: v })),
  tint("强调色", "tint", "tint"),
  tint("侧栏底色", "railTint", "railtint", "rail"),
  tint("图标边框", "faceRim", "frame", "frame"),
  onComputer({
    page: "look",
    name: "缩放",
    control: (c) => (
      <span className="flex items-center gap-1">
        <IconKey label={w("缩小")} onClick={() => ask("ir:zoom:out")}>
          <Minus size={15} />
        </IconKey>
        <button type="button" aria-label={w("实际大小")} onClick={() => ask("ir:zoom:reset")} className="g-press h-7 w-12 rounded-md text-center text-ink-2 hover:g-picked hover:text-ink">
          {Math.round((c.prefs.zoom || 1) * 100)}%
        </button>
        <IconKey label={w("放大")} onClick={() => ask("ir:zoom:in")}>
          <Plus size={15} />
        </IconKey>
      </span>
    ),
  }),
  onComputer(choice("look", "服务器栏位置", "railAt", "railat", [["left", "左侧"], ["top", "顶部"]])),
  onComputer(choice("look", "侧栏图标倾角", "railTilt", "railtilt", [["left", "左倾"], ["straight", "端正"], ["right", "右倾"]])),
  flip("look", "风味装饰", "fun", (on) => "ir:fun:" + (on ? "1" : "0")),
  choice("look", "语言", "lang", "lang", [["", "跟随系统"], ["zh", "中文"], ["en", "English"]], takeAppLang),

  { page: "note", name: "系统通知", shown: (c) => !!c.st.notices, control: (c) => <Granted ok={c.st.notices === "on"} run={() => ask("ir:console:right:notice")} /> },
  flip("note", "勿扰模式", "dnd", (on) => "ir:dnd:" + (on ? "on" : "off")),
  remind("审批提醒", "approval", [["notification", "系统通知"], ["badge", "仅角标"], ["silent", "静默"]]),
  remind("提及提醒", "mention", [["notification", "系统通知"], ["badge", "仅角标"], ["silent", "静默"]]),
  onMac(flip("note", "显示菜单栏图标", "menuBarIcon", (on) => "ir:menubar:" + (on ? "show" : "hide"))),
  { ...choice("note", "菜单栏角标", "menuBarBadge", "menubar", [["number", "数字"], ["dot", "圆点"], ["off", "关"]]), shown: (c) => c.mac && c.prefs.menuBarIcon },
  onMac({
    page: "note",
    name: "隐藏程序坞图标",
    control: (c) => <Switch label={w("隐藏程序坞图标")} on={c.prefs.hideDock && c.prefs.menuBarIcon} disabled={!c.prefs.menuBarIcon} onChange={(on) => (c.patch({ hideDock: on }), ask("ir:hidedock:" + (on ? "on" : "off")))} />,
  }),

  chord("global"),
  chord("previous"),
  chord("next"),
  {
    page: "keys",
    name: "数字键切服",
    control: (c) => <Choice label="数字键切服" value={c.prefs.shortcuts.digits || "primary"} set={(v) => saveShortcut(c, "digits", v)} items={[["primary", c.mac ? "⌘ 1–9" : "Ctrl+1–9"], ["alt", c.mac ? "⌥ 1–9" : "Alt+1–9"], ["off", "关"]]} />,
  },

  { page: "upd", name: "版本与更新", sub: (c) => c.st.version || undefined, control: (c) => <UpdateControl c={c} /> },
  {
    page: "upd",
    name: "Beta 更新",
    shown: (c) => typeof c.prefs.update.beta === "boolean",
    control: (c) => <Switch label={w("Beta 更新")} on={!!c.prefs.update.beta} onChange={(on) => (c.patch({ update: { ...c.prefs.update, beta: on } }), ask("ir:beta:" + (on ? "on" : "off")))} />,
  },
  { page: "upd", name: "重启应用", shown: (c) => !!c.prefs.update.canRestart, control: () => <WordKey label={w("重启")} sure={w("确认重启")} run={() => ask("ir:restart")} /> },
];
