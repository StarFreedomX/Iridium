// 为系统预留: what of this machine all agents and services together leave free (settings ›
// Iridium; docs/api.md "设置"): a slider each for memory and CPU, resting where the machine's size
// puts it till one is set. Not drawn where they cannot be limited.
import { Slider } from "@base-ui/react/slider";
import { useQueryClient } from "@tanstack/react-query";
import { Fragment, useRef, useState } from "react";
import { useApi } from "./api/useapi";
import type { ReserveAmount, ReservePatch, ReserveSettings } from "./api/types.gen";
import { t } from "./i18n";
import { Block } from "./rows";
import { errText, toast } from "./toast";
import { cn } from "./ui";

const GB = 1024;
const gb = (mb: number) => `${Number((mb / GB).toFixed(1))} GB`;
const cores = (n: number) => t("reserve.cores", { n });

type Kind = "memory" | "cpu";
const KINDS: Record<Kind, { step: number; say: (n: number) => string; patch: (n: number) => ReservePatch }> = {
  memory: { step: GB / 2, say: gb, patch: (n) => ({ memoryMB: n }) },
  cpu: { step: 1, say: cores, patch: (n) => ({ cpuCores: n }) },
};

export function ReserveBlock({ r }: { r: ReserveSettings }) {
  const api = useApi();
  const qc = useQueryClient();
  // Where a slider is held, and till what was let go of is in force.
  const [held, setHeld] = useState<{ [k in Kind]?: number }>({});
  const turn = useRef(0);
  const kinds = (["memory", "cpu"] as const).filter((k) => r[k].max > 0);
  const at = (k: Kind) => held[k] ?? r[k].now;
  const hold = (k: Kind, n: number) => {
    turn.current++;
    setHeld((h) => ({ ...h, [k]: n }));
  };
  const put = (k: Kind, n: number) => {
    const mine = ++turn.current;
    api
      .putSettings({ reserve: KINDS[k].patch(n) })
      .then(
        (got) => qc.setQueryData(["settings"], got),
        (e) => toast(t("reserve.title"), { error: true, description: errText(e) }),
      )
      .finally(() => mine === turn.current && setHeld({}));
  };
  if (!kinds.length) return null;
  const left = kinds.map((k) => KINDS[k].say(r[k].total - at(k))).join(t("reserve.and"));
  return (
    <Block title={t("reserve.title")} note={t("reserve.left", { v: left })}>
      <div className="grid grid-cols-[auto_minmax(0,1fr)_auto_auto] items-center gap-x-3 px-2.5 text-sm">
        {kinds.map((k) => (
          <Row key={k} kind={k} a={r[k]} value={at(k)} hold={(n) => hold(k, n)} put={(n) => put(k, n)} />
        ))}
      </div>
    </Block>
  );
}

function Row({ kind, a, value, hold, put }: { kind: Kind; a: ReserveAmount; value: number; hold: (n: number) => void; put: (n: number) => void }) {
  const { step, say } = KINDS[kind];
  const words = (n: number) => (n ? say(n) : t("reserve.none"));
  const label = t(`reserve.${kind}`);
  const auto = !a.set && value === a.now;
  return (
    <Fragment>
      <span className="whitespace-nowrap">{label}</span>
      <Slider.Root thumbAlignment="edge" value={value} min={0} max={a.max} step={step} onValueChange={(v) => hold(v as number)} onValueCommitted={(v) => put(v as number)}>
        <Slider.Control className="flex h-10 cursor-pointer touch-none items-center pointer-coarse:h-11">
          <Slider.Track className="h-1 w-full rounded-full bg-fill-2">
            <Slider.Indicator className="rounded-full bg-ink-3" />
            <Slider.Thumb
              aria-label={`${t("reserve.title")} ${label}`}
              getAriaValueText={(_, v) => words(v)}
              className="size-4 rounded-full bg-paper shadow-[0_0_0_0.5px_var(--edge),0_1px_3px_oklch(0_0_0/0.25)] dark:bg-ink has-focus-visible:outline-2 has-focus-visible:outline-offset-1 has-focus-visible:outline-ink-3 pointer-coarse:size-5"
            />
          </Slider.Track>
        </Slider.Control>
      </Slider.Root>
      <span className="min-w-[4.5em] text-right whitespace-nowrap text-ink-2 tabular-nums">{words(value)}</span>
      {/* 自动 and the key back to it in one place, as wide as the wider: nothing beside them moves. */}
      <span className="grid justify-items-end text-xs">
        <span aria-hidden={!auto} className={cn("pointer-events-none col-start-1 row-start-1 self-center px-2 text-ink-3 transition-opacity duration-(--dur-2)", !auto && "opacity-0")}>
          {t("reserve.auto")}
        </span>
        <button
          type="button"
          inert={auto}
          onClick={() => put(-1)}
          className={cn("g-press col-start-1 row-start-1 h-7 rounded-md px-2 whitespace-nowrap text-ink-2 transition-opacity duration-(--dur-2) hover:g-picked pointer-coarse:h-9", auto && "opacity-0")}
        >
          {t("reserve.reset")}
        </button>
      </span>
    </Fragment>
  );
}
