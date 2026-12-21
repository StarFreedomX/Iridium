// Unified channel stage: shares ONE top-bar trigger key (StageKey) and ONE top-right overlay slot
// (StageOverlay) across ICU live desktop preview and interactive web pages (static file/dir,
// reverse-proxied local services, and inline HTML links opened from chat messages).
import { useQueryClient } from "@tanstack/react-query";
import { Popover } from "@base-ui/react/popover";
import {
  Check,
  ExternalLink,
  Lock,
  Maximize2,
  Minimize2,
  Monitor,
  RotateCw,
  Trash2,
  Users,
  X,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api } from "../../api/client";
import type { WebPage } from "../../api/types.gen";
import { Choose, type ChooseOption } from "../../choose";
import { cuHostsQ, useApps, useHostAccess } from "../../data";
import { t, useLang } from "../../i18n";
import { isFar } from "../../node";
import { useAhead } from "../../prefetch";
import { errText, toast } from "../../toast";
import { cn, MonitorCodeIcon, PHONE, PopoverPortal, PopSurface, Tip, useMedia } from "../../ui";
import { CUScreenOverlay } from "./cuscreen";
import {
  closeInlineWebPage,
  collapseStageOutside,
  hideStage,
  setStageExpanded,
  setStageTab,
  toggleStage,
  useResolvedStage,
  webpagesQ,
  type InlineStagePage,
} from "./stagestate";

const KEY_MINI = "g-press grid size-6 shrink-0 place-items-center rounded-md text-ink-3 hover:g-picked hover:text-ink disabled:opacity-40 pointer-coarse:size-7";
const KEY_BAR = "g-press grid size-6 shrink-0 place-items-center rounded-md text-ink-2 hover:g-picked hover:text-ink disabled:opacity-40 pointer-coarse:size-7";

function readThemeVars(): { theme: "light" | "dark"; vars: Record<string, string> } {
  const root = document.documentElement;
  const theme = root.dataset.theme === "dark" ? "dark" : "light";
  const cs = getComputedStyle(root);
  const pick = (name: string) => cs.getPropertyValue(name).trim();
  const vars: Record<string, string> = {};
  const map: [string, string][] = [
    ["--ir-paper", "--paper"],
    ["--ir-ink", "--ink"],
    ["--ir-ink-2", "--ink-2"],
    ["--ir-ink-3", "--ink-3"],
    ["--ir-fill", "--fill"],
    ["--ir-edge", "--edge"],
    ["--ir-run", "--run"],
    ["--ir-need", "--need"],
    ["--ir-err", "--err"],
  ];
  for (const [dst, src] of map) {
    const v = pick(src);
    if (v) vars[dst] = v;
  }
  return { theme, vars };
}

function appendStageParams(baseUrl: string, theme: "light" | "dark", layout: "desktop" | "phone", rev: number): string {
  try {
    const u = new URL(baseUrl, window.location.origin);
    u.searchParams.set("theme", theme);
    u.searchParams.set("layout", layout);
    if (rev > 0) u.searchParams.set("_r", String(rev));
    return u.pathname + u.search;
  } catch {
    return baseUrl;
  }
}

/** Unified top-bar trigger key for ICU + interactive web pages.
 *  - Shows MonitorCodeIcon (</> inside monitor) whenever web pages exist, Monitor when only ICU.
 *  - On PHONE layout, hides completely when idle (0 web pages & ICU inactive) to preserve title width. */
export function StageKey({ id }: { id: string }) {
  useLang();
  const qc = useQueryClient();
  const full = useHostAccess();
  const phone = useMedia(PHONE);
  const far = isFar(id);
  const stage = useResolvedStage(id, full);

  const ahead = useAhead(() => {
    if (full && !far) void qc.prefetchQuery(cuHostsQ);
    if (!far && id) void qc.prefetchQuery(webpagesQ(id));
  }, [qc, full, far, id]);

  const available = (full && !far) || stage.hasWebPages;
  if (!available) return null;
  // On phone portrait layout, take 0px when idle; manual ICU lives inside the ⋯ menu.
  if (phone && !stage.shown && !stage.cuActive && !stage.hasWebPages) return null;

  const defaultTab = stage.activeTab || (stage.hasWebPages ? stage.pages[0]?.id || stage.inlines[0]?.id || "cu" : "cu");
  const label = stage.hasWebPages ? t("stage.title") : t("cu.screen");

  return (
    <Tip label={label} side="bottom">
      <button
        type="button"
        data-stage-trigger=""
        aria-label={label}
        aria-pressed={stage.shown}
        {...ahead}
        onClick={() => toggleStage(id, stage.shown, defaultTab, stage.latestAt)}
        className={cn(
          "g-press relative grid shrink-0 place-items-center rounded-md text-ink-2 hover:g-picked hover:text-ink",
          phone ? "h-9 w-8" : "size-8 pointer-coarse:size-10",
          stage.shown && "g-picked text-ink",
        )}
      >
        {stage.hasWebPages ? <MonitorCodeIcon size={16} /> : <Monitor size={15} />}
        {stage.itemCount > 1 ? (
          <span
            aria-hidden
            className="absolute top-0.5 right-0.5 grid h-3.5 min-w-3.5 place-items-center rounded-full bg-run px-0.5 text-[9px] leading-none font-semibold text-white tabular-nums"
            style={{ boxShadow: "0 0 0 1.5px var(--paper)" }}
          >
            {stage.itemCount}
          </span>
        ) : stage.liveDot ? (
          <span
            aria-hidden
            className="absolute top-1.5 right-1.5 size-1.5 rounded-full bg-run"
            style={{ boxShadow: "0 0 0 1.5px var(--paper)" }}
          />
        ) : null}
      </button>
    </Tip>
  );
}

/** Per-webpage access scope control (All / Members / Selected members) for managers. */
function AccessControl({ channelId, page }: { channelId: string; page: WebPage }) {
  const qc = useQueryClient();
  const apps = useApps().data;
  const [busy, setBusy] = useState(false);
  const [pickOpen, setPickOpen] = useState(false);

  const logins = useMemo(() => {
    const out: { id: string; name: string }[] = [];
    const seen = new Set<string>();
    for (const l of apps?.logins ?? []) {
      if (!l.id || seen.has(l.id)) continue;
      seen.add(l.id);
      out.push({ id: l.id, name: l.name || l.id });
    }
    return out;
  }, [apps?.logins]);

  const update = async (access: string, allowUsers?: string[]) => {
    setBusy(true);
    try {
      await api.patchWebPage(page.id, {
        access,
        ...(allowUsers !== undefined ? { allow_users: allowUsers } : {}),
      });
      await qc.invalidateQueries({ queryKey: ["webpages", channelId] });
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    } finally {
      setBusy(false);
    }
  };

  const options: ChooseOption[] = [
    { value: "all", label: t("stage.access.all") },
    { value: "members", label: t("stage.access.members") },
    { value: "selected", label: t("stage.access.selected") },
  ];

  const selectedSet = useMemo(() => new Set(page.allow_users ?? []), [page.allow_users]);

  const toggleUser = (uid: string) => {
    const next = new Set(selectedSet);
    if (next.has(uid)) next.delete(uid);
    else next.add(uid);
    void update("selected", Array.from(next));
  };

  return (
    <div className="flex shrink-0 items-center gap-1">
      <div className="w-22 shrink-0">
        <Choose
          compact
          align="end"
          label={t("stage.access")}
          value={page.access || "all"}
          options={options}
          onChange={(v) => {
            if (v === "selected") {
              void update("selected", page.allow_users ?? []);
              setPickOpen(true);
            } else {
              setPickOpen(false);
              void update(v);
            }
          }}
          popupClassName="min-w-28"
        />
      </div>
      {page.access === "selected" && (
        <Popover.Root open={pickOpen} onOpenChange={setPickOpen}>
          <Tip label={t("stage.selectUsers")} side="bottom">
            <Popover.Trigger
              render={
                <button
                  type="button"
                  disabled={busy}
                  aria-label={t("stage.selectUsers")}
                  className="g-press flex h-6 shrink-0 items-center gap-1 rounded-md border border-edge bg-paper px-1.5 text-[11px] text-ink-2 hover:g-picked hover:text-ink"
                >
                  <Users size={11} />
                  <span className="tabular-nums">{selectedSet.size}</span>
                </button>
              }
            />
          </Tip>
          <PopoverPortal>
            <Popover.Positioner side="bottom" align="end" sideOffset={6} className="z-60">
              <Popover.Popup data-overlay-keep="" className="w-48">
                <PopSurface className="max-h-56 overflow-y-auto p-1">
                  <div className="px-2 py-1 text-[11px] font-medium text-ink-3">{t("stage.selectUsers")}</div>
                  {logins.length === 0 ? (
                    <div className="px-2 py-2 text-xs text-ink-3">—</div>
                  ) : (
                    logins.map((u) => {
                      const on = selectedSet.has(u.id);
                      return (
                        <button
                          key={u.id}
                          type="button"
                          onClick={() => toggleUser(u.id)}
                          className="g-press flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs text-ink hover:g-picked"
                        >
                          <span className={cn("grid size-3.5 shrink-0 place-items-center rounded border", on ? "border-ink bg-ink text-on-ink" : "border-edge")}>
                            {on && <Check size={10} />}
                          </span>
                          <span className="min-w-0 flex-1 truncate">{u.name}</span>
                        </button>
                      );
                    })
                  )}
                </PopSurface>
              </Popover.Popup>
            </Popover.Positioner>
          </PopoverPortal>
        </Popover.Root>
      )}
    </div>
  );
}

/** Isolated sandboxed iframe with live host theme & layout (desktop/phone) postMessage sync. */
function SandboxedWebFrame({ src, title, layout, reloadRev }: { src: string; title: string; layout: "desktop" | "phone"; reloadRev: number }) {
  const frameRef = useRef<HTMLIFrameElement>(null);
  const [theme, setTheme] = useState<"light" | "dark">(() => (typeof document !== "undefined" && document.documentElement.dataset.theme === "dark" ? "dark" : "light"));

  const pushTheme = useCallback(() => {
    const win = frameRef.current?.contentWindow;
    if (!win) return;
    const { theme: th, vars } = readThemeVars();
    win.postMessage({ type: "ir-stage-theme", theme: th, layout, vars }, "*");
  }, [layout]);

  useEffect(() => {
    const root = document.documentElement;
    const obs = new MutationObserver(() => {
      const next = root.dataset.theme === "dark" ? "dark" : "light";
      setTheme(next);
      pushTheme();
    });
    obs.observe(root, { attributes: true, attributeFilter: ["data-theme"] });
    return () => obs.disconnect();
  }, [pushTheme]);

  useEffect(() => {
    pushTheme();
  }, [layout, pushTheme]);

  const fullSrc = useMemo(() => appendStageParams(src, theme, layout, reloadRev), [src, theme, layout, reloadRev]);

  return (
    <iframe
      ref={frameRef}
      key={`${src}#${reloadRev}`}
      title={title}
      src={fullSrc}
      sandbox="allow-scripts allow-forms allow-downloads allow-popups"
      referrerPolicy="no-referrer"
      onLoad={pushTheme}
      className="block size-full min-h-0 flex-1 border-0 bg-paper"
    />
  );
}

/** Unified top-right floating window + expanded modal inside ChannelPage.
 *  Never spawns two competing overlays: ICU and all interactive web pages share one container. */
export function StageOverlay({ id }: { id: string }) {
  useLang();
  const qc = useQueryClient();
  const full = useHostAccess();
  const phone = useMedia(PHONE);
  const far = isFar(id);
  const stage = useResolvedStage(id, full);
  const [reloadRev, setReloadRev] = useState(0);
  const asideRef = useRef<HTMLElement>(null);

  const webOpen = stage.shown && !!stage.activeTab && stage.activeTab !== "cu";
  const latestAt = stage.latestAt;
  const cuSeq = stage.cuLive?.seq ?? 0;

  useEffect(() => {
    if (!webOpen) return;
    const onPointerDown = (e: PointerEvent) => {
      if (e.pointerType === "mouse" && e.button !== 0) return;
      const target = e.target instanceof Element ? e.target : null;
      if (!target) return;
      if (asideRef.current?.contains(target)) return;
      if (target.closest("[data-stage-trigger], [data-overlay-keep], [role='listbox'], [role='dialog'], [role='alertdialog']")) return;
      collapseStageOutside(id, latestAt, cuSeq);
    };
    document.addEventListener("pointerdown", onPointerDown, true);
    return () => document.removeEventListener("pointerdown", onPointerDown, true);
  }, [webOpen, id, latestAt, cuSeq]);

  if (!stage.shown || !stage.activeTab) return null;

  // Build unified switcher options whenever multiple stage items exist.
  const canCU = full && !far;
  const includeCU = canCU && (stage.cuActive || stage.activeTab === "cu" || stage.hasWebPages);
  type SwitchItem = { id: string; label: string; dot?: boolean; kind: "cu" | "static" | "service" | "inline" };
  const items: SwitchItem[] = [];
  if (includeCU) {
    items.push({ id: "cu", label: t("stage.cu"), dot: stage.cuActive, kind: "cu" });
  }
  for (const p of stage.pages) {
    items.push({ id: p.id, label: p.title, dot: p.kind === "service" && p.proc_state === "running", kind: p.kind === "service" ? "service" : "static" });
  }
  for (const inl of stage.inlines) {
    items.push({ id: inl.id, label: inl.title, kind: "inline" });
  }

  const showSwitcher = items.length > 1;
  const switchOptions: ChooseOption[] = items.map((it) => ({
    value: it.id,
    label: (
      <span className="flex min-w-0 items-center gap-1.5">
        {it.kind === "cu" ? <Monitor size={12} className="shrink-0 text-ink-2" /> : <MonitorCodeIcon size={12} className="shrink-0 text-ink-2" />}
        <span className="truncate">{it.label}</span>
        {it.dot && <span aria-hidden className="ml-auto size-1.5 shrink-0 rounded-full bg-run" />}
      </span>
    ),
  }));

  const switcher = showSwitcher ? (
    stage.expanded && !phone && items.length <= 4 ? (
      <div className="flex shrink-0 items-center gap-0.5 rounded-md bg-fill p-0.5">
        {items.map((it) => {
          const active = it.id === stage.activeTab;
          return (
            <button
              key={it.id}
              type="button"
              onClick={() => setStageTab(id, it.id)}
              className={cn(
                "g-press flex h-6 max-w-36 items-center gap-1 rounded px-2 text-[11px] transition-colors",
                active ? "bg-paper font-semibold text-ink shadow-xs" : "text-ink-2 hover:text-ink",
              )}
            >
              {it.dot && <span aria-hidden className="size-1.5 shrink-0 rounded-full bg-run" />}
              <span className="truncate">{it.label}</span>
            </button>
          );
        })}
      </div>
    ) : (
      <div className="flex min-w-0 max-w-36 shrink sm:max-w-44">
        <Choose
          compact
          align="start"
          label={t("stage.title")}
          value={stage.activeTab}
          options={switchOptions}
          onChange={(v) => setStageTab(id, v)}
          popupClassName="min-w-[max(var(--anchor-width),10.5rem)]"
        />
      </div>
    )
  ) : null;

  // 1. ICU tab: host the real CUScreenOverlay in this exact slot with the shared switcher.
  if (stage.activeTab === "cu") {
    return (
      <CUScreenOverlay
        id={id}
        forceVisible
        switcher={switcher}
        expanded={stage.expanded}
        onExpandedChange={(v) => setStageExpanded(id, v)}
        onOutsideDismiss={() => collapseStageOutside(id, latestAt, cuSeq)}
      />
    );
  }

  // 2. Interactive web page tab (mounted static/service OR ephemeral inline HTML).
  const mounted: WebPage | undefined = stage.pages.find((p) => p.id === stage.activeTab);
  const inline: InlineStagePage | undefined = !mounted ? stage.inlines.find((x) => x.id === stage.activeTab) : undefined;
  if (!mounted && !inline) return null;

  const title = mounted ? mounted.title : inline!.title;
  const serveURL = mounted ? (mounted.allowed ? mounted.serve_url : "") : inline!.url;
  const isRunning = mounted?.kind === "service" && mounted.proc_state === "running";
  const kindTag = mounted
    ? mounted.kind === "service"
      ? `${t("stage.service")}${mounted.port ? ` :${mounted.port}` : ""}`
      : t("stage.static")
    : t("stage.static");

  const removePage = async () => {
    if (inline) {
      closeInlineWebPage(id, inline.id);
      if (stage.pages.length === 0 && !stage.cuActive) hideStage(id, stage.latestAt);
      return;
    }
    if (!mounted) return;
    try {
      await api.deleteWebPage(mounted.id);
      await qc.invalidateQueries({ queryKey: ["webpages", id] });
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    }
  };

  // Collapsed mini state:
  // - Phone: ultra-slim 36px single-row floating strip right below the 42px top bar.
  // - Desktop: compact w-60 card in the exact top-right CUScreenOverlay corner.
  if (!stage.expanded) {
    if (phone) {
      return (
        <aside
          ref={asideRef}
          aria-label={title}
          className="g-fade glass thick float absolute inset-x-2 top-11.5 z-20 flex h-9 items-center gap-1.5 overflow-hidden rounded-lg px-2 select-none"
        >
          <span aria-hidden className={cn("size-1.5 shrink-0 rounded-full", isRunning ? "bg-run" : "bg-ink-3")} />
          {switcher ? (
            switcher
          ) : (
            <button
              type="button"
              onClick={() => setStageExpanded(id, true)}
              className="min-w-0 flex-1 truncate text-left text-xs font-semibold text-ink"
            >
              {title}
            </button>
          )}
          <span className="shrink-0 rounded bg-fill px-1.5 py-0.5 text-[10px] text-ink-3 tabular-nums">{kindTag}</span>
          <div className="ml-auto flex shrink-0 items-center gap-0.5">
            <Tip label={t("stage.expand")} side="bottom">
              <button
                type="button"
                aria-label={t("stage.expand")}
                onClick={() => setStageExpanded(id, true)}
                className={cn(KEY_MINI, "bg-fill/80 text-ink")}
              >
                <Maximize2 size={12} />
              </button>
            </Tip>
            <Tip label={t("stage.hide")} side="bottom">
              <button
                type="button"
                aria-label={t("stage.hide")}
                onClick={() => hideStage(id, stage.latestAt)}
                className={KEY_MINI}
              >
                <X size={12} />
              </button>
            </Tip>
          </div>
        </aside>
      );
    }

    return (
      <aside
        ref={asideRef}
        aria-label={title}
        className="g-fade glass thick float absolute top-13 right-3 z-20 flex w-60 flex-col overflow-hidden rounded-lg select-none"
      >
        <div className="flex h-8 shrink-0 items-center gap-1 border-b border-edge px-1.5 text-xs text-ink-2">
          {switcher ? (
            switcher
          ) : (
            <span className="flex min-w-0 flex-1 items-center gap-1.5 px-1 font-semibold text-ink">
              <span aria-hidden className={cn("size-1.5 shrink-0 rounded-full", isRunning ? "bg-run" : "bg-ink-3")} />
              <span className="truncate">{title}</span>
            </span>
          )}
          <div className="ml-auto flex shrink-0 items-center gap-0.5">
            <Tip label={t("stage.expand")} side="bottom">
              <button
                type="button"
                aria-label={t("stage.expand")}
                onClick={() => setStageExpanded(id, true)}
                className={KEY_MINI}
              >
                <Maximize2 size={11} />
              </button>
            </Tip>
            <Tip label={t("stage.hide")} side="bottom">
              <button
                type="button"
                aria-label={t("stage.hide")}
                onClick={() => hideStage(id, stage.latestAt)}
                className={KEY_MINI}
              >
                <X size={11} />
              </button>
            </Tip>
          </div>
        </div>
        <div className="flex flex-col gap-2 p-2.5">
          <div className="flex items-center justify-between gap-2 text-[11px] text-ink-2">
            <span className="truncate tabular-nums">{kindTag}</span>
            {mounted?.kind === "service" && mounted.proc_state && (
              <span className={cn("shrink-0 rounded px-1.5 py-0.5 text-[10px] font-medium", isRunning ? "bg-run/15 text-run" : "bg-fill text-ink-3")}>
                {mounted.proc_state}
              </span>
            )}
          </div>
          <button
            type="button"
            onClick={() => setStageExpanded(id, true)}
            className="g-press flex h-7.5 w-full items-center justify-center gap-1.5 rounded-md bg-ink text-xs font-medium text-on-ink hover:opacity-92"
          >
            <span>{t("stage.expand")}</span>
            <Maximize2 size={11} />
          </button>
        </div>
      </aside>
    );
  }

  // Expanded modal state (matches CUScreenOverlay expanded geometry, never covers sidebar or phone bottom dock).
  return (
    <aside
      ref={asideRef}
      aria-label={title}
      className={cn(
        "g-fade glass thick float absolute flex flex-col overflow-hidden rounded-lg select-none",
        phone
          ? "inset-x-2 top-11.5 bottom-[var(--phone-stage-foot)] z-45"
          : "inset-x-3 top-12.5 z-30 mx-auto h-[calc(100%-3.75rem)] max-w-5xl",
      )}
    >
      <div className="flex h-9 shrink-0 items-center gap-1.5 border-b border-edge px-2 text-xs text-ink-2">
        {switcher ? (
          switcher
        ) : (
          <span className="flex min-w-0 items-center gap-1.5 font-semibold text-ink">
            <MonitorCodeIcon size={14} className="shrink-0 text-ink-2" />
            <span className="truncate">{title}</span>
          </span>
        )}
        {!phone && <span className="shrink-0 text-[11px] text-ink-3 tabular-nums">{kindTag}</span>}

        <div className="ml-auto flex shrink-0 items-center gap-1">
          {mounted?.can_manage && !phone && <AccessControl channelId={id} page={mounted} />}
          {serveURL && (
            <Tip label={t("stage.reload")} side="bottom">
              <button
                type="button"
                aria-label={t("stage.reload")}
                onClick={() => setReloadRev((r) => r + 1)}
                className={KEY_BAR}
              >
                <RotateCw size={12} />
              </button>
            </Tip>
          )}
          {serveURL && !phone && (
            <Tip label={t("stage.newTab")} side="bottom">
              <a
                href={serveURL}
                target="_blank"
                rel="noopener noreferrer"
                aria-label={t("stage.newTab")}
                className={KEY_BAR}
              >
                <ExternalLink size={12} />
              </a>
            </Tip>
          )}
          {(mounted?.can_manage || inline) && (
            <Tip label={t("stage.remove")} side="bottom">
              <button
                type="button"
                aria-label={t("stage.remove")}
                onClick={() => void removePage()}
                className={cn(KEY_BAR, "hover:text-err")}
              >
                <Trash2 size={12} />
              </button>
            </Tip>
          )}
          <Tip label={t("stage.collapse")} side="bottom">
            <button
              type="button"
              aria-label={t("stage.collapse")}
              onClick={() => setStageExpanded(id, false)}
              className={KEY_BAR}
            >
              <Minimize2 size={12} />
            </button>
          </Tip>
        </div>
      </div>

      {mounted && !mounted.allowed ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-ink-3">
          <Lock size={20} />
          <span className="text-sm">{t("stage.restricted")}</span>
        </div>
      ) : serveURL ? (
        <SandboxedWebFrame src={serveURL} title={title} layout={phone ? "phone" : "desktop"} reloadRev={reloadRev} />
      ) : (
        <div className="flex flex-1 items-center justify-center p-6 text-sm text-ink-3">—</div>
      )}
    </aside>
  );
}
