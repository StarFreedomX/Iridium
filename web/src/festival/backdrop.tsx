import { memo, useEffect, useId, useRef } from "react";
import type { FestivalId } from "./calendar";
import { loadFestivalScene } from "./registry";
import { isDarkTheme, isMotionPaused } from "./runtime";
import type { FestivalInstance } from "./types";
import "./festival.css";

const IDLE_FRAME_MS = 32; // ~30fps idle cadence (matches frost.tsx and docs/动画.md)

export const FestivalBackdrop = memo(function FestivalBackdrop({
  id,
  quiet,
  burst,
}: {
  id: FestivalId;
  quiet: boolean;
  burst?: boolean;
}) {
  const rawId = useId();
  const scope = `fx${rawId.replace(/[^a-zA-Z0-9]/g, "")}`;
  const skyRef = useRef<HTMLCanvasElement>(null);
  const clipRef = useRef<HTMLSpanElement>(null);
  const glassRef = useRef<HTMLCanvasElement>(null);
  const overlayRef = useRef<HTMLDivElement>(null);

  const quietRef = useRef(quiet);
  quietRef.current = quiet;
  const instRef = useRef<FestivalInstance | null>(null);
  const wakeRef = useRef<((boost?: number) => void) | null>(null);
  const prevBurstRef = useRef(false);

  useEffect(() => {
    const host = clipRef.current?.parentElement;
    if (burst && !prevBurstRef.current && host && !isMotionPaused(host)) {
      instRef.current?.onBurst();
      wakeRef.current?.(1.4);
    }
    prevBurstRef.current = Boolean(burst);
  }, [burst]);

  useEffect(() => {
    instRef.current?.onInput?.();
    wakeRef.current?.(0);
  }, [quiet]);

  useEffect(() => {
    const skyCanvas = skyRef.current;
    const clipEl = clipRef.current;
    const glassCanvas = glassRef.current;
    const overlay = overlayRef.current;
    const host = clipEl?.parentElement;
    if (!skyCanvas || !glassCanvas || !overlay || !host) return;

    let dead = false;
    let raf = 0;
    let visible = true;
    let lastDraw = 0;
    let activeBoost = 0;
    let inst: FestivalInstance | null = null;
    let lastW = 0;
    let lastH = 0;
    let lastDpr = 0;

    const syncSize = () => {
      if (!inst) return;
      const rect = host.getBoundingClientRect();
      const nw = rect.width;
      const nh = rect.height;
      const ndpr = Math.min(2, window.devicePixelRatio || 1);
      if (nw < 10 || nh < 10) return;
      if (Math.abs(nw - lastW) < 0.5 && Math.abs(nh - lastH) < 0.5 && ndpr === lastDpr) return;
      lastW = nw;
      lastH = nh;
      lastDpr = ndpr;
      inst.resize(nw, nh, ndpr);
      if (isMotionPaused(host)) {
        inst.resetMotion?.();
        inst.step(0);
      }
    };

    const stop = () => {
      if (raf) {
        cancelAnimationFrame(raf);
        raf = 0;
      }
    };

    const tick = (now: number) => {
      raf = 0;
      if (dead || !inst || !visible) return;
      if (isMotionPaused(host)) {
        inst.resetMotion?.();
        if (lastW > 0) inst.step(0);
        return;
      }
      raf = requestAnimationFrame(tick);

      const interactive = activeBoost > 0 || Boolean(inst.isInteractive?.());
      const minGap = interactive ? 0 : IDLE_FRAME_MS;
      if (minGap > 0 && lastDraw > 0 && now - lastDraw < minGap) return;

      const dt = lastDraw ? Math.min(0.05, Math.max(0.001, (now - lastDraw) / 1000)) : 0.016;
      lastDraw = now;
      if (activeBoost > 0) activeBoost = Math.max(0, activeBoost - dt);
      inst.step(dt);
    };

    const syncPausedAttr = (pausedNow: boolean) => {
      if (pausedNow) host.setAttribute("data-fx-paused", "1");
      else host.removeAttribute("data-fx-paused");
    };

    const wake = (boost = 0) => {
      if (dead || !inst) return;
      if (boost > 0) activeBoost = Math.max(activeBoost, boost);
      const motionPaused = isMotionPaused(host);
      if (!visible || motionPaused) {
        syncPausedAttr(true);
        stop();
        if (motionPaused) {
          inst.resetMotion?.();
          if (visible && lastW > 0) inst.step(0);
        }
        return;
      }
      syncPausedAttr(false);
      if (!raf) {
        lastDraw = 0;
        raf = requestAnimationFrame(tick);
      }
    };
    wakeRef.current = wake;

    const ro = typeof ResizeObserver !== "undefined" ? new ResizeObserver(syncSize) : null;
    ro?.observe(host);

    const io =
      typeof IntersectionObserver !== "undefined"
        ? new IntersectionObserver(
            (entries) => {
              visible = entries.some((e) => e.isIntersecting);
              wake();
            },
            { threshold: 0 },
          )
        : null;
    io?.observe(host);

    const mo = new MutationObserver(() => {
      inst?.onThemeChange?.(isDarkTheme());
      wake(0.5);
    });
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme", "data-still"] });

    const reduceMq =
      typeof window.matchMedia === "function" ? window.matchMedia("(prefers-reduced-motion: reduce)") : null;
    const onReduceChange = () => wake();
    reduceMq?.addEventListener?.("change", onReduceChange);

    const onVis = () => wake();
    document.addEventListener("visibilitychange", onVis);

    const onInput = () => {
      if (isMotionPaused(host)) return;
      inst?.onInput?.();
      wake(0.9);
    };
    host.addEventListener("input", onInput, { passive: true });
    const onEmblemClick = () => {
      inst?.onEmblemClick?.();
      if (!isMotionPaused(host)) wake(0.8);
    };
    host.addEventListener("fx:emblem-click", onEmblemClick);

    void loadFestivalScene(id).then((def) => {
      if (dead) return;
      inst = def.mount({
        host,
        skyCanvas,
        glassCanvas,
        clip: clipEl,
        overlay,
        scope,
        getDark: isDarkTheme,
        getQuiet: () => quietRef.current,
        wake,
      });
      instRef.current = inst;
      syncSize();
      if (isMotionPaused(host)) {
        syncPausedAttr(true);
        inst.resetMotion?.();
        if (lastW > 0) inst.step(0);
      } else {
        syncPausedAttr(!visible);
        if (lastW > 0) inst.step(0.016);
        wake();
      }
    });

    return () => {
      dead = true;
      stop();
      wakeRef.current = null;
      instRef.current = null;
      inst?.destroy();
      inst = null;
      ro?.disconnect();
      io?.disconnect();
      mo.disconnect();
      reduceMq?.removeEventListener?.("change", onReduceChange);
      document.removeEventListener("visibilitychange", onVis);
      host.removeEventListener("input", onInput);
      host.removeEventListener("fx:emblem-click", onEmblemClick);
      host.removeAttribute("data-fx-paused");
      skyCanvas.width = 0;
      skyCanvas.height = 0;
      glassCanvas.width = 0;
      glassCanvas.height = 0;
      overlay.innerHTML = "";
      clipEl.querySelectorAll(":scope > :not(.fx-glass)").forEach((el) => el.remove());
    };
  }, [id, scope]);

  return (
    <>
      <canvas ref={skyRef} aria-hidden="true" className="fx-sky" />
      <div ref={overlayRef} aria-hidden="true" className="fx-overlay" />
      <span ref={clipRef} aria-hidden="true" className="fx-clip" data-festival={id}>
        <canvas ref={glassRef} className="fx-glass" />
      </span>
    </>
  );
});
