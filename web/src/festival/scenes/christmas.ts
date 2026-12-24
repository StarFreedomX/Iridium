import cornerPineRaw from "../assets/christmas/corner-pine.svg?raw";
import giftBoxRaw from "../assets/christmas/gift-box.svg?raw";
import santaSleighRaw from "../assets/christmas/santa-sleigh.svg?raw";
import snowGlobeRaw from "../assets/christmas/snow-globe.svg?raw";
import { clamp, isMotionPaused, mulberry, rgba, scopeSvgIds } from "../runtime";
import type { FestivalInstance, FestivalMountContext, FestivalSceneDef, RGB } from "../types";

type Palette = {
  pocketDeep: RGB;
  pocketSoft: RGB;
  pineDeep: RGB;
  pineMid: RGB;
  pineFrost: RGB;
  berryHi: RGB;
  goldCore: RGB;
  wire: RGB;
  bulbWarm: RGB;
  bulbIce: RGB;
  snow: RGB;
  snowBright: RGB;
  filigree: RGB;
  filigreeGold: RGB;
  auroraA: RGB;
  auroraB: RGB;
  auroraC: RGB;
  rimSheen: RGB;
};

const PAL: { light: Palette; dark: Palette } = {
  light: {
    pocketDeep: [56, 92, 134],
    pocketSoft: [112, 152, 192],
    pineDeep: [38, 86, 74],
    pineMid: [66, 126, 108],
    pineFrost: [198, 226, 236],
    berryHi: [255, 210, 214],
    goldCore: [255, 250, 224],
    wire: [132, 124, 114],
    bulbWarm: [248, 192, 76],
    bulbIce: [122, 194, 240],
    snow: [148, 184, 224],
    snowBright: [255, 255, 255],
    filigree: [112, 154, 198],
    filigreeGold: [214, 162, 58],
    auroraA: [20, 168, 156],
    auroraB: [76, 118, 228],
    auroraC: [148, 96, 222],
    rimSheen: [232, 186, 94],
  },
  dark: {
    pocketDeep: [26, 54, 92],
    pocketSoft: [54, 96, 146],
    pineDeep: [34, 82, 72],
    pineMid: [72, 144, 124],
    pineFrost: [212, 238, 252],
    berryHi: [255, 222, 226],
    goldCore: [255, 253, 236],
    wire: [174, 168, 160],
    bulbWarm: [255, 216, 112],
    bulbIce: [152, 222, 255],
    snow: [226, 240, 255],
    snowBright: [255, 255, 255],
    filigree: [154, 206, 250],
    filigreeGold: [255, 224, 132],
    auroraA: [86, 242, 212],
    auroraB: [142, 174, 255],
    auroraC: [188, 134, 255],
    rimSheen: [252, 226, 146],
  },
};

const BAYER4 = [
  -7.5, 0.5, -5.5, 2.5,
  4.5, -3.5, 6.5, -1.5,
  -4.5, 3.5, -6.5, 1.5,
  7.5, -0.5, 5.5, -2.5,
];

function createSnowflakeSprite(dark: boolean, detailed: boolean): HTMLCanvasElement {
  const p = dark ? PAL.dark : PAL.light;
  const sz = 28;
  const c = document.createElement("canvas");
  c.width = sz;
  c.height = sz;
  const g = c.getContext("2d");
  if (!g) return c;
  const m = sz / 2;
  if (!detailed) {
    const rg = g.createRadialGradient(m, m, 0.4, m, m, 8);
    rg.addColorStop(0, rgba(p.snowBright, 0.96));
    rg.addColorStop(0.45, rgba(p.snow, dark ? 0.65 : 0.78));
    rg.addColorStop(1, rgba(p.snow, 0));
    g.fillStyle = rg;
    g.fillRect(0, 0, sz, sz);
    return c;
  }
  g.save();
  g.translate(m, m);
  g.strokeStyle = rgba(dark ? p.snowBright : p.snow, dark ? 0.95 : 0.92);
  g.lineWidth = 1.15;
  g.lineCap = "round";
  for (let i = 0; i < 6; i++) {
    g.save();
    g.rotate((i * Math.PI) / 3);
    g.beginPath();
    g.moveTo(0, 0);
    g.lineTo(0, -9.5);
    g.moveTo(0, -4.8);
    g.lineTo(-2.6, -7.0);
    g.moveTo(0, -4.8);
    g.lineTo(2.6, -7.0);
    g.moveTo(0, -7.4);
    g.lineTo(-1.6, -8.8);
    g.moveTo(0, -7.4);
    g.lineTo(1.6, -8.8);
    g.stroke();
    g.restore();
  }
  g.restore();
  return c;
}

/** Pre-baked Gaussian-falloff radial brush for filter-free, WebKit-safe aurora curtains. */
function createAuroraSprite(col: RGB, dark: boolean): HTMLCanvasElement {
  const sz = 48;
  const c = document.createElement("canvas");
  c.width = sz;
  c.height = sz;
  const g = c.getContext("2d");
  if (!g) return c;
  const m = sz / 2;
  const peak = dark ? 0.165 : 0.175;
  const rg = g.createRadialGradient(m, m, 0, m, m, m);
  rg.addColorStop(0, rgba(col, peak));
  rg.addColorStop(0.18, rgba(col, peak * 0.85));
  rg.addColorStop(0.36, rgba(col, peak * 0.58));
  rg.addColorStop(0.55, rgba(col, peak * 0.3));
  rg.addColorStop(0.74, rgba(col, peak * 0.11));
  rg.addColorStop(0.88, rgba(col, peak * 0.028));
  rg.addColorStop(1, rgba(col, 0));
  g.fillStyle = rg;
  g.fillRect(0, 0, sz, sz);
  return c;
}

/** Pre-baked fairy bulb halo + filament sprite (zero per-frame gradient churn). */
function createBulbSprite(core: RGB, col: RGB, dark: boolean): HTMLCanvasElement {
  const sz = 56;
  const c = document.createElement("canvas");
  c.width = sz;
  c.height = sz;
  const g = c.getContext("2d");
  if (!g) return c;
  const m = sz / 2;
  const r = m - 2;
  const hg = g.createRadialGradient(m, m, 1, m, m, r);
  hg.addColorStop(0, rgba(core, 0.95));
  hg.addColorStop(0.28, rgba(col, dark ? 0.68 : 0.52));
  hg.addColorStop(0.62, rgba(col, dark ? 0.22 : 0.16));
  hg.addColorStop(1, rgba(col, 0));
  g.fillStyle = hg;
  g.fillRect(0, 0, sz, sz);

  g.fillStyle = rgba(core, 0.98);
  g.beginPath();
  g.ellipse(m, m + 0.6, 3.4, 4.6, 0, 0, Math.PI * 2);
  g.fill();
  return c;
}

/** Pre-baked snow globe ambient halo sprite (matches 0d7512da2 without per-frame gradients). */
function createGlobeHaloSprite(dark: boolean): HTMLCanvasElement {
  const p = dark ? PAL.dark : PAL.light;
  const sz = 56;
  const c = document.createElement("canvas");
  c.width = sz;
  c.height = sz;
  const g = c.getContext("2d");
  if (!g) return c;
  const m = sz / 2;
  const hg = g.createRadialGradient(m, m, 3, m, m, 26);
  hg.addColorStop(0, rgba(p.bulbIce, dark ? 0.24 : 0.14));
  hg.addColorStop(0.55, rgba(p.bulbWarm, dark ? 0.12 : 0.06));
  hg.addColorStop(1, rgba(p.bulbIce, 0));
  g.fillStyle = hg;
  g.fillRect(0, 0, sz, sz);
  return c;
}

function createCrystalFiligree(w: number, h: number, dpr: number, dark: boolean): HTMLCanvasElement {
  const p = dark ? PAL.dark : PAL.light;
  const c = document.createElement("canvas");
  c.width = Math.max(1, Math.round(w * dpr));
  c.height = Math.max(1, Math.round(h * dpr));
  const g = c.getContext("2d");
  if (!g) return c;
  g.scale(dpr, dpr);
  const rnd = mulberry(12252026);

  const drawCrystalSnowflake = (cx: number, cy: number, R: number, rot: number) => {
    g.save();
    g.translate(cx, cy);
    g.rotate(rot);

    const drawHex = (r: number, fillA: number, strokeA: number, lw = 0.7) => {
      g.beginPath();
      for (let k = 0; k < 6; k++) {
        const a = (k * Math.PI) / 3 - Math.PI / 2;
        const px = Math.cos(a) * r;
        const py = Math.sin(a) * r;
        if (k === 0) g.moveTo(px, py);
        else g.lineTo(px, py);
      }
      g.closePath();
      if (fillA > 0) {
        g.fillStyle = rgba(p.filigree, fillA);
        g.fill();
      }
      if (strokeA > 0) {
        g.strokeStyle = rgba(p.filigree, strokeA);
        g.lineWidth = lw;
        g.stroke();
      }
    };

    drawHex(R * 0.34, dark ? 0.14 : 0.1, dark ? 0.52 : 0.38, 0.75);
    drawHex(R * 0.18, dark ? 0.18 : 0.12, dark ? 0.65 : 0.48, 0.65);

    for (let k = 0; k < 6; k++) {
      g.save();
      g.rotate((k * Math.PI) / 3);

      g.fillStyle = rgba(p.filigree, dark ? 0.16 : 0.11);
      g.beginPath();
      g.moveTo(0, -R * 0.18);
      g.lineTo(-R * 0.085, -R * 0.56);
      g.lineTo(0, -R);
      g.lineTo(R * 0.085, -R * 0.56);
      g.closePath();
      g.fill();

      g.strokeStyle = rgba(p.filigree, dark ? 0.62 : 0.46);
      g.lineWidth = 0.8;
      g.lineCap = "round";
      g.lineJoin = "round";
      g.beginPath();
      g.moveTo(0, -R * 0.18);
      g.lineTo(0, -R);
      g.stroke();

      const branches: readonly [number, number, number][] = [
        [0.44, 0.3, 0.72],
        [0.68, 0.21, 0.62],
      ];
      for (const [pos, len, lw] of branches) {
        const y0 = -R * pos;
        const dx = R * len * 0.866;
        const dy = R * len * 0.5;
        g.lineWidth = lw;
        g.beginPath();
        g.moveTo(-dx, y0 - dy);
        g.lineTo(0, y0);
        g.lineTo(dx, y0 - dy);
        g.stroke();
      }

      g.fillStyle = rgba(p.filigree, dark ? 0.76 : 0.56);
      g.beginPath();
      g.moveTo(0, -R * 1.08);
      g.lineTo(R * 0.07, -R * 0.96);
      g.lineTo(0, -R * 0.86);
      g.lineTo(-R * 0.07, -R * 0.96);
      g.closePath();
      g.fill();

      g.restore();
    }

    g.strokeStyle = rgba(p.filigreeGold, dark ? 0.86 : 0.7);
    g.lineWidth = 0.7;
    g.beginPath();
    g.moveTo(-3.2, 0);
    g.lineTo(3.2, 0);
    g.moveTo(0, -3.2);
    g.lineTo(0, 3.2);
    g.stroke();
    g.fillStyle = rgba(p.goldCore, dark ? 0.92 : 0.8);
    g.beginPath();
    g.arc(0, 0, 1.05, 0, Math.PI * 2);
    g.fill();
    g.restore();
  };

  const midY = Math.min(h - 24, 24);
  drawCrystalSnowflake(w * 0.23, midY + 1, 16, 0.15);
  drawCrystalSnowflake(w * 0.48, midY, 21, 0);
  drawCrystalSnowflake(w * 0.71, midY + 1, 15, -0.2);

  g.strokeStyle = rgba(p.filigree, dark ? 0.22 : 0.16);
  g.lineWidth = 0.65;
  g.setLineDash([2.5, 4.5]);
  g.beginPath();
  g.ellipse(w * 0.48, h * 2.1, w * 0.44, h * 1.9, 0, Math.PI * 1.16, Math.PI * 1.84);
  g.stroke();
  g.setLineDash([]);

  for (let i = 0; i < 18; i++) {
    const sx = 46 + rnd() * Math.max(20, w - 92);
    const sy = 8 + rnd() * Math.max(8, h - 16);
    const gold = i % 3 === 0;
    g.strokeStyle = rgba(gold ? p.filigreeGold : p.filigree, dark ? 0.64 : 0.44);
    g.lineWidth = 0.7;
    if (gold) {
      g.beginPath();
      g.moveTo(sx - 3.6, sy);
      g.lineTo(sx + 3.6, sy);
      g.moveTo(sx, sy - 3.6);
      g.lineTo(sx, sy + 3.6);
      g.stroke();
    } else {
      g.fillStyle = rgba(p.filigree, dark ? 0.62 : 0.42);
      g.beginPath();
      g.arc(sx, sy, 0.95, 0, Math.PI * 2);
      g.fill();
    }
  }
  return c;
}

function drawDistantSnowyPines(g: CanvasRenderingContext2D, w: number, h: number, p: Palette, dark: boolean) {
  const drawTree = (tx: number, baseY: number, treeH: number, treeW: number, alpha: number) => {
    g.save();
    for (let t = 0; t < 4; t++) {
      const yTop = baseY - treeH + t * (treeH * 0.22);
      const yBot = yTop + treeH * 0.36;
      const hw = treeW * (0.34 + t * 0.22);
      const tg = g.createLinearGradient(tx, yTop, tx, yBot);
      tg.addColorStop(0, rgba(p.pineFrost, alpha * (dark ? 0.55 : 0.52)));
      tg.addColorStop(0.32, rgba(p.pineMid, alpha * (dark ? 0.52 : 0.44)));
      tg.addColorStop(1, rgba(p.pineDeep, alpha * (dark ? 0.48 : 0.38)));
      g.fillStyle = tg;
      g.beginPath();
      g.moveTo(tx, yTop);
      g.quadraticCurveTo(tx - hw * 0.5, yBot - 2, tx - hw, yBot);
      g.quadraticCurveTo(tx, yBot - 2.5, tx + hw, yBot);
      g.quadraticCurveTo(tx + hw * 0.5, yBot - 2, tx, yTop);
      g.closePath();
      g.fill();
    }
    g.restore();
  };
  drawTree(w - 64, h + 4, 38, 16, 0.72);
  drawTree(w - 86, h + 4, 46, 20, 0.85);
  drawTree(w - 112, h + 4, 30, 13, 0.55);
}

/** Applies subtle 1-LSB ordered Bayer 4x4 dither to translucent pixels so tall composer gradients never show concentric banding. */
function ditherAlphaBand(ctx: CanvasRenderingContext2D, startX: number, cw: number, ch: number) {
  const rw = cw - startX;
  if (rw <= 0 || ch <= 0) return;
  try {
    const img = ctx.getImageData(startX, 0, rw, ch);
    const data = img.data;
    for (let y = 0; y < ch; y++) {
      const row = (y & 3) * 4;
      const off = y * rw;
      for (let x = 0; x < rw; x++) {
        const idx = (off + x) * 4 + 3;
        const a = data[idx]!;
        if (a > 0 && a < 254) {
          const d = (BAYER4[row + (x & 3)]! / 16) * 2.2;
          data[idx] = clamp(Math.round(a + d), 0, 255);
        }
      }
    }
    ctx.putImageData(img, startX, 0);
  } catch {
    // Headless / synthetic canvas stubs without pixel buffer support.
  }
}

function drawStarburst(g: CanvasRenderingContext2D, x: number, y: number, r: number, col: RGB, alpha: number) {
  if (alpha <= 0.02) return;
  g.save();
  g.translate(x, y);
  const drawRay = (len: number, wid: number) => {
    const rg = g.createLinearGradient(-len, 0, len, 0);
    rg.addColorStop(0, rgba(col, 0));
    rg.addColorStop(0.5, rgba(col, alpha));
    rg.addColorStop(1, rgba(col, 0));
    g.fillStyle = rg;
    g.beginPath();
    g.moveTo(-len, 0);
    g.quadraticCurveTo(0, -wid, len, 0);
    g.quadraticCurveTo(0, wid, -len, 0);
    g.fill();
  };
  drawRay(r, 1.15);
  g.rotate(Math.PI * 0.5);
  drawRay(r, 1.15);
  g.rotate(Math.PI * 0.25);
  drawRay(r * 0.55, 0.75);
  g.rotate(Math.PI * 0.5);
  drawRay(r * 0.55, 0.75);
  g.restore();
}

const christmasScene: FestivalSceneDef = {
  id: "christmas",

  sendEmblem(scope: string) {
    return scopeSvgIds(giftBoxRaw, `${scope}-gift`);
  },

  mount(ctx: FestivalMountContext): FestivalInstance {
    const { host, skyCanvas, glassCanvas, overlay, scope, getDark, getQuiet } = ctx;
    const skyCtx = skyCanvas.getContext("2d");
    const glassCtx = glassCanvas.getContext("2d");

    // Mount exterior Toshiko SVG props inside the shared overlay (100% pointer-events: none)
    overlay.innerHTML = "";

    const sleighStage = document.createElement("div");
    sleighStage.className = "fx-xmas-sleigh-stage";
    const sleighRunner = document.createElement("div");
    sleighRunner.className = "fx-xmas-sleigh";
    sleighRunner.innerHTML = scopeSvgIds(santaSleighRaw, `${scope}-sleigh`);
    sleighStage.appendChild(sleighRunner);
    overlay.appendChild(sleighStage);

    const pineEl = document.createElement("div");
    pineEl.className = "fx-xmas-pine";
    pineEl.innerHTML = scopeSvgIds(cornerPineRaw, `${scope}-pine`);
    overlay.appendChild(pineEl);
    const pineBellEl = pineEl.querySelector<SVGElement>(".pine-bell");

    const globeEl = document.createElement("div");
    globeEl.className = "fx-xmas-globe";
    globeEl.innerHTML = scopeSvgIds(snowGlobeRaw, `${scope}-globe`);
    overlay.appendChild(globeEl);

    const globeSnow = Array.from({ length: 16 }, (_, i) => {
      const rnd = mulberry(1225 + i * 31);
      const a = rnd() * Math.PI * 2;
      const rad = rnd() * 9.5;
      return {
        x: Math.cos(a) * rad,
        y: Math.sin(a) * rad,
        vx: (rnd() - 0.5) * 4,
        vy: 2.5 + rnd() * 4,
        r: 0.55 + rnd() * 0.7,
        a: 0.55 + rnd() * 0.45,
      };
    });

    const globeSnowLayer = globeEl.querySelector<SVGGElement>(".globe-snow");
    const globeFlakeEls: SVGCircleElement[] = [];
    if (globeSnowLayer) {
      for (const sd of globeSnow) {
        const c = document.createElementNS("http://www.w3.org/2000/svg", "circle");
        c.setAttribute("fill", "#f2f8ff");
        c.setAttribute("cx", (48 + sd.x * 3.1).toFixed(1));
        c.setAttribute("cy", (45 + sd.y * 3.1).toFixed(1));
        c.setAttribute("r", (sd.r * 2.35).toFixed(2));
        c.setAttribute("fill-opacity", (sd.a * 0.72).toFixed(2));
        globeSnowLayer.appendChild(c);
        globeFlakeEls.push(c);
      }
    }

    let dark = getDark();
    let lastQuiet = getQuiet();
    let glassDpr = 1;
    let skyDpr = 1;
    let w = 0;
    let h = 48;
    let skyW = 0;
    const skyH = 220;
    const padX = 24;
    const roofY = 168;

    let flakeSoft = createSnowflakeSprite(dark, false);
    let flakeCrisp = createSnowflakeSprite(dark, true);
    let bulbWarmSpr = createBulbSprite(PAL[dark ? "dark" : "light"].goldCore, PAL[dark ? "dark" : "light"].bulbWarm, dark);
    let bulbIceSpr = createBulbSprite(PAL[dark ? "dark" : "light"].goldCore, PAL[dark ? "dark" : "light"].bulbIce, dark);
    let globeHaloSpr = createGlobeHaloSprite(dark);
    let auroraSprA = createAuroraSprite(PAL[dark ? "dark" : "light"].auroraA, dark);
    let auroraSprB = createAuroraSprite(PAL[dark ? "dark" : "light"].auroraB, dark);
    let auroraSprC = createAuroraSprite(PAL[dark ? "dark" : "light"].auroraC, dark);

    // Low-res offscreen buffer for silky, filter-free aurora curtains (identical on WebKit & Chromium)
    const auroraBuf = document.createElement("canvas");
    auroraBuf.width = 104;
    auroraBuf.height = 32;
    const auroraCtx = auroraBuf.getContext("2d");
    let auroraDirty = true;
    let auroraAccum = 0;

    // Cached static interior glass backdrop (zero redraws while idle or cursor parked still)
    const staticGlass = document.createElement("canvas");
    const staticGlassCtx = staticGlass.getContext("2d");
    let staticGlassDirty = true;
    let glassDirty = true;
    let skyHadBurst = false;

    let filigreeCanvas: HTMLCanvasElement | null = null;
    const lanternScratch = document.createElement("canvas");
    const lanternCtx = lanternScratch.getContext("2d");

    const rebuildSprites = () => {
      const p = dark ? PAL.dark : PAL.light;
      flakeSoft = createSnowflakeSprite(dark, false);
      flakeCrisp = createSnowflakeSprite(dark, true);
      bulbWarmSpr = createBulbSprite(p.goldCore, p.bulbWarm, dark);
      bulbIceSpr = createBulbSprite(p.goldCore, p.bulbIce, dark);
      globeHaloSpr = createGlobeHaloSprite(dark);
      auroraSprA = createAuroraSprite(p.auroraA, dark);
      auroraSprB = createAuroraSprite(p.auroraB, dark);
      auroraSprC = createAuroraSprite(p.auroraC, dark);
      auroraDirty = true;
    };

    const bulbCount = 9;
    const bulbs = Array.from({ length: bulbCount }, (_, i) => ({
      t: i / (bulbCount - 1),
      colorKey: (i % 3 === 1 ? "bulbIce" : "bulbWarm") as "bulbWarm" | "bulbIce",
      yOff: 0,
      vy: 0,
      glow: 0,
      phase: i * 0.9,
    }));

    type Flake = { x: number; y: number; vx: number; vy: number; size: number; rot: number; spin: number; phase: number; crisp: boolean; alpha: number };
    type AuroraSweep = { age: number; life: number; glints: { u: number; y: number; sz: number; gold: boolean }[] };
    type Dust = { x: number; y: number; vx: number; vy: number; size: number; isStar: boolean; isRuby: boolean; phase: number; age: number; life: number };
    type Ribbon = { x: number; y: number; vx: number; vy: number; rot: number; spin: number; len: number; isRed: boolean; age: number; life: number };

    const flakes: Flake[] = [];
    const auroraSweeps: AuroraSweep[] = [];
    const sleighDust: Dust[] = [];
    const ribbonScraps: Ribbon[] = [];

    const sleigh = { active: false, age: 0, life: 1.85, x: 0, y: 0, dustAccum: 0, litBulbs: new Set<number>() };
    const ptr = { x: -999, y: -999, vx: 0, vy: 0, insideBox: false, insideStage: false, lanternAlpha: 0, moveTimer: 0 };
    const pine = { sway: 0, swayV: 0, bell: 0, bellV: 0, settled: true };
    const globe = { rock: 0, rockV: 0, storm: 0, settled: true };
    let auroraAlpha = 0.25;
    let auroraTimer = 4.2;
    let time = 0;
    let nextAurora = 14 + Math.random() * 12;

    const bulbX = (t: number) => {
      const start = 48;
      const end = Math.max(start + 40, w - (w <= 360 ? 52 : 162));
      return start + t * (end - start);
    };

    const shakeGlobe = () => {
      globe.rockV += (Math.random() > 0.5 ? 1 : -1) * 5.2;
      globe.storm = 1.0;
      globe.settled = false;
      for (const s of globeSnow) {
        s.vx = (Math.random() - 0.5) * 32;
        s.vy = -12 - Math.random() * 24;
      }
    };

    const bakeStaticGlass = () => {
      if (!staticGlassCtx || w < 10 || h < 10) return;
      const p = dark ? PAL.dark : PAL.light;
      const quietScale = getQuiet() ? 0.58 : 1;
      const cw = Math.max(1, Math.round(w * glassDpr));
      const ch = Math.max(1, Math.round(h * glassDpr));
      if (staticGlass.width !== cw || staticGlass.height !== ch) {
        staticGlass.width = cw;
        staticGlass.height = ch;
      }
      staticGlassCtx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);
      staticGlassCtx.clearRect(0, 0, w, h);

      // Right-side winter pocket radial gradient, scaled gently with composer height + ordered dither
      const pocketR = Math.max(215, Math.min(310, 185 + h * 0.72));
      const pocket = staticGlassCtx.createRadialGradient(w - 86, h * 0.52, 8, w - 102, h * 0.54, pocketR);
      pocket.addColorStop(0, rgba(p.pocketDeep, (dark ? 0.44 : 0.21) * quietScale));
      pocket.addColorStop(0.32, rgba(p.pocketDeep, (dark ? 0.28 : 0.14) * quietScale));
      pocket.addColorStop(0.62, rgba(p.pocketSoft, (dark ? 0.13 : 0.065) * quietScale));
      pocket.addColorStop(0.86, rgba(p.pocketSoft, (dark ? 0.035 : 0.018) * quietScale));
      pocket.addColorStop(1, rgba(p.pocketSoft, 0));
      staticGlassCtx.fillStyle = pocket;
      staticGlassCtx.fillRect(0, 0, w, h);

      const ditherStart = Math.max(0, Math.floor((w - pocketR - 110) * glassDpr));
      ditherAlphaBand(staticGlassCtx, ditherStart, cw, ch);

      staticGlassCtx.save();
      staticGlassCtx.globalAlpha = quietScale;
      drawDistantSnowyPines(staticGlassCtx, w, h, p, dark);
      staticGlassCtx.restore();

      // Soft ambient bulb warmth under top rim
      for (const b of bulbs) {
        const bx = bulbX(b.t);
        const col = p[b.colorKey];
        const rg = staticGlassCtx.createRadialGradient(bx, 1, 1, bx, 1, 20);
        rg.addColorStop(0, rgba(col, (dark ? 0.18 : 0.11) * quietScale));
        rg.addColorStop(1, rgba(col, 0));
        staticGlassCtx.fillStyle = rg;
        staticGlassCtx.fillRect(bx - 22, 0, 44, 24);
      }

      const sheenX = w - 120;
      const sheen = staticGlassCtx.createLinearGradient(sheenX - 180, 0, sheenX + 180, 0);
      sheen.addColorStop(0, rgba(p.rimSheen, 0));
      sheen.addColorStop(0.5, rgba(p.rimSheen, dark ? 0.5 : 0.42));
      sheen.addColorStop(1, rgba(p.rimSheen, 0));
      staticGlassCtx.fillStyle = sheen;
      staticGlassCtx.fillRect(0, 0, w, 1.5);

      staticGlassDirty = false;
      glassDirty = true;
    };

    const renderAuroraBuffer = () => {
      if (!auroraCtx) return;
      const bw = auroraBuf.width;
      const bh = auroraBuf.height;
      auroraCtx.clearRect(0, 0, bw, bh);
      const stamps = 26;
      for (let i = 0; i < stamps; i++) {
        const u = i / (stamps - 1);
        const env = Math.sin(u * Math.PI);
        if (env <= 0.02) continue;
        const bx = 12 + u * (bw - 24);
        const by = 16.5 + Math.sin(u * 5.0 + time * 0.85) * 3.8 + Math.cos(u * 8.4 - time * 0.55) * 1.4;
        const shimmer = 0.72 + 0.28 * Math.sin(u * 10 + time * 1.9);
        const rx = 10.5;
        const ry = 8.5 + Math.sin(u * 6.8 + time * 1.15) * 2.1;

        const lowerSpr = u < 0.48 ? auroraSprA : auroraSprB;
        const upperSpr = u < 0.34 ? auroraSprB : u < 0.74 ? auroraSprC : auroraSprA;

        auroraCtx.globalAlpha = env * shimmer * 0.72;
        auroraCtx.drawImage(upperSpr, bx - rx, by - 2.6 - ry, rx * 2, ry * 2);

        auroraCtx.globalAlpha = env * shimmer;
        auroraCtx.drawImage(lowerSpr, bx - rx, by + 1.2 - ry * 0.9, rx * 2, ry * 1.8);
      }
      auroraCtx.globalAlpha = 1;
      auroraDirty = false;
    };

    const spawnRibbonScatter = () => {
      const rx = padX + w - 24;
      const ry = roofY + 6;
      for (let i = 0; i < 12; i++) {
        const a = -Math.PI * 0.85 + Math.random() * Math.PI * 0.7;
        const spd = 42 + Math.random() * 64;
        ribbonScraps.push({
          x: rx + (Math.random() - 0.5) * 8,
          y: ry,
          vx: Math.cos(a) * spd,
          vy: Math.sin(a) * spd - 26,
          rot: Math.random() * Math.PI * 2,
          spin: (Math.random() - 0.5) * 9,
          len: 5.5 + Math.random() * 5.0,
          isRed: i % 3 === 0,
          age: 0,
          life: 0.95 + Math.random() * 0.45,
        });
      }
    };

    let lastPx = 0;
    let lastPy = 0;
    const onMove = (e: PointerEvent) => {
      if (isMotionPaused(host)) return;
      const br = host.getBoundingClientRect();
      const nx = e.clientX - br.left;
      const ny = e.clientY - br.top;
      const inStage = nx >= -34 && nx <= br.width + 34 && ny >= -108 && ny <= br.height + 18;
      if (!inStage) {
        if (ptr.insideStage || ptr.insideBox) {
          ptr.insideStage = false;
          ptr.insideBox = false;
          ptr.moveTimer = 0.4;
          glassDirty = true;
        }
        return;
      }
      const moved = !ptr.insideStage || Math.abs(nx - lastPx) > 0.4 || Math.abs(ny - lastPy) > 0.4;
      ptr.vx = clamp((nx - lastPx) * 16, -180, 180);
      ptr.vy = clamp((ny - lastPy) * 16, -180, 180);
      lastPx = nx;
      lastPy = ny;
      ptr.x = nx;
      ptr.y = ny;
      ptr.insideStage = true;
      ptr.insideBox = nx >= 0 && nx <= br.width && ny >= 0 && ny <= br.height;
      if (moved) {
        ptr.moveTimer = 0.45;
        if (ptr.insideBox) glassDirty = true;
      }

      if (ny > -20 && ny < 16) {
        for (const b of bulbs) {
          const bx = bulbX(b.t);
          if (Math.abs(nx - bx) < 22 && b.glow < 0.45) {
            b.vy += clamp(Math.abs(ptr.vx) * 0.35 + 24, 24, 56);
            b.glow = 1.0;
            glassDirty = true;
          }
        }
      }
      if (nx < 46 && ny > -26 && ny < 18 && Math.hypot(ptr.vx, ptr.vy) > 14) {
        pine.bellV = clamp(pine.bellV + ptr.vx * 0.025, -4.5, 4.5);
        pine.swayV = clamp(pine.swayV + ptr.vx * 0.004, -0.5, 0.5);
        pine.settled = false;
      }
      const globeX = br.width - 130;
      if (br.width > 360 && Math.abs(nx - globeX) < 28 && ny > -34 && ny < 10 && Math.abs(ptr.vx) > 16) {
        globe.rockV = clamp(globe.rockV + ptr.vx * 0.02, -3.8, 3.8);
        globe.storm = Math.min(1, globe.storm + 0.35);
        globe.settled = false;
      }
    };
    window.addEventListener("pointermove", onMove, { passive: true });

    const anyBulbDynamic = () => bulbs.some((b) => b.glow > 0.02 || Math.abs(b.yOff) > 0.05 || Math.abs(b.vy) > 0.2);

    return {
      resize(nw: number, nh: number, ndpr: number) {
        w = nw;
        h = nh;
        skyW = w + padX * 2;
        glassDpr = Math.min(2, ndpr);
        skyDpr = Math.min(1.25, ndpr);
        skyCanvas.width = Math.max(1, Math.round(skyW * skyDpr));
        skyCanvas.height = Math.max(1, Math.round(skyH * skyDpr));
        skyCtx?.setTransform(skyDpr, 0, 0, skyDpr, 0, 0);
        glassCanvas.width = Math.max(1, Math.round(w * glassDpr));
        glassCanvas.height = Math.max(1, Math.round(h * glassDpr));
        glassCtx?.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);
        lanternScratch.width = glassCanvas.width;
        lanternScratch.height = glassCanvas.height;
        filigreeCanvas = createCrystalFiligree(w, h, glassDpr, dark);
        staticGlassDirty = true;
        auroraDirty = true;
        glassDirty = true;

        if (!flakes.length) {
          const rnd = mulberry(1225);
          for (let i = 0; i < 32; i++) {
            const crisp = i % 4 === 0;
            flakes.push({
              x: padX + rnd() * w,
              y: 36 + rnd() * (roofY - 36),
              vx: -5 - rnd() * 10,
              vy: crisp ? 10 + rnd() * 12 : 14 + rnd() * 18,
              size: crisp ? 8.5 + rnd() * 5.0 : 4.5 + rnd() * 4.5,
              rot: rnd() * Math.PI * 2,
              spin: (rnd() - 0.5) * 1.4,
              phase: rnd() * Math.PI * 2,
              crisp,
              alpha: 0.45 + rnd() * 0.48,
            });
          }
        }
      },

      onThemeChange(nextDark: boolean) {
        if (nextDark === dark) return;
        dark = nextDark;
        rebuildSprites();
        if (w > 0) {
          filigreeCanvas = createCrystalFiligree(w, h, glassDpr, dark);
          staticGlassDirty = true;
          glassDirty = true;
        }
      },

      onInput() {
        const b = bulbs[Math.floor(Math.random() * bulbs.length)];
        if (b) {
          b.glow = Math.max(b.glow, 0.65);
          b.vy += 16;
          glassDirty = true;
        }
      },

      onBurst() {
        const glints: AuroraSweep["glints"] = [];
        for (let i = 0; i < 9; i++) {
          glints.push({
            u: 0.08 + (i / 8) * 0.82 + (Math.random() - 0.5) * 0.05,
            y: 8 + Math.random() * Math.max(12, h - 16),
            sz: 5.5 + Math.random() * 4.5,
            gold: i % 3 === 0,
          });
        }
        auroraSweeps.push({ age: 0, life: 1.28, glints });
        sleigh.active = true;
        sleigh.age = 0;
        sleigh.dustAccum = 0;
        sleigh.litBulbs.clear();
        sleighRunner.classList.add("flying");
        spawnRibbonScatter();
        shakeGlobe();
        pine.bellV += 4.2;
        pine.swayV += 0.6;
        pine.settled = false;
        auroraTimer = Math.max(auroraTimer, 4.2);
        glassDirty = true;
        skyHadBurst = true;
      },

      isInteractive() {
        const targetLantern = ptr.insideBox ? 1 : 0;
        const lanternTransitioning = Math.abs(targetLantern - ptr.lanternAlpha) > 0.005;
        return (
          sleigh.active ||
          sleighDust.length > 0 ||
          ribbonScraps.length > 0 ||
          auroraSweeps.length > 0 ||
          ptr.moveTimer > 0 ||
          lanternTransitioning ||
          globe.storm > 0.01 ||
          !pine.settled ||
          !globe.settled ||
          anyBulbDynamic()
        );
      },

      resetMotion() {
        sleigh.active = false;
        sleigh.age = 0;
        sleigh.dustAccum = 0;
        sleigh.litBulbs.clear();
        sleighRunner.classList.remove("flying");
        sleighRunner.style.opacity = "0";
        sleighRunner.style.transform = "";
        sleighDust.length = 0;
        ribbonScraps.length = 0;
        auroraSweeps.length = 0;
        ptr.insideStage = false;
        ptr.insideBox = false;
        ptr.lanternAlpha = 0;
        ptr.moveTimer = 0;
        pine.sway = 0;
        pine.swayV = 0;
        pine.bell = 0;
        pine.bellV = 0;
        pine.settled = true;
        pineEl.style.transform = "";
        if (pineBellEl) pineBellEl.style.transform = "";
        globe.rock = 0;
        globe.rockV = 0;
        globe.storm = 0;
        globe.settled = true;
        globeEl.style.transform = "";
        for (const b of bulbs) {
          b.glow = 0;
          b.yOff = 0;
          b.vy = 0;
        }
        auroraAlpha = 0.24;
        auroraDirty = true;
        glassDirty = true;
        skyHadBurst = true;
      },

      step(dt: number) {
        if (!skyCtx || !glassCtx || w < 10) return;
        const p = dark ? PAL.dark : PAL.light;
        const quietNow = getQuiet();
        if (quietNow !== lastQuiet) {
          lastQuiet = quietNow;
          staticGlassDirty = true;
          glassDirty = true;
        }
        const quietScale = quietNow ? 0.58 : 1;

        let lanternChanged = false;
        if (dt > 0) {
          time += dt;
          if (ptr.moveTimer > 0) ptr.moveTimer = Math.max(0, ptr.moveTimer - dt);

          const targetLantern = ptr.insideBox ? 1 : 0;
          if (Math.abs(targetLantern - ptr.lanternAlpha) > 0.005) {
            ptr.lanternAlpha += (targetLantern - ptr.lanternAlpha) * Math.min(1, dt * 7);
            if (Math.abs(targetLantern - ptr.lanternAlpha) <= 0.005) {
              ptr.lanternAlpha = targetLantern;
            }
            lanternChanged = true;
            glassDirty = true;
          }

          nextAurora -= dt;
          if (nextAurora <= 0) {
            auroraTimer = 6.5;
            nextAurora = 18 + Math.random() * 14;
          }
          if (auroraTimer > 0) auroraTimer = Math.max(0, auroraTimer - dt);
          const targetAurora = auroraTimer > 0 ? Math.sin(clamp(auroraTimer / 6.5, 0, 1) * Math.PI) : 0;
          auroraAlpha += (targetAurora - auroraAlpha) * Math.min(1, dt * 3);
        }

        // 1. Glass interior: cached static backdrop, ZERO redraws while idle or cursor parked still
        if (staticGlassDirty) bakeStaticGlass();

        const hasActiveGlassMotion =
          lanternChanged ||
          auroraSweeps.length > 0 ||
          bulbs.some((b) => b.glow > 0.02);

        if (glassDirty || hasActiveGlassMotion) {
          glassCtx.setTransform(1, 0, 0, 1, 0, 0);
          glassCtx.clearRect(0, 0, glassCanvas.width, glassCanvas.height);
          glassCtx.drawImage(staticGlass, 0, 0);
          glassCtx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);

          for (const b of bulbs) {
            if (b.glow <= 0.02) continue;
            const bx = bulbX(b.t);
            const col = p[b.colorKey];
            const gr = 18 + b.glow * 16;
            const rg = glassCtx.createRadialGradient(bx, 1, 1, bx, 1, gr);
            rg.addColorStop(0, rgba(col, (dark ? 0.34 : 0.24) * b.glow * quietScale));
            rg.addColorStop(1, rgba(col, 0));
            glassCtx.fillStyle = rg;
            glassCtx.fillRect(bx - gr - 2, 0, (gr + 2) * 2, gr + 4);
          }

          if (filigreeCanvas && lanternCtx && ptr.lanternAlpha > 0.01) {
            lanternCtx.setTransform(1, 0, 0, 1, 0, 0);
            lanternCtx.clearRect(0, 0, lanternScratch.width, lanternScratch.height);
            lanternCtx.drawImage(filigreeCanvas, 0, 0);
            lanternCtx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);
            lanternCtx.globalCompositeOperation = "destination-in";
            const eff = ptr.lanternAlpha * quietScale;
            const lg = lanternCtx.createRadialGradient(ptr.x, ptr.y, 10, ptr.x, ptr.y, 152);
            lg.addColorStop(0, `rgba(0,0,0,${eff.toFixed(3)})`);
            lg.addColorStop(0.58, `rgba(0,0,0,${(eff * 0.56).toFixed(3)})`);
            lg.addColorStop(1, "rgba(0,0,0,0)");
            lanternCtx.fillStyle = lg;
            lanternCtx.fillRect(0, 0, w, h);
            lanternCtx.globalCompositeOperation = "source-over";
            glassCtx.drawImage(lanternScratch, 0, 0, w, h);

            const glow = glassCtx.createRadialGradient(ptr.x, ptr.y, 2, ptr.x, ptr.y, 110);
            glow.addColorStop(0, rgba(p.bulbIce, eff * (dark ? 0.14 : 0.1)));
            glow.addColorStop(0.55, rgba(p.bulbWarm, eff * (dark ? 0.08 : 0.05)));
            glow.addColorStop(1, rgba(p.bulbWarm, 0));
            glassCtx.fillStyle = glow;
            glassCtx.fillRect(0, 0, w, h);

            const sheenX = clamp(ptr.x, 30, w - 30);
            const sheen = glassCtx.createLinearGradient(sheenX - 180, 0, sheenX + 180, 0);
            sheen.addColorStop(0, rgba(p.rimSheen, 0));
            sheen.addColorStop(0.5, rgba(p.rimSheen, dark ? 0.42 : 0.34));
            sheen.addColorStop(1, rgba(p.rimSheen, 0));
            glassCtx.fillStyle = sheen;
            glassCtx.fillRect(0, 0, w, 1.5);
          }

          for (let i = auroraSweeps.length - 1; i >= 0; i--) {
            const sw = auroraSweeps[i]!;
            sw.age += dt;
            if (sw.age >= sw.life) {
              auroraSweeps.splice(i, 1);
              continue;
            }
            const prog = sw.age / sw.life;
            const ease = 1 - Math.pow(1 - prog, 2.05);
            const cx = w - 10 - ease * (w + 130);
            const env = Math.sin(clamp(prog, 0, 1) * Math.PI);
            glassCtx.save();
            glassCtx.translate(cx, h * 0.5);
            glassCtx.transform(1, 0, -0.42, 1, 0, 0);
            const bw = 132;
            const ag = glassCtx.createLinearGradient(-bw * 0.5, 0, bw * 0.5, 0);
            ag.addColorStop(0, rgba(p.auroraA, 0));
            ag.addColorStop(0.24, rgba(p.auroraA, env * (dark ? 0.42 : 0.32)));
            ag.addColorStop(0.52, rgba(p.auroraB, env * (dark ? 0.38 : 0.28)));
            ag.addColorStop(0.78, rgba(p.auroraC, env * (dark ? 0.26 : 0.2)));
            ag.addColorStop(1, rgba(p.auroraC, 0));
            glassCtx.fillStyle = ag;
            glassCtx.fillRect(-bw * 0.5, -h, bw, h * 2);
            glassCtx.strokeStyle = rgba(p.goldCore, env * (dark ? 0.65 : 0.52));
            glassCtx.lineWidth = 1.25;
            glassCtx.beginPath();
            glassCtx.moveTo(-bw * 0.16, -h);
            glassCtx.lineTo(-bw * 0.16, h);
            glassCtx.stroke();
            glassCtx.restore();

            for (const gl of sw.glints) {
              const gx = gl.u * w;
              const dist = Math.abs(gx - cx);
              if (dist < 72) {
                const ga = (1 - dist / 72) * env;
                drawStarburst(glassCtx, gx, gl.y, gl.sz * (0.65 + ga * 0.55), gl.gold ? p.goldCore : p.auroraA, ga * (dark ? 0.95 : 0.85));
              }
            }
          }

          glassDirty = hasActiveGlassMotion;
        }

        // 2. Overhead sky (skyDpr <= 1.25, zero ctx.filter, zero per-frame gradients at idle)
        const burstActive = sleigh.active || sleighDust.length > 0 || ribbonScraps.length > 0;
        if (burstActive || skyHadBurst || dt === 0) {
          skyCtx.clearRect(0, 0, skyW, skyH);
          skyHadBurst = burstActive;
        } else {
          // Idle sky elements stay strictly inside y in [18, roofY + 26]
          skyCtx.clearRect(0, 18, skyW, roofY + 26 - 18);
        }

        if (auroraAlpha > 0.01) {
          auroraAccum += dt;
          if (auroraDirty || auroraAccum >= 0.09) {
            auroraAccum = 0;
            renderAuroraBuffer();
          }
          skyCtx.imageSmoothingEnabled = true;
          skyCtx.globalAlpha = clamp(auroraAlpha, 0, 1);
          skyCtx.drawImage(auroraBuf, padX + w * 0.02, roofY - 118, w * 0.96, 114);
          skyCtx.globalAlpha = 1;
        }

        const flakeAlphaScale = dark ? 0.9 : 0.82;
        for (const fl of flakes) {
          if (dt > 0) {
            fl.x += (fl.vx + Math.sin(time * 1.2 + fl.phase) * 10) * dt;
            fl.y += fl.vy * dt;
            if (fl.crisp) fl.rot += fl.spin * dt;
            if (fl.y > roofY + 4) {
              fl.y = 24 + Math.random() * 18;
              fl.x = padX + Math.random() * (w + 32);
            }
            if (fl.x < padX - 16) fl.x = padX + w + 12;
          }
          const topFade = clamp((fl.y - 22) / 36, 0, 1);
          const a = fl.alpha * topFade * flakeAlphaScale;
          if (a <= 0.01) continue;
          skyCtx.globalAlpha = a;
          if (fl.crisp) {
            skyCtx.save();
            skyCtx.translate(fl.x, fl.y);
            skyCtx.rotate(fl.rot);
            skyCtx.drawImage(flakeCrisp, -fl.size * 0.5, -fl.size * 0.5, fl.size, fl.size);
            skyCtx.restore();
          } else {
            const half = fl.size * 0.5;
            skyCtx.drawImage(flakeSoft, fl.x - half, fl.y - half, fl.size, fl.size);
          }
        }
        skyCtx.globalAlpha = 1;

        const startX = padX + 34;
        const endX = padX + Math.max(84, w - (w <= 360 ? 40 : 156));
        const wirePts: { x: number; y: number; bulb?: (typeof bulbs)[number] }[] = [{ x: startX, y: roofY + 1 }];
        for (const b of bulbs) {
          if (dt > 0) {
            if (b.glow > 0) {
              b.glow = Math.max(0, b.glow - dt * 1.65);
              if (b.glow <= 0.02) {
                b.glow = 0;
                glassDirty = true;
              }
            }
            if (Math.abs(b.yOff) > 0.01 || Math.abs(b.vy) > 0.05) {
              b.vy += (-180 * b.yOff - 10 * b.vy) * dt;
              b.yOff = clamp(b.yOff + b.vy * dt, -6, 8);
              if (Math.abs(b.yOff) < 0.02 && Math.abs(b.vy) < 0.15) {
                b.yOff = 0;
                b.vy = 0;
              }
            }
          }
          wirePts.push({ x: padX + bulbX(b.t), y: roofY + 2.5 + b.yOff, bulb: b });
        }
        wirePts.push({ x: endX, y: roofY + 1 });

        skyCtx.strokeStyle = rgba(p.wire, dark ? 0.52 : 0.44);
        skyCtx.lineWidth = 0.85;
        skyCtx.beginPath();
        skyCtx.moveTo(wirePts[0]!.x, wirePts[0]!.y);
        for (let i = 0; i < wirePts.length - 1; i++) {
          const a = wirePts[i]!;
          const b = wirePts[i + 1]!;
          skyCtx.quadraticCurveTo((a.x + b.x) * 0.5, Math.max(a.y, b.y) + 2.4, b.x, b.y);
        }
        skyCtx.stroke();

        for (const pt of wirePts) {
          if (!pt.bulb) continue;
          const b = pt.bulb;
          const spr = b.colorKey === "bulbIce" ? bulbIceSpr : bulbWarmSpr;
          const breathe = dt > 0 ? 0.78 + 0.22 * Math.sin(time * 2.2 + b.phase) : 0.88;
          const r = 9.5 + b.glow * 9.5;
          skyCtx.globalAlpha = clamp(breathe + b.glow * 0.45, 0, 1);
          skyCtx.drawImage(spr, pt.x - r, pt.y + 1 - r, r * 2, r * 2);

          if (b.glow > 0.08) {
            skyCtx.globalAlpha = 1;
            drawStarburst(skyCtx, pt.x, pt.y + 1, 9 + b.glow * 12, p.goldCore, b.glow * (dark ? 0.96 : 0.88));
          }
        }
        skyCtx.globalAlpha = 1;

        if (w > 360) {
          const gxAura = padX + w - 130;
          const gyAura = roofY - 16;
          skyCtx.drawImage(globeHaloSpr, gxAura - 28, gyAura - 28, 56, 56);
        }

        if (dt <= 0) return;

        // Pine & jingle bell spring physics (exact 0d7512da2 constants; zero DOM writes once settled)
        if (!pine.settled) {
          pine.swayV += (-36 * pine.sway - 5.2 * pine.swayV) * dt;
          pine.sway += pine.swayV * dt;
          pine.bellV += (-42 * pine.bell - 3.6 * pine.bellV) * dt;
          pine.bell += pine.bellV * dt;
          if (
            Math.abs(pine.sway) < 0.001 &&
            Math.abs(pine.swayV) < 0.004 &&
            Math.abs(pine.bell) < 0.002 &&
            Math.abs(pine.bellV) < 0.006
          ) {
            pine.sway = 0;
            pine.swayV = 0;
            pine.bell = 0;
            pine.bellV = 0;
            pine.settled = true;
            pineEl.style.transform = "";
            if (pineBellEl) pineBellEl.style.transform = "";
          } else {
            pineEl.style.transform = `rotate(${((pine.sway * 180) / Math.PI).toFixed(2)}deg)`;
            if (pineBellEl) pineBellEl.style.transform = `rotate(${clamp((pine.bell * 180) / Math.PI, -26, 26).toFixed(2)}deg)`;
          }
        }

        // Crystal snow globe physics & live 16-flake blizzard inside .globe-snow
        if (!globe.settled || globe.storm > 0) {
          globe.storm = Math.max(0, globe.storm - dt * 0.45);
          globe.rockV += (-70 * globe.rock - 6.2 * globe.rockV) * dt;
          globe.rock += globe.rockV * dt;

          if (globe.storm > 0.01) {
            for (let i = 0; i < globeSnow.length; i++) {
              const s = globeSnow[i]!;
              s.vx *= Math.max(0, 1 - dt * 1.4);
              s.vy += (6.5 - globe.storm * 4.0) * dt;
              s.vy = clamp(s.vy, -24, 5.5 + globe.storm * 8);
              s.x += (s.vx + Math.sin(time * 2.4 + s.r * 9) * (1.8 + globe.storm * 8)) * dt;
              s.y += s.vy * dt;
              const d = Math.hypot(s.x, s.y);
              if (d > 10.2) {
                s.x *= 10.2 / d;
                s.y *= 10.2 / d;
                s.vx *= -0.5;
              }
              if (s.y > 7.5) {
                s.y = -9.2 + Math.random() * 3;
                s.x = (Math.random() - 0.5) * 14;
              }
              const el = globeFlakeEls[i];
              if (el) {
                el.setAttribute("cx", (48 + s.x * 3.1).toFixed(1));
                el.setAttribute("cy", (45 + s.y * 3.1).toFixed(1));
                el.setAttribute("fill-opacity", (s.a * (0.72 + globe.storm * 0.28)).toFixed(2));
              }
            }
          }

          if (globe.storm <= 0.01 && Math.abs(globe.rock) < 0.001 && Math.abs(globe.rockV) < 0.005) {
            globe.rock = 0;
            globe.rockV = 0;
            globe.storm = 0;
            globe.settled = true;
            globeEl.style.transform = "";
            for (let i = 0; i < globeFlakeEls.length && i < globeSnow.length; i++) {
              globeFlakeEls[i]!.setAttribute("fill-opacity", (globeSnow[i]!.a * 0.72).toFixed(2));
            }
          } else {
            globeEl.style.transform = `rotate(${clamp((globe.rock * 180) / Math.PI, -16, 16).toFixed(2)}deg)`;
          }
        }

        // Santa sleigh flyover + stardust wake + bulb ignition sync (exact 0d7512da2 flight path)
        if (sleigh.active) {
          sleigh.age += dt;
          const pr = sleigh.age / sleigh.life;
          if (pr >= 1) {
            sleigh.active = false;
            sleighRunner.style.opacity = "0";
            sleighRunner.classList.remove("flying");
          } else {
            const easeX = pr * 0.9 + 0.1 * (1 - Math.pow(1 - pr, 2));
            const sx = skyW + 8 - easeX * (skyW + 132);
            const arcLift = Math.sin(pr * Math.PI) * 34;
            const bob = Math.sin(pr * Math.PI * 6.5) * 1.8;
            const sy = roofY - 58 - arcLift + bob;
            const pitchDeg = Math.cos(pr * Math.PI) * 7.5;
            const edgeAlpha = clamp(pr / 0.1, 0, 1) * clamp((1 - pr) / 0.14, 0, 1);

            sleigh.x = sx;
            sleigh.y = sy;
            sleighRunner.style.opacity = edgeAlpha.toFixed(3);
            sleighRunner.style.transform = `translate3d(${(sx - 58).toFixed(1)}px, ${(sy - 17).toFixed(1)}px, 0) rotate(${pitchDeg.toFixed(2)}deg)`;

            for (let bi = 0; bi < bulbs.length; bi++) {
              if (sleigh.litBulbs.has(bi)) continue;
              const bx = padX + bulbX(bulbs[bi]!.t);
              if (sx <= bx + 12) {
                sleigh.litBulbs.add(bi);
                bulbs[bi]!.vy += 42;
                bulbs[bi]!.glow = 1.0;
                glassDirty = true;
              }
            }

            sleigh.dustAccum += dt * 44;
            while (sleigh.dustAccum >= 1) {
              sleigh.dustAccum -= 1;
              const isStar = Math.random() < 0.34;
              const isRuby = !isStar && Math.random() < 0.22;
              sleighDust.push({
                x: sx + 38 + (Math.random() - 0.5) * 18,
                y: sy + 9 + (Math.random() - 0.5) * 10,
                vx: 18 + Math.random() * 28,
                vy: 4 + Math.random() * 18,
                size: isStar ? 5.2 + Math.random() * 4.5 : 1.2 + Math.random() * 1.8,
                isStar,
                isRuby,
                phase: Math.random() * Math.PI * 2,
                age: 0,
                life: 0.65 + Math.random() * 0.45,
              });
            }
          }
        }

        for (let i = sleighDust.length - 1; i >= 0; i--) {
          const d = sleighDust[i]!;
          d.age += dt;
          if (d.age >= d.life) {
            sleighDust.splice(i, 1);
            continue;
          }
          d.vx *= Math.max(0, 1 - dt * 1.8);
          d.vy += 12 * dt;
          d.x += d.vx * dt;
          d.y += d.vy * dt;
          const pr = d.age / d.life;
          const tw = 0.65 + 0.35 * Math.sin(time * 14 + d.phase);
          const topF = clamp((d.y - 18) / 36, 0, 1);
          const a = (1 - pr) * (1 - pr) * tw * topF;
          if (a <= 0.01) continue;
          if (d.isStar) {
            drawStarburst(skyCtx, d.x, d.y, d.size * (0.7 + (1 - pr) * 0.45), p.bulbWarm, a * (dark ? 0.96 : 0.88));
          } else {
            const col = d.isRuby ? p.berryHi : d.phase > 3.1 ? p.bulbIce : p.goldCore;
            const gr = d.size * 2.6;
            const sg = skyCtx.createRadialGradient(d.x, d.y, 0.2, d.x, d.y, gr);
            sg.addColorStop(0, rgba(p.goldCore, a * 0.95));
            sg.addColorStop(0.45, rgba(col, a * (dark ? 0.68 : 0.55)));
            sg.addColorStop(1, rgba(col, 0));
            skyCtx.fillStyle = sg;
            skyCtx.beginPath();
            skyCtx.arc(d.x, d.y, gr, 0, Math.PI * 2);
            skyCtx.fill();
          }
        }

        for (let i = ribbonScraps.length - 1; i >= 0; i--) {
          const rs = ribbonScraps[i]!;
          rs.age += dt;
          if (rs.age >= rs.life) {
            ribbonScraps.splice(i, 1);
            continue;
          }
          rs.vx *= Math.max(0, 1 - dt * 2.1);
          rs.vy += 42 * dt;
          rs.x += (rs.vx + Math.sin(time * 8 + rs.rot) * 14) * dt;
          rs.y += rs.vy * dt;
          rs.rot += rs.spin * dt;
          const fade = clamp(1 - Math.pow(rs.age / rs.life, 2), 0, 1);
          skyCtx.save();
          skyCtx.translate(rs.x, rs.y);
          skyCtx.rotate(rs.rot);
          skyCtx.strokeStyle = rs.isRed ? `rgba(226,42,58,${(fade * 0.92).toFixed(3)})` : `rgba(255,222,126,${(fade * 0.95).toFixed(3)})`;
          skyCtx.lineWidth = 1.75;
          skyCtx.lineCap = "round";
          skyCtx.beginPath();
          skyCtx.moveTo(-rs.len * 0.5, 0);
          skyCtx.quadraticCurveTo(0, -rs.len * 0.35, rs.len * 0.5, 0.4);
          skyCtx.stroke();
          skyCtx.restore();
        }
      },

      destroy() {
        window.removeEventListener("pointermove", onMove);
        overlay.innerHTML = "";
        lanternScratch.width = 0;
        lanternScratch.height = 0;
        staticGlass.width = 0;
        staticGlass.height = 0;
        auroraBuf.width = 0;
        auroraBuf.height = 0;
        if (filigreeCanvas) {
          filigreeCanvas.width = 0;
          filigreeCanvas.height = 0;
          filigreeCanvas = null;
        }
      },
    };
  },
};

export default christmasScene;
