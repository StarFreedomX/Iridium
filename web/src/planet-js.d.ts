// The planet's two scripts, plain JavaScript shared with the gate pages and the starting page
// (internal/webapp/web/planet.js, planet-engine.js).
declare module "*/planet.js" {
  export type Name = "mercury" | "venus" | "earth" | "mars" | "jupiter" | "saturn" | "uranus" | "neptune";
  export type Ring = { n: number; rx: number; ry: number; open: number; tilt: number; spin: number; u: number };
  export type Place = { cx: number; cy: number; r: number; tilt: number; rings: Ring[] };
  /** The canvas's box in its host, each planet's place in it, the wheel they ride as one is changed for another. */
  export type Layout = {
    box: [x: number, y: number, w: number, h: number];
    places: Record<Name, Place>;
    move: { rx: number; ry: number; sweep?: boolean };
  };
  /** A face on a planet: which one, where on it (its own directions), its picture. */
  export type Stuck = { key: string; on: Name; dir: number[]; up: number[] };
  export type Planet = {
    readonly name: Name;
    readonly ready: Promise<void>;
    set(name: Name): void;
    /** The dots drawn along by a hand: how far along the eight (0 to 7); let go, the one it stops at. */
    scrub(at: number): void;
    settle(to: number): void;
    onName(f: () => void): () => void;
    layout(): void;
    pause(on: boolean): void;
    hit(e: { clientX: number; clientY: number }): boolean;
    spot(): { x: number; y: number; r: number } | null;
    over(clientX: number, clientY: number): boolean;
    stick(key: string, pic: ImageBitmap, clientX: number, clientY: number, size: number): void;
    peel(key: string): void;
    close(): void;
  };
  export type Options = {
    layout: (w: number, h: number) => Layout;
    worker: () => Worker;
    engine: () => Promise<{ run: unknown }>;
    /** Which page is over which: the one on top has the planet (the home 0, a page 1, the update's 2). */
    level?: number;
    hand?: HTMLElement;
    busy?: (on: boolean) => void;
    onLift?: (key: string, clientX: number, clientY: number, pointerId: number) => boolean;
    onStuck?: (s: Stuck) => void;
    onOff?: (key: string) => void;
    blocked?: (e: PointerEvent) => boolean;
    stuck?: () => (Stuck & { pic: ImageBitmap })[];
  };
  type Engine<Said, Tell> = { worker: () => Worker; engine: () => Promise<{ run: (canvas: HTMLCanvasElement, say: (m: Said) => void) => ((m: Tell) => void) | null }> };
  /** An engine and its canvas (planet.js). */
  export type Craft<Said, Tell> = { readonly canvas: HTMLCanvasElement; hear: ((m: Said & { lost?: true; none?: true }) => void) | null; readonly lost: boolean; readonly none: boolean; tell(m: Tell): void; end(): void };
  export function craft<Said, Tell>(o: { className: string } & Engine<Said, Tell>): Craft<Said, Tell>;
  export function warm(o: Pick<Options, "worker" | "engine">): void;
  export function waiting(host: HTMLElement, said: string, planet: Planet | null): (() => void) | undefined;
  export const PLANETS: Name[];
  export const REACH: number;
  export function placed(name: Name, cx: number, cy: number, r: number, tilt?: number, fan?: number): Place;
  export function mount(host: HTMLElement, o: Options): Planet;
  export function dots(host: HTMLElement, planet: Planet, zh: boolean): () => void;
  export function beside(w: number, h: number): Layout;
  export function centred(w: number, h: number): Layout;
  export function dwell(reach: number, ms?: number): { at(x: number, y: number, t: number, on: boolean): number };
}
declare module "*/planet-engine.js" {
  export const run: (canvas: HTMLCanvasElement | OffscreenCanvas, say: (m: object) => void) => ((m: object) => void) | null;
  export const planet: unknown;
}
