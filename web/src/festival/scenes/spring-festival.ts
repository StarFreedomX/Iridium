import goldClouds from "../assets/spring-festival/clouds.json";
import fuEmblemRaw from "../assets/spring-festival/fu-emblem.svg?raw";
import { GLYPH_PATHS } from "../assets/spring-festival/glyphs";
import palaceLanternRaw from "../assets/spring-festival/palace-lantern.svg?raw";
import { springZodiacIndex } from "../lunar";
import { clamp, ditherAlphaBand, isMotionPaused, measureDraftRight, mulberry, rgba, scopeSvgIds } from "../runtime";
import type { FestivalInstance, FestivalMountContext, FestivalSceneDef, RGB } from "../types";

type Palette = {
  pocketDeep: RGB;
  pocketWarm: RGB;
  redDeep: RGB;
  redMain: RGB;
  redBright: RGB;
  redPaper: RGB;
  goldDeep: RGB;
  goldMid: RGB;
  goldBright: RGB;
  goldCore: RGB;
  filigree: RGB;
  filigreeRed: RGB;
  fwGold: RGB;
  fwRed: RGB;
  fwOrange: RGB;
  rimGold: RGB;
  rimRed: RGB;
};

const PAL: { light: Palette; dark: Palette } = {
  light: {
    pocketDeep: [188, 22, 26],
    pocketWarm: [232, 86, 44],
    redDeep: [154, 14, 18],
    redMain: [214, 26, 30],
    redBright: [242, 58, 42],
    redPaper: [216, 28, 34],
    goldDeep: [176, 114, 22],
    goldMid: [228, 168, 42],
    goldBright: [255, 212, 84],
    goldCore: [255, 248, 214],
    filigree: [198, 128, 28],
    filigreeRed: [198, 32, 36],
    fwGold: [226, 148, 26],
    fwRed: [224, 34, 38],
    fwOrange: [242, 108, 36],
    rimGold: [226, 158, 46],
    rimRed: [214, 36, 38],
  },
  dark: {
    pocketDeep: [132, 16, 20],
    pocketWarm: [186, 46, 30],
    redDeep: [148, 14, 18],
    redMain: [224, 30, 32],
    redBright: [255, 76, 52],
    redPaper: [236, 40, 42],
    goldDeep: [184, 120, 26],
    goldMid: [248, 194, 68],
    goldBright: [255, 228, 118],
    goldCore: [255, 252, 228],
    filigree: [248, 198, 84],
    filigreeRed: [236, 56, 52],
    fwGold: [255, 216, 94],
    fwRed: [255, 68, 62],
    fwOrange: [255, 146, 68],
    rimGold: [255, 212, 98],
    rimRed: [238, 52, 46],
  },
};

const ZODIACS = [
  { char: "鼠", branch: "子" },
  { char: "牛", branch: "丑" },
  { char: "虎", branch: "寅" },
  { char: "兔", branch: "卯" },
  { char: "龙", branch: "辰" },
  { char: "蛇", branch: "巳" },
  { char: "马", branch: "午" },
  { char: "羊", branch: "未" },
  { char: "猴", branch: "申" },
  { char: "鸡", branch: "酉" },
  { char: "狗", branch: "戌" },
  { char: "猪", branch: "亥" },
] as const;

// Flagship cloud composition archetype #0 from springfestival-v18.html (「云绕金印 · 斜势托举」)
type CloudSpec = readonly [number, number, number, number, boolean, number, number, "near" | "mid" | "far"];
const IDLE_CLOUDS: readonly CloudSpec[] = [
  [0, -121, 30.2, 58, false, 0.72, 0.62, "near"],
  [2, -49, 13.0, 31, true, 0.5, 0.43, "mid"],
  [1, -222, 17.0, 44, false, 0.46, 0.4, "far"],
];
const HOVER_CLOUDS: readonly CloudSpec[] = [
  [0, -56, 29.8, 57, false, 0.76, 0.66, "near"],
  [1, 70, 17.5, 46, true, 0.68, 0.6, "mid"],
  [2, 124, 34.0, 31, false, 0.52, 0.46, "far"],
];

const glyphCache = new Map<string, Path2D>();
function drawCalligraphy(g: CanvasRenderingContext2D, ch: string, x: number, y: number, size: number, fillStyle: string, rot = 0) {
  const d = GLYPH_PATHS[ch];
  if (!d || typeof Path2D === "undefined") return;
  let p2d = glyphCache.get(ch);
  if (!p2d) {
    p2d = new Path2D(d);
    glyphCache.set(ch, p2d);
  }
  g.save();
  g.translate(x, y);
  if (rot) g.rotate(rot);
  const s = size / 100;
  g.scale(s, s);
  g.fillStyle = fillStyle;
  g.fill(p2d);
  g.restore();
}

function drawZodiacMedallion(
  g: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  R: number,
  zodiacIdx: number,
  p: Palette,
  dark: boolean,
  a = 1,
  showSealTag = false,
) {
  const z = ZODIACS[zodiacIdx] ?? ZODIACS[6]!;
  g.save();
  g.translate(cx, cy);

  const octPath = (rad: number, cut: number) => {
    g.beginPath();
    g.moveTo(-rad + cut, -rad);
    g.lineTo(rad - cut, -rad);
    g.lineTo(rad, -rad + cut);
    g.lineTo(rad, rad - cut);
    g.lineTo(rad - cut, rad);
    g.lineTo(-rad + cut, rad);
    g.lineTo(-rad, rad - cut);
    g.lineTo(-rad, -rad + cut);
    g.closePath();
  };

  const rOuter = R * 0.84;
  const rInner = R * 0.71;

  g.save();
  g.shadowColor = dark ? `rgba(240, 196, 110, ${(0.34 * a).toFixed(3)})` : `rgba(224, 150, 90, ${(0.28 * a).toFixed(3)})`;
  g.shadowBlur = dark ? 10 : 8;
  g.fillStyle = dark ? rgba(p.filigreeRed, 0.24 * a) : `rgba(255, 240, 232, ${(0.62 * a).toFixed(3)})`;
  octPath(rOuter, rOuter * 0.34);
  g.fill();
  g.strokeStyle = rgba(p.filigree, (dark ? 0.74 : 0.6) * a);
  g.lineWidth = 1.0;
  octPath(rOuter, rOuter * 0.34);
  g.stroke();
  g.restore();

  g.strokeStyle = rgba(p.filigree, (dark ? 0.34 : 0.26) * a);
  g.lineWidth = 0.6;
  octPath(rInner, rInner * 0.34);
  g.stroke();

  drawCalligraphy(g, z.char, 0, 0, R * 0.98, rgba(dark ? p.goldBright : p.filigreeRed, (dark ? 0.96 : 0.88) * a));

  if (showSealTag) {
    const tx = rOuter + 12.5;
    g.fillStyle = rgba(p.redMain, (dark ? 0.78 : 0.64) * a);
    g.strokeStyle = rgba(p.goldBright, (dark ? 0.78 : 0.64) * a);
    g.lineWidth = 0.75;
    g.beginPath();
    g.roundRect(tx - 6.6, -12.2, 13.2, 24.4, 1.8);
    g.fill();
    g.stroke();
    const sealInk = rgba(p.goldCore, (dark ? 0.96 : 0.94) * a);
    drawCalligraphy(g, z.branch, tx, -5.0, 9.4, sealInk);
    drawCalligraphy(g, "年", tx, 5.2, 9.4, sealInk);
  }
  g.restore();
}

function drawSealGoldHalo(g: CanvasRenderingContext2D, cx: number, cy: number, dark: boolean, a = 1) {
  if (a <= 0.01) return;
  g.save();
  g.translate(cx, cy);
  g.scale(78, 28);
  const rg = g.createRadialGradient(0, 0, 0, 0, 0, 1);
  if (dark) {
    rg.addColorStop(0, `rgba(240, 196, 110, ${(0.3 * a).toFixed(3)})`);
    rg.addColorStop(0.45, `rgba(240, 196, 110, ${(0.12 * a).toFixed(3)})`);
    rg.addColorStop(1, "rgba(240, 196, 110, 0)");
  } else {
    rg.addColorStop(0, `rgba(232, 160, 90, ${(0.38 * a).toFixed(3)})`);
    rg.addColorStop(0.45, `rgba(232, 160, 90, ${(0.15 * a).toFixed(3)})`);
    rg.addColorStop(1, "rgba(232, 168, 96, 0)");
  }
  g.fillStyle = rg;
  g.beginPath();
  g.arc(0, 0, 1, 0, Math.PI * 2);
  g.fill();
  g.restore();
}

function createNewYearFiligreeBg(w: number, h: number, dpr: number, dark: boolean): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = Math.max(1, Math.round(w * dpr));
  c.height = Math.max(1, Math.round(h * dpr));
  const g = c.getContext("2d");
  if (!g) return c;
  g.scale(dpr, dpr);
  drawSealGoldHalo(g, w * 0.5 + 8, h * 0.5, dark, 1.0);
  return c;
}

function createNewYearFiligreeSeal(w: number, h: number, dpr: number, dark: boolean, zodiacIdx: number): HTMLCanvasElement {
  const p = dark ? PAL.dark : PAL.light;
  const c = document.createElement("canvas");
  c.width = Math.max(1, Math.round(w * dpr));
  c.height = Math.max(1, Math.round(h * dpr));
  const g = c.getContext("2d");
  if (!g) return c;
  g.scale(dpr, dpr);
  drawZodiacMedallion(g, w * 0.5, h * 0.5, 18.5, zodiacIdx, p, dark, 1.0, true);
  return c;
}

function createBracketSprite(side: -1 | 1, dark: boolean): HTMLCanvasElement {
  const p = dark ? PAL.dark : PAL.light;
  const sz = 64;
  const c = document.createElement("canvas");
  c.width = sz;
  c.height = sz;
  const g = c.getContext("2d");
  if (!g) return c;
  // Center corner reference at (32, 18)
  const cx = 32;
  const ry = 18;
  const innerX = cx - side * 20;
  const hookX = cx + side * 6.5;
  const hookY = ry + 1.5;

  // Warm candlelight halo behind palace lantern
  const lHalo = g.createRadialGradient(hookX, hookY + 13, 2, hookX, hookY + 13, 26);
  lHalo.addColorStop(0, rgba(p.redBright, dark ? 0.4 : 0.17));
  lHalo.addColorStop(0.5, rgba(p.redMain, dark ? 0.17 : 0.075));
  lHalo.addColorStop(1, rgba(p.redMain, 0));
  g.fillStyle = lHalo;
  g.beginPath();
  g.arc(hookX, hookY + 13, 26, 0, Math.PI * 2);
  g.fill();

  g.strokeStyle = rgba(p.goldMid, dark ? 0.92 : 0.86);
  g.lineWidth = 1.65;
  g.lineCap = "round";
  g.beginPath();
  g.moveTo(innerX, ry + 0.5);
  g.quadraticCurveTo(cx - side * 4, ry - 1.5, hookX, hookY);
  g.stroke();

  g.strokeStyle = rgba(p.goldBright, 0.92);
  g.lineWidth = 1.1;
  g.beginPath();
  g.arc(cx - side * 12, ry - 3.2, 2.8, side < 0 ? 0.2 : Math.PI * 0.8, side < 0 ? Math.PI * 1.45 : Math.PI * 2.1);
  g.stroke();

  // Woven crimson silk Chinese knot
  const kx = cx - side * 3.5;
  const ky = ry + 0.5;
  const r = 3.8;
  g.save();
  g.translate(kx, ky);
  g.strokeStyle = rgba(p.redBright, 0.98);
  g.lineWidth = r * 0.34;
  g.lineCap = "round";
  g.lineJoin = "round";
  for (let i = 0; i < 4; i++) {
    g.save();
    g.rotate((i * Math.PI) / 2);
    g.beginPath();
    g.arc(0, -r * 0.92, r * 0.36, 0, Math.PI * 2);
    g.stroke();
    g.restore();
  }
  g.save();
  g.rotate(Math.PI / 4);
  g.fillStyle = rgba(p.redMain, 0.98);
  g.beginPath();
  g.roundRect(-r * 0.72, -r * 0.72, r * 1.44, r * 1.44, r * 0.25);
  g.fill();
  g.strokeStyle = rgba(p.goldBright, 0.92);
  g.lineWidth = 0.65;
  g.strokeRect(-r * 0.52, -r * 0.52, r * 1.04, r * 1.04);
  g.beginPath();
  g.moveTo(-r * 0.52, 0);
  g.lineTo(r * 0.52, 0);
  g.moveTo(0, -r * 0.52);
  g.lineTo(0, r * 0.52);
  g.stroke();
  g.restore();
  g.fillStyle = rgba(p.goldCore, 0.98);
  g.beginPath();
  g.arc(0, 0, r * 0.24, 0, Math.PI * 2);
  g.fill();
  g.restore();
  return c;
}

function createSparkSprite(core: RGB, col: RGB, dark: boolean): HTMLCanvasElement {
  const sz = 24;
  const c = document.createElement("canvas");
  c.width = sz;
  c.height = sz;
  const g = c.getContext("2d");
  if (!g) return c;
  const m = sz / 2;
  const hg = g.createRadialGradient(m, m, 0.5, m, m, m - 1);
  hg.addColorStop(0, rgba(core, dark ? 0.96 : 0.9));
  hg.addColorStop(0.42, rgba(col, dark ? 0.58 : 0.48));
  hg.addColorStop(1, rgba(col, 0));
  g.fillStyle = hg;
  g.fillRect(0, 0, sz, sz);
  g.fillStyle = rgba(dark ? core : col, dark ? 0.98 : 0.94);
  g.beginPath();
  g.arc(m, m, 3.2, 0, Math.PI * 2);
  g.fill();
  return c;
}


function createSealHaloSprite(dark: boolean): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = 164;
  c.height = 64;
  const g = c.getContext("2d");
  if (!g) return c;
  g.save();
  g.translate(82, 32);
  g.scale(78, 28);
  const rg = g.createRadialGradient(0, 0, 0, 0, 0, 1);
  if (dark) {
    rg.addColorStop(0, "rgba(240, 196, 110, 0.32)");
    rg.addColorStop(0.45, "rgba(240, 196, 110, 0.13)");
    rg.addColorStop(1, "rgba(240, 196, 110, 0)");
  } else {
    rg.addColorStop(0, "rgba(232, 160, 90, 0.40)");
    rg.addColorStop(0.45, "rgba(232, 160, 90, 0.16)");
    rg.addColorStop(1, "rgba(232, 168, 96, 0)");
  }
  g.fillStyle = rg;
  g.beginPath();
  g.arc(0, 0, 1, 0, Math.PI * 2);
  g.fill();
  g.restore();
  return c;
}

function createTopSheenSprite(p: Palette, dark: boolean): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = 400;
  c.height = 4;
  const g = c.getContext("2d");
  if (!g) return c;
  const sheen = g.createLinearGradient(0, 0, 400, 0);
  sheen.addColorStop(0, rgba(p.rimGold, 0));
  sheen.addColorStop(0.35, rgba(p.rimRed, dark ? 0.42 : 0.34));
  sheen.addColorStop(0.55, rgba(p.rimGold, dark ? 0.68 : 0.56));
  sheen.addColorStop(1, rgba(p.rimGold, 0));
  g.fillStyle = sheen;
  g.fillRect(0, 0, 400, 4);
  return c;
}

const springFestivalScene: FestivalSceneDef = {
  id: "spring-festival",

  sendEmblem(scope: string) {
    return scopeSvgIds(fuEmblemRaw, `${scope}-fu`);
  },

  mount(ctx: FestivalMountContext): FestivalInstance {
    const { host, skyCanvas, glassCanvas, clip, overlay, scope, getDark, getQuiet } = ctx;
    const skyCtx = skyCanvas.getContext("2d");
    const glassCtx = glassCanvas.getContext("2d");
    const zodiacIdx = springZodiacIndex(new Date());

    // Mount interior cloud layer (z-index 1) + foreground zodiac seal canvas (z-index 2) inside clip
    const cloudRoot = document.createElement("div");
    cloudRoot.className = "fx-sf-clouds";
    cloudRoot.setAttribute("aria-hidden", "true");
    const cloudIdle = document.createElement("span");
    const cloudReveal = document.createElement("span");
    cloudReveal.style.opacity = "0";
    cloudRoot.append(cloudIdle, cloudReveal);

    const sealCanvas = document.createElement("canvas");
    sealCanvas.className = "fx-sf-seal";
    sealCanvas.setAttribute("aria-hidden", "true");
    const sealCtx = sealCanvas.getContext("2d");
    clip.append(cloudRoot, sealCanvas);

    // Mount Toshiko left & right palace lanterns in overlay (100% pointer-events: none)
    overlay.innerHTML = "";
    const leftLanternEl = document.createElement("div");
    leftLanternEl.className = "fx-sf-lantern left";
    leftLanternEl.innerHTML = scopeSvgIds(palaceLanternRaw, `${scope}-ll`);
    const leftTasselEl = leftLanternEl.querySelector<SVGElement>(".lantern-tassel");

    const rightLanternEl = document.createElement("div");
    rightLanternEl.className = "fx-sf-lantern right";
    rightLanternEl.innerHTML = scopeSvgIds(palaceLanternRaw, `${scope}-rl`);
    const rightTasselEl = rightLanternEl.querySelector<SVGElement>(".lantern-tassel");
    overlay.append(leftLanternEl, rightLanternEl);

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

    let typedDraftRight = 0;
    let rightDraftVis = 1;
    let centerDraftVis = 1;

    const arrangeClouds = () => {
      for (const [layerIdx, layer] of [cloudIdle, cloudReveal].entries()) {
        const anchor = layerIdx ? "50%" : "100%";
        const specs = layerIdx ? HOVER_CLOUDS : IDLE_CLOUDS;
        layer.innerHTML = specs
          .map(([artIdx, bx, by, bw, bflip, aDark, aLight, depth], idx) => {
            const op = dark ? aDark : aLight;
            const svg = scopeSvgIds(goldClouds[artIdx] ?? "", `${scope}-c${layerIdx}-${idx}`);
            return `<span class="fx-sf-plume ${depth}" style="left:calc(${anchor} + ${(bx - bw / 2).toFixed(1)}px);top:${by.toFixed(1)}px;width:${bw.toFixed(1)}px;opacity:${op.toFixed(3)};transform:translateY(-50%) scaleX(${bflip ? -1 : 1})"><span class="fx-sf-plume-inner fx-sf-drift-${idx % 3}">${svg}</span></span>`;
          })
          .join("");
      }
    };

    const readTextMask = () => {
      const end = measureDraftRight(host, true);
      typedDraftRight = measureDraftRight(host, false);
      if (end > 0) {
        const mask = `linear-gradient(to right, transparent ${(end + 6).toFixed(0)}px, black ${(end + 48).toFixed(0)}px)`;
        cloudRoot.style.maskImage = mask;
        cloudRoot.style.webkitMaskImage = mask;
      } else {
        cloudRoot.style.maskImage = "";
        cloudRoot.style.webkitMaskImage = "";
      }
      cloudRoot.classList.toggle("covered", w > 0 && end + 6 >= w);
      if (w > 0 && typedDraftRight > 0) {
        rightDraftVis = clamp((w - 116 - typedDraftRight) / 36, 0, 1);
        centerDraftVis = clamp((w * 0.5 - 76 - typedDraftRight) / 36, 0, 1);
      } else {
        rightDraftVis = 1;
        centerDraftVis = 1;
      }
      glassDirty = true;
    };

    arrangeClouds();

    let bracketLeftSpr = createBracketSprite(-1, dark);
    let bracketRightSpr = createBracketSprite(1, dark);
    let sealHaloSpr = createSealHaloSprite(dark);
    let topSheenSpr = createTopSheenSprite(PAL[dark ? "dark" : "light"], dark);
    let sparkSprites: Record<"fwGold" | "fwRed" | "fwOrange", HTMLCanvasElement> = {
      fwGold: createSparkSprite(PAL[dark ? "dark" : "light"].goldCore, PAL[dark ? "dark" : "light"].fwGold, dark),
      fwRed: createSparkSprite(PAL[dark ? "dark" : "light"].goldCore, PAL[dark ? "dark" : "light"].fwRed, dark),
      fwOrange: createSparkSprite(PAL[dark ? "dark" : "light"].goldCore, PAL[dark ? "dark" : "light"].fwOrange, dark),
    };

    const rebuildSprites = () => {
      const p = dark ? PAL.dark : PAL.light;
      bracketLeftSpr = createBracketSprite(-1, dark);
      bracketRightSpr = createBracketSprite(1, dark);
      sealHaloSpr = createSealHaloSprite(dark);
      topSheenSpr = createTopSheenSprite(p, dark);
      sparkSprites = {
        fwGold: createSparkSprite(p.goldCore, p.fwGold, dark),
        fwRed: createSparkSprite(p.goldCore, p.fwRed, dark),
        fwOrange: createSparkSprite(p.goldCore, p.fwOrange, dark),
      };
    };

    let filigreeBg: HTMLCanvasElement | null = null;
    let filigreeSeal: HTMLCanvasElement | null = null;
    const staticGlass = document.createElement("canvas");
    const staticGlassCtx = staticGlass.getContext("2d");
    const staticSeal = document.createElement("canvas");
    const staticSealCtx = staticSeal.getContext("2d");
    const lanternScratch = document.createElement("canvas");
    const lanternCtx = lanternScratch.getContext("2d");
    const sealScratch = document.createElement("canvas");
    const sealScratchCtx = sealScratch.getContext("2d");
    const unionMask = document.createElement("canvas");
    const unionMaskCtx = unionMask.getContext("2d");

    let staticDirty = true;
    let glassDirty = true;
    let cloudsDirty = true;
    let skyHadBurst = false;

    type Confetti = { x: number; y: number; vx: number; vy: number; size: number; rot: number; spin: number; phase: number; isRed: boolean; alpha: number };
    type BurstConf = { x: number; y: number; vx: number; vy: number; rot: number; spin: number; w: number; h: number; age: number; life: number; isGold: boolean };
    type Rocket = { x: number; y: number; tx: number; ty: number; age: number; dur: number; style: "festive" | "willow" | "crown" | "soft"; scale: number; trail: { x: number; y: number }[] };
    type Spark = { x: number; y: number; vx: number; vy: number; age: number; life: number; colorKey: "fwGold" | "fwRed" | "fwOrange"; r: number; drag: number; grav: number; trail: { x: number; y: number }[]; twinklePhase: number };
    type Flash = { x: number; y: number; age: number; life: number; maxR: number };
    type FoilFlash = { age: number; life: number; flecks: { x: number; y: number; vx: number; vy: number; sz: number; rot: number; spin: number; delay: number; isRed: boolean }[] };
    type RocketJob = { delay: number; x: number; tx: number; ty: number; dur: number; style: "festive" | "willow" | "crown"; scale: number };
    type GlassGlow = { x: number; age: number; life: number; radius: number; isGold: boolean };

    const confetti: Confetti[] = [];
    const burstsConf: BurstConf[] = [];
    const rockets: Rocket[] = [];
    const sparks: Spark[] = [];
    const flashes: Flash[] = [];
    const foilFlashes: FoilFlash[] = [];
    const rocketQueue: RocketJob[] = [];
    const glassGlows: GlassGlow[] = [];

    let sendSealAge = -1;
    const SEND_SEAL_LIFE = 2.15;

    const ptr = { x: -999, y: -999, vx: 0, vy: 0, insideBox: false, insideStage: false, lanternAlpha: 0, moveTimer: 0 };
    const leftLantern = { ang: 0, angV: 0, tasselAng: 0, tasselV: 0, settled: true };
    const rightLantern = { ang: 0, angV: 0, tasselAng: 0, tasselV: 0, settled: true };
    const cracker = { popQueue: 0, popTimer: 0 };
    let time = 0;
    let nextAutoFw = 5.5 + Math.random() * 5.5;

    const bakeStaticInterior = () => {
      if (!staticGlassCtx || !staticSealCtx || w < 10 || h < 10) return;
      const p = dark ? PAL.dark : PAL.light;
      const quietScale = getQuiet() ? 0.58 : 1;
      const cw = Math.max(1, Math.round(w * glassDpr));
      const ch = Math.max(1, Math.round(h * glassDpr));
      if (staticGlass.width !== cw || staticGlass.height !== ch) {
        staticGlass.width = cw;
        staticGlass.height = ch;
        staticSeal.width = cw;
        staticSeal.height = ch;
      }

      staticGlassCtx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);
      staticGlassCtx.clearRect(0, 0, w, h);

      const pocketR = Math.max(250, Math.min(340, 230 + h * 0.72));
      const pocket = staticGlassCtx.createRadialGradient(w - 86, h * 0.5, 8, w - 110, h * 0.5, pocketR);
      pocket.addColorStop(0, rgba(p.pocketDeep, (dark ? 0.54 : 0.22) * quietScale));
      pocket.addColorStop(0.52, rgba(p.pocketWarm, (dark ? 0.22 : 0.09) * quietScale));
      pocket.addColorStop(1, rgba(p.pocketWarm, 0));
      staticGlassCtx.fillStyle = pocket;
      staticGlassCtx.fillRect(0, 0, w, h);

      ditherAlphaBand(staticGlassCtx, Math.floor((w - pocketR - 110) * glassDpr), cw, ch);

      const leftGlow = staticGlassCtx.createRadialGradient(4, h * 0.45, 2, 12, h * 0.45, 62);
      leftGlow.addColorStop(0, rgba(p.redBright, (dark ? 0.24 : 0.1) * quietScale));
      leftGlow.addColorStop(1, rgba(p.redMain, 0));
      staticGlassCtx.fillStyle = leftGlow;
      staticGlassCtx.fillRect(0, 0, 82, h);

      staticSealCtx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);
      staticSealCtx.clearRect(0, 0, w, h);
      drawZodiacMedallion(staticSealCtx, w - 76, h * 0.5, 15.6, zodiacIdx, p, dark, (dark ? 0.94 : 0.86) * quietScale, false);

      staticDirty = false;
      glassDirty = true;
    };

    const updateCloudReveal = (sendSealAlpha: number) => {
      const la = ptr.lanternAlpha;
      const sa = sendSealAlpha;
      const eff = Math.max(la, sa);
      const quietOp = getQuiet() ? 0.68 : 1;
      cloudIdle.style.opacity = (Math.max(0, 1 - 1.18 * eff) * quietOp).toFixed(3);
      if (eff <= 0.01) {
        cloudReveal.style.opacity = "0";
        cloudReveal.style.maskImage = "";
        cloudReveal.style.webkitMaskImage = "";
        cloudReveal.style.transform = "";
        return;
      }
      cloudReveal.style.opacity = quietOp.toFixed(3);
      const masks: string[] = [];
      if (la > 0.01) {
        masks.push(
          `radial-gradient(circle 198px at ${ptr.x.toFixed(1)}px ${ptr.y.toFixed(1)}px, rgba(0,0,0,${la.toFixed(3)}) 0%, rgba(0,0,0,${(la * 0.72).toFixed(3)}) 66%, rgba(0,0,0,0) 100%)`,
        );
      }
      if (sa > 0.01) {
        masks.push(
          `radial-gradient(circle 250px at 50% 50%, rgba(0,0,0,${sa.toFixed(3)}) 0%, rgba(0,0,0,${(sa * 0.86).toFixed(3)}) 64%, rgba(0,0,0,0) 100%)`,
        );
      }
      const maskStr = masks.join(", ");
      cloudReveal.style.maskImage = maskStr;
      cloudReveal.style.webkitMaskImage = maskStr;
      if (w > 0) {
        const useX = sa > 0.05 ? w * 0.5 : ptr.x;
        const shift = clamp((useX / w - 0.5) * 2, -1, 1);
        cloudReveal.style.transform = `translate3d(${(-shift * 3.2).toFixed(2)}px, 0, 0)`;
      }
    };

    const popFirecracker = (count = 14) => {
      const fx = padX + w - 24;
      const fy = roofY - 2;
      flashes.push({ x: fx, y: fy, age: 0, life: 0.22, maxR: 22 });
      for (let i = 0; i < 10; i++) {
        const a = -Math.PI * 0.9 + Math.random() * Math.PI * 0.8;
        const spd = 48 + Math.random() * 68;
        sparks.push({
          x: fx,
          y: fy,
          vx: Math.cos(a) * spd,
          vy: Math.sin(a) * spd - 26,
          age: 0,
          life: 0.36 + Math.random() * 0.18,
          colorKey: i % 2 === 0 ? "fwGold" : "fwOrange",
          r: 0.9,
          drag: 3.4,
          grav: 90,
          trail: [{ x: fx, y: fy }],
          twinklePhase: Math.random() * Math.PI * 2,
        });
      }
      for (let i = 0; i < count; i++) {
        const a = -Math.PI * 0.88 + Math.random() * Math.PI * 0.76;
        const spd = 36 + Math.random() * 66;
        burstsConf.push({
          x: fx + (Math.random() - 0.5) * 8,
          y: fy + (Math.random() - 0.5) * 5,
          vx: Math.cos(a) * spd,
          vy: Math.sin(a) * spd - 24,
          rot: Math.random() * Math.PI * 2,
          spin: (Math.random() - 0.5) * 11,
          w: 2.9 + Math.random() * 2.4,
          h: 1.5 + Math.random() * 1.4,
          age: 0,
          life: 1.2 + Math.random() * 0.7,
          isGold: i % 4 === 0,
        });
      }
    };

    const burstFirework = (cx: number, cy: number, style: "festive" | "willow" | "crown" | "soft" = "festive", scale = 1.0) => {
      flashes.push({ x: cx, y: cy, age: 0, life: 0.44, maxR: 54 * scale });
      glassGlows.push({
        x: clamp(cx - padX, 24, Math.max(40, w - 24)),
        age: 0,
        life: 1.15,
        radius: 135 * scale,
        isGold: style === "willow" || style === "crown",
      });
      glassDirty = true;

      if (style === "willow") {
        const count = 34;
        for (let i = 0; i < count; i++) {
          const a = (i / count) * Math.PI * 2 + (Math.random() - 0.5) * 0.1;
          const spd = (68 + Math.random() * 44) * scale;
          sparks.push({
            x: cx,
            y: cy,
            vx: Math.cos(a) * spd,
            vy: Math.sin(a) * spd - 12 * scale,
            age: 0,
            life: 1.38 + Math.random() * 0.42,
            colorKey: i % 4 === 0 ? "fwOrange" : "fwGold",
            r: 0.96 * scale,
            drag: 2.05,
            grav: 62,
            trail: [{ x: cx, y: cy }],
            twinklePhase: Math.random() * Math.PI * 2,
          });
        }
        for (let i = 0; i < 12; i++) {
          const a = (i / 12) * Math.PI * 2;
          const spd = (28 + Math.random() * 14) * scale;
          sparks.push({
            x: cx,
            y: cy,
            vx: Math.cos(a) * spd,
            vy: Math.sin(a) * spd - 4 * scale,
            age: 0,
            life: 0.68 + Math.random() * 0.2,
            colorKey: "fwRed",
            r: 0.85 * scale,
            drag: 2.7,
            grav: 34,
            trail: [{ x: cx, y: cy }],
            twinklePhase: Math.random() * Math.PI * 2,
          });
        }
        return;
      }

      if (style === "crown") {
        const outer = 36;
        for (let i = 0; i < outer; i++) {
          const a = (i / outer) * Math.PI * 2 + (Math.random() - 0.5) * 0.08;
          const spd = (86 + Math.random() * 42) * scale;
          sparks.push({
            x: cx,
            y: cy,
            vx: Math.cos(a) * spd,
            vy: Math.sin(a) * spd - 10 * scale,
            age: 0,
            life: 1.2 + Math.random() * 0.36,
            colorKey: i % 2 === 0 ? "fwGold" : "fwRed",
            r: 1.06 * scale,
            drag: 2.45,
            grav: 50,
            trail: [{ x: cx, y: cy }],
            twinklePhase: Math.random() * Math.PI * 2,
          });
        }
        const inner = 18;
        for (let i = 0; i < inner; i++) {
          const a = (i / inner) * Math.PI * 2 + 0.18;
          const spd = (44 + Math.random() * 16) * scale;
          sparks.push({
            x: cx,
            y: cy,
            vx: Math.cos(a) * spd,
            vy: Math.sin(a) * spd - 5 * scale,
            age: 0,
            life: 0.78 + Math.random() * 0.24,
            colorKey: i % 3 === 0 ? "fwOrange" : "fwGold",
            r: 0.92 * scale,
            drag: 2.7,
            grav: 34,
            trail: [{ x: cx, y: cy }],
            twinklePhase: Math.random() * Math.PI * 2,
          });
        }
        return;
      }

      const outerCount = style === "festive" ? 36 : 24;
      for (let i = 0; i < outerCount; i++) {
        const a = (i / outerCount) * Math.PI * 2 + (Math.random() - 0.5) * 0.12;
        const spd = (style === "festive" ? 84 + Math.random() * 52 : 62 + Math.random() * 38) * scale;
        const colorKey: "fwGold" | "fwRed" | "fwOrange" =
          style === "festive"
            ? i % 3 === 0
              ? "fwRed"
              : i % 3 === 1
                ? "fwGold"
                : "fwOrange"
            : i % 2 === 0
              ? "fwGold"
              : "fwRed";
        sparks.push({
          x: cx,
          y: cy,
          vx: Math.cos(a) * spd,
          vy: Math.sin(a) * spd - 9 * scale,
          age: 0,
          life: style === "festive" ? 1.18 + Math.random() * 0.38 : 0.88 + Math.random() * 0.3,
          colorKey,
          r: 1.05 * scale,
          drag: 2.45,
          grav: 52,
          trail: [{ x: cx, y: cy }],
          twinklePhase: Math.random() * Math.PI * 2,
        });
      }
      const innerCount = style === "festive" ? 16 : 10;
      for (let i = 0; i < innerCount; i++) {
        const a = (i / innerCount) * Math.PI * 2 + 0.14;
        const spd = (40 + Math.random() * 16) * scale;
        sparks.push({
          x: cx,
          y: cy,
          vx: Math.cos(a) * spd,
          vy: Math.sin(a) * spd - 4 * scale,
          age: 0,
          life: 0.68 + Math.random() * 0.24,
          colorKey: style === "festive" ? "fwGold" : "fwRed",
          r: 0.9 * scale,
          drag: 2.8,
          grav: 36,
          trail: [{ x: cx, y: cy }],
          twinklePhase: Math.random() * Math.PI * 2,
        });
      }
    };

    const launchFirework = (targetX?: number, targetY?: number, style: "festive" | "willow" | "crown" | "soft" = "festive", scale = 1.0) => {
      const sx = targetX ?? padX + w * (0.22 + Math.random() * 0.54);
      const sy = targetY ?? roofY - 82 + Math.random() * 26;
      rockets.push({
        x: sx + (Math.random() - 0.5) * 24,
        y: roofY - 2,
        tx: sx,
        ty: sy,
        age: 0,
        dur: 0.38,
        style,
        scale,
        trail: [],
      });
      skyHadBurst = true;
    };

    let lastPx = 0;
    let lastPy = 0;
    const onMove = (e: PointerEvent) => {
      if (isMotionPaused(host)) return;
      const br = host.getBoundingClientRect();
      const nx = e.clientX - br.left;
      const ny = e.clientY - br.top;
      const inStage = nx >= -38 && nx <= br.width + 38 && ny >= -120 && ny <= br.height + 20;
      if (!inStage) {
        if (ptr.insideStage || ptr.insideBox) {
          ptr.insideStage = false;
          ptr.insideBox = false;
          ptr.moveTimer = 0.4;
          glassDirty = true;
          cloudsDirty = true;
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
        glassDirty = true;
        if (ptr.insideBox) cloudsDirty = true;
      }

      if (nx < 22 && nx > -26 && ny > -10 && ny < 42 && Math.abs(ptr.vx) > 10) {
        leftLantern.angV = clamp(leftLantern.angV + ptr.vx * 0.018, -3.2, 3.2);
        leftLantern.settled = false;
      }
      if (nx > br.width - 22 && nx < br.width + 26 && ny > -10 && ny < 42 && Math.abs(ptr.vx) > 10) {
        rightLantern.angV = clamp(rightLantern.angV + ptr.vx * 0.018, -3.2, 3.2);
        rightLantern.settled = false;
      }
    };
    window.addEventListener("pointermove", onMove, { passive: true });

    const stepLantern = (l: typeof leftLantern, el: HTMLDivElement, tasselEl: SVGElement | null, dt: number) => {
      if (l.settled) return;
      l.angV += (-24 * l.ang - 2.6 * l.angV) * dt;
      l.ang += l.angV * dt;
      l.tasselV += (-30 * (l.tasselAng - l.ang) - 4.0 * l.tasselV) * dt;
      l.tasselAng += l.tasselV * dt;
      if (
        Math.abs(l.ang) < 0.001 &&
        Math.abs(l.angV) < 0.005 &&
        Math.abs(l.tasselAng) < 0.002 &&
        Math.abs(l.tasselV) < 0.008
      ) {
        l.ang = 0;
        l.angV = 0;
        l.tasselAng = 0;
        l.tasselV = 0;
        l.settled = true;
        el.style.transform = "";
        if (tasselEl) tasselEl.style.transform = "";
      } else {
        el.style.transform = `rotate(${((l.ang * 180) / Math.PI).toFixed(2)}deg)`;
        if (tasselEl) {
          tasselEl.style.transform = `rotate(${clamp((((l.tasselAng - l.ang) * 1.45 * 180) / Math.PI), -24, 24).toFixed(2)}deg)`;
        }
      }
    };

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

        sealCanvas.width = glassCanvas.width;
        sealCanvas.height = glassCanvas.height;
        sealCtx?.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);

        lanternScratch.width = glassCanvas.width;
        lanternScratch.height = glassCanvas.height;
        sealScratch.width = glassCanvas.width;
        sealScratch.height = glassCanvas.height;
        unionMask.width = glassCanvas.width;
        unionMask.height = glassCanvas.height;

        filigreeBg = createNewYearFiligreeBg(w, h, glassDpr, dark);
        filigreeSeal = createNewYearFiligreeSeal(w, h, glassDpr, dark, zodiacIdx);
        readTextMask();
        staticDirty = true;
        glassDirty = true;
        cloudsDirty = true;

        if (!confetti.length) {
          const rnd = mulberry(20260217);
          for (let i = 0; i < 20; i++) {
            confetti.push({
              x: padX + rnd() * w,
              y: 44 + rnd() * (roofY - 44),
              vx: (rnd() - 0.5) * 10,
              vy: -6 - rnd() * 10,
              size: 1.5 + rnd() * 2.1,
              rot: rnd() * Math.PI * 2,
              spin: (rnd() - 0.5) * 4.2,
              phase: rnd() * Math.PI * 2,
              isRed: i % 3 === 0,
              alpha: 0.48 + rnd() * 0.44,
            });
          }
        }
      },

      onThemeChange(nextDark: boolean) {
        if (nextDark === dark) return;
        dark = nextDark;
        rebuildSprites();
        arrangeClouds();
        if (w > 0) {
          filigreeBg = createNewYearFiligreeBg(w, h, glassDpr, dark);
          filigreeSeal = createNewYearFiligreeSeal(w, h, glassDpr, dark, zodiacIdx);
          staticDirty = true;
          glassDirty = true;
          cloudsDirty = true;
        }
      },

      onInput() {
        readTextMask();
        leftLantern.angV += (Math.random() - 0.5) * 0.9;
        rightLantern.angV += (Math.random() - 0.5) * 0.9;
        leftLantern.settled = false;
        rightLantern.settled = false;
      },

      onBurst() {
        const flecks: FoilFlash["flecks"] = [];
        for (let i = 0; i < 24; i++) {
          flecks.push({
            x: w * (0.08 + Math.random() * 0.84),
            y: -2 + Math.random() * Math.max(14, h * 0.65),
            vx: (Math.random() - 0.5) * 18,
            vy: 8 + Math.random() * 18,
            sz: 1.6 + Math.random() * 2.3,
            rot: Math.random() * Math.PI * 2,
            spin: (Math.random() - 0.5) * 7.5,
            delay: 0.22 + Math.random() * 0.42,
            isRed: i % 5 === 0,
          });
        }
        foilFlashes.push({ age: 0, life: 1.85, flecks });
        sendSealAge = 0;
        rocketQueue.push(
          { delay: 0.0, x: padX + w - 28, tx: padX + w * 0.74 + (Math.random() - 0.5) * 26, ty: roofY - 78 + Math.random() * 12, dur: 0.28, style: "festive", scale: 1.24 },
          { delay: 0.16, x: padX + w * 0.34, tx: padX + w * 0.26 + (Math.random() - 0.5) * 24, ty: roofY - 92 + Math.random() * 12, dur: 0.3, style: "willow", scale: 1.2 },
          { delay: 0.34, x: padX + w * 0.54, tx: padX + w * 0.5 + (Math.random() - 0.5) * 22, ty: roofY - 102 + Math.random() * 10, dur: 0.28, style: "crown", scale: 1.15 },
        );
        cracker.popQueue = 3;
        cracker.popTimer = 0;
        leftLantern.angV -= 2.4;
        rightLantern.angV += 2.8;
        leftLantern.settled = false;
        rightLantern.settled = false;
        glassDirty = true;
        cloudsDirty = true;
        skyHadBurst = true;
      },

      isInteractive() {
        const targetLantern = ptr.insideBox ? 1 : 0;
        const lanternTransitioning = Math.abs(targetLantern - ptr.lanternAlpha) > 0.005;
        return (
          sendSealAge >= 0 ||
          rockets.length > 0 ||
          rocketQueue.length > 0 ||
          sparks.length > 0 ||
          flashes.length > 0 ||
          burstsConf.length > 0 ||
          foilFlashes.length > 0 ||
          glassGlows.length > 0 ||
          cracker.popQueue > 0 ||
          ptr.moveTimer > 0 ||
          lanternTransitioning ||
          !leftLantern.settled ||
          !rightLantern.settled
        );
      },

      resetMotion() {
        rockets.length = 0;
        rocketQueue.length = 0;
        sparks.length = 0;
        flashes.length = 0;
        burstsConf.length = 0;
        foilFlashes.length = 0;
        glassGlows.length = 0;
        cracker.popQueue = 0;
        cracker.popTimer = 0;
        sendSealAge = -1;
        ptr.insideStage = false;
        ptr.insideBox = false;
        ptr.lanternAlpha = 0;
        ptr.moveTimer = 0;
        leftLantern.ang = 0;
        leftLantern.angV = 0;
        leftLantern.tasselAng = 0;
        leftLantern.tasselV = 0;
        leftLantern.settled = true;
        leftLanternEl.style.transform = "";
        if (leftTasselEl) leftTasselEl.style.transform = "";
        rightLantern.ang = 0;
        rightLantern.angV = 0;
        rightLantern.tasselAng = 0;
        rightLantern.tasselV = 0;
        rightLantern.settled = true;
        rightLanternEl.style.transform = "";
        if (rightTasselEl) rightTasselEl.style.transform = "";
        staticDirty = true;
        glassDirty = true;
        cloudsDirty = true;
        skyHadBurst = true;
      },

      step(dt: number) {
        if (!skyCtx || !glassCtx || !sealCtx || w < 10) return;
        const p = dark ? PAL.dark : PAL.light;
        const quietNow = getQuiet();
        if (quietNow !== lastQuiet) {
          lastQuiet = quietNow;
          readTextMask();
          staticDirty = true;
          glassDirty = true;
          cloudsDirty = true;
        }

        let lanternChanged = false;
        let sendSealAlpha = 0;
        if (dt > 0) {
          time += dt;
          if (ptr.moveTimer > 0) ptr.moveTimer = Math.max(0, ptr.moveTimer - dt);

          const targetLantern = ptr.insideBox ? 1 : 0;
          if (Math.abs(targetLantern - ptr.lanternAlpha) > 0.005) {
            ptr.lanternAlpha += (targetLantern - ptr.lanternAlpha) * Math.min(1, dt * 7);
            if (Math.abs(targetLantern - ptr.lanternAlpha) <= 0.005) ptr.lanternAlpha = targetLantern;
            lanternChanged = true;
            glassDirty = true;
            cloudsDirty = true;
          }

          nextAutoFw -= dt;
          if (nextAutoFw <= 0) {
            launchFirework(undefined, undefined, "soft", 0.86);
            nextAutoFw = 8 + Math.random() * 7;
          }

          if (cracker.popQueue > 0) {
            cracker.popTimer -= dt;
            if (cracker.popTimer <= 0) {
              popFirecracker(10);
              cracker.popQueue--;
              cracker.popTimer = 0.13;
            }
          }

          for (let i = rocketQueue.length - 1; i >= 0; i--) {
            const rq = rocketQueue[i]!;
            rq.delay -= dt;
            if (rq.delay <= 0) {
              rocketQueue.splice(i, 1);
              rockets.push({ x: rq.x, y: roofY - 2, tx: rq.tx, ty: rq.ty, age: 0, dur: rq.dur, style: rq.style, scale: rq.scale, trail: [] });
            }
          }

          if (sendSealAge >= 0) {
            sendSealAge += dt;
            if (sendSealAge >= SEND_SEAL_LIFE) {
              sendSealAge = -1;
            } else if (sendSealAge > 0.2) {
              const tIn = clamp((sendSealAge - 0.2) / 0.52, 0, 1);
              const tOut = sendSealAge > 1.2 ? clamp(1 - (sendSealAge - 1.2) / 0.95, 0, 1) : 1;
              const sIn = tIn * tIn * (3 - 2 * tIn);
              const sOut = tOut * tOut * (3 - 2 * tOut);
              sendSealAlpha = sIn * sOut * 0.9;
            }
            glassDirty = true;
            cloudsDirty = true;
          }
        }

        if (cloudsDirty || dt === 0) {
          updateCloudReveal(sendSealAlpha);
          cloudsDirty = lanternChanged || sendSealAge >= 0;
        }

        // 1. Interior glass & zodiac seal (pre-baked sprites: breathing seal halo + pointer top gold gleam)
        if (staticDirty) bakeStaticInterior();
        const effAlpha = Math.max(ptr.lanternAlpha, sendSealAlpha);
        const rightVis = Math.max(0, 1 - effAlpha * 1.18) * rightDraftVis;
        const sealBreatheActive = rightVis > 0.02 && dt > 0;
        const hasActiveInterior = lanternChanged || sendSealAge >= 0 || glassGlows.length > 0 || foilFlashes.length > 0 || sealBreatheActive;

        if (glassDirty || hasActiveInterior) {
          glassCtx.setTransform(1, 0, 0, 1, 0, 0);
          glassCtx.clearRect(0, 0, glassCanvas.width, glassCanvas.height);
          glassCtx.drawImage(staticGlass, 0, 0);
          glassCtx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);

          if (rightVis > 0.02) {
            const phase = dt === 0 ? 0.5 : 0.5 - 0.5 * Math.cos((time * Math.PI * 2) / 4.8);
            const sc = 0.94 + 0.1 * phase;
            const ba = (0.76 + 0.24 * phase) * rightVis * (getQuiet() ? 0.58 : 1);
            const hw = 82 * sc;
            const hh = 32 * sc;
            glassCtx.globalAlpha = clamp(ba, 0, 1);
            glassCtx.drawImage(sealHaloSpr, w - 76 - hw, h * 0.5 - hh, hw * 2, hh * 2);
            glassCtx.globalAlpha = 1;
          }

          sealCtx.setTransform(1, 0, 0, 1, 0, 0);
          sealCtx.clearRect(0, 0, sealCanvas.width, sealCanvas.height);
          if (rightVis > 0.02) {
            sealCtx.globalAlpha = rightVis;
            sealCtx.drawImage(staticSeal, 0, 0);
            sealCtx.globalAlpha = 1;
          }
          sealCtx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);

          if (filigreeBg && filigreeSeal && lanternCtx && sealScratchCtx && unionMaskCtx && effAlpha > 0.01 && centerDraftVis > 0.01) {
            unionMaskCtx.setTransform(1, 0, 0, 1, 0, 0);
            unionMaskCtx.clearRect(0, 0, unionMask.width, unionMask.height);
            unionMaskCtx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);
            if (ptr.lanternAlpha > 0.01) {
              const lg = unionMaskCtx.createRadialGradient(ptr.x, ptr.y, 18, ptr.x, ptr.y, 198);
              lg.addColorStop(0, `rgba(0,0,0,${ptr.lanternAlpha.toFixed(3)})`);
              lg.addColorStop(0.66, `rgba(0,0,0,${(ptr.lanternAlpha * 0.72).toFixed(3)})`);
              lg.addColorStop(1, "rgba(0,0,0,0)");
              unionMaskCtx.fillStyle = lg;
              unionMaskCtx.fillRect(0, 0, w, h);
            }
            if (sendSealAlpha > 0.01) {
              const sg = unionMaskCtx.createRadialGradient(w * 0.5, h * 0.5, 32, w * 0.5, h * 0.5, 245);
              sg.addColorStop(0, `rgba(0,0,0,${sendSealAlpha.toFixed(3)})`);
              sg.addColorStop(0.66, `rgba(0,0,0,${(sendSealAlpha * 0.84).toFixed(3)})`);
              sg.addColorStop(1, "rgba(0,0,0,0)");
              unionMaskCtx.fillStyle = sg;
              unionMaskCtx.fillRect(0, 0, w, h);
            }

            lanternCtx.setTransform(1, 0, 0, 1, 0, 0);
            lanternCtx.clearRect(0, 0, lanternScratch.width, lanternScratch.height);
            lanternCtx.drawImage(filigreeBg, 0, 0);
            lanternCtx.globalCompositeOperation = "destination-in";
            lanternCtx.drawImage(unionMask, 0, 0);
            lanternCtx.globalCompositeOperation = "source-over";
            glassCtx.globalAlpha = centerDraftVis; glassCtx.drawImage(lanternScratch, 0, 0, w, h); glassCtx.globalAlpha = 1;

            sealScratchCtx.setTransform(1, 0, 0, 1, 0, 0);
            sealScratchCtx.clearRect(0, 0, sealScratch.width, sealScratch.height);
            sealScratchCtx.drawImage(filigreeSeal, 0, 0);
            sealScratchCtx.globalCompositeOperation = "destination-in";
            sealScratchCtx.drawImage(unionMask, 0, 0);
            sealScratchCtx.globalCompositeOperation = "source-over";
            sealCtx.globalAlpha = centerDraftVis; sealCtx.drawImage(sealScratch, 0, 0, w, h); sealCtx.globalAlpha = 1;

            if (ptr.lanternAlpha > 0.01) {
              const glow = glassCtx.createRadialGradient(ptr.x, ptr.y, 2, ptr.x, ptr.y, 118);
              glow.addColorStop(0, rgba(p.goldBright, ptr.lanternAlpha * (dark ? 0.17 : 0.12)));
              glow.addColorStop(0.55, rgba(p.redMain, ptr.lanternAlpha * (dark ? 0.11 : 0.06)));
              glow.addColorStop(1, rgba(p.redMain, 0));
              glassCtx.fillStyle = glow;
              glassCtx.fillRect(0, 0, w, h);
            }
            if (sendSealAlpha > 0.01) {
              const sglow = glassCtx.createRadialGradient(w * 0.5, h * 0.5, 4, w * 0.5, h * 0.5, 140);
              sglow.addColorStop(0, rgba(p.goldBright, sendSealAlpha * (dark ? 0.22 : 0.16)));
              sglow.addColorStop(0.55, rgba(p.redMain, sendSealAlpha * (dark ? 0.13 : 0.08)));
              sglow.addColorStop(1, rgba(p.redMain, 0));
              glassCtx.fillStyle = sglow;
              glassCtx.fillRect(0, 0, w, h);
            }
          }

          const sheenX = ptr.insideStage ? clamp(ptr.x, 30, w - 30) : w - 120;
          glassCtx.drawImage(topSheenSpr, sheenX - 200, 0, 400, 1.8);

          for (let i = glassGlows.length - 1; i >= 0; i--) {
            const gg = glassGlows[i]!;
            gg.age += dt;
            if (gg.age >= gg.life) {
              glassGlows.splice(i, 1);
              continue;
            }
            const pr = gg.age / gg.life;
            const env = Math.sin(clamp(pr, 0, 1) * Math.PI) * (1 - pr * 0.35);
            const rad = gg.radius * (0.65 + 0.45 * pr);
            const grd = glassCtx.createRadialGradient(gg.x, -4, 4, gg.x, 8, rad);
            grd.addColorStop(0, rgba(gg.isGold ? p.goldBright : p.fwOrange, env * (dark ? 0.32 : 0.22)));
            grd.addColorStop(0.5, rgba(p.redBright, env * (dark ? 0.14 : 0.09)));
            grd.addColorStop(1, rgba(p.redMain, 0));
            glassCtx.fillStyle = grd;
            glassCtx.fillRect(0, 0, w, h);
          }

          for (let i = foilFlashes.length - 1; i >= 0; i--) {
            const ff = foilFlashes[i]!;
            ff.age += dt;
            if (ff.age >= ff.life) {
              foilFlashes.splice(i, 1);
              continue;
            }
            for (const fl of ff.flecks) {
              const fa = ff.age - fl.delay;
              if (fa <= 0) continue;
              const lp = clamp(fa / (ff.life - fl.delay), 0, 1);
              const x = fl.x + fl.vx * fa + Math.sin(time * 4.5 + fl.rot) * 5;
              const y = fl.y + fl.vy * fa;
              if (y < -4 || y > h + 4) continue;
              const a = Math.sin(lp * Math.PI) * (0.5 + 0.5 * Math.abs(Math.cos(fl.rot + fa * fl.spin)));
              glassCtx.save();
              glassCtx.translate(x, y);
              glassCtx.rotate(fl.rot + fa * fl.spin);
              glassCtx.fillStyle = rgba(fl.isRed ? p.redBright : p.goldBright, a * (dark ? 0.9 : 0.78));
              glassCtx.fillRect(-fl.sz * 0.55, -fl.sz * 0.35, fl.sz * 1.1, fl.sz * 0.7);
              glassCtx.restore();
            }
          }

          glassDirty = hasActiveInterior;
        }

        // 2. Exterior sky
        const burstActive = rockets.length > 0 || sparks.length > 0 || flashes.length > 0 || burstsConf.length > 0;
        if (burstActive || skyHadBurst || dt === 0) {
          skyCtx.clearRect(0, 0, skyW, skyH);
          skyHadBurst = burstActive;
        } else {
          skyCtx.clearRect(0, 26, skyW, skyH - 26);
        }

        // Floating gold & vermilion confetti embers (exact 20 from v18)
        for (const em of confetti) {
          if (dt > 0) {
            em.x += (em.vx + Math.sin(time * 1.6 + em.phase) * 9) * dt;
            em.y += em.vy * dt;
            em.rot += em.spin * dt;
            if (em.y < 32) {
              em.y = roofY + 2;
              em.x = padX + Math.random() * w;
            }
            if (em.x < padX - 10) em.x = padX + w + 8;
            if (em.x > padX + w + 10) em.x = padX - 8;
          }
          const topFade = clamp((em.y - 24) / 36, 0, 1);
          const botFade = clamp((roofY - em.y) / 14, 0, 1);
          const shimmer = dt > 0 ? 0.55 + 0.45 * Math.sin(time * 4.2 + em.phase) : 0.8;
          const a = em.alpha * topFade * botFade * shimmer;
          if (a <= 0.01) continue;
          skyCtx.save();
          skyCtx.translate(em.x, em.y);
          skyCtx.rotate(em.rot);
          const sx = em.size * (0.4 + 0.6 * Math.abs(Math.cos(em.rot * 1.3)));
          skyCtx.fillStyle = rgba(em.isRed ? p.redPaper : p.goldBright, a * (dark ? 0.88 : 0.78));
          skyCtx.fillRect(-sx, -em.size * 0.55, sx * 2, em.size * 1.1);
          skyCtx.restore();
        }

        // Pre-baked left & right gold scroll hooks + Chinese knots + candlelight halos
        skyCtx.drawImage(bracketLeftSpr, padX + 4 - 32, roofY - 18);
        skyCtx.drawImage(bracketRightSpr, padX + w - 4 - 32, roofY - 18);

        if (dt <= 0) return;

        for (let i = burstsConf.length - 1; i >= 0; i--) {
          const cf = burstsConf[i]!;
          cf.age += dt;
          if (cf.age >= cf.life) {
            burstsConf.splice(i, 1);
            continue;
          }
          cf.vx *= Math.max(0, 1 - dt * 2.4);
          cf.vy *= Math.max(0, 1 - dt * 2.2);
          cf.vy += 46 * dt;
          cf.x += (cf.vx + Math.sin(time * 9 + cf.rot) * 14) * dt;
          cf.y += cf.vy * dt;
          cf.rot += cf.spin * dt;
          const fade = clamp(1 - Math.pow(cf.age / cf.life, 2), 0, 1);
          skyCtx.save();
          skyCtx.translate(cf.x, cf.y);
          skyCtx.rotate(cf.rot);
          const flutter = 0.35 + 0.65 * Math.abs(Math.cos(cf.rot * 1.6));
          skyCtx.fillStyle = rgba(cf.isGold ? p.goldBright : p.redPaper, fade * 0.94);
          skyCtx.fillRect(-cf.w * 0.5, -cf.h * 0.5 * flutter, cf.w, cf.h * flutter);
          skyCtx.restore();
        }

        for (let i = flashes.length - 1; i >= 0; i--) {
          const fl = flashes[i]!;
          fl.age += dt;
          if (fl.age >= fl.life) {
            flashes.splice(i, 1);
            continue;
          }
          const prog = fl.age / fl.life;
          const fade = (1 - prog) * (1 - prog);
          const r = fl.maxR * (0.45 + 0.55 * prog);
          const fg = skyCtx.createRadialGradient(fl.x, fl.y, 1, fl.x, fl.y, r);
          fg.addColorStop(0, rgba(p.goldBright, fade * (dark ? 0.3 : 0.16)));
          fg.addColorStop(0.55, rgba(p.redBright, fade * (dark ? 0.14 : 0.07)));
          fg.addColorStop(1, rgba(p.redBright, 0));
          skyCtx.fillStyle = fg;
          skyCtx.beginPath();
          skyCtx.arc(fl.x, fl.y, r, 0, Math.PI * 2);
          skyCtx.fill();
        }

        for (let i = rockets.length - 1; i >= 0; i--) {
          const rk = rockets[i]!;
          rk.age += dt;
          const prog = clamp(rk.age / rk.dur, 0, 1);
          const ease = 1 - Math.pow(1 - prog, 2.2);
          const cx = rk.x + (rk.tx - rk.x) * ease;
          const cy = rk.y + (rk.ty - rk.y) * ease;
          rk.trail.unshift({ x: cx, y: cy });
          if (rk.trail.length > 12) rk.trail.pop();
          for (let k = 0; k < rk.trail.length - 1; k++) {
            const a = rk.trail[k]!;
            const b = rk.trail[k + 1]!;
            const f = 1 - k / rk.trail.length;
            skyCtx.strokeStyle = rgba(p.fwGold, f * f * (dark ? 0.88 : 0.76));
            skyCtx.lineWidth = 1.3 * f;
            skyCtx.lineCap = "round";
            skyCtx.beginPath();
            skyCtx.moveTo(a.x, a.y);
            skyCtx.lineTo(b.x, b.y);
            skyCtx.stroke();
          }
          skyCtx.fillStyle = rgba(p.goldCore, 0.98);
          skyCtx.beginPath();
          skyCtx.arc(cx, cy, 1.4, 0, Math.PI * 2);
          skyCtx.fill();
          if (prog >= 1) {
            burstFirework(rk.tx, rk.ty, rk.style, rk.scale);
            rockets.splice(i, 1);
          }
        }

        for (let i = sparks.length - 1; i >= 0; i--) {
          const sp = sparks[i]!;
          sp.age += dt;
          if (sp.age >= sp.life) {
            sparks.splice(i, 1);
            continue;
          }
          const df = Math.max(0, 1 - dt * sp.drag);
          sp.vx *= df;
          sp.vy *= df;
          sp.vy += sp.grav * dt;
          sp.x += sp.vx * dt;
          sp.y += sp.vy * dt;
          sp.trail.unshift({ x: sp.x, y: sp.y });
          if (sp.trail.length > 18) sp.trail.pop();

          const prog = sp.age / sp.life;
          const crackle = prog > 0.62 ? 0.38 + 0.62 * Math.sin(time * 32 + sp.twinklePhase) : 1;
          const fade = (1 - prog * prog) * crackle * clamp((sp.y - 20) / 36, 0, 1);
          if (fade <= 0.01) continue;
          const col = p[sp.colorKey];

          if (sp.trail.length > 1) {
            for (let k = 0; k < sp.trail.length - 1; k++) {
              const a = sp.trail[k]!;
              const b = sp.trail[k + 1]!;
              const f = 1 - k / sp.trail.length;
              skyCtx.strokeStyle = rgba(col, fade * f * f * (dark ? 0.92 : 0.88));
              skyCtx.lineWidth = Math.max(0.38, sp.r * 1.18 * f);
              skyCtx.lineCap = "round";
              skyCtx.beginPath();
              skyCtx.moveTo(a.x, a.y);
              skyCtx.lineTo(b.x, b.y);
              skyCtx.stroke();
            }
          }
          const spr = sparkSprites[sp.colorKey];
          const hr = sp.r * 2.8;
          skyCtx.globalAlpha = fade;
          skyCtx.drawImage(spr, sp.x - hr, sp.y - hr, hr * 2, hr * 2);
        }
        skyCtx.globalAlpha = 1;

        stepLantern(leftLantern, leftLanternEl, leftTasselEl, dt);
        stepLantern(rightLantern, rightLanternEl, rightTasselEl, dt);
      },

      destroy() {
        window.removeEventListener("pointermove", onMove);
        overlay.innerHTML = "";
        cloudRoot.remove();
        sealCanvas.width = 0;
        sealCanvas.height = 0;
        sealCanvas.remove();
        staticGlass.width = 0;
        staticGlass.height = 0;
        staticSeal.width = 0;
        staticSeal.height = 0;
        lanternScratch.width = 0;
        lanternScratch.height = 0;
        sealScratch.width = 0;
        sealScratch.height = 0;
        unionMask.width = 0;
        unionMask.height = 0;
        if (filigreeBg) {
          filigreeBg.width = 0;
          filigreeBg.height = 0;
          filigreeBg = null;
        }
        if (filigreeSeal) {
          filigreeSeal.width = 0;
          filigreeSeal.height = 0;
          filigreeSeal = null;
        }
      },
    };
  },
};

export default springFestivalScene;
