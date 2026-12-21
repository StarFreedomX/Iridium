// Non-modal top-anchored Managed Processes floating overlay (prochost + procmon), mirroring
// CUScreenOverlay's non-blocking geometry so users can continue switching channels and chatting.
import { useQueryClient } from "@tanstack/react-query";
import { useQuery } from "./api/query";
import { FileText, Play, Plus, RefreshCw, RotateCw, Square, Trash2, X } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { api } from "./api/client";
import type { ManagedProc, ProcSample } from "./api/types.gen";
import { t, useLang } from "./i18n";
import { closeProcs, procsQ, useProcsOpen } from "./procsopen";
import { openChat } from "./route";
import { errText, toast } from "./toast";
import { cn, IconKey, IrMark, PHONE, useMedia } from "./ui";

function formatBytes(n?: number): string {
  if (!n || n <= 0) return "0 B";
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(n < 10 * 1024 ? 1 : 0)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(n < 100 * 1024 * 1024 ? 1 : 0)} MB`;
  return `${(n / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

function formatCPU(v?: number): string {
  if (!v || v <= 0.05) return "0%";
  return `${v.toFixed(v >= 10 ? 0 : 1)}%`;
}

function formatUptime(startedAt?: number): string {
  if (!startedAt || startedAt <= 0) return "";
  const sec = Math.max(0, Math.floor((Date.now() - startedAt) / 1000));
  if (sec < 60) return `${sec}s`;
  const min = Math.floor(sec / 60);
  if (min < 60) return `${min}m`;
  const hr = Math.floor(min / 60);
  const remMin = min % 60;
  if (hr < 24) return remMin ? `${hr}h ${remMin}m` : `${hr}h`;
  const days = Math.floor(hr / 24);
  const remHr = hr % 24;
  return remHr ? `${days}d ${remHr}h` : `${days}d`;
}

/** Splits a shell-style command line into argv tokens (respects single/double quotes). */
export function parseArgv(line: string): string[] {
  const out: string[] = [];
  let cur = "";
  let quote: "'" | '"' | "" = "";
  let has = false;
  for (let i = 0; i < line.length; i++) {
    const ch = line[i]!;
    if (quote) {
      if (ch === quote) {
        quote = "";
      } else if (ch === "\\" && quote === '"' && i + 1 < line.length) {
        cur += line[++i]!;
      } else {
        cur += ch;
      }
      has = true;
      continue;
    }
    if (ch === "'" || ch === '"') {
      quote = ch;
      has = true;
      continue;
    }
    if (/\s/.test(ch)) {
      if (has) {
        out.push(cur);
        cur = "";
        has = false;
      }
      continue;
    }
    if (ch === "\\" && i + 1 < line.length) {
      cur += line[++i]!;
    } else {
      cur += ch;
    }
    has = true;
  }
  if (has) out.push(cur);
  return out;
}

function stateDot(state: string): string {
  switch (state) {
    case "running":
      return "bg-run";
    case "starting":
      return "bg-need";
    case "failed":
      return "bg-err";
    default:
      return "bg-ink-4/50";
  }
}

function stateLabel(state: string): string {
  switch (state) {
    case "running":
      return t("procs.running");
    case "starting":
      return t("procs.starting");
    case "failed":
      return t("procs.failed");
    default:
      return t("procs.stopped");
  }
}

function restartLabel(policy?: string): string {
  if (policy === "on-failure") return t("procs.restart.onFailure");
  if (policy === "always") return t("procs.restart.always");
  return "";
}

function MiniSparkline({ series }: { series?: ProcSample[] }) {
  if (!series || series.length < 2) return null;
  const vals = series.map((s) => s.cpuPercent);
  const max = Math.max(10, ...vals);
  const w = 68;
  const h = 18;
  const step = w / Math.max(1, vals.length - 1);
  const pts = vals.map((v, i) => `${(i * step).toFixed(1)},${(h - 2 - (v / max) * (h - 4)).toFixed(1)}`).join(" ");
  return (
    <svg width={w} height={h} viewBox={`0 0 ${w} ${h}`} aria-hidden="true" className="shrink-0 text-ink-3">
      <polyline fill="none" stroke="currentColor" strokeWidth="1.25" strokeLinejoin="round" strokeLinecap="round" points={pts} />
    </svg>
  );
}

/** Standalone Managed Processes window inside FileWindow. */
export default function ProcsWindow() {
  useLang();
  const open = useProcsOpen();
  const qc = useQueryClient();
  const { data, isFetching } = useQuery({
    ...procsQ,
    enabled: open,
    refetchInterval: open ? 2000 : false,
  });

  const [creating, setCreating] = useState(false);
  const [name, setName] = useState("");
  const [cmdLine, setCmdLine] = useState("");
  const [cwd, setCwd] = useState("");
  const [port, setPort] = useState("");
  const [restart, setRestart] = useState<"no" | "on-failure" | "always">("on-failure");
  const [busyID, setBusyID] = useState<string | null>(null);
  const [logTarget, setLogTarget] = useState<{ id: string; name: string } | null>(null);
  const [logStream, setLogStream] = useState<"all" | "out" | "err">("all");

  const {
    data: logs,
    isFetching: logsLoading,
    refetch: refetchLogs,
  } = useQuery({
    queryKey: ["proc-logs", logTarget?.id, logStream],
    queryFn: () => api.procLogs(logTarget!.id, { tail: 200, stream: logStream }),
    enabled: open && !!logTarget,
    refetchInterval: open && !!logTarget ? 3000 : false,
    meta: { inside: true },
  });

  const refresh = () => void qc.invalidateQueries({ queryKey: ["procs"] });

  const runAction = async (id: string, fn: () => Promise<unknown>) => {
    setBusyID(id);
    try {
      await fn();
      refresh();
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    } finally {
      setBusyID(null);
    }
  };

  const onCreate = async (e: FormEvent) => {
    e.preventDefault();
    const argv = parseArgv(cmdLine);
    if (!argv.length) return;
    const pNum = port.trim() ? Number(port.trim()) : 0;
    if (port.trim() && (!Number.isInteger(pNum) || pNum < 1 || pNum > 65535)) {
      toast(t("err.action"), { error: true, description: "Invalid port (1-65535)" });
      return;
    }
    setBusyID("__create__");
    try {
      await api.createProc({
        name: name.trim() || argv[0]!,
        argv,
        cwd: cwd.trim() || undefined,
        restart,
        port: pNum || undefined,
      });
      setName("");
      setCmdLine("");
      setCwd("");
      setPort("");
      setCreating(false);
      refresh();
    } catch (err) {
      toast(t("err.action"), { error: true, description: errText(err) });
    } finally {
      setBusyID(null);
    }
  };

  const onClearAgents = async (all: boolean) => {
    setBusyID("__clear__");
    try {
      const res = await api.clearProcAgents(all);
      toast(t("procs.clearedAgents", { n: res.stopped }));
      refresh();
    } catch (err) {
      toast(t("err.action"), { error: true, description: errText(err) });
    } finally {
      setBusyID(null);
    }
  };

  const procs = data?.procs ?? [];
  const services = procs.filter((p) => p.kind === "service");
  const agents = procs.filter((p) => p.kind === "agent");
  const system = procs.filter((p) => p.kind !== "service" && p.kind !== "agent");
  const idleAgents = agents.filter((a) => !a.busy).length;
  const total = data?.total;
  const phone = useMedia(PHONE);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !e.defaultPrevented) {
        const tag = (e.target as HTMLElement | null)?.tagName;
        if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
        closeProcs();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  if (!open) return null;

  return (
    <aside
      aria-label={t("procs.title")}
      className={cn(
        "g-fade glass thick float absolute flex flex-col overflow-hidden rounded-lg outline-none",
        phone
          ? "inset-x-2 top-11.5 z-45 max-h-[calc(100%-var(--phone-stage-foot)-3.25rem)]"
          : "inset-x-3 top-12.5 z-35 mx-auto max-h-[min(68dvh,calc(100%-3.75rem))] max-w-4xl",
      )}
    >
      {/* Header */}
      <div className="flex shrink-0 flex-wrap items-center gap-2 border-b border-edge px-3.5 py-2">
        <span className="text-sm font-medium text-ink">{t("procs.title")}</span>
        {total && (
          <div className="flex items-center gap-2 text-xs text-ink-3 tabular-nums">
            <span>CPU {formatCPU(total.cpuPercent)}</span>
            <span>·</span>
            <span>{formatBytes(total.memBytes)}</span>
            <span>·</span>
            <span>{t("procs.count", { n: total.procs })}</span>
            <MiniSparkline series={data?.history} />
          </div>
        )}
        <div className="ml-auto flex items-center gap-1.5">
          {agents.length > 0 && (
            <button
              type="button"
              disabled={busyID !== null}
              onClick={() => void onClearAgents(idleAgents === 0)}
              className="g-press h-7 rounded-md border border-edge px-2.5 text-xs text-ink-2 hover:g-picked hover:text-ink disabled:opacity-45"
            >
              {idleAgents > 0 ? `${t("procs.clearAgents")} (${idleAgents})` : `${t("procs.clearAllAgents")} (${agents.length})`}
            </button>
          )}
          <button
            type="button"
            onClick={() => setCreating((v) => !v)}
            className={cn(
              "g-press inline-flex h-7 items-center gap-1 rounded-md border border-edge px-2.5 text-xs text-ink-2 hover:g-picked hover:text-ink",
              creating && "g-picked font-medium text-ink",
            )}
          >
            <Plus size={13} aria-hidden="true" />
            <span>{t("procs.new")}</span>
          </button>
          <IconKey label={t("procs.refresh")} onClick={refresh} className="size-7">
            <RefreshCw size={13} className={cn(isFetching && "animate-spin")} />
          </IconKey>
          <IconKey label={t("nav.close")} onClick={closeProcs} className="size-7">
            <X size={14} />
          </IconKey>
        </div>
      </div>

        {/* Inline new-service form */}
        {creating && (
          <form onSubmit={(e) => void onCreate(e)} className="shrink-0 border-b border-edge bg-wash px-4 py-3 text-xs">
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <input
                type="text"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder={t("procs.name")}
                className="h-8 rounded-md border border-edge bg-paper px-2.5 text-xs text-ink outline-none focus:border-ink-3"
              />
              <input
                type="text"
                required
                value={cmdLine}
                onChange={(e) => setCmdLine(e.target.value)}
                placeholder={t("procs.cmd")}
                className="h-8 rounded-md border border-edge bg-paper px-2.5 font-mono text-xs text-ink outline-none focus:border-ink-3"
              />
              <input
                type="text"
                value={cwd}
                onChange={(e) => setCwd(e.target.value)}
                placeholder={t("procs.cwd")}
                className="h-8 rounded-md border border-edge bg-paper px-2.5 font-mono text-xs text-ink outline-none focus:border-ink-3"
              />
              <div className="flex items-center gap-2">
                <input
                  type="text"
                  inputMode="numeric"
                  value={port}
                  onChange={(e) => setPort(e.target.value)}
                  placeholder={t("procs.port")}
                  className="h-8 w-28 rounded-md border border-edge bg-paper px-2.5 font-mono text-xs text-ink outline-none focus:border-ink-3"
                />
                <select
                  aria-label={t("procs.restartPolicy")}
                  value={restart}
                  onChange={(e) => setRestart(e.target.value as "no" | "on-failure" | "always")}
                  className="h-8 flex-1 rounded-md border border-edge bg-paper px-2 text-xs text-ink outline-none focus:border-ink-3"
                >
                  <option value="no">{t("procs.restart.no")}</option>
                  <option value="on-failure">{t("procs.restart.onFailure")}</option>
                  <option value="always">{t("procs.restart.always")}</option>
                </select>
              </div>
            </div>
            <div className="mt-2.5 flex items-center justify-end gap-1.5">
              <button type="button" onClick={() => setCreating(false)} className="g-press h-7 rounded-md px-2.5 text-xs text-ink-3 hover:text-ink">
                {t("procs.cancel")}
              </button>
              <button
                type="submit"
                disabled={busyID !== null || !cmdLine.trim()}
                className="g-press h-7 rounded-md bg-ink px-3 text-xs font-medium text-on-ink disabled:opacity-45"
              >
                {t("procs.create")}
              </button>
            </div>
          </form>
        )}

        {/* Main list */}
        <div className="no-bar min-h-0 flex-1 overflow-y-auto px-4 py-3">
          {procs.length === 0 ? (
            <p className="m-0 py-14 text-center text-sm text-ink-4">{t("procs.empty")}</p>
          ) : (
            <div className="flex flex-col gap-5">
              {system.length > 0 && (
                <ProcSection title={t("procs.system")} count={system.length}>
                  {system.map((p) => (
                    <ProcRow
                      key={p.id}
                      p={p}
                      busy={busyID === p.id}
                      displayName={p.kind === "tunnel" ? t("procs.tunnel") : p.name}
                      onLogs={p.dir ? () => setLogTarget({ id: p.id, name: p.kind === "tunnel" ? t("procs.tunnel") : p.name }) : undefined}
                    />
                  ))}
                </ProcSection>
              )}

              {services.length > 0 && (
                <ProcSection title={t("procs.services")} count={services.length}>
                  {services.map((p) => (
                    <ProcRow
                      key={p.id}
                      p={p}
                      busy={busyID === p.id}
                      onStart={() => void runAction(p.id, () => api.startProc(p.id))}
                      onStop={() => void runAction(p.id, () => api.stopProc(p.id))}
                      onRestart={() => void runAction(p.id, () => api.restartProc(p.id))}
                      onLogs={() => setLogTarget({ id: p.id, name: p.name })}
                      onDelete={() => {
                        if (logTarget?.id === p.id) setLogTarget(null);
                        void runAction(p.id, () => api.deleteProc(p.id));
                      }}
                    />
                  ))}
                </ProcSection>
              )}

              {agents.length > 0 && (
                <ProcSection title={t("procs.agents")} count={agents.length}>
                  {agents.map((p) => (
                    <ProcRow
                      key={p.id}
                      p={p}
                      busy={busyID === p.id}
                      onStop={() => void runAction(p.id, () => api.stopProc(p.id))}
                      onLogs={() => setLogTarget({ id: p.id, name: p.name })}
                      onOpenChannel={(chID) => {
                        closeProcs();
                        openChat(chID);
                      }}
                    />
                  ))}
                </ProcSection>
              )}
            </div>
          )}
        </div>

        {/* Log drawer */}
        {logTarget && (
          <div className="flex h-56 shrink-0 flex-col border-t border-edge bg-wash">
            <div className="flex h-8 shrink-0 items-center gap-2 border-b border-edge px-3 text-xs">
              <FileText size={13} className="shrink-0 text-ink-3" />
              <span className="min-w-0 truncate font-medium text-ink">{logTarget.name}</span>
              <div className="ml-2 flex items-center gap-0.5">
                {(["all", "out", "err"] as const).map((st) => (
                  <button
                    key={st}
                    type="button"
                    onClick={() => setLogStream(st)}
                    className={cn(
                      "g-press rounded px-1.5 py-0.5 text-[11px] text-ink-3 hover:text-ink",
                      logStream === st && "g-picked font-medium text-ink",
                    )}
                  >
                    {st === "all" ? "All" : st === "out" ? t("procs.stdout") : t("procs.stderr")}
                  </button>
                ))}
              </div>
              <div className="ml-auto flex items-center gap-0.5">
                <IconKey label={t("procs.refresh")} onClick={() => void refetchLogs()} className="size-6">
                  <RefreshCw size={12} className={cn(logsLoading && "animate-spin")} />
                </IconKey>
                <IconKey label={t("nav.close")} onClick={() => setLogTarget(null)} className="size-6">
                  <X size={13} />
                </IconKey>
              </div>
            </div>
            <pre className="no-bar m-0 min-h-0 flex-1 overflow-auto px-3 py-2 font-mono text-[11.5px] leading-[1.5] break-all whitespace-pre-wrap text-ink-2 select-text">
              {logs?.out || logs?.err ? (
                <>
                  {logs.out}
                  {logs.out && logs.err ? "\n--- stderr ---\n" : ""}
                  {logs.err && <span className="text-err">{logs.err}</span>}
                </>
              ) : (
                <span className="text-ink-4">{t("procs.noLogs")}</span>
              )}
            </pre>
          </div>
        )}
    </aside>
  );
}

function ProcSection({ title, count, children }: { title: string; count: number; children: React.ReactNode }) {
  return (
    <section>
      <div className="mb-1.5 flex items-center gap-1.5 px-1 text-xs font-medium text-ink-3">
        <span>{title}</span>
        <span className="tabular-nums opacity-75">{count}</span>
      </div>
      <div className="divide-y divide-edge border-y border-edge">{children}</div>
    </section>
  );
}

function ProcRow({
  p,
  busy,
  displayName,
  onStart,
  onStop,
  onRestart,
  onLogs,
  onDelete,
  onOpenChannel,
}: {
  p: ManagedProc;
  busy: boolean;
  displayName?: string;
  onStart?: () => void;
  onStop?: () => void;
  onRestart?: () => void;
  onLogs?: () => void;
  onDelete?: () => void;
  onOpenChannel?: (id: string) => void;
}) {
  const running = p.state === "running" || p.state === "starting";
  const rLabel = restartLabel(p.restart);
  const uptime = running ? formatUptime(p.startedAt) : "";
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 px-1 py-2.5 text-sm">
      {p.kind === "self" ? (
        <span className="relative grid shrink-0 place-items-center">
          <IrMark size={16} className="text-ink" />
          <span aria-hidden className="absolute -right-0.5 -bottom-0.5 size-1.5 rounded-full bg-run ring-[1.5px] ring-paper" />
        </span>
      ) : (
        <span className={cn("size-2 shrink-0 rounded-full", stateDot(p.state))} title={stateLabel(p.state)} />
      )}
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="truncate font-medium text-ink">{displayName ?? p.name}</span>
          {p.version && <span className="rounded bg-fill px-1.5 py-0.5 font-mono text-[11px] text-ink-3">{p.version}</span>}
          {p.agent && <span className="rounded bg-fill px-1.5 py-0.5 text-[11px] text-ink-3">{p.agent}</span>}
          {p.busy && <span className="rounded bg-run/15 px-1.5 py-0.5 text-[11px] text-run">{t("procs.busy")}</span>}
          {p.port ? <span className="rounded bg-fill px-1.5 py-0.5 font-mono text-[11px] text-ink-3">:{p.port}</span> : null}
          {rLabel && <span className="rounded bg-fill px-1.5 py-0.5 text-[11px] text-ink-3">{rLabel}</span>}
          {uptime && <span className="text-[11px] text-ink-3 tabular-nums">{uptime}</span>}
          {p.restartRequired && <span className="rounded bg-need/15 px-1.5 py-0.5 text-[11px] text-need">{t("procs.restartRequired")}</span>}
          {!running && <span className="text-xs text-ink-3">{stateLabel(p.state)}</span>}
        </div>
        {p.argv && p.argv.length > 0 && (
          <div className="mt-0.5 truncate font-mono text-[11.5px] text-ink-3">{p.argv.join(" ")}</div>
        )}
        {p.channels && p.channels.length > 0 && (
          <div className="mt-1 flex flex-wrap items-center gap-1">
            {p.channels.map((ch) => (
              <button
                key={ch.id}
                type="button"
                onClick={() => onOpenChannel?.(ch.id)}
                className={cn(
                  "g-press inline-flex max-w-48 items-center gap-1 truncate rounded bg-fill px-1.5 py-0.5 text-[11px] text-ink-2 hover:g-picked hover:text-ink",
                  ch.archived && "text-ink-4",
                )}
              >
                <span className="truncate">{ch.name}</span>
                {ch.archived && <span className="shrink-0 opacity-75">({t("procs.archived")})</span>}
              </button>
            ))}
          </div>
        )}
      </div>

      {/* Live metrics */}
      <div className="flex shrink-0 items-center gap-2 text-xs text-ink-3 tabular-nums">
        {p.pid ? <span>#{p.pid}</span> : null}
        {running && (
          <>
            <span>{formatCPU(p.latest.cpuPercent)}</span>
            <span>{formatBytes(p.latest.memBytes)}</span>
          </>
        )}
      </div>

      {/* Actions */}
      <div className="flex shrink-0 items-center gap-0.5">
        {p.kind === "service" && !running && onStart && (
          <IconKey label={t("procs.start")} disabled={busy} onClick={onStart} className="size-7">
            <Play size={13} />
          </IconKey>
        )}
        {running && onStop && (
          <IconKey label={t("procs.stop")} disabled={busy} onClick={onStop} className="size-7">
            <Square size={12} fill="currentColor" />
          </IconKey>
        )}
        {p.kind === "service" && onRestart && (
          <IconKey label={t("procs.restart")} disabled={busy} onClick={onRestart} className="size-7">
            <RotateCw size={13} />
          </IconKey>
        )}
        {onLogs && (
          <IconKey label={t("procs.logs")} onClick={onLogs} className="size-7">
            <FileText size={13} />
          </IconKey>
        )}
        {p.kind === "service" && onDelete && (
          <IconKey label={t("procs.delete")} disabled={busy} onClick={onDelete} className="size-7 text-ink-3 hover:text-err">
            <Trash2 size={13} />
          </IconKey>
        )}
      </div>
    </div>
  );
}
