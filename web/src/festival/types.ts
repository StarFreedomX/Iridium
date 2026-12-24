import type { FestivalId } from "./calendar";

export type RGB = readonly [number, number, number];

export type FestivalMountContext = {
  host: HTMLElement;
  skyCanvas: HTMLCanvasElement;
  glassCanvas: HTMLCanvasElement;
  clip: HTMLElement;
  overlay: HTMLElement;
  scope: string;
  getDark: () => boolean;
  getQuiet: () => boolean;
  wake?: (boost?: number) => void;
};

export type FestivalInstance = {
  resize: (w: number, h: number, dpr: number) => void;
  step: (dt: number) => void;
  onBurst: () => void;
  onThemeChange?: (dark: boolean) => void;
  onInput?: () => void;
  onEmblemClick?: () => void;
  /** Returns true while transient interactive/burst animations require 60fps; idle runs at 30fps. */
  isInteractive?: () => boolean;
  /** Clears transient motion (bursts, flights, springs) when entering reduced-motion or [data-still]. */
  resetMotion?: () => void;
  destroy: () => void;
};

export type FestivalSceneDef = {
  id: FestivalId;
  /** Returns scoped SVG markup for the empty-state 28x28 send button ornament. */
  sendEmblem: (scope: string, variant?: string) => string;
  mount: (ctx: FestivalMountContext) => FestivalInstance;
};
