import { RIDDLE_GLYPH } from "../assets/lantern/glyph";
import koiFishRaw from "../assets/lantern/koi-fish.svg?raw";
import skyLanternEmblemRaw from "../assets/lantern/sky-lantern-emblem.svg?raw";
import { clamp, ditherAlphaBand, isMotionPaused, measureDraftRight, mulberry, rgba, scopeSvgIds } from "../runtime";
import type { FestivalInstance, FestivalMountContext, FestivalSceneDef, RGB } from "../types";

type Palette = {
  pocketWarm: RGB;
  pocketSoft: RGB;
  rimGold: RGB;
  filigree: RGB;
  filigreeAccent: RGB;
  lanternTop: RGB;
  lanternMid: RGB;
  lanternCore: RGB;
  sparkGold: RGB;
  sparkCore: RGB;
  riddleRed: RGB;
  riddleDeep: RGB;
  jade: RGB;
  gold: RGB;
};

const PAL: { light: Palette; dark: Palette } = {
  light: {
    pocketWarm: [242, 152, 54],
    pocketSoft: [252, 204, 128],
    rimGold: [218, 136, 44],
    filigree: [192, 114, 34],
    filigreeAccent: [212, 68, 42],
    lanternTop: [188, 56, 18],
    lanternMid: [238, 128, 30],
    lanternCore: [255, 244, 192],
    sparkGold: [232, 138, 28],
    sparkCore: [255, 244, 194],
    riddleRed: [198, 42, 36],
    riddleDeep: [134, 20, 22],
    jade: [74, 168, 134],
    gold: [232, 174, 62],
  },
  dark: {
    pocketWarm: [246, 152, 48],
    pocketSoft: [158, 76, 42],
    rimGold: [255, 206, 114],
    filigree: [252, 198, 96],
    filigreeAccent: [248, 114, 62],
    lanternTop: [214, 72, 22],
    lanternMid: [255, 164, 58],
    lanternCore: [255, 252, 224],
    sparkGold: [255, 196, 82],
    sparkCore: [255, 252, 226],
    riddleRed: [216, 48, 40],
    riddleDeep: [132, 18, 22],
    jade: [92, 202, 162],
    gold: [255, 212, 108],
  },
};

const PAD_X = 24;
const ROOF_Y = 168;
const SKY_H = 220;

let cachedRiddlePath: Path2D | null = null;
function getRiddlePath(): Path2D | null {
  if (typeof Path2D === "undefined") return null;
  if (!cachedRiddlePath) cachedRiddlePath = new Path2D(RIDDLE_GLYPH.d);
  return cachedRiddlePath;
}

function drawRiddleGlyph(g: CanvasRenderingContext2D, cx: number, cy: number, targetSize: number, color: string) {
  const p2d = getRiddlePath();
  if (!p2d) return;
  const [x0, y0, x1, y1] = RIDDLE_GLYPH.b;
  const sc = targetSize / Math.max(x1 - x0, y1 - y0);
  g.save();
  g.translate(cx, cy);
  g.scale(sc, -sc);
  g.translate(-(x0 + x1) * 0.5, -(y0 + y1) * 0.5);
  g.fillStyle = color;
  g.fill(p2d);
  g.restore();
}

function makeSkyLanternSprite(p: Palette, dark: boolean, withRibs: boolean): HTMLCanvasElement {
  // Logical radius 24 -> 96x96 canvas at 2x scale
  const c = document.createElement("canvas");
  c.width = 96;
  c.height = 96;
  const g = c.getContext("2d");
  if (!g) return c;
  g.scale(2, 2);
  g.translate(24, 24);

  const haloR = dark ? 20 : 16;
  const hg = g.createRadialGradient(0, 2, 1, 0, 2, haloR);
  hg.addColorStop(0, rgba(p.lanternCore, dark ? 0.42 : 0.28));
  hg.addColorStop(0.42, rgba(p.lanternMid, dark ? 0.22 : 0.16));
  hg.addColorStop(1, rgba(p.lanternMid, 0));
  g.fillStyle = hg;
  g.beginPath();
  g.arc(0, 2, haloR, 0, Math.PI * 2);
  g.fill();

  const pg = g.createRadialGradient(0, 5.5, 0.5, 0, -1, 12.5);
  pg.addColorStop(0, rgba(p.lanternCore, 0.98));
  pg.addColorStop(0.35, rgba(p.lanternMid, 0.95));
  pg.addColorStop(1, rgba(p.lanternTop, 0.9));
  g.fillStyle = pg;
  g.beginPath();
  g.moveTo(-6.2, -3.6);
  g.bezierCurveTo(-6.2, -7.4, -3.0, -8.8, 0, -8.8);
  g.bezierCurveTo(3.0, -8.8, 6.2, -7.4, 6.2, -3.6);
  g.bezierCurveTo(6.2, 0.2, 4.6, 4.0, 3.8, 6.8);
  g.quadraticCurveTo(0, 7.6, -3.8, 6.8);
  g.bezierCurveTo(-4.6, 4.0, -6.2, 0.2, -6.2, -3.6);
  g.closePath();
  g.fill();

  if (withRibs) {
    g.strokeStyle = rgba(p.lanternTop, 0.34);
    g.lineWidth = 0.55;
    g.beginPath();
    g.moveTo(-2.3, -8.5);
    g.quadraticCurveTo(-3.4, -1, -1.8, 6.8);
    g.moveTo(2.3, -8.5);
    g.quadraticCurveTo(3.4, -1, 1.8, 6.8);
    g.stroke();
  }

  g.fillStyle = rgba(p.lanternCore, 0.94);
  g.beginPath();
  g.arc(0, 6.3, 1.55, 0, Math.PI * 2);
  g.fill();
  return c;
}

function makeGlowSprite(inner: RGB, outer: RGB, innerA: number, midA: number, sz = 32): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = sz;
  c.height = sz;
  const g = c.getContext("2d");
  if (!g) return c;
  const r = sz * 0.5;
  const rg = g.createRadialGradient(r, r, r * 0.05, r, r, r);
  rg.addColorStop(0, rgba(inner, innerA));
  rg.addColorStop(0.5, rgba(outer, midA));
  rg.addColorStop(1, rgba(outer, 0));
  g.fillStyle = rg;
  g.fillRect(0, 0, sz, sz);
  return c;
}

function drawRiddleTag(
  g: CanvasRenderingContext2D,
  anchorX: number,
  anchorY: number,
  ang: number,
  tasselAng: number,
  glow: number,
  p: Palette,
) {
  g.save();
  g.translate(anchorX, anchorY);

  g.strokeStyle = rgba(p.gold, 0.92);
  g.lineWidth = 1.2;
  g.beginPath();
  g.arc(0, -1.5, 2.8, Math.PI * 0.9, Math.PI * 2.15);
  g.stroke();
  g.beginPath();
  g.moveTo(0, -1.5);
  g.lineTo(-4.5, 1.8);
  g.stroke();

  g.translate(-4.5, 1.8);
  g.rotate(ang);

  g.fillStyle = rgba(p.jade, 0.96);
  g.beginPath();
  g.arc(0, 2.4, 2.2, 0, Math.PI * 2);
  g.fill();
  g.fillStyle = "rgba(255,255,255,0.58)";
  g.beginPath();
  g.arc(-0.7, 1.7, 0.75, 0, Math.PI * 2);
  g.fill();

  if (glow > 0.02) {
    const rg = g.createRadialGradient(0, 14, 1, 0, 14, 18);
    rg.addColorStop(0, rgba(p.gold, 0.42 * glow));
    rg.addColorStop(1, rgba(p.gold, 0));
    g.fillStyle = rg;
    g.beginPath();
    g.arc(0, 14, 18, 0, Math.PI * 2);
    g.fill();
  }

  const sg = g.createLinearGradient(-4.5, 5, 4.5, 23);
  sg.addColorStop(0, rgba(p.riddleRed, 0.98));
  sg.addColorStop(1, rgba(p.riddleDeep, 0.98));
  g.fillStyle = sg;
  g.beginPath();
  g.roundRect(-5.6, 5.0, 11.2, 18.2, 2.4);
  g.fill();

  g.strokeStyle = rgba(p.gold, 0.88);
  g.lineWidth = 0.7;
  g.beginPath();
  g.roundRect(-4.3, 6.2, 8.6, 15.8, 1.3);
  g.stroke();

  drawRiddleGlyph(g, 0, 14.1, 8.2, rgba(p.lanternCore, 0.96));

  g.fillStyle = rgba(p.gold, 0.96);
  g.beginPath();
  g.arc(0, 24.4, 1.5, 0, Math.PI * 2);
  g.fill();

  g.translate(0, 25.0);
  g.rotate(tasselAng);
  g.strokeStyle = rgba(p.riddleRed, 0.94);
  g.lineCap = "round";
  for (const [dx, len, lw] of [
    [-1.6, 8.6, 0.85],
    [0, 9.8, 1.0],
    [1.6, 8.6, 0.85],
  ] as const) {
    g.lineWidth = lw;
    g.beginPath();
    g.moveTo(0, 0);
    g.quadraticCurveTo(dx * 0.6, len * 0.5, dx, len);
    g.stroke();
  }
  g.restore();
}

type BgLantern = {
  x: number;
  y: number;
  vy: number;
  swayAmp: number;
  swayFreq: number;
  phase: number;
  sc: number;
  depth: number;
  baseAlpha: number;
};

type HeroLantern = {
  x: number;
  y: number;
  vx: number;
  vy: number;
  sc: number;
  targetSc: number;
  age: number;
  life: number;
  phase: number;
};

type Spark = {
  x: number;
  y: number;
  vx: number;
  vy: number;
  g: number;
  r: number;
  age: number;
  life: number;
  trail: [number, number][];
};

type GlassMote = {
  x: number;
  y: number;
  vy: number;
  r: number;
  phase: number;
  alpha: number;
};

type WashEmber = {
  x: number;
  y: number;
  vx: number;
  vy: number;
  r: number;
  phase: number;
  delay: number;
};

type LanternWash = {
  age: number;
  life: number;
  embers: WashEmber[];
};


const LANTERN_RIDDLES: readonly (readonly [string, string])[] = [
  ["白白胖胖水中漂，甜甜蜜蜜心里藏（打一节令美食）", "谜底：汤圆"],
  ["红纸糊身竹作骨，一缕烛火送清风（打一上元物件）", "谜底：孔明灯"],
  ["十五的月亮照高楼，千门万户挂银钩（打一传统节日）", "谜底：元宵节"],
  ["身披金鳞不游海，摇尾穿梭灯市中（打一非遗花灯）", "谜底：鱼灯"],
];

const lanternScene: FestivalSceneDef = {
  id: "lantern",
  sendEmblem(scope) {
    return scopeSvgIds(skyLanternEmblemRaw, scope);
  },

  mount(ctx: FestivalMountContext): FestivalInstance {
    const { host, skyCanvas, glassCanvas, clip, overlay, scope, getDark, getQuiet, wake } = ctx;
    const skyCtx = skyCanvas.getContext("2d")!;
    const glassCtx = glassCanvas.getContext("2d")!;

    // Clipped Koi fish lantern vignette revealed under cursor spotlight (no unregistered inline CSS vars)
    const fishStage = document.createElement("span");
    fishStage.className = "fx-lantern-fish-stage";
    fishStage.setAttribute("aria-hidden", "true");
    const fishLight = document.createElement("span");
    fishLight.className = "fx-lantern-fish-light";
    fishLight.setAttribute("aria-hidden", "true");
    fishLight.innerHTML = scopeSvgIds(koiFishRaw, `${scope}-koi`);
    fishStage.append(fishLight);
    clip.append(fishStage);

    // Clickable hanging riddle tag (strictly left of attach button x<=8px) & on-demand pop-up riddle bar
    const riddleHit = document.createElement("button");
    riddleHit.type = "button";
    riddleHit.tabIndex = -1;
    riddleHit.className = "fx-lantern-riddle-hit";
    riddleHit.title = "拨动灯谜玉穗签，换一条上元灯谜";

    const riddleBar = document.createElement("div");
    riddleBar.className = "fx-lantern-riddle-bar";
    const riddleText = document.createElement("span");
    riddleText.className = "fx-lantern-riddle-text";
    const riddlePrefix = document.createElement("span");
    riddlePrefix.className = "fx-lantern-riddle-prefix";
    riddlePrefix.textContent = "上元灯谜：";
    const riddleQ = document.createElement("strong");
    riddleText.append("🏮 ", riddlePrefix, riddleQ);
    const riddleAns = document.createElement("button");
    riddleAns.type = "button";
    riddleAns.tabIndex = -1;
    riddleAns.className = "fx-lantern-riddle-ans";
    riddleAns.textContent = "点击看谜底";
    riddleBar.append(riddleText, riddleAns);
    overlay.append(riddleHit, riddleBar);

    let riddleOpen = false;
    let riddleIdx = -1;
    const setRiddleOpen = (open: boolean) => {
      riddleOpen = open;
      riddleBar.classList.toggle("open", open);
    };
    const showRiddleAt = (idx: number) => {
      const pair = LANTERN_RIDDLES[idx % LANTERN_RIDDLES.length]!;
      riddleQ.textContent = pair[0];
      riddleAns.textContent = "点击看谜底";
      setRiddleOpen(true);
    };
    riddleHit.addEventListener("click", (e) => {
      e.stopPropagation();
      riddleIdx = (riddleIdx + 1) % LANTERN_RIDDLES.length;
      showRiddleAt(riddleIdx);
      if (!isMotionPaused(host)) {
        tag.angV = clamp(tag.angV + 3.8, -5.5, 5.5);
        tag.glow = 1;
        for (let i = 0; i < 6; i++) {
          const a = -Math.PI * 0.8 + Math.random() * Math.PI * 1.4;
          const spd = 16 + Math.random() * 24;
          sparks.push({
            x: PAD_X + 5,
            y: ROOF_Y + 18,
            vx: Math.cos(a) * spd,
            vy: Math.sin(a) * spd - 10,
            g: 36,
            r: 0.9 + Math.random() * 1.0,
            age: 0,
            life: 0.45 + Math.random() * 0.25,
            trail: [],
          });
        }
        wake?.(0.9);
      }
    });
    riddleAns.addEventListener("click", (e) => {
      e.stopPropagation();
      if (riddleIdx >= 0) {
        riddleAns.textContent = LANTERN_RIDDLES[riddleIdx % LANTERN_RIDDLES.length]![1];
      }
    });

    let dark = getDark();
    let skyDpr = 1;
    let glassDpr = 1;
    let w = 0;
    let h = 48;
    let skyW = 0;
    let time = 0;
    let coverAlpha = 1;
    let lastFishOpacity = "";
    let lastFishMask = "";
    let lastFishLit = false;

    const bgLanterns: BgLantern[] = [];
    const heroLanterns: HeroLantern[] = [];
    const sparks: Spark[] = [];
    const glassMotes: GlassMote[] = [];
    const lanternWashes: LanternWash[] = [];

    const ptr = { x: -999, y: -999, vx: 0, vy: 0, insideBox: false, lanternAlpha: 0, moveTimer: 0, animTimer: 0 };
    const tag = { ang: 0.04, angV: 0, tasselAng: 0.03, tasselV: 0, glow: 0 };
    let nextRain = 12 + Math.random() * 10;

    // Pre-baked offscreen buffers
    const staticGlass = document.createElement("canvas");
    const skyGlowBuf = document.createElement("canvas");
    let lanternSpriteSmall = makeSkyLanternSprite(dark ? PAL.dark : PAL.light, dark, false);
    let lanternSpriteBig = makeSkyLanternSprite(dark ? PAL.dark : PAL.light, dark, true);
    let moteSprite = makeGlowSprite((dark ? PAL.dark : PAL.light).lanternCore, (dark ? PAL.dark : PAL.light).pocketWarm, 1, 0.55, 32);
    let emberSprite = makeGlowSprite((dark ? PAL.dark : PAL.light).lanternCore, (dark ? PAL.dark : PAL.light).sparkGold, 0.96, 0.54, 32);
    let spotSprite = makeGlowSprite((dark ? PAL.dark : PAL.light).rimGold, (dark ? PAL.dark : PAL.light).pocketWarm, dark ? 0.16 : 0.13, dark ? 0.07 : 0.05, 128);

    function rebuildSprites() {
      const p = dark ? PAL.dark : PAL.light;
      lanternSpriteSmall = makeSkyLanternSprite(p, dark, false);
      lanternSpriteBig = makeSkyLanternSprite(p, dark, true);
      moteSprite = makeGlowSprite(p.lanternCore, p.pocketWarm, 1, 0.55, 32);
      emberSprite = makeGlowSprite(p.lanternCore, p.sparkGold, dark ? 0.96 : 0.88, dark ? 0.56 : 0.44, 32);
      spotSprite = makeGlowSprite(p.rimGold, p.pocketWarm, dark ? 0.16 : 0.13, dark ? 0.07 : 0.05, 128);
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
      const pocket = sctx.createRadialGradient(w - 30, h * 0.52, 4, w - 58, h * 0.5, 210);
      pocket.addColorStop(0, rgba(p.pocketWarm, dark ? 0.3 : 0.22));
      pocket.addColorStop(0.45, rgba(p.pocketSoft, dark ? 0.13 : 0.11));
      pocket.addColorStop(1, rgba(p.pocketSoft, 0));
      sctx.fillStyle = pocket;
      sctx.fillRect(0, 0, w, h);
      ditherAlphaBand(sctx, Math.floor(Math.max(0, w - 275) * glassDpr), cw, ch);
    }

    function rebuildSkyGlow() {
      if (skyW < 10) return;
      const gh = ROOF_Y + 12;
      skyGlowBuf.width = Math.max(1, Math.round(skyW * skyDpr));
      skyGlowBuf.height = Math.max(1, Math.round(gh * skyDpr));
      const g = skyGlowBuf.getContext("2d");
      if (!g) return;
      g.setTransform(skyDpr, 0, 0, skyDpr, 0, 0);
      const p = dark ? PAL.dark : PAL.light;
      const sg = g.createRadialGradient(PAD_X + w * 0.62, ROOF_Y - 22, 10, PAD_X + w * 0.58, ROOF_Y - 10, 260);
      sg.addColorStop(0, rgba(p.pocketWarm, dark ? 0.11 : 0.08));
      sg.addColorStop(1, rgba(p.pocketWarm, 0));
      g.fillStyle = sg;
      g.fillRect(0, 0, skyW, gh);
      const fade = g.createLinearGradient(0, ROOF_Y - 10, 0, gh);
      fade.addColorStop(0, "black");
      fade.addColorStop(1, "transparent");
      g.globalCompositeOperation = "destination-in";
      g.fillStyle = fade;
      g.fillRect(0, 0, skyW, gh);
    }

    function fitFish() {
      if (w < 10) return;
      const right = measureDraftRight(host);
      if (right <= 0) {
        coverAlpha = 1;
        return;
      }
      const fishLeft = w * 0.5 - 46;
      coverAlpha = clamp((fishLeft - (right + 6)) / 36, 0, 1);
    }

    function updateFishDom(effAlpha: number) {
      const lit = effAlpha > 0.01 && !isMotionPaused(host);
      if (lit !== lastFishLit) {
        fishStage.classList.toggle("lit", lit);
        lastFishLit = lit;
      }
      const opStr = effAlpha > 0.008 ? effAlpha.toFixed(3) : "0";
      if (opStr !== lastFishOpacity) {
        fishStage.style.opacity = opStr;
        lastFishOpacity = opStr;
      }
      if (effAlpha > 0.008) {
        const mask = `radial-gradient(circle 176px at ${ptr.x.toFixed(1)}px ${ptr.y.toFixed(1)}px, rgba(0,0,0,1) 0%, rgba(0,0,0,0.76) 56%, rgba(0,0,0,0) 100%)`;
        if (mask !== lastFishMask) {
          fishStage.style.webkitMaskImage = mask;
          fishStage.style.maskImage = mask;
          lastFishMask = mask;
        }
      }
    }

    function launchWishLantern(ox?: number, oy?: number) {
      const lx = ox ?? PAD_X + w - 24;
      const ly = oy ?? ROOF_Y + 2;
      heroLanterns.push({
        x: lx,
        y: ly,
        vx: -8 - Math.random() * 14,
        vy: -(24 + Math.random() * 12),
        sc: 0.65,
        targetSc: 1.06 + Math.random() * 0.18,
        age: 0,
        life: 4.8 + Math.random() * 1.2,
        phase: Math.random() * Math.PI * 2,
      });
      for (let i = 0; i < 10; i++) {
        sparks.push({
          x: lx + (Math.random() - 0.5) * 14,
          y: ly + (Math.random() - 0.5) * 6,
          vx: (Math.random() - 0.5) * 32,
          vy: -(18 + Math.random() * 32),
          g: 28,
          r: 0.9 + Math.random() * 1.1,
          age: 0,
          life: 0.75 + Math.random() * 0.45,
          trail: [],
        });
      }
    }

    function triggerStarRain(cx?: number) {
      const ox = cx ?? PAD_X + w * (0.3 + Math.random() * 0.42);
      const oy = ROOF_Y - 78 + Math.random() * 16;
      for (let i = 0; i < 18; i++) {
        const spread = (i / 17 - 0.5) * 2 + (Math.random() - 0.5) * 0.22;
        sparks.push({
          x: ox + spread * 48,
          y: oy + Math.abs(spread) * 10 + (Math.random() - 0.5) * 8,
          vx: spread * (16 + Math.random() * 14),
          vy: -(8 + Math.random() * 12) + Math.abs(spread) * 6,
          g: 30 + Math.random() * 14,
          r: 0.95 + Math.random() * 1.15,
          age: 0,
          life: 1.28 + Math.random() * 0.52,
          trail: [],
        });
      }
    }

    function blitSkyLantern(x: number, y: number, sc: number, tilt: number, flick: number, alpha: number) {
      if (alpha <= 0.01) return;
      const spr = sc >= 0.72 ? lanternSpriteBig : lanternSpriteSmall;
      skyCtx.save();
      skyCtx.translate(x, y);
      if (tilt) skyCtx.rotate(tilt);
      skyCtx.globalAlpha = clamp(alpha * (0.94 + flick * 0.06), 0, 1);
      const half = 24 * sc;
      skyCtx.drawImage(spr, -half, -half, half * 2, half * 2);
      skyCtx.restore();
    }

    let lastPx = 0;
    let lastPy = 0;
    const onMove = (e: PointerEvent) => {
      if (isMotionPaused(host)) return;
      const br = host.getBoundingClientRect();
      const nx = e.clientX - br.left;
      const ny = e.clientY - br.top;
      const inStage = nx >= -34 && nx <= br.width + 34 && ny >= -116 && ny <= br.height + 18;
      if (!inStage) {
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
      ptr.insideBox = nx >= 0 && nx <= br.width && ny >= 0 && ny <= br.height;
      if (moved) { ptr.moveTimer = 0.28; if (ptr.insideBox) ptr.animTimer = 0.65; }

      if (nx > -20 && nx < 28 && ny > -8 && ny < 42 && Math.abs(ptr.vx) > 10) {
        tag.angV = clamp(tag.angV + ptr.vx * 0.015, -3.2, 3.2);
        tag.glow = Math.min(1, tag.glow + 0.35);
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

        rebuildStaticGlass();
        rebuildSkyGlow();
        fitFish();

        if (!bgLanterns.length) {
          const rnd = mulberry(20260303);
          for (let i = 0; i < 14; i++) {
            const depth = i < 6 ? 0 : i < 11 ? 1 : 2;
            const sc = depth === 0 ? 0.34 + rnd() * 0.14 : depth === 1 ? 0.54 + rnd() * 0.16 : 0.76 + rnd() * 0.16;
            bgLanterns.push({
              x: PAD_X + 26 + rnd() * Math.max(40, w - 52),
              y: 42 + rnd() * (ROOF_Y - 52),
              vy: -(4.5 + depth * 2.8 + rnd() * 2.4),
              swayAmp: 3.5 + rnd() * 5.0,
              swayFreq: 0.45 + rnd() * 0.45,
              phase: rnd() * Math.PI * 2,
              sc,
              depth,
              baseAlpha: depth === 0 ? 0.52 : depth === 1 ? 0.72 : 0.88,
            });
          }
          for (let i = 0; i < 8; i++) {
            glassMotes.push({
              x: w * 0.66 + rnd() * (w * 0.3),
              y: 6 + rnd() * Math.max(8, h - 12),
              vy: -(3.2 + rnd() * 4.5),
              r: 0.55 + rnd() * 0.9,
              phase: rnd() * Math.PI * 2,
              alpha: 0.28 + rnd() * 0.34,
            });
          }
        }
      },

      onThemeChange(nd: boolean) {
        if (nd === dark) return;
        dark = nd;
        rebuildSprites();
        rebuildStaticGlass();
        rebuildSkyGlow();
      },

      onInput() {
        fitFish();
        if (riddleOpen && (measureDraftRight(host) > 0 || getQuiet())) setRiddleOpen(false);
      },

      onBurst() {
        if (riddleOpen) setRiddleOpen(false);
        if (isMotionPaused(host)) return;
        const embers: WashEmber[] = [];
        for (let i = 0; i < 18; i++) {
          embers.push({
            x: w * (0.14 + Math.pow(Math.random(), 0.65) * 0.82),
            y: h - 2 + Math.random() * 10,
            vx: (Math.random() - 0.5) * 18 - 8,
            vy: -(24 + Math.random() * 34),
            r: 0.9 + Math.random() * 1.45,
            phase: Math.random() * Math.PI * 2,
            delay: Math.random() * 0.18,
          });
        }
        lanternWashes.push({ age: 0, life: 1.22, embers });
        launchWishLantern(PAD_X + w - 24, ROOF_Y - 2);
        triggerStarRain(PAD_X + w - 115);
        tag.angV -= 2.2;
        tag.glow = 1.0;
      },

      isInteractive() {
        const target = ptr.insideBox ? 1 : 0;
        const lanternTransitioning = Math.abs(target - ptr.lanternAlpha) > 0.015;
        return (
          ptr.moveTimer > 0 ||
          lanternTransitioning ||
          heroLanterns.length > 0 ||
          sparks.length > 0 ||
          lanternWashes.length > 0 ||
          tag.glow > 0.02 ||
          Math.abs(tag.angV) > 0.05
        );
      },

      resetMotion() {
        heroLanterns.length = 0;
        sparks.length = 0;
        lanternWashes.length = 0;
        ptr.insideBox = false;
        ptr.lanternAlpha = 0;
        ptr.moveTimer = 0;
        ptr.animTimer = 0;
        tag.ang = 0.04;
        tag.angV = 0;
        tag.tasselAng = 0.03;
        tag.tasselV = 0;
        tag.glow = 0;
        updateFishDom(0);
      },

      step(dt: number) {
        if (w < 10) return;
        const nd = getDark();
        if (nd !== dark) {
          dark = nd;
          rebuildSprites();
          rebuildStaticGlass();
          rebuildSkyGlow();
        }
        const p = dark ? PAL.dark : PAL.light;
        const paused = dt === 0 || isMotionPaused(host);
        time += dt;
        if (ptr.moveTimer > 0) ptr.moveTimer = Math.max(0, ptr.moveTimer - dt);
        if (ptr.animTimer > 0) ptr.animTimer = Math.max(0, ptr.animTimer - dt);

        const targetAlpha = ptr.insideBox && !paused ? 1 : 0;
        ptr.lanternAlpha += (targetAlpha - ptr.lanternAlpha) * Math.min(1, dt * 7);
        if (Math.abs(targetAlpha - ptr.lanternAlpha) < 0.002) ptr.lanternAlpha = targetAlpha;

        if (!paused && !getQuiet()) {
          nextRain -= dt;
          if (nextRain <= 0) {
            triggerStarRain();
            nextRain = 15 + Math.random() * 12;
          }
        }

        // === 1. GLASS LAYER ===
        glassCtx.clearRect(0, 0, w, h);
        glassCtx.drawImage(staticGlass, 0, 0, w, h);

        // 8 drifting warm motes on right pocket (pre-baked sprite, 0 per-frame gradients)
        for (const m of glassMotes) {
          if (!paused) {
            m.y += m.vy * dt;
            if (m.y < -4) {
              m.y = h + 4;
              m.x = w * 0.66 + Math.random() * (w * 0.3);
            }
          }
          const edgeFade = clamp((m.x - w * 0.42) / (w * 0.18), 0, 1) * clamp((w - 48 - m.x) / 28, 0, 1);
          const a = m.alpha * edgeFade * (0.65 + 0.35 * Math.sin(time * 2.4 + m.phase)) * (dark ? 0.85 : 0.72);
          if (a <= 0.02) continue;
          const r = m.r * 3.2;
          glassCtx.globalAlpha = a;
          glassCtx.drawImage(moteSprite, m.x - r, m.y - r, r * 2, r * 2);
        }
        glassCtx.globalAlpha = 1;

        // Cursor-lantern spotlight illuminating glass & Toshiko Koi fish
        if (ptr.lanternAlpha > 0.008) {
          glassCtx.globalAlpha = ptr.lanternAlpha;
          glassCtx.drawImage(spotSprite, ptr.x - 128, ptr.y - 128, 256, 256);
          glassCtx.globalAlpha = 1;
        }
        updateFishDom(ptr.lanternAlpha * coverAlpha);

        // Send thermal bloom + rising golden updraft embers
        for (let i = lanternWashes.length - 1; i >= 0; i--) {
          const lw = lanternWashes[i]!;
          lw.age += dt;
          if (lw.age >= lw.life) {
            lanternWashes.splice(i, 1);
            continue;
          }
          const prog = lw.age / lw.life;
          const env = Math.sin(clamp(prog, 0, 1) * Math.PI);
          const riseY = h + 14 - (1 - Math.pow(1 - prog, 2.0)) * (h + 26);

          const ug = glassCtx.createRadialGradient(w - 52 - prog * 95, riseY, 6, w - 70 - prog * 95, riseY + 8, w * 0.48);
          ug.addColorStop(0, rgba(p.lanternCore, env * (dark ? 0.34 : 0.26)));
          ug.addColorStop(0.45, rgba(p.lanternMid, env * (dark ? 0.18 : 0.14)));
          ug.addColorStop(1, rgba(p.pocketWarm, 0));
          glassCtx.fillStyle = ug;
          glassCtx.fillRect(0, 0, w, h);

          const vg = glassCtx.createLinearGradient(0, riseY + 28, 0, riseY - 22);
          vg.addColorStop(0, rgba(p.lanternMid, 0));
          vg.addColorStop(0.48, rgba(p.rimGold, env * (dark ? 0.26 : 0.18)));
          vg.addColorStop(1, rgba(p.lanternCore, 0));
          glassCtx.fillStyle = vg;
          glassCtx.fillRect(0, 0, w, h);

          for (const em of lw.embers) {
            const ea = lw.age - em.delay;
            if (ea <= 0) continue;
            const ep = clamp(ea / (lw.life - em.delay), 0, 1);
            const ex = em.x + em.vx * ea + Math.sin(time * 5 + em.phase) * 3.5;
            const ey = em.y + em.vy * ea;
            if (ey < -6 || ey > h + 8) continue;
            const a = Math.sin(ep * Math.PI) * (0.65 + 0.35 * Math.sin(time * 9 + em.phase));
            const er = em.r * 3.2;
            glassCtx.globalAlpha = a;
            glassCtx.drawImage(emberSprite, ex - er, ey - er, er * 2, er * 2);
          }
          glassCtx.globalAlpha = 1;
        }

        // === 2. OVERHEAD SKY STAGE ===
        skyCtx.clearRect(0, 0, skyW, SKY_H);
        skyCtx.drawImage(skyGlowBuf, 0, 0, skyW, ROOF_Y + 12);

        for (const l of bgLanterns) {
          if (!paused) {
            l.y += l.vy * dt;
            if (l.y < 14) {
              l.y = ROOF_Y + 6;
              l.x = PAD_X + 26 + Math.random() * Math.max(40, w - 52);
            }
          }
          const lx = l.x + Math.sin(time * l.swayFreq + l.phase) * l.swayAmp;
          const topFade = clamp((l.y - 18) / 38, 0, 1);
          const botFade = clamp((ROOF_Y + 6 - l.y) / 24, 0, 1);
          const flick = 0.5 + 0.5 * Math.sin(time * 5.2 + l.phase * 2.1);
          const tilt = Math.cos(time * l.swayFreq + l.phase) * 0.07;
          blitSkyLantern(lx, l.y, l.sc, tilt, flick, l.baseAlpha * topFade * botFade);
        }

        for (let i = heroLanterns.length - 1; i >= 0; i--) {
          const hl = heroLanterns[i]!;
          hl.age += dt;
          if (hl.age >= hl.life || hl.y < 6) {
            heroLanterns.splice(i, 1);
            continue;
          }
          hl.x += (hl.vx + Math.sin(time * 1.4 + hl.phase) * 8) * dt;
          hl.vx *= Math.pow(0.55, dt);
          hl.y += hl.vy * dt;
          hl.sc += (hl.targetSc - hl.sc) * Math.min(1, dt * 3.8);
          const fadeIn = clamp(hl.age / 0.25, 0, 1);
          const fadeOut = clamp((hl.y - 16) / 42, 0, 1) * clamp((hl.life - hl.age) / 0.8, 0, 1);
          const flick = 0.5 + 0.5 * Math.sin(time * 6.4 + hl.phase);
          blitSkyLantern(hl.x, hl.y, hl.sc, hl.vx * 0.008, flick, fadeIn * fadeOut * 0.98);
        }

        for (let i = sparks.length - 1; i >= 0; i--) {
          const sp = sparks[i]!;
          sp.age += dt;
          if (sp.age >= sp.life) {
            sparks.splice(i, 1);
            continue;
          }
          sp.trail.push([sp.x, sp.y]);
          if (sp.trail.length > 11) sp.trail.shift();
          sp.vy += sp.g * dt;
          sp.vx *= Math.pow(0.42, dt);
          sp.x += sp.vx * dt;
          sp.y += sp.vy * dt;
          const a = Math.pow(1 - sp.age / sp.life, 1.25) * clamp((sp.y - 18) / 36, 0, 1);
          if (sp.trail.length > 1) {
            skyCtx.strokeStyle = rgba(p.sparkGold, a * (dark ? 0.55 : 0.44));
            skyCtx.lineWidth = sp.r * 0.9;
            skyCtx.lineCap = "round";
            skyCtx.beginPath();
            skyCtx.moveTo(sp.trail[0]![0], sp.trail[0]![1]);
            for (let k = 1; k < sp.trail.length; k++) skyCtx.lineTo(sp.trail[k]![0], sp.trail[k]![1]);
            skyCtx.stroke();
          }
          skyCtx.fillStyle = rgba(p.sparkCore, a * (dark ? 0.96 : 0.88));
          skyCtx.beginPath();
          skyCtx.arc(sp.x, sp.y, sp.r * (0.65 + a * 0.45), 0, Math.PI * 2);
          skyCtx.fill();
        }

        // Left-corner hanging riddle jade-tassel slip (pointer-events: none, springs on hover brush & send)
        if (!paused) {
          tag.glow = Math.max(0, tag.glow - dt * 1.4);
          tag.angV += (-34 * tag.ang - 3.6 * tag.angV + Math.sin(time * 1.1) * 0.14) * dt;
          tag.ang = clamp(tag.ang + tag.angV * dt, -0.58, 0.58);
          tag.tasselV += (-46 * (tag.tasselAng - tag.ang * 0.45) - 4.2 * tag.tasselV) * dt;
          tag.tasselAng = clamp(tag.tasselAng + tag.tasselV * dt, -0.55, 0.55);
        }
        drawRiddleTag(skyCtx, PAD_X + 5, ROOF_Y + 3, tag.ang, tag.tasselAng, tag.glow, p);
      },

      destroy() {
        window.removeEventListener("pointermove", onMove);
        overlay.innerHTML = "";
        fishStage.remove();
        staticGlass.width = 0;
        staticGlass.height = 0;
        skyGlowBuf.width = 0;
        skyGlowBuf.height = 0;
      },
    };
  },
};

export default lanternScene;
