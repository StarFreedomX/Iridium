// The planet's two scripts, plain JavaScript shared with the gate pages and the starting page
// (internal/webapp/web/planet.js, planet-engine.js).
declare module "*/planet.js" {
  export type Name = "mercury" | "venus" | "earth" | "mars" | "jupiter" | "saturn" | "uranus" | "neptune";
  export type Place = { cx: number; cy: number; r: number; rx: number; ry: number; tilt: number; u: number };
  /** The canvas's box in its host, each planet's place in it, how one leaves as another comes. */
  export type Layout = {
    box: [x: number, y: number, w: number, h: number];
    places: Record<Name, Place>;
    move: { gone: [number, number]; away: [number, number]; seq?: boolean; sweep?: boolean; face?: number };
  };
  /** A face on a planet: which one, where on it (its own directions), its picture. */
  export type Stuck = { key: string; on: Name; dir: number[]; up: number[] };
  export type Planet = {
    readonly name: Name;
    set(name: Name): void;
    onName(f: () => void): () => void;
    layout(): void;
    pause(on: boolean): void;
    over(clientX: number, clientY: number): boolean;
    stick(key: string, pic: ImageBitmap, clientX: number, clientY: number, size: number): void;
    peel(key: string): void;
    close(): void;
  };
  export type Options = {
    layout: (w: number, h: number) => Layout;
    worker: () => Worker;
    engine: () => Promise<{ run: unknown }>;
    enter?: boolean;
    hand?: HTMLElement;
    busy?: (on: boolean) => void;
    onLift?: (key: string, clientX: number, clientY: number, pointerId: number) => boolean;
    onStuck?: (s: Stuck) => void;
    onOff?: (key: string) => void;
    blocked?: (e: PointerEvent) => boolean;
    stuck?: () => (Stuck & { pic: ImageBitmap })[];
  };
  export const PLANETS: Name[];
  export function placed(name: Name, cx: number, cy: number, r: number, o?: { belt?: number; flat?: number; tilt?: number; tile?: number; least?: number }): Place;
  export function mount(host: HTMLElement, o: Options): Planet;
  export function dots(host: HTMLElement, planet: Planet, zh: boolean): () => void;
  export function beside(w: number, h: number): Layout;
  export function centred(w: number, h: number): Layout;
  export function dwell(reach: number, ms?: number): { at(x: number, y: number, t: number, on: boolean): number };
}
declare module "*/planet-engine.js" {
  export const run: unknown;
}
