import pumpkinRaw from "../assets/halloween/pumpkin.svg?raw";
import witchHatRaw from "../assets/halloween/witch-hat.svg?raw";
import { clamp, ditherAlphaBand, isMotionPaused, measureDraftRight, mulberry, rgba, scopeSvgIds } from "../runtime";
import type { FestivalInstance, FestivalMountContext, FestivalSceneDef, RGB } from "../types";

type Palette = {
  mistDeep: RGB;
  mistSoft: RGB;
  mistTeal: RGB;
  wispTeal: RGB;
  wispViolet: RGB;
  wispAmber: RGB;
  wispCore: RGB;
  eyeGlow: RGB;
  eyeIris: RGB;
  eyePupil: RGB;
  web: RGB;
  sigil: RGB;
  sigilAccent: RGB;
  bat: RGB;
  rimSheen: RGB;
  lanternGlow: RGB;
  lanternCore: RGB;
  spiderBody: RGB;
};

type WispColorKey = "wispTeal" | "wispViolet" | "wispAmber";

const PAL: { light: Palette; dark: Palette } = {
  light: {
    mistDeep: [72, 54, 108],
    mistSoft: [118, 96, 156],
    mistTeal: [64, 154, 150],
    wispTeal: [46, 178, 168],
    wispViolet: [128, 86, 214],
    wispAmber: [218, 144, 48],
    wispCore: [255, 255, 252],
    eyeGlow: [248, 198, 72],
    eyeIris: [255, 236, 148],
    eyePupil: [42, 26, 56],
    web: [116, 106, 138],
    sigil: [122, 92, 184],
    sigilAccent: [46, 168, 162],
    bat: [58, 46, 82],
    rimSheen: [132, 98, 212],
    lanternGlow: [255, 198, 82],
    lanternCore: [255, 248, 202],
    spiderBody: [54, 42, 74],
  },
  dark: {
    mistDeep: [48, 32, 86],
    mistSoft: [88, 62, 142],
    mistTeal: [46, 146, 144],
    wispTeal: [116, 248, 232],
    wispViolet: [188, 146, 255],
    wispAmber: [255, 198, 102],
    wispCore: [255, 255, 255],
    eyeGlow: [255, 212, 92],
    eyeIris: [255, 242, 172],
    eyePupil: [24, 16, 36],
    web: [176, 168, 206],
    sigil: [182, 144, 255],
    sigilAccent: [114, 244, 228],
    bat: [204, 194, 232],
    rimSheen: [180, 144, 255],
    lanternGlow: [255, 206, 88],
    lanternCore: [255, 250, 210],
    spiderBody: [198, 188, 228],
  },
};

const PAD_X = 24;
const ROOF_Y = 168;
const SKY_H = 220;

function makeGlowSprite(core: RGB, outer: RGB, coreA: number, midA: number, sz = 32): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = sz;
  c.height = sz;
  const g = c.getContext("2d");
  if (!g) return c;
  const r = sz * 0.5;
  const rg = g.createRadialGradient(r, r, r * 0.04, r, r, r);
  rg.addColorStop(0, rgba(core, coreA));
  rg.addColorStop(0.42, rgba(outer, midA));
  rg.addColorStop(1, rgba(outer, 0));
  g.fillStyle = rg;
  g.fillRect(0, 0, sz, sz);
  return c;
}

function makeMistSprite(col: RGB, alpha: number): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = 160;
  c.height = 36;
  const g = c.getContext("2d");
  if (!g) return c;
  g.translate(80, 18);
  g.scale(1, 18 / 80);
  const mg = g.createRadialGradient(0, 0, 8, 0, 0, 80);
  mg.addColorStop(0, rgba(col, alpha));
  mg.addColorStop(1, rgba(col, 0));
  g.fillStyle = mg;
  g.beginPath();
  g.arc(0, 0, 80, 0, Math.PI * 2);
  g.fill();
  return c;
}

function createArcaneFiligree(w: number, h: number, dpr: number, p: Palette, dark: boolean): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = Math.max(1, Math.round(w * dpr));
  c.height = Math.max(1, Math.round(h * dpr));
  const g = c.getContext("2d");
  if (!g) return c;
  g.scale(dpr, dpr);
  const rnd = mulberry(10312026);
  const hubs = [w * 0.28, w * 0.54, w * 0.77];
  for (let idx = 0; idx < hubs.length; idx++) {
    const cx = hubs[idx]!;
    const cy = h * 0.52;
    const r1 = 18 + (idx % 2) * 5;
    const r2 = r1 + 9;
    g.save();
    g.strokeStyle = rgba(p.sigil, dark ? 0.42 : 0.28);
    g.lineWidth = 0.75;
    g.beginPath();
    g.arc(cx, cy, r1, 0, Math.PI * 2);
    g.stroke();
    g.setLineDash([2, 3.5]);
    g.strokeStyle = rgba(p.sigilAccent, dark ? 0.48 : 0.32);
    g.beginPath();
    g.arc(cx, cy, r2, 0, Math.PI * 2);
    g.stroke();
    g.setLineDash([]);
    g.strokeStyle = rgba(p.sigil, dark ? 0.34 : 0.22);
    g.beginPath();
    const pts = idx === 1 ? 6 : 4;
    for (let k = 0; k <= pts; k++) {
      const a = (k / pts) * Math.PI * 2 + 0.28;
      const px = cx + Math.cos(a) * r1;
      const py = cy + Math.sin(a) * r1;
      if (k === 0) g.moveTo(px, py);
      else g.lineTo(px, py);
    }
    g.stroke();
    for (let k = 0; k < 8; k++) {
      const a = (k / 8) * Math.PI * 2;
      g.strokeStyle = rgba(k % 2 === 0 ? p.sigilAccent : p.sigil, dark ? 0.52 : 0.34);
      g.beginPath();
      g.moveTo(cx + Math.cos(a) * (r2 - 2), cy + Math.sin(a) * (r2 - 2));
      g.lineTo(cx + Math.cos(a) * (r2 + 2.5), cy + Math.sin(a) * (r2 + 2.5));
      g.stroke();
    }
    g.restore();
  }
  g.strokeStyle = rgba(p.sigil, dark ? 0.28 : 0.2);
  g.lineWidth = 0.65;
  g.beginPath();
  g.moveTo(40, h * 0.52);
  g.lineTo(w - 40, h * 0.52);
  g.stroke();
  for (let i = 0; i < 18; i++) {
    const sx = 46 + rnd() * Math.max(20, w - 92);
    const sy = 8 + rnd() * Math.max(12, h - 16);
    g.fillStyle = rgba(i % 3 === 0 ? p.sigilAccent : p.sigil, dark ? 0.78 : 0.58);
    g.beginPath();
    g.moveTo(sx, sy - 2.6);
    g.lineTo(sx + 1.8, sy);
    g.lineTo(sx, sy + 2.6);
    g.lineTo(sx - 1.8, sy);
    g.closePath();
    g.fill();
  }
  return c;
}

function drawCornerWeb(g: CanvasRenderingContext2D, originX: number, originY: number, dirX: number, dirY: number, radius: number, p: Palette, dark: boolean) {
  g.save();
  g.strokeStyle = rgba(p.web, dark ? 0.26 : 0.24);
  g.lineWidth = 0.65;
  const spokes = 6;
  const startA = dirX < 0 ? (dirY > 0 ? Math.PI * 0.52 : Math.PI) : dirY < 0 ? -Math.PI * 0.48 : 0;
  const span = Math.PI * 0.46;
  const angles: number[] = [];
  for (let i = 0; i < spokes; i++) {
    const a = startA + (i / (spokes - 1)) * span;
    angles.push(a);
    g.beginPath();
    g.moveTo(originX, originY);
    g.lineTo(originX + Math.cos(a) * radius, originY + Math.sin(a) * radius);
    g.stroke();
  }
  for (const frac of [0.3, 0.54, 0.78, 0.96]) {
    const rr = radius * frac;
    g.beginPath();
    for (let i = 0; i < angles.length - 1; i++) {
      const a0 = angles[i]!;
      const a1 = angles[i + 1]!;
      const midA = (a0 + a1) * 0.5;
      const sag = rr * 0.86;
      g.moveTo(originX + Math.cos(a0) * rr, originY + Math.sin(a0) * rr);
      g.quadraticCurveTo(originX + Math.cos(midA) * sag, originY + Math.sin(midA) * sag, originX + Math.cos(a1) * rr, originY + Math.sin(a1) * rr);
    }
    g.stroke();
  }
  g.restore();
}

function drawBat(g: CanvasRenderingContext2D, x: number, y: number, size: number, rot: number, flapPhase: number, col: RGB, alpha: number) {
  if (alpha <= 0.01) return;
  const flap = Math.sin(flapPhase);
  const wingY = -flap * size * 0.52;
  const tipY = -flap * size * 0.85;
  g.save();
  g.translate(x, y);
  g.rotate(rot);
  g.fillStyle = rgba(col, alpha);
  g.beginPath();
  g.moveTo(0, -size * 0.16);
  g.lineTo(-size * 0.14, -size * 0.34);
  g.lineTo(-size * 0.22, -size * 0.14);
  g.quadraticCurveTo(-size * 0.62, wingY - size * 0.38, -size * 1.15, tipY);
  g.quadraticCurveTo(-size * 0.72, wingY + size * 0.16, -size * 0.45, size * 0.18);
  g.quadraticCurveTo(-size * 0.22, size * 0.08, 0, size * 0.24);
  g.quadraticCurveTo(size * 0.22, size * 0.08, size * 0.45, size * 0.18);
  g.quadraticCurveTo(size * 0.72, wingY + size * 0.16, size * 1.15, tipY);
  g.quadraticCurveTo(size * 0.62, wingY - size * 0.38, size * 0.22, -size * 0.14);
  g.lineTo(size * 0.14, -size * 0.34);
  g.closePath();
  g.fill();
  g.restore();
}

function drawPeekingEyes(
  g: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  lookX: number,
  lookY: number,
  openAmt: number,
  shyAlpha: number,
  p: Palette,
  eyeHaloSprite: HTMLCanvasElement,
) {
  if (shyAlpha <= 0.02 || openAmt <= 0.03) return;
  g.save();
  const eyeGap = 11.5;
  const ew = 5.6;
  const eh = 3.1 * openAmt;
  for (const side of [-1, 1] as const) {
    const ex = cx + side * eyeGap * 0.5;
    const ey = cy;
    g.globalAlpha = shyAlpha;
    g.drawImage(eyeHaloSprite, ex - 11, ey - 11, 22, 22);
    g.globalAlpha = 1;
    g.save();
    g.translate(ex, ey);
    g.rotate(side * -0.14);
    g.beginPath();
    g.moveTo(-ew, 0);
    g.quadraticCurveTo(0, -eh * 1.35, ew, 0);
    g.quadraticCurveTo(0, eh * 1.05, -ew, 0);
    g.closePath();
    g.fillStyle = rgba(p.eyeIris, shyAlpha * 0.96);
    g.fill();
    if (openAmt > 0.25) {
      g.clip();
      g.fillStyle = rgba(p.eyePupil, shyAlpha * 0.92);
      g.beginPath();
      g.ellipse(lookX * 1.65, lookY * 0.7, 0.95, eh * 0.95, 0, 0, Math.PI * 2);
      g.fill();
      g.fillStyle = rgba(p.wispCore, shyAlpha * 0.92);
      g.beginPath();
      g.arc(lookX * 1.1 - 1.1, -eh * 0.28, 0.72, 0, Math.PI * 2);
      g.fill();
    }
    g.restore();
  }
  g.restore();
}

function drawWebSpider(g: CanvasRenderingContext2D, anchorX: number, anchorY: number, drop: number, swing: number, p: Palette, dark: boolean, time: number) {
  g.save();
  g.translate(anchorX, anchorY);
  g.rotate(swing);
  const len = Math.max(4, drop);
  g.strokeStyle = rgba(p.web, dark ? 0.65 : 0.55);
  g.lineWidth = 0.65;
  g.beginPath();
  g.moveTo(0, 0);
  g.lineTo(0, len);
  g.stroke();
  g.translate(0, len);
  g.scale(0.76, 0.76);
  g.strokeStyle = rgba(p.spiderBody, dark ? 0.88 : 0.84);
  g.lineWidth = 0.95;
  g.lineCap = "round";
  const legWave = Math.sin(time * 5.5) * 0.5;
  for (const side of [-1, 1] as const) {
    for (const [sy, cx, ex, ey] of [
      [-2.0, 4.8, 6.0, -2.5 + legWave],
      [-0.5, 5.4, 6.6, 0.2 - legWave],
      [1.1, 5.0, 6.2, 2.8 + legWave],
      [2.4, 4.0, 4.8, 5.0 - legWave],
    ] as const) {
      g.beginPath();
      g.moveTo(side * 1.4, sy);
      g.quadraticCurveTo(side * cx, sy - 1.5, side * ex, ey);
      g.stroke();
    }
  }
  g.fillStyle = rgba(p.spiderBody, dark ? 0.94 : 0.9);
  g.beginPath();
  g.ellipse(0, -1.6, 3.0, 3.5, 0, 0, Math.PI * 2);
  g.fill();
  g.beginPath();
  g.arc(0, 2.3, 2.0, 0, Math.PI * 2);
  g.fill();
  g.fillStyle = rgba(p.wispTeal, 0.96);
  g.beginPath();
  g.arc(-0.8, 2.8, 0.62, 0, Math.PI * 2);
  g.arc(0.8, 2.8, 0.62, 0, Math.PI * 2);
  g.fill();
  g.restore();
}

type Wisp = { x: number; y: number; vx: number; vy: number; homeU: number; homeY: number; orbitR: number; orbitAng: number; speed: number; colorKey: WispColorKey; size: number; trail: { x: number; y: number }[] };
type Ember = { x: number; y: number; vx: number; vy: number; r: number; phase: number; colorKey: WispColorKey; alpha: number };
type Bat = { x: number; y: number; vx: number; vy: number; size: number; flapPhase: number; flapSpd: number; age: number; life: number };
type RunePulse = { cx: number; cy: number; age: number; life: number; seed: number };
type Spark = { x: number; y: number; vx: number; vy: number; r: number; age: number; life: number };


function makeRimSheenSprite(color: RGB, dark: boolean): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = 360;
  c.height = 4;
  const g = c.getContext("2d");
  if (!g) return c;
  const sheen = g.createLinearGradient(0, 0, 360, 0);
  sheen.addColorStop(0, rgba(color, 0));
  sheen.addColorStop(0.5, rgba(color, dark ? 0.52 : 0.42));
  sheen.addColorStop(1, rgba(color, 0));
  g.fillStyle = sheen;
  g.fillRect(0, 0, 360, 4);
  return c;
}

const halloweenScene: FestivalSceneDef = {
  id: "halloween",
  sendEmblem(scope) {
    return scopeSvgIds(pumpkinRaw, scope);
  },

  mount(ctx: FestivalMountContext): FestivalInstance {
    const { host, skyCanvas, glassCanvas, overlay, scope, getDark, getQuiet, wake } = ctx;
    const skyCtx = skyCanvas.getContext("2d")!;
    const glassCtx = glassCanvas.getContext("2d")!;

    // Velvet witch hat on top-left corner (overlay, pointer-events: none)
    const hatEl = document.createElement("div");
    hatEl.className = "fx-hw-hat";
    hatEl.setAttribute("aria-hidden", "true");
    hatEl.innerHTML = scopeSvgIds(witchHatRaw, `${scope}-ht`);
    overlay.append(hatEl);

    let dark = getDark();
    let skyDpr = 1;
    let glassDpr = 1;
    let w = 0;
    let h = 48;
    let skyW = 0;
    let time = 0;
    let faceIdx = isMotionPaused(host) ? 0 : Math.floor(Math.random() * 4);
    host.setAttribute("data-hw-face", String(faceIdx));
    let draftRight = 0;
    let popTimer: ReturnType<typeof setTimeout> | null = null;
    let nextRareBats = 12 + Math.random() * 10;
    let lanternScratchDirty = true;

    const wisps: Wisp[] = [
      { x: 0, y: 0, vx: 0, vy: 0, homeU: 0.28, homeY: ROOF_Y - 56, orbitR: 54, orbitAng: 0.4, speed: 0.95, colorKey: "wispTeal", size: 4.8, trail: [] },
      { x: 0, y: 0, vx: 0, vy: 0, homeU: 0.56, homeY: ROOF_Y - 70, orbitR: 66, orbitAng: 2.5, speed: 0.78, colorKey: "wispViolet", size: 4.3, trail: [] },
      { x: 0, y: 0, vx: 0, vy: 0, homeU: 0.74, homeY: ROOF_Y - 48, orbitR: 46, orbitAng: 4.6, speed: 1.15, colorKey: "wispAmber", size: 3.5, trail: [] },
    ];
    const embers: Ember[] = [];
    const bats: Bat[] = [];
    const runePulses: RunePulse[] = [];
    const sparks: Spark[] = [];

    const ptr = { x: -999, y: -999, vx: 0, vy: 0, insideBox: false, insideStage: false, lanternAlpha: 0, moveTimer: 0 };
    const eyes = { lookX: 0, lookY: 0, shyAlpha: 1, blinkT: 0, nextBlink: 3.2 };
    const hat = { lift: 0, liftV: 0, tip: 0, tipV: 0, settled: true };
    const spider = { drop: 20, dropV: 0, swing: 0.02, swingV: 0 };

    // Pre-baked offscreen buffers
    const staticGlass = document.createElement("canvas");
    const lanternScratch = document.createElement("canvas");
    const lanternCtx = lanternScratch.getContext("2d")!;
    let filigreeCanvas: HTMLCanvasElement | null = null;
    let eyeHaloSprite = makeGlowSprite((dark ? PAL.dark : PAL.light).eyeGlow, (dark ? PAL.dark : PAL.light).eyeGlow, dark ? 0.42 : 0.34, dark ? 0.16 : 0.12, 32);
    let hoverGlowSprite = makeGlowSprite((dark ? PAL.dark : PAL.light).wispTeal, (dark ? PAL.dark : PAL.light).wispViolet, dark ? 0.14 : 0.1, dark ? 0.09 : 0.06, 128);
    let mistSoftSprite = makeMistSprite((dark ? PAL.dark : PAL.light).mistSoft, dark ? 0.22 : 0.13);
    let mistTealSprite = makeMistSprite((dark ? PAL.dark : PAL.light).mistTeal, dark ? 0.22 : 0.13);
    let sparkSprite = makeGlowSprite((dark ? PAL.dark : PAL.light).lanternCore, (dark ? PAL.dark : PAL.light).lanternGlow, 1, 0.75, 24);
    let emberSprites: Record<WispColorKey, HTMLCanvasElement> = buildEmberSprites(dark ? PAL.dark : PAL.light, dark);
    let rimSheenSprite = makeRimSheenSprite((dark ? PAL.dark : PAL.light).rimSheen, dark);
    let wispHaloSprites: Record<WispColorKey, HTMLCanvasElement> = buildWispHalos(dark ? PAL.dark : PAL.light, dark);

    function buildEmberSprites(p: Palette, isDark: boolean): Record<WispColorKey, HTMLCanvasElement> {
      return {
        wispTeal: makeGlowSprite(p.wispCore, p.wispTeal, 0.95, isDark ? 0.85 : 0.72, 24),
        wispViolet: makeGlowSprite(p.wispCore, p.wispViolet, 0.95, isDark ? 0.85 : 0.72, 24),
        wispAmber: makeGlowSprite(p.wispCore, p.wispAmber, 0.95, isDark ? 0.85 : 0.72, 24),
      };
    }

    function buildWispHalos(p: Palette, isDark: boolean): Record<WispColorKey, HTMLCanvasElement> {
      return {
        wispTeal: makeGlowSprite(p.wispTeal, p.wispTeal, isDark ? 0.68 : 0.56, isDark ? 0.24 : 0.18, 48),
        wispViolet: makeGlowSprite(p.wispViolet, p.wispViolet, isDark ? 0.68 : 0.56, isDark ? 0.24 : 0.18, 48),
        wispAmber: makeGlowSprite(p.wispAmber, p.wispAmber, isDark ? 0.68 : 0.56, isDark ? 0.24 : 0.18, 48),
      };
    }

    function rebuildSprites() {
      const p = dark ? PAL.dark : PAL.light;
      eyeHaloSprite = makeGlowSprite(p.eyeGlow, p.eyeGlow, dark ? 0.42 : 0.34, dark ? 0.16 : 0.12, 32);
      hoverGlowSprite = makeGlowSprite(p.wispTeal, p.wispViolet, dark ? 0.14 : 0.1, dark ? 0.09 : 0.06, 128);
      mistSoftSprite = makeMistSprite(p.mistSoft, dark ? 0.22 : 0.13);
      mistTealSprite = makeMistSprite(p.mistTeal, dark ? 0.22 : 0.13);
      sparkSprite = makeGlowSprite(p.lanternCore, p.lanternGlow, 1, 0.75, 24);
      emberSprites = buildEmberSprites(p, dark);
      rimSheenSprite = makeRimSheenSprite(p.rimSheen, dark);
      wispHaloSprites = buildWispHalos(p, dark);
    }

    function rebuildStaticGlass() {
      if (w < 10 || h < 10) return;
      const cw = Math.max(1, Math.round(w * glassDpr));
      const ch = Math.max(1, Math.round(h * glassDpr));
      staticGlass.width = cw;
      staticGlass.height = ch;
      const sctx = staticGlass.getContext("2d");
      if (!sctx) return;
      sctx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);
      const p = dark ? PAL.dark : PAL.light;

      const eyeX = w - 88;
      const eyeY = Math.min(25, h * 0.48);
      const pocket = sctx.createRadialGradient(eyeX + 12, eyeY, 10, eyeX - 18, eyeY + 4, 210);
      pocket.addColorStop(0, rgba(p.mistDeep, dark ? 0.54 : 0.25));
      pocket.addColorStop(0.48, rgba(p.mistSoft, dark ? 0.24 : 0.12));
      pocket.addColorStop(1, rgba(p.mistSoft, 0));
      sctx.fillStyle = pocket;
      sctx.fillRect(0, 0, w, h);

      const leftMist = sctx.createRadialGradient(22, h, 4, 22, h, 118);
      leftMist.addColorStop(0, rgba(p.mistTeal, dark ? 0.16 : 0.11));
      leftMist.addColorStop(1, rgba(p.mistTeal, 0));
      sctx.fillStyle = leftMist;
      sctx.fillRect(0, 0, w, h);

      ditherAlphaBand(sctx, Math.floor(Math.max(0, w - 320) * glassDpr), cw, ch);
      drawCornerWeb(sctx, w - 2, 2, -1, 1, 44, p, dark);
      drawCornerWeb(sctx, 2, h - 2, 1, -1, 30, p, dark);

      filigreeCanvas = createArcaneFiligree(w, h, glassDpr, p, dark);
      lanternScratchDirty = true;
    }

    function spawnBatFlock(fromSend: boolean) {
      const count = fromSend ? 6 : 3;
      const ox = fromSend ? PAD_X + w - 42 : PAD_X + w * (0.2 + Math.random() * 0.5);
      const oy = fromSend ? ROOF_Y - 4 : ROOF_Y - 44 + Math.random() * 24;
      for (let i = 0; i < count; i++) {
        const dir = fromSend ? -1 : Math.random() > 0.5 ? 1 : -1;
        bats.push({
          x: ox + (Math.random() - 0.5) * 26,
          y: oy + (Math.random() - 0.5) * 12,
          vx: dir * (58 + Math.random() * 72) + (fromSend ? (Math.random() - 0.5) * 38 : 0),
          vy: -(32 + Math.random() * 46),
          size: 5.8 + Math.random() * 4.2,
          flapPhase: Math.random() * Math.PI * 2,
          flapSpd: 18 + Math.random() * 7,
          age: 0,
          life: 1.35 + Math.random() * 0.55,
        });
      }
    }

    let lastPx = -999;
    let lastPy = -999;
    const onMove = (e: PointerEvent) => {
      if (isMotionPaused(host)) return;
      const br = host.getBoundingClientRect();
      const nx = e.clientX - br.left;
      const ny = e.clientY - br.top;
      const inStage = nx >= -34 && nx <= br.width + 34 && ny >= -108 && ny <= br.height + 18;
      if (!inStage) {
        ptr.insideStage = false;
        ptr.insideBox = false;
        return;
      }
      ptr.vx = clamp((nx - lastPx) * 16, -180, 180);
      ptr.vy = clamp((ny - lastPy) * 16, -180, 180);
      const moved = Math.abs(nx - lastPx) > 0.35 || Math.abs(ny - lastPy) > 0.35;
      lastPx = nx;
      lastPy = ny;
      ptr.x = nx;
      ptr.y = ny;
      ptr.insideStage = true;
      ptr.insideBox = nx >= 0 && nx <= br.width && ny >= 0 && ny <= br.height;
      if (moved) {
        ptr.moveTimer = 0.28;
        if (ptr.insideBox) lanternScratchDirty = true;
      }
      if (nx < 48 && ny < 14 && ny > -42) hat.settled = false;
      const spiderLocalX = br.width - 50;
      if (Math.abs(nx - spiderLocalX) < 28 && ny >= 0 && ny < 36 && Math.abs(ptr.vx) > 10) {
        spider.swingV = clamp(spider.swingV + ptr.vx * 0.014, -2.2, 2.2);
      }
    };
    window.addEventListener("pointermove", onMove, { passive: true });

    return {
      resize(nw: number, nh: number, ndpr: number) {
        w = nw;
        h = nh;
        skyW = w + PAD_X * 2;
        skyDpr = Math.min(1.25, ndpr);
        glassDpr = Math.min(2, ndpr);
        skyCanvas.width = Math.round(skyW * skyDpr);
        skyCanvas.height = Math.round(SKY_H * skyDpr);
        skyCtx.setTransform(skyDpr, 0, 0, skyDpr, 0, 0);
        glassCanvas.width = Math.round(w * glassDpr);
        glassCanvas.height = Math.round(h * glassDpr);
        glassCtx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);
        lanternScratch.width = glassCanvas.width;
        lanternScratch.height = glassCanvas.height;

        rebuildStaticGlass();
        draftRight = measureDraftRight(host);
        for (const wp of wisps) {
          if (!wp.trail.length) {
            wp.x = PAD_X + w * wp.homeU;
            wp.y = wp.homeY;
          }
        }
        if (!embers.length) {
          const rnd = mulberry(1031);
          for (let i = 0; i < 24; i++) {
            embers.push({
              x: PAD_X + rnd() * w,
              y: 42 + rnd() * (ROOF_Y - 46),
              vx: (rnd() - 0.5) * 10,
              vy: -7 - rnd() * 14,
              r: 1.0 + rnd() * 1.9,
              phase: rnd() * Math.PI * 2,
              colorKey: i % 5 === 0 ? "wispAmber" : i % 2 === 0 ? "wispTeal" : "wispViolet",
              alpha: 0.42 + rnd() * 0.45,
            });
          }
        }
      },

      onThemeChange(nd: boolean) {
        if (nd === dark) return;
        dark = nd;
        rebuildSprites();
        rebuildStaticGlass();
      },

      onInput() {
        draftRight = measureDraftRight(host);
        lanternScratchDirty = true;
      },

      onEmblemClick() {
        faceIdx = (faceIdx + 1) % 4;
        host.setAttribute("data-hw-face", String(faceIdx));
        if (isMotionPaused(host)) return;
        host.classList.remove("fx-hw-pop");
        void host.offsetWidth;
        host.classList.add("fx-hw-pop");
        if (popTimer) clearTimeout(popTimer);
        popTimer = setTimeout(() => {
          host.classList.remove("fx-hw-pop");
          popTimer = null;
        }, 420);
        const px = PAD_X + w - 24;
        for (let i = 0; i < 8; i++) {
          sparks.push({
            x: px + (Math.random() - 0.5) * 14,
            y: ROOF_Y + 6,
            vx: (Math.random() - 0.5) * 34,
            vy: -22 - Math.random() * 28,
            r: 1.0 + Math.random() * 1.2,
            age: 0,
            life: 0.55 + Math.random() * 0.3,
          });
        }
        wake?.(0.8);
      },

      onBurst() {
        if (isMotionPaused(host)) return;
        runePulses.push({ cx: w * 0.54, cy: h * 0.5, age: 0, life: 1.08, seed: Math.random() * Math.PI * 2 });
        spawnBatFlock(true);
        for (const wp of wisps) {
          wp.vx += (Math.random() - 0.5) * 140;
          wp.vy -= 55 + Math.random() * 45;
        }
        hat.liftV = -46;
        hat.tipV = -1.8;
        hat.settled = false;
        spider.swingV += 2.6;

        // Cycle 4 carved Jack-o'-Lantern expressions on Send + emit warm pumpkin candle sparks
        faceIdx = (faceIdx + 1) % 4;
        host.setAttribute("data-hw-face", String(faceIdx));
        const px = PAD_X + w - 24;
        for (let i = 0; i < 8; i++) {
          sparks.push({
            x: px + (Math.random() - 0.5) * 14,
            y: ROOF_Y + 6,
            vx: (Math.random() - 0.5) * 34,
            vy: -22 - Math.random() * 28,
            r: 1.0 + Math.random() * 1.2,
            age: 0,
            life: 0.55 + Math.random() * 0.3,
          });
        }
      },

      isInteractive() {
        const target = ptr.insideBox ? 1 : 0;
        const lanternTransitioning = Math.abs(target - ptr.lanternAlpha) > 0.015;
        return (
          ptr.moveTimer > 0 ||
          lanternTransitioning ||
          runePulses.length > 0 ||
          bats.length > 0 ||
          sparks.length > 0 ||
          !hat.settled
        );
      },

      resetMotion() {
        runePulses.length = 0;
        bats.length = 0;
        sparks.length = 0;
        ptr.insideBox = false;
        ptr.insideStage = false;
        ptr.lanternAlpha = 0;
        ptr.moveTimer = 0;
        hat.lift = 0;
        hat.liftV = 0;
        hat.tip = 0;
        hat.tipV = 0;
        hat.settled = true;
        hatEl.style.transform = "";
        if (popTimer) {
          clearTimeout(popTimer);
          popTimer = null;
        }
        host.classList.remove("fx-hw-pop");
        spider.drop = 20;
        spider.dropV = 0;
        spider.swing = 0.02;
        spider.swingV = 0;
        eyes.lookX = 0;
        eyes.lookY = 0;
        eyes.shyAlpha = 1;
        eyes.blinkT = 0;
        for (const wp of wisps) wp.trail.length = 0;
      },

      step(dt: number) {
        if (w < 10) return;
        const nd = getDark();
        if (nd !== dark) {
          dark = nd;
          rebuildSprites();
          rebuildStaticGlass();
        }
        const p = dark ? PAL.dark : PAL.light;
        const paused = dt === 0 || isMotionPaused(host);
        time += dt;
        if (ptr.moveTimer > 0) ptr.moveTimer = Math.max(0, ptr.moveTimer - dt);

        const prevLantern = ptr.lanternAlpha;
        const targetLantern = ptr.insideBox && !paused ? 1 : 0;
        ptr.lanternAlpha += (targetLantern - ptr.lanternAlpha) * Math.min(1, dt * 7);
        if (Math.abs(targetLantern - ptr.lanternAlpha) < 0.002) ptr.lanternAlpha = targetLantern;
        if (Math.abs(ptr.lanternAlpha - prevLantern) > 0.001) lanternScratchDirty = true;

        if (!paused && !getQuiet()) {
          nextRareBats -= dt;
          if (nextRareBats <= 0) {
            spawnBatFlock(false);
            nextRareBats = 14 + Math.random() * 14;
          }
        }

        // === 1. GLASS LAYER ===
        glassCtx.clearRect(0, 0, w, h);
        glassCtx.drawImage(staticGlass, 0, 0, w, h);

        const spiderX = w - 50;
        if (!paused) {
          const nearSpider = ptr.insideStage && Math.hypot(ptr.x - spiderX, ptr.y - 20) < 48;
          const targetDrop = nearSpider ? 4 : 20 + Math.sin(time * 1.4) * 2.5;
          spider.dropV += ((targetDrop - spider.drop) * (nearSpider ? 110 : 18) - spider.dropV * (nearSpider ? 14 : 4.5)) * dt;
          spider.drop = clamp(spider.drop + spider.dropV * dt, 3, 28);
          spider.swingV += (-22 * spider.swing - 2.6 * spider.swingV + Math.sin(time * 1.2 + 1.2) * 0.08) * dt;
          spider.swing += spider.swingV * dt;
        }
        const spiderDraft = draftRight > 0 ? clamp((w - 64 - draftRight) / 30, 0, 1) : 1;
        if (spiderDraft > 0.02) {
          glassCtx.save();
          glassCtx.globalAlpha = spiderDraft;
          drawWebSpider(glassCtx, spiderX, 2, spider.drop, spider.swing, p, dark, time);
          glassCtx.restore();
        }

        const eyeX = w - 88;
        const eyeY = Math.min(25, h * 0.48);
        let openAmt = 1;
        if (!paused) {
          let targetLookX = Math.sin(time * 0.7) * 0.6;
          let targetLookY = Math.cos(time * 0.5) * 0.35;
          let targetShy = 1;
          if (ptr.insideStage) {
            const dx = ptr.x - eyeX;
            const dy = ptr.y - eyeY;
            const d = Math.hypot(dx, dy);
            targetLookX = clamp(dx / 90, -1, 1);
            targetLookY = clamp(dy / 55, -1, 1);
            if (d < 82) targetShy = clamp((d - 34) / 48, 0, 1);
          }
          eyes.lookX += (targetLookX - eyes.lookX) * Math.min(1, dt * 8);
          eyes.lookY += (targetLookY - eyes.lookY) * Math.min(1, dt * 8);
          eyes.shyAlpha += (targetShy - eyes.shyAlpha) * Math.min(1, dt * 6);
          eyes.nextBlink -= dt;
          if (eyes.nextBlink <= 0) {
            eyes.blinkT = 0.24;
            eyes.nextBlink = 2.8 + Math.random() * 4.2;
          }
          if (eyes.blinkT > 0) {
            eyes.blinkT = Math.max(0, eyes.blinkT - dt);
            openAmt = Math.abs((eyes.blinkT / 0.24) * 2 - 1);
          }
        }
        const eyesDraft = draftRight > 0 ? clamp((w - 114 - draftRight) / 36, 0, 1) : 1;
        drawPeekingEyes(glassCtx, eyeX, eyeY, eyes.lookX, eyes.lookY, openAmt, eyes.shyAlpha * eyesDraft, p, eyeHaloSprite);

        if (filigreeCanvas && ptr.lanternAlpha > 0.01) {
          if (lanternScratchDirty) {
            lanternCtx.setTransform(1, 0, 0, 1, 0, 0);
            lanternCtx.clearRect(0, 0, lanternScratch.width, lanternScratch.height);
            lanternCtx.drawImage(filigreeCanvas, 0, 0);
            lanternCtx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);
            lanternCtx.globalCompositeOperation = "destination-in";
            const lg = lanternCtx.createRadialGradient(ptr.x, ptr.y, 10, ptr.x, ptr.y, 152);
            lg.addColorStop(0, `rgba(0,0,0,${ptr.lanternAlpha.toFixed(3)})`);
            lg.addColorStop(0.6, `rgba(0,0,0,${(ptr.lanternAlpha * 0.58).toFixed(3)})`);
            lg.addColorStop(1, "rgba(0,0,0,0)");
            lanternCtx.fillStyle = lg;
            lanternCtx.fillRect(0, 0, w, h);
            if (draftRight > 0) {
              const dm = lanternCtx.createLinearGradient(draftRight + 4, 0, draftRight + 40, 0);
              dm.addColorStop(0, "rgba(0,0,0,0)");
              dm.addColorStop(1, "rgba(0,0,0,1)");
              lanternCtx.fillStyle = dm;
              lanternCtx.fillRect(0, 0, w, h);
            }
            lanternCtx.globalCompositeOperation = "source-over";
            lanternScratchDirty = false;
          }
          glassCtx.drawImage(lanternScratch, 0, 0, w, h);
          glassCtx.globalAlpha = ptr.lanternAlpha;
          glassCtx.drawImage(hoverGlowSprite, ptr.x - 114, ptr.y - 114, 228, 228);
          glassCtx.globalAlpha = 1;
        }

        const sheenX = ptr.insideStage ? clamp(ptr.x, 30, w - 30) : eyeX;
        glassCtx.drawImage(rimSheenSprite, sheenX - 180, 0, 360, 1.5);

        for (let i = runePulses.length - 1; i >= 0; i--) {
          const rp = runePulses[i]!;
          rp.age += dt;
          if (rp.age >= rp.life) {
            runePulses.splice(i, 1);
            continue;
          }
          const prog = rp.age / rp.life;
          const ease = 1 - Math.pow(1 - prog, 2.6);
          const env = Math.sin(clamp(prog * 1.15, 0, 1) * Math.PI) * (1 - prog * 0.45);
          const rx = 18 + ease * 42;
          const ry = 10 + ease * 11;
          glassCtx.save();
          const sg = glassCtx.createRadialGradient(rp.cx, rp.cy, 2, rp.cx, rp.cy, rx * 2.1);
          sg.addColorStop(0, rgba(p.wispViolet, env * (dark ? 0.38 : 0.28)));
          sg.addColorStop(0.55, rgba(p.wispTeal, env * (dark ? 0.18 : 0.14)));
          sg.addColorStop(1, rgba(p.wispViolet, 0));
          glassCtx.fillStyle = sg;
          glassCtx.fillRect(0, 0, w, h);

          glassCtx.translate(rp.cx, rp.cy);
          glassCtx.scale(1, ry / rx);
          const drawPoly = (r: number, sides: number, ang: number, col: RGB, lw: number, alpha: number) => {
            glassCtx.save();
            glassCtx.rotate(ang);
            glassCtx.strokeStyle = rgba(col, alpha);
            glassCtx.lineWidth = lw;
            glassCtx.beginPath();
            for (let k = 0; k < sides; k++) {
              const a = (k * Math.PI * 2) / sides;
              const px = Math.cos(a) * r;
              const py = Math.sin(a) * r;
              if (k === 0) glassCtx.moveTo(px, py);
              else glassCtx.lineTo(px, py);
            }
            glassCtx.closePath();
            glassCtx.stroke();
            glassCtx.restore();
          };
          glassCtx.save();
          glassCtx.rotate(rp.seed + prog * 0.55);
          glassCtx.setLineDash([4, 4]);
          glassCtx.strokeStyle = rgba(p.wispViolet, env * (dark ? 0.72 : 0.66));
          glassCtx.lineWidth = 1.4;
          glassCtx.beginPath();
          glassCtx.arc(0, 0, rx * 1.02, 0, Math.PI * 2);
          glassCtx.stroke();
          glassCtx.setLineDash([]);
          glassCtx.restore();

          drawPoly(rx * 0.94, 4, rp.seed + prog * 1.15, p.wispViolet, 1.8, env * (dark ? 0.92 : 0.8));
          drawPoly(rx * 0.94, 4, rp.seed + Math.PI / 4 - prog * 0.95, p.wispTeal, 1.55, env * (dark ? 0.86 : 0.74));

          glassCtx.strokeStyle = rgba(p.wispAmber, env * (dark ? 0.9 : 0.76));
          glassCtx.lineWidth = 1.6;
          for (let k = 0; k < 8; k++) {
            const a = rp.seed + (k * Math.PI) / 4 + prog * 0.45;
            const r0 = rx * 1.06;
            const r1 = rx * 1.24;
            glassCtx.beginPath();
            glassCtx.moveTo(Math.cos(a) * r0, Math.sin(a) * r0);
            glassCtx.lineTo(Math.cos(a) * r1, Math.sin(a) * r1);
            glassCtx.stroke();
          }
          glassCtx.restore();

          if (prog < 0.72) {
            const z = prog / 0.72;
            const za = Math.sin(z * Math.PI) * (dark ? 0.72 : 0.54);
            const span = z * (w * 0.52);
            glassCtx.lineWidth = 1.3;
            glassCtx.lineCap = "round";
            for (const [dir, yEdge, col] of [
              [-1, 2.2, p.wispTeal],
              [1, h - 2.2, p.wispViolet],
            ] as const) {
              const x0 = rp.cx + dir * span * 0.25;
              const x1 = clamp(rp.cx + dir * span, 8, w - 8);
              const zg = glassCtx.createLinearGradient(x0, yEdge, x1, yEdge);
              zg.addColorStop(0, rgba(col, 0));
              zg.addColorStop(0.7, rgba(col, za));
              zg.addColorStop(1, rgba(p.wispCore, za * 1.15));
              glassCtx.strokeStyle = zg;
              glassCtx.beginPath();
              glassCtx.moveTo(x0, yEdge);
              glassCtx.lineTo(x1, yEdge);
              glassCtx.stroke();
            }
          }
        }

        // === 2. EXTERIOR SKY STAGE ===
        skyCtx.clearRect(0, 0, skyW, SKY_H);

        // Creeping rim mist (pre-baked sprites, 0 gradients/frame)
        for (let i = 0; i < 4; i++) {
          const mx = PAD_X + w * (0.14 + i * 0.24) + Math.sin(time * (0.35 + i * 0.08) + i * 1.7) * 28;
          const rx = 95 + (i % 2) * 32;
          const ry = 13 + (i % 2) * 4;
          skyCtx.drawImage(i % 2 === 0 ? mistSoftSprite : mistTealSprite, mx - rx, ROOF_Y - 1 - ry, rx * 2, ry * 2);
        }

        // Floating spectral embers (pre-baked sprites)
        for (const em of embers) {
          if (!paused) {
            em.x += (em.vx + Math.sin(time * 1.6 + em.phase) * 9) * dt;
            em.y += em.vy * dt;
            if (em.y < 28) {
              em.y = ROOF_Y + 2;
              em.x = PAD_X + Math.random() * w;
            }
            if (em.x < PAD_X - 10) em.x = PAD_X + w + 8;
            if (em.x > PAD_X + w + 10) em.x = PAD_X - 8;
          }
          const topFade = clamp((em.y - 22) / 36, 0, 1);
          const botFade = clamp((ROOF_Y - em.y) / 14, 0, 1);
          const pulse = 0.55 + 0.45 * Math.sin(time * 3.4 + em.phase);
          const a = em.alpha * topFade * botFade * pulse;
          if (a <= 0.01) continue;
          const r = em.r * 3.8;
          skyCtx.globalAlpha = a;
          skyCtx.drawImage(emberSprites[em.colorKey], em.x - r, em.y - r, r * 2, r * 2);
        }
        skyCtx.globalAlpha = 1;

        // 3 dancing will-o'-the-wisps
        for (const wp of wisps) {
          if (!paused) {
            wp.orbitAng += wp.speed * dt;
            let tx = PAD_X + w * wp.homeU + Math.cos(wp.orbitAng) * 34;
            let ty = wp.homeY + Math.sin(wp.orbitAng * 1.4) * 16;
            if (ptr.insideStage) {
              const px = PAD_X + clamp(ptr.x, 20, w - 20);
              const py = clamp(ROOF_Y + ptr.y - 42, ROOF_Y - 88, ROOF_Y - 14);
              tx = px + Math.cos(wp.orbitAng * 1.35) * wp.orbitR;
              ty = clamp(py + Math.sin(wp.orbitAng * 1.7) * (wp.orbitR * 0.42), ROOF_Y - 94, ROOF_Y - 10);
            }
            wp.vx += ((tx - wp.x) * 4.2 - wp.vx * 2.6) * dt;
            wp.vy += ((ty - wp.y) * 4.2 - wp.vy * 2.6) * dt;
            wp.x += wp.vx * dt;
            wp.y += wp.vy * dt;
            wp.trail.unshift({ x: wp.x, y: wp.y });
            if (wp.trail.length > 22) wp.trail.pop();
          }
          const col = p[wp.colorKey];
          if (wp.trail.length > 3) {
            for (let i = 1; i < wp.trail.length - 1; i++) {
              const p0 = wp.trail[i - 1]!;
              const p1 = wp.trail[i]!;
              const p2 = wp.trail[i + 1]!;
              const frac = 1 - i / wp.trail.length;
              skyCtx.strokeStyle = rgba(col, frac * frac * (dark ? 0.62 : 0.52));
              skyCtx.lineWidth = wp.size * 0.95 * frac;
              skyCtx.lineCap = "round";
              skyCtx.beginPath();
              skyCtx.moveTo((p0.x + p1.x) * 0.5, (p0.y + p1.y) * 0.5);
              skyCtx.quadraticCurveTo(p1.x, p1.y, (p1.x + p2.x) * 0.5, (p1.y + p2.y) * 0.5);
              skyCtx.stroke();
            }
          }
          const glowR = wp.size * 3.8;
          skyCtx.drawImage(wispHaloSprites[wp.colorKey], wp.x - glowR, wp.y - glowR, glowR * 2, glowR * 2);

          const flick = Math.sin(time * 9.5 + wp.orbitAng * 2) * 1.1;
          skyCtx.save();
          skyCtx.translate(wp.x, wp.y);
          skyCtx.rotate(clamp(-wp.vx * 0.015, -0.35, 0.35));
          const fr = wp.size * 1.15;
          skyCtx.fillStyle = rgba(col, 0.92);
          skyCtx.beginPath();
          skyCtx.moveTo(0, fr * 0.9);
          skyCtx.bezierCurveTo(-fr * 1.05, fr * 0.55, -fr * 0.78, -fr * 0.75, flick, -fr * 2.05);
          skyCtx.bezierCurveTo(fr * 0.78, -fr * 0.75, fr * 1.05, fr * 0.55, 0, fr * 0.9);
          skyCtx.closePath();
          skyCtx.fill();
          skyCtx.fillStyle = rgba(p.wispCore, 0.96);
          skyCtx.beginPath();
          skyCtx.ellipse(0, fr * 0.1, fr * 0.36, fr * 0.52, 0, 0, Math.PI * 2);
          skyCtx.fill();
          skyCtx.restore();
        }

        for (let i = bats.length - 1; i >= 0; i--) {
          const b = bats[i]!;
          b.age += dt;
          if (b.age >= b.life) {
            bats.splice(i, 1);
            continue;
          }
          b.flapPhase += b.flapSpd * dt;
          b.x += b.vx * dt;
          b.y += (b.vy + Math.sin(b.flapPhase * 0.5) * 18) * dt;
          const prog = b.age / b.life;
          const topF = clamp((b.y - 18) / 36, 0, 1);
          const alpha = Math.sin(clamp(prog * 5, 0, 1) * Math.PI * 0.5) * (1 - prog * prog) * topF;
          drawBat(skyCtx, b.x, b.y, b.size, Math.atan2(b.vy, Math.abs(b.vx)) * (b.vx < 0 ? -0.35 : 0.35), b.flapPhase, p.bat, alpha * (dark ? 0.88 : 0.82));
        }

        for (let i = sparks.length - 1; i >= 0; i--) {
          const sp = sparks[i]!;
          sp.age += dt;
          if (sp.age >= sp.life) {
            sparks.splice(i, 1);
            continue;
          }
          sp.x += sp.vx * dt;
          sp.y += sp.vy * dt;
          sp.vx *= 0.96;
          const fade = (1 - sp.age / sp.life) * clamp((sp.y - 18) / 36, 0, 1);
          const r = sp.r * 3;
          skyCtx.globalAlpha = fade;
          skyCtx.drawImage(sparkSprite, sp.x - r, sp.y - r, r * 2, r * 2);
        }
        skyCtx.globalAlpha = 1;

        // Corner witch hat spring — settles cleanly to zero DOM writes at idle
        if (!paused && !hat.settled) {
          const nearHat = ptr.insideStage && ptr.x < 48 && ptr.y < 14 && ptr.y > -42;
          const targetLift = nearHat ? -5.5 : 0;
          const targetTip = nearHat ? -0.18 : 0;
          hat.liftV += ((targetLift - hat.lift) * 110 - hat.liftV * 12) * dt;
          hat.lift += hat.liftV * dt;
          hat.tipV += ((targetTip - hat.tip) * 90 - hat.tipV * 10) * dt;
          hat.tip += hat.tipV * dt;
          if (
            !nearHat &&
            Math.abs(hat.lift) < 0.02 &&
            Math.abs(hat.liftV) < 0.05 &&
            Math.abs(hat.tip) < 0.002 &&
            Math.abs(hat.tipV) < 0.005
          ) {
            hat.lift = 0;
            hat.liftV = 0;
            hat.tip = 0;
            hat.tipV = 0;
            hat.settled = true;
            hatEl.style.transform = "";
          } else {
            const deg = (-19.5 + (hat.tip * 180) / Math.PI).toFixed(2);
            hatEl.style.transform = `translate3d(0, ${hat.lift.toFixed(2)}px, 0) rotate(${deg}deg)`;
          }
        }
      },

      destroy() {
        window.removeEventListener("pointermove", onMove);
        if (popTimer) clearTimeout(popTimer);
        host.classList.remove("fx-hw-pop");
        host.removeAttribute("data-hw-face");
        overlay.innerHTML = "";
        staticGlass.width = 0;
        staticGlass.height = 0;
        lanternScratch.width = 0;
        lanternScratch.height = 0;
        if (filigreeCanvas) {
          filigreeCanvas.width = 0;
          filigreeCanvas.height = 0;
          filigreeCanvas = null;
        }
      },
    };
  },
};

export default halloweenScene;
