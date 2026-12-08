// Two choices side by side, and the line that says which step one is on (kumo, 2026-12-08; docs/
// 前端设计规范.md “两个选择”): the one advised a white card lifted as the sidebar's chosen row
// (g-picked), ink, semibold; the other its words alone in ink-3, no box. No black key, no outlined
// key, no grey. The gate pages' cards are the same paper (internal/webapp/web/gate.css --picked).
import { LoaderCircle } from "lucide-react";
import type { ReactNode } from "react";
import { cn } from "./ui";

export type ChoiceKey = {
  children: ReactNode;
  onClick?: () => void;
  /** A link instead of a button (a download, a page elsewhere). */
  href?: string;
  external?: boolean;
  disabled?: boolean;
  /** Working: a small spinner before its words, the key held. */
  busy?: boolean;
};

const KEY = "g-press flex h-12 flex-1 items-center whitespace-nowrap justify-center gap-2 rounded-[14px] px-4 text-md disabled:opacity-50 aria-disabled:opacity-50";
const GO = cn(KEY, "g-picked font-semibold text-ink transition-[translate,box-shadow,opacity] duration-(--dur-2) ease-(--ease-out) hover:-translate-y-px enabled:active:translate-y-0");
const NO = cn(KEY, "text-ink-3 hover:text-ink-2");

function Key({ k, look }: { k: ChoiceKey; look: string }) {
  const inner = (
    <>
      {k.busy && <LoaderCircle size={16} className="shrink-0 animate-spin" />}
      {k.children}
    </>
  );
  if (k.href)
    return (
      <a href={k.href} onClick={k.onClick} className={look} {...(k.external ? { target: "_blank", rel: "noreferrer" } : {})}>
        {inner}
      </a>
    );
  return (
    <button type="button" onClick={k.onClick} disabled={k.disabled || k.busy} className={look}>
      {inner}
    </button>
  );
}

/** The pair: `no` (skip, deny) at the left in plain words, `go` (the one advised) at the right on
 *  its card; `no` left out, `go` alone across the width. */
export function Choice({ no, go, className }: { no?: ChoiceKey; go?: ChoiceKey; className?: string }) {
  return (
    <div className={cn("flex w-full items-center gap-2.5", className)}>
      {no && <Key k={no} look={NO} />}
      {go && <Key k={go} look={GO} />}
    </div>
  );
}

/** Which step of `n` one is on: a thin rounded track in faint ink, its lit part (one step's share)
 *  in ink where the step is, gliding as it changes; as the phone home bar's page line. */
export function StepLine({ n, at, className }: { n: number; at: number; className?: string }) {
  return (
    <span
      role="progressbar"
      aria-valuemin={1}
      aria-valuemax={n}
      aria-valuenow={at + 1}
      className={cn("relative block h-0.5 overflow-hidden rounded-full bg-[color-mix(in_srgb,var(--ink)_10%,transparent)]", className)}
      style={{ width: `calc(${Math.min(n, 6) * 16}px * var(--s, 1))` }}
    >
      <i
        className="absolute inset-y-0 left-0 rounded-full bg-ink transition-transform duration-(--dur-3) ease-(--ease-out)"
        style={{ width: `${100 / n}%`, transform: `translateX(${at * 100}%)` }}
      />
    </span>
  );
}
