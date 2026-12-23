// A managed process's state as a word and a dot. An agent's row says what the agent does, not that
// its process is alive: one kept warm between turns is idle (kumo, 2026-12-22).
import type { ManagedProc } from "./api/types.gen";
import { t } from "./i18n";

export function agentIdle(p: ManagedProc): boolean {
  return p.kind === "agent" && p.state === "running" && !p.busy;
}

export function procDot(p: ManagedProc): string {
  if (p.state === "failed") return "bg-err";
  if (p.state === "starting") return "bg-need";
  if (p.state !== "running" || agentIdle(p)) return "bg-ink-4";
  return p.healthState === "unhealthy" ? "bg-need" : "bg-run";
}

export function procLabel(p: ManagedProc): string {
  if (p.state === "starting") return t("procs.starting");
  if (p.state === "failed") return t("procs.failed");
  if (p.state !== "running") return t("procs.stopped");
  if (p.kind === "agent") return t(p.busy ? "procs.working" : "procs.idle");
  if (p.healthState === "healthy") return t("procs.healthy");
  if (p.healthState === "unhealthy") return t("procs.unhealthy");
  return t("procs.running");
}
