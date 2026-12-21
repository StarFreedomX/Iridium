// Compact live process tab rendered inside the Activity (formerly Inbox) popover and mobile sheet.
import { useQueryClient } from "@tanstack/react-query";
import { ArrowUpRight, Play, RotateCw, Square } from "lucide-react";
import { useState } from "react";
import { api } from "./api/client";
import { useQuery } from "./api/query";
import type { ManagedProc } from "./api/types.gen";
import { t } from "./i18n";
import { openProcs, procsQ } from "./procsopen";
import { errText, toast } from "./toast";
import { cn, Tip } from "./ui";

function fmtMem(n?: number): string {
  if (!n || n <= 0) return "0 B";
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(n < 100 * 1024 * 1024 ? 1 : 0)} MB`;
  return `${(n / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

function fmtCPU(v?: number): string {
  if (!v || v <= 0.05) return "0%";
  return `${v.toFixed(v >= 10 ? 0 : 1)}%`;
}

export function ActivityProcsTab({ close }: { close: () => void }) {
  const qc = useQueryClient();
  const [busyID, setBusyID] = useState<string | null>(null);
  const { data } = useQuery({
    ...procsQ,
    meta: { inside: true },
    refetchInterval: 3000,
  });

  const procs = data?.procs ?? [];
  const services = procs.filter((p) => p.kind === "service");
  const agents = procs.filter((p) => p.kind === "agent");
  const system = procs.filter((p) => p.kind !== "service" && p.kind !== "agent");
  const idleAgents = agents.filter((a) => !a.busy).length;

  const run = async (id: string, fn: () => Promise<unknown>) => {
    setBusyID(id);
    try {
      await fn();
      await qc.invalidateQueries({ queryKey: ["procs"] });
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    } finally {
      setBusyID(null);
    }
  };

  const openPanel = () => {
    close();
    openProcs();
  };

  const renderRow = (p: ManagedProc) => {
    const running = p.state === "running" || p.state === "starting";
    const failed = p.state === "failed";
    const busy = busyID === p.id;
    const dot = running ? "bg-run" : failed ? "bg-err" : "bg-ink-4";
    const meta = [
      p.port ? `:${p.port}` : "",
      running && p.latest ? fmtMem(p.latest.memBytes) : "",
      running && p.latest && p.latest.cpuPercent > 0.05 ? fmtCPU(p.latest.cpuPercent) : "",
      failed ? t("procs.failed") : !running ? t("procs.stopped") : "",
    ]
      .filter(Boolean)
      .join(" · ");

    return (
      <div
        key={p.id}
        className="flex items-center gap-2 rounded-lg px-2 py-1.5 text-xs hover:bg-wash"
      >
        <span aria-hidden className={cn("size-1.5 shrink-0 rounded-full", dot)} />
        <button
          type="button"
          onClick={openPanel}
          className="min-w-0 flex-1 text-left"
        >
          <div className="truncate font-medium text-ink">{p.name || p.id}</div>
          {meta && <div className="truncate text-[11px] text-ink-3 tabular-nums">{meta}</div>}
        </button>
        <div className="flex shrink-0 items-center gap-0.5">
          {p.kind === "service" && !running && (
            <Tip label={t("procs.start")} side="bottom">
              <button
                type="button"
                aria-label={t("procs.start")}
                disabled={busy}
                onClick={() => void run(p.id, () => api.startProc(p.id))}
                className="g-press grid size-6 place-items-center rounded-md text-ink-2 hover:g-picked hover:text-ink disabled:opacity-40"
              >
                <Play size={11} />
              </button>
            </Tip>
          )}
          {running && (p.kind === "service" || p.kind === "agent") && (
            <Tip label={t("procs.stop")} side="bottom">
              <button
                type="button"
                aria-label={t("procs.stop")}
                disabled={busy}
                onClick={() => void run(p.id, () => api.stopProc(p.id))}
                className="g-press grid size-6 place-items-center rounded-md text-ink-2 hover:g-picked hover:text-ink disabled:opacity-40"
              >
                <Square size={10} fill="currentColor" />
              </button>
            </Tip>
          )}
          {p.kind === "service" && (
            <Tip label={t("procs.restart")} side="bottom">
              <button
                type="button"
                aria-label={t("procs.restart")}
                disabled={busy}
                onClick={() => void run(p.id, () => api.restartProc(p.id))}
                className="g-press grid size-6 place-items-center rounded-md text-ink-2 hover:g-picked hover:text-ink disabled:opacity-40"
              >
                <RotateCw size={11} />
              </button>
            </Tip>
          )}
        </div>
      </div>
    );
  };

  return (
    <div className="flex flex-col">
      {services.length > 0 && (
        <>
          <div className="flex h-7 items-center gap-1.5 px-2 pt-1 text-xs text-ink-3">
            <span aria-hidden className="size-1.5 shrink-0 rounded-full bg-run" />
            <span>{t("procs.services")}</span>
            <span className="tabular-nums opacity-75">{services.length}</span>
          </div>
          {services.map(renderRow)}
        </>
      )}
      {agents.length > 0 && (
        <>
          <div className="flex h-7 items-center gap-1.5 px-2 pt-1.5 text-xs text-ink-3">
            <span aria-hidden className="size-1.5 shrink-0 rounded-full bg-run" />
            <span>{t("procs.agents")}</span>
            <span className="tabular-nums opacity-75">{agents.length}</span>
            <button
              type="button"
              disabled={busyID !== null}
              onClick={() => void run("__clear__", () => api.clearProcAgents(idleAgents === 0))}
              className="g-press ml-auto rounded px-1.5 py-0.5 text-[11px] text-ink-2 hover:g-picked hover:text-ink disabled:opacity-40"
            >
              {idleAgents > 0 ? t("procs.clearAgents") : t("procs.clearAllAgents")}
            </button>
          </div>
          {agents.map(renderRow)}
        </>
      )}
      {system.length > 0 && (
        <>
          <div className="flex h-7 items-center gap-1.5 px-2 pt-1.5 text-xs text-ink-3">
            <span aria-hidden className="size-1.5 shrink-0 rounded-full bg-ink-4" />
            <span>{t("procs.system")}</span>
            <span className="tabular-nums opacity-75">{system.length}</span>
          </div>
          {system.map(renderRow)}
        </>
      )}
      {procs.length === 0 && <p className="m-0 px-2 py-6 text-center text-sm text-ink-4">{t("procs.empty")}</p>}
      <div className="mt-1.5 flex items-center justify-between border-t border-edge px-2 pt-2 text-[11px] text-ink-3 tabular-nums">
        <span>
          {data?.total ? `CPU ${fmtCPU(data.total.cpuPercent)} · ${fmtMem(data.total.memBytes)}` : t("procs.title")}
        </span>
        <button
          type="button"
          onClick={openPanel}
          className="g-press inline-flex items-center gap-0.5 rounded-md px-1.5 py-0.5 font-medium text-ink hover:g-picked"
        >
          <span>{t("activity.expand")}</span>
          <ArrowUpRight size={12} />
        </button>
      </div>
    </div>
  );
}
