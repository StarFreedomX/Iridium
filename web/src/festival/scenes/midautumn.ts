import lotusLanternRaw from "../assets/midautumn/lotus-lantern.svg?raw";
import rabbitOsmanthusRaw from "../assets/midautumn/rabbit-osmanthus.svg?raw";
import { clamp, ditherAlphaBand, isMotionPaused, measureDraftRight, mulberry, rgba, scopeSvgIds } from "../runtime";
import type { FestivalInstance, FestivalMountContext, FestivalSceneDef, RGB } from "../types";

type Palette = {
  skyPocket: RGB;
  skyPocketSoft: RGB;
  moonCore: RGB;
  moonEdge: RGB;
  moonHalo: RGB;
  cloudInk: RGB;
  cloudSilver: RGB;
  cloudGold: RGB;
  gold: RGB;
  goldBright: RGB;
  goldDeep: RGB;
  filigree: RGB;
  filigreeStar: RGB;
  rimSheen: RGB;
  meteor: RGB;
  lotusOuter: RGB;
  lotusGlow: RGB;
};

const PAL: { light: Palette; dark: Palette } = {
  light: {
    skyPocket: [58, 76, 114],
    skyPocketSoft: [108, 128, 162],
    moonCore: [255, 253, 242],
    moonEdge: [248, 224, 158],
    moonHalo: [244, 212, 136],
    cloudInk: [76, 94, 132],
    cloudSilver: [238, 242, 248],
    cloudGold: [246, 214, 140],
    gold: [212, 146, 36],
    goldBright: [244, 192, 74],
    goldDeep: [168, 98, 22],
    filigree: [98, 108, 132],
    filigreeStar: [208, 144, 34],
    rimSheen: [228, 174, 68],
    meteor: [186, 136, 46],
    lotusOuter: [238, 198, 206],
    lotusGlow: [250, 198, 94],
  },
  dark: {
    skyPocket: [36, 52, 92],
    skyPocketSoft: [64, 86, 136],
    moonCore: [255, 253, 240],
    moonEdge: [248, 226, 168],
    moonHalo: [248, 222, 150],
    cloudInk: [72, 94, 142],
    cloudSilver: [176, 198, 236],
    cloudGold: [252, 226, 158],
    gold: [248, 200, 96],
    goldBright: [255, 234, 156],
    goldDeep: [214, 148, 52],
    filigree: [186, 202, 234],
    filigreeStar: [255, 230, 142],
    rimSheen: [252, 226, 148],
    meteor: [255, 244, 204],
    lotusOuter: [242, 202, 214],
    lotusGlow: [255, 214, 116],
  },
};

const PAD_X = 24;
const ROOF_Y = 168;
const SKY_H = 220;

function createOsmanthusSprite(p: Palette, dark: boolean, variant: 0 | 1 | 2): HTMLCanvasElement {
  const sz = 32;
  const c = document.createElement("canvas");
  c.width = sz;
  c.height = sz;
  const g = c.getContext("2d");
  if (!g) return c;
  const m = sz / 2;
  if (variant === 0) {
    g.save();
    g.translate(m, m);
    for (let i = 0; i < 4; i++) {
      g.save();
      g.rotate((i * Math.PI) / 2 + 0.38);
      const pg = g.createRadialGradient(0, -4.5, 0.4, 0, -4.8, 6.2);
      pg.addColorStop(0, rgba(p.goldBright, 0.98));
      pg.addColorStop(0.62, rgba(p.gold, 0.94));
      pg.addColorStop(1, rgba(p.goldDeep, 0.55));
      g.fillStyle = pg;
      g.beginPath();
      g.ellipse(0, -5.0, 3.0, 4.4, 0, 0, Math.PI * 2);
      g.fill();
      g.restore();
    }
    g.fillStyle = rgba(p.moonCore, 0.94);
    g.beginPath();
    g.arc(0, 0, 1.5, 0, Math.PI * 2);
    g.fill();
    g.restore();
  } else if (variant === 1) {
    g.save();
    g.translate(m, m);
    const pg = g.createRadialGradient(0, 0, 0.5, 0, 0, 6.5);
    pg.addColorStop(0, rgba(p.goldBright, 0.98));
    pg.addColorStop(0.65, rgba(p.gold, 0.9));
    pg.addColorStop(1, rgba(p.goldDeep, 0));
    g.fillStyle = pg;
    g.beginPath();
    g.ellipse(0, 0, 3.5, 5.4, 0.3, 0, Math.PI * 2);
    g.fill();
    g.restore();
  } else {
    const rg = g.createRadialGradient(m, m, 0.5, m, m, 10.5);
    rg.addColorStop(0, rgba(p.moonCore, 0.98));
    rg.addColorStop(0.32, rgba(p.goldBright, dark ? 0.78 : 0.62));
    rg.addColorStop(1, rgba(p.gold, 0));
    g.fillStyle = rg;
    g.fillRect(0, 0, sz, sz);
  }
  return c;
}

function createSilkRibbonSprite(p: Palette, dark: boolean, nearLeft: boolean): HTMLCanvasElement {
  // Logical 128 x 24 at 2x -> 256 x 48
  const c = document.createElement("canvas");
  c.width = 256;
  c.height = 48;
  const g = c.getContext("2d");
  if (!g) return c;
  g.scale(2, 2);
  g.translate(64, 14);
  const half = 60;
  const thick = 6;

  const grad = g.createLinearGradient(-half, 0, half, 0);
  grad.addColorStop(0, rgba(p.cloudInk, 0));
  grad.addColorStop(0.24, rgba(nearLeft ? p.cloudGold : p.cloudInk, dark ? 0.42 : 0.34));
  grad.addColorStop(0.52, rgba(p.cloudInk, dark ? 0.56 : 0.44));
  grad.addColorStop(0.78, rgba(!nearLeft ? p.cloudGold : p.cloudInk, dark ? 0.4 : 0.32));
  grad.addColorStop(1, rgba(p.cloudInk, 0));
  g.fillStyle = grad;
  g.beginPath();
  g.moveTo(-half, 0);
  g.bezierCurveTo(-half * 0.55, -thick * 1.15, -half * 0.08, -thick * 0.35, half * 0.25, -thick * 0.88);
  g.bezierCurveTo(half * 0.62, -thick * 1.05, half * 0.85, -thick * 0.25, half, 0);
  g.bezierCurveTo(half * 0.68, thick * 0.55, half * 0.18, thick * 0.22, -half * 0.2, thick * 0.62);
  g.bezierCurveTo(-half * 0.58, thick * 0.68, -half * 0.84, thick * 0.2, -half, 0);
  g.closePath();
  g.fill();

  const edgeGrad = g.createLinearGradient(-half * 0.85, 0, half * 0.85, 0);
  edgeGrad.addColorStop(0, rgba(p.cloudGold, 0));
  edgeGrad.addColorStop(0.45, rgba(p.cloudGold, dark ? 0.52 : 0.48));
  edgeGrad.addColorStop(0.75, rgba(p.cloudSilver, dark ? 0.36 : 0.38));
  edgeGrad.addColorStop(1, rgba(p.cloudSilver, 0));
  g.strokeStyle = edgeGrad;
  g.lineWidth = 0.9;
  g.beginPath();
  g.moveTo(-half * 0.82, -thick * 0.08);
  g.bezierCurveTo(-half * 0.42, -thick * 0.92, -half * 0.05, -thick * 0.26, half * 0.26, -thick * 0.72);
  g.bezierCurveTo(half * 0.56, -thick * 0.82, half * 0.76, -thick * 0.2, half * 0.86, -thick * 0.04);
  g.stroke();
  return c;
}

function createLotusPoolSprite(p: Palette, dark: boolean): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = 96;
  c.height = 40;
  const g = c.getContext("2d");
  if (!g) return c;
  g.translate(48, 20);
  g.scale(1, 0.34);
  const pool = g.createRadialGradient(0, -4, 2, 0, 0, 42);
  pool.addColorStop(0, rgba(p.lotusGlow, dark ? 0.36 : 0.22));
  pool.addColorStop(0.52, rgba(p.lotusOuter, dark ? 0.14 : 0.08));
  pool.addColorStop(1, rgba(p.lotusOuter, 0));
  g.fillStyle = pool;
  g.beginPath();
  g.arc(0, 0, 42, 0, Math.PI * 2);
  g.fill();
  return c;
}

function createRadialSprite(col: RGB, alpha: number, sz = 128): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = sz;
  c.height = sz;
  const g = c.getContext("2d");
  if (!g) return c;
  const r = sz * 0.5;
  const rg = g.createRadialGradient(r, r, r * 0.03, r, r, r);
  rg.addColorStop(0, rgba(col, alpha));
  rg.addColorStop(1, rgba(col, 0));
  g.fillStyle = rg;
  g.fillRect(0, 0, sz, sz);
  return c;
}

function createFiligreeCanvas(w: number, h: number, dpr: number, p: Palette, dark: boolean): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = Math.max(1, Math.round(w * dpr));
  c.height = Math.max(1, Math.round(h * dpr));
  const g = c.getContext("2d");
  if (!g) return c;
  g.scale(dpr, dpr);
  const rnd = mulberry(8152026);

  g.strokeStyle = rgba(p.filigree, dark ? 0.22 : 0.16);
  g.lineWidth = 0.7;
  g.setLineDash([2.5, 4]);
  g.beginPath();
  g.ellipse(w * 0.54, h * 2.2, w * 0.44, h * 2.0, 0, Math.PI * 1.15, Math.PI * 1.85);
  g.stroke();
  g.setLineDash([]);

  const stars: { x: number; y: number; r: number; bright: boolean }[] = [];
  const cols = Math.max(9, Math.floor(w / 46));
  for (let i = 0; i < cols; i++) {
    const sx = 32 + ((w - 64) * (i + 0.18 + rnd() * 0.64)) / cols;
    const sy = 9 + rnd() * Math.max(12, h - 18);
    stars.push({ x: sx, y: sy, r: 1.05 + rnd() * 1.3, bright: rnd() > 0.42 });
  }
  g.lineWidth = 0.85;
  for (let i = 0; i < stars.length - 1; i++) {
    const a = stars[i]!;
    const b = stars[i + 1]!;
    if (Math.hypot(b.x - a.x, b.y - a.y) < 108) {
      const lg = g.createLinearGradient(a.x, a.y, b.x, b.y);
      lg.addColorStop(0, rgba(p.filigree, dark ? 0.42 : 0.28));
      lg.addColorStop(0.5, rgba(p.filigreeStar, dark ? 0.72 : 0.46));
      lg.addColorStop(1, rgba(p.filigree, dark ? 0.42 : 0.28));
      g.strokeStyle = lg;
      g.beginPath();
      g.moveTo(a.x, a.y);
      g.lineTo(b.x, b.y);
      g.stroke();
    }
  }
  g.strokeStyle = rgba(p.filigree, dark ? 0.34 : 0.24);
  g.lineWidth = 0.85;
  for (let i = 0; i < Math.floor(w / 108); i++) {
    const cx = 66 + i * 106 + (rnd() - 0.5) * 20;
    const cy = h * (0.34 + rnd() * 0.34);
    const rad = 5.2 + rnd() * 3.5;
    g.beginPath();
    g.arc(cx, cy, rad, Math.PI * 0.85, Math.PI * 2.15);
    g.arc(cx + rad * 1.48, cy + 1.2, rad * 0.68, Math.PI * 1.1, Math.PI * 2.45);
    g.stroke();
  }
  for (const s of stars) {
    if (s.bright) {
      g.strokeStyle = rgba(p.filigreeStar, dark ? 0.62 : 0.42);
      g.lineWidth = 0.85;
      g.beginPath();
      g.moveTo(s.x - 5.2, s.y);
      g.lineTo(s.x + 5.2, s.y);
      g.moveTo(s.x, s.y - 5.2);
      g.lineTo(s.x, s.y + 5.2);
      g.stroke();
    }
    g.fillStyle = rgba(s.bright ? p.filigreeStar : p.filigree, dark ? 0.84 : 0.62);
    g.beginPath();
    g.arc(s.x, s.y, s.r, 0, Math.PI * 2);
    g.fill();
  }
  return c;
}

type Ribbon = { rx: number; ry: number; len: number; thick: number; phase: number; speed: number; ox: number; oy: number; fade: number; side: number; front: boolean };
type Petal = { x: number; y: number; vx: number; vy: number; rot: number; spin: number; tilt: number; tiltSpd: number; size: number; kind: 0 | 1 | 2; phase: number; alpha: number };
type RimItem = { u: number; yOff: number; size: number; rot: number; kind: 0 | 1; displaced: number; alpha: number };
type Puff = { x: number; y: number; vx: number; vy: number; rot: number; spin: number; size: number; kind: 0 | 1 | 2; age: number; life: number; gale?: boolean };
type MoonTide = { age: number; life: number; motes: { u: number; y: number; r: number; phase: number; gold: boolean }[] };
type WindArc = { age: number; life: number; y0: number; y1: number; bend: number; wave: number };
type Meteor = { x: number; y: number; vx: number; vy: number; age: number; life: number; len: number };
type LotusRipple = { age: number; life: number };

const midAutumnScene: FestivalSceneDef = {
  id: "midautumn",
  sendEmblem() {
    return '<span class="fx-ma-moon"></span>';
  },

  mount(ctx: FestivalMountContext): FestivalInstance {
    const { host, skyCanvas, glassCanvas, clip, overlay, scope, getDark, getQuiet } = ctx;
    const skyCtx = skyCanvas.getContext("2d")!;
    const glassCtx = glassCanvas.getContext("2d")!;

    // 1) Translucent Porcelain Lotus River Lantern on top-left rim (overlay, pointer-events: none)
    const lotusEl = document.createElement("div");
    lotusEl.className = "fx-ma-lotus";
    lotusEl.setAttribute("aria-hidden", "true");
    lotusEl.innerHTML = scopeSvgIds(lotusLanternRaw, `${scope}-lt`);
    overlay.append(lotusEl);
    const lotusFlame = lotusEl.querySelector<SVGGElement>(".lotus-flame");
    let flameTick = 0;
    let lastFlameTf = "";

    // 2) Clipped Song-painting Jade Rabbit & Golden Osmanthus vignette (zero inline CSS vars)
    const rabbitStage = document.createElement("div");
    rabbitStage.className = "fx-ma-rabbit";
    rabbitStage.setAttribute("aria-hidden", "true");
    rabbitStage.innerHTML = scopeSvgIds(rabbitOsmanthusRaw, `${scope}-rb`);
    clip.append(rabbitStage);

    let dark = getDark();
    let skyDpr = 1;
    let glassDpr = 1;
    let w = 0;
    let h = 48;
    let skyW = 0;
    let time = 0;
    let coverAlpha = 1;
    let lotusEchoTimer = -1;
    let moonPulse = 0;
    let breeze = 0;
    let nextMeteor = 9 + Math.random() * 10;
    let lastRabbitOp = "";
    let lanternScratchDirty = true;

    const ptr = { x: -999, y: -999, vx: 0, vy: 0, insideBox: false, insideStage: false, lanternAlpha: 0, moonReveal: 0, moveTimer: 0 };
    const lotus = { rock: 0, rockV: 0, glow: 0, settled: true };

    const ribbons: Ribbon[] = [
      { rx: 118, ry: 17, len: 108, thick: 5.2, phase: 0.4, speed: 0.22, ox: 0, oy: 0, fade: 1, side: -1, front: true },
      { rx: 86, ry: 29, len: 122, thick: 6.0, phase: 2.1, speed: 0.18, ox: 0, oy: 0, fade: 1, side: -1, front: true },
      { rx: 66, ry: 13, len: 88, thick: 4.5, phase: 3.7, speed: 0.25, ox: 0, oy: 0, fade: 1, side: 1, front: false },
      { rx: 132, ry: 37, len: 114, thick: 4.8, phase: 4.9, speed: 0.16, ox: 0, oy: 0, fade: 1, side: -1, front: true },
      { rx: 72, ry: 40, len: 92, thick: 4.4, phase: 1.3, speed: 0.2, ox: 0, oy: 0, fade: 1, side: 1, front: true },
    ];
    const petals: Petal[] = [];
    const rimItems: RimItem[] = [];
    const puffs: Puff[] = [];
    const moonTides: MoonTide[] = [];
    const windArcs: WindArc[] = [];
    const meteors: Meteor[] = [];
    const lotusRipples: LotusRipple[] = [];

    // Pre-baked offscreen buffers
    const staticGlass = document.createElement("canvas");
    const lanternScratch = document.createElement("canvas");
    const lanternCtx = lanternScratch.getContext("2d")!;
    let filigreeCanvas: HTMLCanvasElement | null = null;
    let sprites: [HTMLCanvasElement, HTMLCanvasElement, HTMLCanvasElement] = buildOsmanthusSprites(dark ? PAL.dark : PAL.light, dark);
    let ribbonSpriteL = createSilkRibbonSprite(dark ? PAL.dark : PAL.light, dark, true);
    let ribbonSpriteR = createSilkRibbonSprite(dark ? PAL.dark : PAL.light, dark, false);
    let lotusPoolSprite = createLotusPoolSprite(dark ? PAL.dark : PAL.light, dark);
    let moonBoostSprite = createRadialSprite((dark ? PAL.dark : PAL.light).moonHalo, dark ? 0.24 : 0.22, 160);
    let hoverGlowSprite = createRadialSprite((dark ? PAL.dark : PAL.light).goldBright, dark ? 0.16 : 0.12, 128);

    function buildOsmanthusSprites(p: Palette, isDark: boolean): [HTMLCanvasElement, HTMLCanvasElement, HTMLCanvasElement] {
      return [
        createOsmanthusSprite(p, isDark, 0),
        createOsmanthusSprite(p, isDark, 1),
        createOsmanthusSprite(p, isDark, 2),
      ];
    }

    function rebuildSprites() {
      const p = dark ? PAL.dark : PAL.light;
      sprites = buildOsmanthusSprites(p, dark);
      ribbonSpriteL = createSilkRibbonSprite(p, dark, true);
      ribbonSpriteR = createSilkRibbonSprite(p, dark, false);
      lotusPoolSprite = createLotusPoolSprite(p, dark);
      moonBoostSprite = createRadialSprite(p.moonHalo, dark ? 0.24 : 0.22, 160);
      hoverGlowSprite = createRadialSprite(p.goldBright, dark ? 0.16 : 0.12, 128);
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

      const moonX = w - 92;
      const moonY = Math.min(25, h * 0.48);
      const pocket = sctx.createRadialGradient(moonX + 10, moonY - 2, 12, moonX - 18, moonY + 4, 215);
      pocket.addColorStop(0, rgba(p.skyPocket, dark ? 0.44 : 0.24));
      pocket.addColorStop(0.45, rgba(p.skyPocketSoft, dark ? 0.22 : 0.12));
      pocket.addColorStop(1, rgba(p.skyPocketSoft, 0));
      sctx.fillStyle = pocket;
      sctx.fillRect(0, 0, w, h);

      const btnMoonX = w - 24;
      const btnMoonY = h * 0.5;
      const lunarAura = sctx.createRadialGradient(btnMoonX, btnMoonY, 10, btnMoonX, btnMoonY, 76);
      lunarAura.addColorStop(0, rgba(p.moonCore, dark ? 0.34 : 0.28));
      lunarAura.addColorStop(0.45, rgba(p.moonEdge, dark ? 0.16 : 0.14));
      lunarAura.addColorStop(1, rgba(p.moonEdge, 0));
      sctx.fillStyle = lunarAura;
      sctx.fillRect(btnMoonX - 80, 0, 120, h);

      ditherAlphaBand(sctx, Math.floor(Math.max(0, w - 330) * glassDpr), cw, ch);
      filigreeCanvas = createFiligreeCanvas(w, h, glassDpr, p, dark);
      lanternScratchDirty = true;
    }

    let draftRight = 0;

    function fitRabbit() {
      if (w < 10) return;
      draftRight = measureDraftRight(host);
      lanternScratchDirty = true;
      if (draftRight <= 0) {
        coverAlpha = 1;
        return;
      }
      const rabLeft = w - 140;
      coverAlpha = clamp((rabLeft - draftRight) / 36, 0, 1);
    }

    function updateRabbitDom() {
      const rmoon = clamp(ptr.moonReveal + moonPulse * 0.65, 0, 1);
      const op = ((0.84 + rmoon * 0.16) * coverAlpha).toFixed(3);
      if (op !== lastRabbitOp) {
        rabbitStage.style.opacity = op;
        lastRabbitOp = op;
      }
    }

    function spawnMeteor(xStart?: number) {
      meteors.push({
        x: xStart ?? PAD_X + w * (0.16 + Math.random() * 0.46),
        y: ROOF_Y - 88 + Math.random() * 26,
        vx: 195 + Math.random() * 75,
        vy: 54 + Math.random() * 24,
        age: 0,
        life: 0.78,
        len: 66 + Math.random() * 26,
      });
    }

    let lastPx = -999;
    let lastPy = -999;
    const onMove = (e: PointerEvent) => {
      if (isMotionPaused(host)) return;
      const br = host.getBoundingClientRect();
      const nx = e.clientX - br.left;
      const ny = e.clientY - br.top;
      const inStage = nx >= -28 && nx <= br.width + 28 && ny >= -100 && ny <= br.height + 16;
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

      if (ny > -28 && ny < 14 && Math.abs(nx - 54) < 28 && Math.abs(ptr.vx) > 10) {
        lotus.rockV = clamp(lotus.rockV + ptr.vx * 0.012, -1.8, 1.8);
        lotus.glow = Math.min(1, lotus.glow + 0.35);
        lotus.settled = false;
        if (lotusRipples.length < 3) lotusRipples.push({ age: 0, life: 1.0 });
      }
      if (ny > -16 && ny < 12 && nx > 10 && nx < br.width - 10) {
        const u = nx / Math.max(1, br.width);
        for (const item of rimItems) {
          if (Math.abs(item.u - u) < 0.055 && item.displaced < 0.4) {
            item.displaced = 1;
            if (puffs.length < 28) {
              puffs.push({
                x: PAD_X + nx,
                y: ROOF_Y - 2,
                vx: ptr.vx * 0.24 + (Math.random() - 0.5) * 24,
                vy: -24 - Math.random() * 24,
                rot: item.rot,
                spin: (Math.random() - 0.5) * 6,
                size: item.size * 1.12,
                kind: item.kind,
                age: 0,
                life: 0.72 + Math.random() * 0.36,
              });
            }
          }
        }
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
        fitRabbit();

        if (!petals.length) {
          const rnd = mulberry(815);
          for (let i = 0; i < 28; i++) {
            const kind: 0 | 1 | 2 = i % 5 === 0 ? 2 : i % 2 === 0 ? 0 : 1;
            petals.push({
              x: PAD_X + rnd() * w,
              y: 40 + rnd() * (ROOF_Y - 42),
              vx: -8 - rnd() * 11,
              vy: kind === 2 ? -4 - rnd() * 5 : 10 + rnd() * 15,
              rot: rnd() * Math.PI * 2,
              spin: (rnd() - 0.5) * 2.2,
              tilt: rnd() * Math.PI * 2,
              tiltSpd: 1.5 + rnd() * 2.4,
              size: kind === 0 ? 8.5 + rnd() * 4.2 : kind === 1 ? 6.5 + rnd() * 3.5 : 7.5 + rnd() * 5,
              kind,
              phase: rnd() * Math.PI * 2,
              alpha: 0.58 + rnd() * 0.4,
            });
          }
        }
        if (!rimItems.length) {
          const rnd = mulberry(8159);
          for (let i = 0; i < 24; i++) {
            const u = 0.05 + (i / 23) * 0.9 + (rnd() - 0.5) * 0.024;
            rimItems.push({
              u: clamp(u, 0.04, 0.96),
              yOff: (rnd() - 0.5) * 2.2,
              size: 7.0 + rnd() * 3.8,
              rot: rnd() * Math.PI * 2,
              kind: rnd() > 0.34 ? 0 : 1,
              displaced: 0,
              alpha: 0.65 + rnd() * 0.32,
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
        fitRabbit();
        if (!isMotionPaused(host)) breeze = Math.min(1, breeze + 0.38);
      },

      onBurst() {
        if (isMotionPaused(host)) return;
        const motes: { u: number; y: number; r: number; phase: number; gold: boolean }[] = [];
        for (let i = 0; i < 12; i++) {
          motes.push({
            u: 0.08 + Math.random() * 0.86,
            y: 7 + Math.random() * Math.max(12, h - 14),
            r: 0.9 + Math.random() * 1.4,
            phase: Math.random() * Math.PI * 2,
            gold: i % 3 === 0,
          });
        }
        moonTides.push({ age: 0, life: 1.18, motes });
        moonPulse = 1.0;
        lotus.glow = 1.0;
        lotus.rockV += 2.1;
        lotus.settled = false;
        lotusRipples.push({ age: 0, life: 1.2 });
        lotusEchoTimer = 0.24;
        windArcs.push(
          { age: 0, life: 1.08, y0: ROOF_Y - 94, y1: ROOF_Y - 26, bend: -20, wave: 9 },
          { age: 0, life: 1.22, y0: ROOF_Y - 62, y1: ROOF_Y - 12, bend: -12, wave: 7 },
        );
        for (let i = 0; i < 18; i++) {
          const frac = i / 17;
          const kind: 0 | 1 | 2 = i % 4 === 0 ? 2 : i % 2 === 0 ? 0 : 1;
          puffs.push({
            x: PAD_X + w * (0.2 + frac * 0.86) + (Math.random() - 0.5) * 24,
            y: ROOF_Y - 102 + Math.random() * 78,
            vx: -(74 + Math.random() * 58),
            vy: 16 + Math.random() * 24,
            rot: Math.random() * Math.PI * 2,
            spin: (Math.random() - 0.5) * 4.2,
            size: i % 4 === 0 ? 10.5 + Math.random() * 3.8 : 7.5 + Math.random() * 3.8,
            kind,
            age: 0,
            life: 1.05 + Math.random() * 0.55,
            gale: true,
          });
        }
        breeze = Math.min(1.45, breeze + 0.95);
      },

      isInteractive() {
        const target = ptr.insideBox ? 1 : 0;
        const lanternTransitioning = Math.abs(target - ptr.lanternAlpha) > 0.015;
        return (
          ptr.moveTimer > 0 ||
          lanternTransitioning ||
          moonTides.length > 0 ||
          windArcs.length > 0 ||
          puffs.length > 0 ||
          meteors.length > 0 ||
          lotusRipples.length > 0 ||
          moonPulse > 0.02 ||
          breeze > 0.02 ||
          !lotus.settled
        );
      },

      resetMotion() {
        moonTides.length = 0;
        windArcs.length = 0;
        puffs.length = 0;
        meteors.length = 0;
        lotusRipples.length = 0;
        lotusEchoTimer = -1;
        moonPulse = 0;
        breeze = 0;
        ptr.insideBox = false;
        ptr.insideStage = false;
        ptr.lanternAlpha = 0;
        ptr.moonReveal = 0;
        ptr.moveTimer = 0;
        lotus.rock = 0;
        lotus.rockV = 0;
        lotus.glow = 0;
        lotus.settled = true;
        lotusEl.style.transform = "";
        if (lotusFlame) lotusFlame.removeAttribute("transform");
        lastFlameTf = "";
        for (const rb of ribbons) {
          rb.ox = 0;
          rb.oy = 0;
          rb.fade = 1;
        }
        for (const item of rimItems) item.displaced = 0;
        updateRabbitDom();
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
        breeze = Math.max(0, breeze - dt * 0.85);

        const moonX = w - 92;
        const moonY = Math.min(25, h * 0.48);
        const distMoon = ptr.insideStage && !paused ? Math.hypot(ptr.x - moonX, ptr.y - moonY) : 999;
        const targetMoon = distMoon < 135 ? clamp(1 - distMoon / 135, 0, 1) : 0;
        ptr.moonReveal += (targetMoon - ptr.moonReveal) * Math.min(1, dt * 6);
        if (Math.abs(targetMoon - ptr.moonReveal) < 0.002) ptr.moonReveal = targetMoon;

        const prevLantern = ptr.lanternAlpha;
        const targetLantern = ptr.insideBox && !paused ? 1 : 0;
        ptr.lanternAlpha += (targetLantern - ptr.lanternAlpha) * Math.min(1, dt * 7);
        if (Math.abs(targetLantern - ptr.lanternAlpha) < 0.002) ptr.lanternAlpha = targetLantern;
        if (Math.abs(ptr.lanternAlpha - prevLantern) > 0.001) lanternScratchDirty = true;

        if (!paused && !getQuiet()) {
          nextMeteor -= dt;
          if (nextMeteor <= 0) {
            spawnMeteor();
            nextMeteor = 16 + Math.random() * 14;
          }
        }

        // === 1. GLASS LAYER ===
        glassCtx.clearRect(0, 0, w, h);
        glassCtx.drawImage(staticGlass, 0, 0, w, h);

        if (ptr.moonReveal > 0.02) {
          glassCtx.globalAlpha = ptr.moonReveal;
          glassCtx.drawImage(moonBoostSprite, moonX - 155, moonY - 155, 310, 310);
          glassCtx.globalAlpha = 1;
        }

        const blitRibbon = (rb: Ribbon, baseX: number, baseY: number, alpha: number) => {
          if (alpha <= 0.01) return;
          const spr = moonX < baseX ? ribbonSpriteL : ribbonSpriteR;
          const rw = rb.len * (128 / 120);
          const rh = rb.thick * 4;
          glassCtx.globalAlpha = clamp(alpha, 0, 1);
          glassCtx.drawImage(spr, baseX - rw * 0.5, baseY - rh * 0.58, rw, rh);
        };

        for (const rb of ribbons) {
          const drift = Math.sin(time * rb.speed + rb.phase) * 10;
          const baseX = w - rb.rx + drift;
          const baseY = rb.ry + Math.cos(time * rb.speed * 0.75 + rb.phase) * 1.8;
          let tx = 0;
          let ty = 0;
          let tf = 1;
          if (ptr.insideStage && !paused) {
            const dx = baseX - ptr.x;
            const dy = baseY - ptr.y;
            const d = Math.hypot(dx, dy);
            if (d < 120) {
              const push = Math.pow(1 - d / 120, 1.35);
              tx = rb.side * push * 58 + (dx / Math.max(12, d)) * push * 22;
              ty = (dy / Math.max(12, d)) * push * 14;
              tf = 1 - push * 0.76;
            }
          }
          if (!paused) {
            rb.ox += (tx - rb.ox) * Math.min(1, dt * 6);
            rb.oy += (ty - rb.oy) * Math.min(1, dt * 6);
            rb.fade += (tf - rb.fade) * Math.min(1, dt * 6);
          }
          if (!rb.front) blitRibbon(rb, baseX + rb.ox, baseY + rb.oy, rb.fade * 0.85);
        }

        for (const rb of ribbons) {
          if (!rb.front) continue;
          const drift = Math.sin(time * rb.speed + rb.phase) * 12;
          const baseX = w - rb.rx + drift;
          const baseY = rb.ry + Math.cos(time * rb.speed * 0.75 + rb.phase) * 2.0;
          blitRibbon(rb, baseX + rb.ox, baseY + rb.oy, rb.fade * (dark ? 0.56 : 0.44));
        }
        glassCtx.globalAlpha = 1;

        if (filigreeCanvas && ptr.lanternAlpha > 0.01) {
          if (lanternScratchDirty) {
            lanternCtx.setTransform(1, 0, 0, 1, 0, 0);
            lanternCtx.clearRect(0, 0, lanternScratch.width, lanternScratch.height);
            lanternCtx.drawImage(filigreeCanvas, 0, 0);
            lanternCtx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);
            lanternCtx.globalCompositeOperation = "destination-in";
            const lg = lanternCtx.createRadialGradient(ptr.x, ptr.y, 8, ptr.x, ptr.y, 148);
            lg.addColorStop(0, `rgba(0,0,0,${ptr.lanternAlpha.toFixed(3)})`);
            lg.addColorStop(0.58, `rgba(0,0,0,${(ptr.lanternAlpha * 0.58).toFixed(3)})`);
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
          glassCtx.drawImage(hoverGlowSprite, ptr.x - 108, ptr.y - 108, 216, 216);
          glassCtx.globalAlpha = 1;
        }

        const sheenX = ptr.insideStage ? clamp(ptr.x, 30, w - 30) : moonX;
        const sheen = glassCtx.createLinearGradient(sheenX - 180, 0, sheenX + 180, 0);
        sheen.addColorStop(0, rgba(p.rimSheen, 0));
        sheen.addColorStop(0.5, rgba(p.rimSheen, (dark ? 0.48 : 0.42) + ptr.moonReveal * 0.22));
        sheen.addColorStop(1, rgba(p.rimSheen, 0));
        glassCtx.fillStyle = sheen;
        glassCtx.fillRect(0, 0, w, 1.5);

        moonPulse = Math.max(0, moonPulse - dt * 1.15);
        updateRabbitDom();
        if (moonPulse > 0.01) {
          glassCtx.globalAlpha = moonPulse;
          glassCtx.drawImage(moonBoostSprite, w - 24 - 130, h * 0.5 - 130, 260, 260);
          glassCtx.globalAlpha = 1;
        }

        for (let i = moonTides.length - 1; i >= 0; i--) {
          const td = moonTides[i]!;
          td.age += dt;
          if (td.age >= td.life) {
            moonTides.splice(i, 1);
            continue;
          }
          const prog = td.age / td.life;
          const ease = 1 - Math.pow(1 - prog, 2.25);
          const frontX = w - 18 - ease * (w + 90);
          const env = Math.sin(clamp(prog, 0, 1) * Math.PI);
          const bandW = 104;
          const tg = glassCtx.createLinearGradient(frontX - 18, 0, frontX + bandW, 0);
          tg.addColorStop(0, rgba(p.moonCore, 0));
          tg.addColorStop(0.18, rgba(p.moonCore, env * (dark ? 0.46 : 0.36)));
          tg.addColorStop(0.45, rgba(p.moonHalo, env * (dark ? 0.26 : 0.2)));
          tg.addColorStop(1, rgba(p.moonHalo, 0));
          glassCtx.fillStyle = tg;
          glassCtx.fillRect(Math.max(0, frontX - 24), 0, bandW + 44, h);

          glassCtx.strokeStyle = rgba(p.moonCore, env * (dark ? 0.82 : 0.62));
          glassCtx.lineWidth = 1.65;
          glassCtx.beginPath();
          glassCtx.moveTo(frontX + 12, 1);
          glassCtx.quadraticCurveTo(frontX - 10, h * 0.5, frontX + 12, h - 1);
          glassCtx.stroke();

          for (const mt of td.motes) {
            const mx = mt.u * w;
            const distBehind = mx - frontX;
            if (distBehind > -8 && distBehind < 120) {
              const ma = Math.sin(clamp((distBehind + 8) / 128, 0, 1) * Math.PI) * env * (0.65 + 0.35 * Math.sin(time * 9 + mt.phase));
              glassCtx.fillStyle = rgba(mt.gold ? p.goldBright : p.moonCore, ma * (dark ? 0.92 : 0.78));
              glassCtx.beginPath();
              glassCtx.arc(mx, mt.y, mt.r, 0, Math.PI * 2);
              glassCtx.fill();
            }
          }
        }

        // === 2. EXTERIOR SKY STAGE ===
        skyCtx.clearRect(0, 0, skyW, SKY_H);

        for (let i = meteors.length - 1; i >= 0; i--) {
          const m = meteors[i]!;
          m.age += dt;
          if (m.age >= m.life) {
            meteors.splice(i, 1);
            continue;
          }
          m.x += m.vx * dt;
          m.y += m.vy * dt;
          const a = Math.sin((m.age / m.life) * Math.PI);
          const spd = Math.hypot(m.vx, m.vy);
          const tx = m.x - (m.vx / spd) * m.len;
          const ty = m.y - (m.vy / spd) * m.len;
          const mg = skyCtx.createLinearGradient(tx, ty, m.x, m.y);
          mg.addColorStop(0, rgba(p.meteor, 0));
          mg.addColorStop(0.65, rgba(p.meteor, a * (dark ? 0.56 : 0.48)));
          mg.addColorStop(1, rgba(p.moonCore, a * (dark ? 0.98 : 0.92)));
          skyCtx.strokeStyle = mg;
          skyCtx.lineWidth = 1.8;
          skyCtx.lineCap = "round";
          skyCtx.beginPath();
          skyCtx.moveTo(tx, ty);
          skyCtx.lineTo(m.x, m.y);
          skyCtx.stroke();
          skyCtx.globalAlpha = a;
          skyCtx.drawImage(sprites[2], m.x - 10, m.y - 10, 20, 20);
          skyCtx.globalAlpha = 1;
        }

        for (const pt of petals) {
          if (!paused) {
            const sway = Math.sin(time * 1.4 + pt.phase) * 14;
            pt.x += (pt.vx - breeze * 28 + sway * 0.4) * dt;
            pt.y += pt.vy * dt;
            pt.rot += pt.spin * dt;
            pt.tilt += pt.tiltSpd * dt;
            if (pt.kind === 2) {
              if (pt.y < 28) {
                pt.y = ROOF_Y + 4;
                pt.x = PAD_X + Math.random() * w;
              }
            } else if (pt.y > ROOF_Y + 5) {
              pt.y = 26 + Math.random() * 18;
              pt.x = PAD_X + Math.random() * (w + 40);
            }
            if (pt.x < PAD_X - 18) pt.x = PAD_X + w + 14;
            if (pt.x > PAD_X + w + 24) pt.x = PAD_X - 12;
          }
          const topFade = clamp((pt.y - 22) / 36, 0, 1);
          const rimFade = pt.kind === 2 ? clamp((ROOF_Y - pt.y) / 14, 0, 1) : 1;
          const twinkle = pt.kind === 2 ? 0.58 + 0.42 * Math.sin(time * 3.1 + pt.phase) : 1;
          skyCtx.save();
          skyCtx.globalAlpha = pt.alpha * topFade * rimFade * twinkle * (dark ? 0.94 : 0.92);
          skyCtx.translate(pt.x, pt.y);
          skyCtx.rotate(pt.rot);
          if (pt.kind !== 2) skyCtx.scale(1, 0.48 + 0.52 * Math.abs(Math.cos(pt.tilt)));
          skyCtx.drawImage(sprites[pt.kind], -pt.size * 0.5, -pt.size * 0.5, pt.size, pt.size);
          skyCtx.restore();
        }

        for (const item of rimItems) {
          if (!paused && item.displaced > 0) item.displaced = Math.max(0, item.displaced - dt * 0.22);
          const rx = PAD_X + item.u * w;
          const ry = ROOF_Y + item.yOff - 0.5;
          const a = item.alpha * (1 - item.displaced);
          if (a <= 0.02) continue;
          skyCtx.save();
          skyCtx.globalAlpha = a * (dark ? 0.92 : 0.88);
          skyCtx.translate(rx, ry);
          skyCtx.rotate(item.rot);
          skyCtx.drawImage(sprites[item.kind], -item.size * 0.5, -item.size * 0.5, item.size, item.size);
          skyCtx.restore();
        }

        for (let i = windArcs.length - 1; i >= 0; i--) {
          const wa = windArcs[i]!;
          wa.age += dt;
          if (wa.age >= wa.life) {
            windArcs.splice(i, 1);
            continue;
          }
          const pr = wa.age / wa.life;
          const head = clamp(pr * 1.35, 0, 1);
          const tail = clamp(pr * 1.35 - 0.48, 0, 1);
          if (head <= tail + 0.01) continue;
          const env = Math.sin(clamp(pr, 0, 1) * Math.PI);
          const xStart = PAD_X + w + 6;
          const xEnd = PAD_X + 10;
          const ptAt = (t: number): [number, number] => [
            xStart + (xEnd - xStart) * t,
            wa.y0 + (wa.y1 - wa.y0) * t + Math.sin(t * Math.PI) * wa.bend + Math.sin(t * Math.PI * 2) * wa.wave,
          ];
          const [hx, hy] = ptAt(head);
          const [tx, ty] = ptAt(tail);
          const wg = skyCtx.createLinearGradient(tx, ty, hx, hy);
          wg.addColorStop(0, rgba(p.goldBright, 0));
          wg.addColorStop(0.55, rgba(p.goldBright, env * (dark ? 0.42 : 0.34)));
          wg.addColorStop(0.92, rgba(p.moonCore, env * (dark ? 0.62 : 0.48)));
          wg.addColorStop(1, rgba(p.moonCore, 0));
          skyCtx.strokeStyle = wg;
          skyCtx.lineWidth = 1.35;
          skyCtx.lineCap = "round";
          skyCtx.beginPath();
          for (let k = 0; k <= 18; k++) {
            const [px, py] = ptAt(tail + (head - tail) * (k / 18));
            if (k === 0) skyCtx.moveTo(px, py);
            else skyCtx.lineTo(px, py);
          }
          skyCtx.stroke();
        }

        for (let i = puffs.length - 1; i >= 0; i--) {
          const pf = puffs[i]!;
          pf.age += dt;
          if (pf.age >= pf.life) {
            puffs.splice(i, 1);
            continue;
          }
          if (pf.gale) {
            pf.vx *= Math.max(0, 1 - dt * 0.65);
            pf.vy += Math.sin(time * 4.5 + pf.rot) * 14 * dt;
          } else {
            pf.vy += (pf.kind === 2 ? -6 : 36) * dt;
            pf.vx *= Math.max(0, 1 - dt * 1.5);
          }
          pf.x += pf.vx * dt;
          pf.y += pf.vy * dt;
          pf.rot += pf.spin * dt;
          const prog = pf.age / pf.life;
          const fadeIn = pf.gale ? clamp(prog * 5, 0, 1) : 1;
          const topF = clamp((pf.y - 20) / 36, 0, 1);
          const rimF = pf.gale ? clamp((ROOF_Y + 6 - pf.y) / 14, 0, 1) : 1;
          skyCtx.save();
          skyCtx.globalAlpha = fadeIn * (1 - prog) * (1 - prog) * topF * rimF * (dark ? 0.94 : 0.9);
          skyCtx.translate(pf.x, pf.y);
          skyCtx.rotate(pf.rot);
          skyCtx.drawImage(sprites[pf.kind], -pf.size * 0.5, -pf.size * 0.5, pf.size, pf.size);
          skyCtx.restore();
        }
        skyCtx.globalAlpha = 1;

        // Lotus river lantern pond ripples & warm rim glow pool (zero dynamic DOM style.filter!)
        if (!paused) {
          lotus.glow = Math.max(0, lotus.glow - dt * 1.1);
          if (lotusEchoTimer >= 0) {
            lotusEchoTimer -= dt;
            if (lotusEchoTimer < 0) {
              lotusRipples.push({ age: 0, life: 1.25 });
              lotusEchoTimer = -1;
            }
          }
          for (let i = lotusRipples.length - 1; i >= 0; i--) {
            lotusRipples[i]!.age += dt;
            if (lotusRipples[i]!.age >= lotusRipples[i]!.life) lotusRipples.splice(i, 1);
          }
          if (!lotus.settled) {
            lotus.rockV += (-26 * lotus.rock - 3.6 * lotus.rockV) * dt;
            lotus.rock += lotus.rockV * dt;
            if (Math.abs(lotus.rock) < 0.002 && Math.abs(lotus.rockV) < 0.005 && lotus.glow < 0.01) {
              lotus.rock = 0;
              lotus.rockV = 0;
              lotus.settled = true;
              lotusEl.style.transform = "";
            } else {
              lotusEl.style.transform = `rotate(${((lotus.rock * 180) / Math.PI).toFixed(2)}deg)`;
            }
          }
        }
        const lotusX = PAD_X + 54;
        for (const rp of lotusRipples) {
          const prog = rp.age / rp.life;
          const rad = 14 + prog * 36;
          const a = (1 - prog) * (1 - prog) * (dark ? 0.52 : 0.38);
          skyCtx.strokeStyle = rgba(p.lotusGlow, a);
          skyCtx.lineWidth = 1.05;
          skyCtx.beginPath();
          skyCtx.ellipse(lotusX, ROOF_Y + 0.5, rad, rad * 0.16, 0, 0, Math.PI * 2);
          skyCtx.stroke();
        }
        const flicker = clamp(0.9 + 0.1 * Math.sin(time * 6.8) + lotus.glow * 0.45, 0, 1.35);
        skyCtx.globalAlpha = Math.min(1, flicker);
        skyCtx.drawImage(lotusPoolSprite, lotusX - 48, ROOF_Y - 20, 96, 40);
        skyCtx.globalAlpha = 1;
        // Gentle lotus candle flame sway (~10Hz quantized SVG transform; pauses on read-back)
        if (!paused && lotusFlame && !host.closest("[data-read-back]")) {
          flameTick += dt;
          if (flameTick >= 0.095) {
            flameTick = 0;
            const s = Math.sin((time * Math.PI * 2) / 2.6);
            const sy = (1.01 + 0.06 * s).toFixed(2);
            const rot = (0.1 + 1.7 * s).toFixed(1);
            const tf = `rotate(${rot}) scale(1,${sy})`;
            if (tf !== lastFlameTf) {
              lastFlameTf = tf;
              lotusFlame.setAttribute("transform", tf);
            }
          }
        }
      },

      destroy() {
        window.removeEventListener("pointermove", onMove);
        overlay.innerHTML = "";
        rabbitStage.remove();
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

export default midAutumnScene;
