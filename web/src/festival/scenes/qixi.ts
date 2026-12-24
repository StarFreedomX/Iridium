import bridgeARaw from "../assets/qixi/bridge-a.svg?raw";
import cornerBlossomRaw from "../assets/qixi/corner-blossom.svg?raw";
import idleMagpieRaw from "../assets/qixi/idle-magpie.svg?raw";
import lockEmblemRaw from "../assets/qixi/lock-emblem.svg?raw";
import { clamp, ditherAlphaBand, isMotionPaused, measureDraftRight, mulberry, rgba, scopeSvgIds, smoothstep } from "../runtime";
import type { FestivalInstance, FestivalMountContext, FestivalSceneDef, RGB } from "../types";

type Palette = {
  pocketRose: RGB;
  pocketLilac: RGB;
  spotRose: RGB;
  spotLilac: RGB;
  mwBlue: RGB;
  mwLilac: RGB;
  mwRose: RGB;
  altair: RGB;
  vega: RGB;
  starSilver: RGB;
  starGold: RGB;
  starPink: RGB;
  magpieInk: RGB;
  magpieWing: RGB;
  pearl: RGB;
};

type StarColorKey = "altair" | "vega" | "starSilver" | "starGold" | "starPink";

const PAL: { light: Palette; dark: Palette } = {
  light: {
    pocketRose: [204, 108, 138],
    pocketLilac: [134, 114, 194],
    spotRose: [212, 126, 162],
    spotLilac: [148, 128, 212],
    mwBlue: [112, 136, 208],
    mwLilac: [164, 126, 198],
    mwRose: [214, 136, 168],
    altair: [92, 136, 214],
    vega: [214, 118, 152],
    starSilver: [118, 122, 186],
    starGold: [212, 156, 68],
    starPink: [206, 112, 146],
    magpieInk: [44, 54, 86],
    magpieWing: [94, 126, 174],
    pearl: [252, 246, 248],
  },
  dark: {
    pocketRose: [188, 92, 134],
    pocketLilac: [122, 112, 216],
    spotRose: [228, 152, 192],
    spotLilac: [164, 154, 244],
    mwBlue: [118, 154, 246],
    mwLilac: [168, 132, 242],
    mwRose: [236, 148, 192],
    altair: [188, 224, 255],
    vega: [255, 208, 226],
    starSilver: [218, 230, 255],
    starGold: [255, 228, 158],
    starPink: [246, 172, 206],
    magpieInk: [214, 226, 252],
    magpieWing: [146, 182, 242],
    pearl: [255, 248, 252],
  },
};

const PAD_X = 24;
const ROOF_Y = 168;
const SKY_H = 220;
const SEND_BRIDGE_LIFE = 1.65;

function makeStarSprite(col: RGB, haloScale: number): HTMLCanvasElement {
  // Logical star radius = 8, halo radius = 8 * haloScale -> size fits cleanly
  const r = 8;
  const hr = Math.ceil(r * haloScale);
  const sz = hr * 2 + 4;
  const c = document.createElement("canvas");
  c.width = sz;
  c.height = sz;
  const g = c.getContext("2d");
  if (!g) return c;
  const mid = sz * 0.5;
  if (haloScale > 0) {
    const hg = g.createRadialGradient(mid, mid, 0.2, mid, mid, hr);
    hg.addColorStop(0, rgba(col, 0.55));
    hg.addColorStop(0.4, rgba(col, 0.18));
    hg.addColorStop(1, rgba(col, 0));
    g.fillStyle = hg;
    g.beginPath();
    g.arc(mid, mid, hr, 0, Math.PI * 2);
    g.fill();
  }
  g.translate(mid, mid);
  g.fillStyle = rgba(col, 1);
  g.beginPath();
  g.moveTo(0, -r);
  g.quadraticCurveTo(r * 0.15, -r * 0.15, r, 0);
  g.quadraticCurveTo(r * 0.15, r * 0.15, 0, r);
  g.quadraticCurveTo(-r * 0.15, r * 0.15, -r, 0);
  g.quadraticCurveTo(-r * 0.15, -r * 0.15, 0, -r);
  g.closePath();
  g.fill();
  return c;
}

function makeSpotSprite(p: Palette, innerA: number, midA: number): HTMLCanvasElement {
  const sz = 160;
  const c = document.createElement("canvas");
  c.width = sz;
  c.height = sz;
  const g = c.getContext("2d");
  if (!g) return c;
  const r = sz * 0.5;
  const rg = g.createRadialGradient(r, r, r * 0.03, r, r, r);
  rg.addColorStop(0, rgba(p.spotRose, innerA));
  rg.addColorStop(0.52, rgba(p.spotLilac, midA));
  rg.addColorStop(1, rgba(p.pocketLilac, 0));
  g.fillStyle = rg;
  g.fillRect(0, 0, sz, sz);
  return c;
}

function drawSkyMagpie(
  g: CanvasRenderingContext2D,
  x: number,
  y: number,
  sc: number,
  dir: number,
  flap: number,
  p: Palette,
  dark: boolean,
  alpha: number,
) {
  if (alpha <= 0.01) return;
  g.save();
  g.translate(x, y);
  g.scale(dir * sc, sc);
  const wy = Math.sin(flap) * 2.4;

  g.fillStyle = rgba(p.magpieInk, alpha);
  g.beginPath();
  g.moveTo(6.2, -0.6);
  g.quadraticCurveTo(3.2, -2.1, 0.5, -1.0);
  g.quadraticCurveTo(-3.5, 0.4, -10.5, 1.8);
  g.quadraticCurveTo(-4.0, 2.2, 0.8, 1.5);
  g.quadraticCurveTo(3.8, 1.2, 6.2, -0.6);
  g.closePath();
  g.fill();

  g.fillStyle = rgba(p.magpieWing, alpha * 0.88);
  g.beginPath();
  g.moveTo(1.4, -0.8);
  g.quadraticCurveTo(-0.8, -6.5 + wy * 0.7, -5.8, -4.6 + wy);
  g.quadraticCurveTo(-2.6, -1.8 + wy * 0.4, -1.6, 0.2);
  g.closePath();
  g.fill();

  g.fillStyle = rgba(p.magpieInk, alpha * 0.96);
  g.beginPath();
  g.moveTo(2.2, -0.3);
  g.quadraticCurveTo(-1.2, -5.8 - wy * 0.8, -7.2, -2.8 - wy);
  g.quadraticCurveTo(-3.2, -0.6 - wy * 0.3, -1.4, 0.9);
  g.closePath();
  g.fill();

  g.fillStyle = rgba(p.pearl, alpha * (dark ? 0.65 : 0.78));
  g.beginPath();
  g.ellipse(0.6, 0.5, 1.8, 0.75, -0.1, 0, Math.PI * 2);
  g.fill();
  g.restore();
}

type MwStar = { t: number; dy: number; r: number; isStar: boolean; colorKey: "starPink" | "starGold" | "starSilver"; phase: number; freq: number; alpha: number };
type SkyMagpie = { x: number; baseY: number; dir: number; sc: number; vx: number; phase: number };
type Spark = { x: number; y: number; vx: number; vy: number; r: number; age: number; life: number; colorKey: "starPink" | "starGold" | "starSilver"; phase: number };
type SilkWave = { age: number; life: number };
type SkyConverge = { age: number; life: number; bloomDone: boolean };

const qixiScene: FestivalSceneDef = {
  id: "qixi",
  sendEmblem(scope) {
    return scopeSvgIds(lockEmblemRaw, scope);
  },

  mount(ctx: FestivalMountContext): FestivalInstance {
    const { host, skyCanvas, glassCanvas, clip, overlay, scope, getDark } = ctx;
    const skyCtx = skyCanvas.getContext("2d")!;
    const glassCtx = glassCanvas.getContext("2d")!;

    // 1) Top-left corner morning glory & red silk thread (overlay, pointer-events: none)
    const blossomEl = document.createElement("span");
    blossomEl.className = "fx-qx-blossom";
    blossomEl.setAttribute("aria-hidden", "true");
    blossomEl.innerHTML = scopeSvgIds(cornerBlossomRaw, `${scope}-bl`);
    overlay.append(blossomEl);

    // 2) Clipped idle right-pocket magpie & Plan-A Cowherd & Weaver Girl Bridge (zero inline CSS vars)
    const idleStage = document.createElement("div");
    idleStage.className = "fx-qx-idle-stage";
    idleStage.setAttribute("aria-hidden", "true");
    const idleWrap = document.createElement("div");
    idleWrap.className = "fx-qx-idle-wrap";
    const idleInner = document.createElement("div");
    idleInner.className = "fx-qx-idle-inner";
    idleInner.innerHTML = scopeSvgIds(idleMagpieRaw, `${scope}-im`);
    idleWrap.append(idleInner);
    idleStage.append(idleWrap);

    const bridgeStage = document.createElement("div");
    bridgeStage.className = "fx-qx-bridge-stage";
    bridgeStage.setAttribute("aria-hidden", "true");
    const bridgeWrap = document.createElement("div");
    bridgeWrap.className = "fx-qx-bridge-wrap";
    const bridgeInner = document.createElement("div");
    bridgeInner.className = "fx-qx-bridge-inner";
    bridgeInner.innerHTML = scopeSvgIds(bridgeARaw, `${scope}-bra`);
    bridgeWrap.append(bridgeInner);
    bridgeStage.append(bridgeWrap);
    clip.append(idleStage, bridgeStage);
    const idleWings = Array.from(idleStage.querySelectorAll<SVGGElement>(".magpie-wing"));
    let idleWingTick = 0;
    const lastIdleWing: string[] = idleWings.map(() => "");

    let dark = getDark();
    let skyDpr = 1;
    let glassDpr = 1;
    let w = 0;
    let h = 48;
    let skyW = 0;
    let time = 0;
    let coverAlpha = 1;
    let idleCoverAlpha = 1;
    let sendBridgeAge = -1;
    let blossomTimer: ReturnType<typeof setTimeout> | null = null;
    let glassDirty = true;
    let lastBridgeOp = "";
    let lastBridgeMask = "";
    let lastBridgeLit = false;
    let lastIdleOp = "";
    let lastIdleLit = false;

    const ptr = { x: -999, y: -999, insideBox: false, lanternAlpha: 0, moveTimer: 0, animTimer: 0 };
    const mwStars: MwStar[] = [];
    const skyMagpies: SkyMagpie[] = [];
    const sparks: Spark[] = [];
    const silkWaves: SilkWave[] = [];
    const skyConverges: SkyConverge[] = [];

    const mwX = (t: number) => PAD_X + w * (0.1 + 0.8 * t);
    const mwY = (t: number) => 140 - 44 * Math.sin(t * Math.PI) - 10 * (t - 0.5);

    // Pre-baked offscreen buffers
    const staticGlass = document.createElement("canvas");
    const milkyWayBuf = document.createElement("canvas");
    let starSprites: Record<StarColorKey, HTMLCanvasElement> = buildStarSprites(dark ? PAL.dark : PAL.light);
    let heroStarSprites: Record<"altair" | "vega" | "starGold", HTMLCanvasElement> = buildHeroSprites(dark ? PAL.dark : PAL.light);
    let hoverSpotSprite = makeSpotSprite(dark ? PAL.dark : PAL.light, dark ? 0.16 : 0.13, dark ? 0.11 : 0.07);
    let sendSpotSprite = makeSpotSprite(dark ? PAL.dark : PAL.light, dark ? 0.18 : 0.14, dark ? 0.13 : 0.08);

    function buildStarSprites(p: Palette): Record<StarColorKey, HTMLCanvasElement> {
      return {
        altair: makeStarSprite(p.altair, 2.4),
        vega: makeStarSprite(p.vega, 2.4),
        starSilver: makeStarSprite(p.starSilver, 2.2),
        starGold: makeStarSprite(p.starGold, 2.4),
        starPink: makeStarSprite(p.starPink, 2.2),
      };
    }

    function buildHeroSprites(p: Palette): Record<"altair" | "vega" | "starGold", HTMLCanvasElement> {
      return {
        altair: makeStarSprite(p.altair, 3.8),
        vega: makeStarSprite(p.vega, 3.8),
        starGold: makeStarSprite(p.starGold, 4.2),
      };
    }

    function rebuildSprites() {
      const p = dark ? PAL.dark : PAL.light;
      starSprites = buildStarSprites(p);
      heroStarSprites = buildHeroSprites(p);
      hoverSpotSprite = makeSpotSprite(p, dark ? 0.16 : 0.13, dark ? 0.11 : 0.07);
      sendSpotSprite = makeSpotSprite(p, dark ? 0.18 : 0.14, dark ? 0.13 : 0.08);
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

      const pocket = sctx.createRadialGradient(w - 38, h * 0.5, 6, w - 72, h * 0.5, 224);
      pocket.addColorStop(0, rgba(p.pocketRose, dark ? 0.3 : 0.14));
      pocket.addColorStop(0.55, rgba(p.pocketLilac, dark ? 0.15 : 0.07));
      pocket.addColorStop(1, rgba(p.pocketLilac, 0));
      sctx.fillStyle = pocket;
      sctx.fillRect(0, 0, w, h);

      const leftGlow = sctx.createRadialGradient(4, h * 0.45, 2, 12, h * 0.45, 58);
      leftGlow.addColorStop(0, rgba(p.pocketLilac, dark ? 0.14 : 0.05));
      leftGlow.addColorStop(1, rgba(p.pocketLilac, 0));
      sctx.fillStyle = leftGlow;
      sctx.fillRect(0, 0, 74, h);

      ditherAlphaBand(sctx, Math.floor(Math.max(0, w - 300) * glassDpr), cw, ch);
      glassDirty = true;
    }

    function rebuildMilkyWay() {
      if (skyW < 10) return;
      milkyWayBuf.width = Math.max(1, Math.round(skyW * skyDpr));
      milkyWayBuf.height = Math.max(1, Math.round(SKY_H * skyDpr));
      const g = milkyWayBuf.getContext("2d");
      if (!g) return;
      g.setTransform(skyDpr, 0, 0, skyDpr, 0, 0);
      const p = dark ? PAL.dark : PAL.light;

      const puffs = 14;
      for (let i = 0; i < puffs; i++) {
        const t = (i + 0.5) / puffs;
        const px = mwX(t);
        const py = mwY(t);
        const env = Math.sin(t * Math.PI);
        const rx = 56 + 22 * env;
        const ry = 20 + 8 * env;
        g.save();
        g.translate(px, py);
        g.rotate(-0.14 * (t - 0.5));
        g.scale(rx, ry);
        const ng = g.createRadialGradient(0, 0, 0, 0, 0, 1);
        const col = i % 3 === 0 ? p.mwRose : i % 2 === 0 ? p.mwBlue : p.mwLilac;
        const baseA = (dark ? 0.085 : 0.062) * env;
        ng.addColorStop(0, rgba(col, baseA));
        ng.addColorStop(0.55, rgba(col, baseA * 0.42));
        ng.addColorStop(1, rgba(col, 0));
        g.fillStyle = ng;
        g.beginPath();
        g.arc(0, 0, 1, 0, Math.PI * 2);
        g.fill();
        g.restore();
      }

      const ax = mwX(0.24);
      const ay = mwY(0.24) - 6;
      const vx = mwX(0.76);
      const vy = mwY(0.76) - 8;
      const cx = (ax + vx) * 0.5;
      const cy = Math.min(ay, vy) - 18;
      const arcG = g.createLinearGradient(ax, ay, vx, vy);
      arcG.addColorStop(0, rgba(p.altair, dark ? 0.28 : 0.22));
      arcG.addColorStop(0.5, rgba(p.starGold, dark ? 0.36 : 0.26));
      arcG.addColorStop(1, rgba(p.vega, dark ? 0.28 : 0.22));
      g.strokeStyle = arcG;
      g.lineWidth = 0.85;
      g.setLineDash([2.2, 4.5]);
      g.beginPath();
      g.moveTo(ax, ay);
      g.quadraticCurveTo(cx, cy, vx, vy);
      g.stroke();
      g.setLineDash([]);
    }

    function blitStar(g: CanvasRenderingContext2D, spr: HTMLCanvasElement, x: number, y: number, r: number, alpha: number) {
      if (alpha <= 0.01) return;
      const sc = r / 8;
      const hw = spr.width * 0.5 * sc;
      const hh = spr.height * 0.5 * sc;
      g.globalAlpha = clamp(alpha, 0, 1);
      g.drawImage(spr, x - hw, y - hh, hw * 2, hh * 2);
    }

    function fitBridge() {
      if (w < 10) return;
      const right = measureDraftRight(host);
      if (right <= 0) {
        coverAlpha = 1;
        idleCoverAlpha = 1;
        return;
      }
      const centerLeft = w * 0.5 - 88;
      coverAlpha = clamp((centerLeft - right) / 36, 0, 1);
      const idleLeft = w - 158;
      idleCoverAlpha = clamp((idleLeft - right) / 42, 0, 1);
    }

    function updateDom(effBridgeAlpha: number, sendBridgeAlpha: number, paused: boolean) {
      const ia = Math.max(0, 1 - 1.25 * effBridgeAlpha) * idleCoverAlpha;
      const idleStr = ia > 0.005 ? ia.toFixed(3) : "0";
      if (idleStr !== lastIdleOp) {
        idleStage.style.opacity = idleStr;
        lastIdleOp = idleStr;
      }
      const idleLit = ia > 0.01 && !paused;
      if (idleLit !== lastIdleLit) {
        idleStage.classList.toggle("lit", idleLit);
        lastIdleLit = idleLit;
      }

      const lit = effBridgeAlpha > 0.01 && coverAlpha > 0.01 && !paused;
      if (lit !== lastBridgeLit) {
        bridgeStage.classList.toggle("lit", lit);
        lastBridgeLit = lit;
      }
      if (effBridgeAlpha > 0.01 && coverAlpha > 0.005) {
        const opStr = coverAlpha.toFixed(3);
        if (opStr !== lastBridgeOp) {
          bridgeStage.style.opacity = opStr;
          lastBridgeOp = opStr;
        }
        const masks: string[] = [];
        if (ptr.lanternAlpha > 0.01) {
          const la = ptr.lanternAlpha;
          masks.push(
            `radial-gradient(circle 228px at ${ptr.x.toFixed(1)}px ${ptr.y.toFixed(1)}px, rgba(0,0,0,${la.toFixed(3)}) 0%, rgba(0,0,0,${(la * 0.82).toFixed(3)}) 58%, rgba(0,0,0,0) 100%)`,
          );
        }
        if (sendBridgeAlpha > 0.01) {
          const sa = sendBridgeAlpha;
          masks.push(
            `radial-gradient(circle 265px at 50% 50%, rgba(0,0,0,${sa.toFixed(3)}) 0%, rgba(0,0,0,${(sa * 0.88).toFixed(3)}) 66%, rgba(0,0,0,0) 100%)`,
          );
        }
        const mStr = masks.join(", ");
        if (mStr !== lastBridgeMask) {
          bridgeStage.style.webkitMaskImage = mStr;
          bridgeStage.style.maskImage = mStr;
          lastBridgeMask = mStr;
        }
      } else if (lastBridgeOp !== "0") {
        bridgeStage.style.opacity = "0";
        lastBridgeOp = "0";
      }
    }

    let lastPx = -999;
    let lastPy = -999;
    const onMove = (e: PointerEvent) => {
      if (isMotionPaused(host)) return;
      const r = host.getBoundingClientRect();
      const nx = e.clientX - r.left;
      const ny = e.clientY - r.top;
      const inside = nx >= 0 && nx <= r.width && ny >= 0 && ny <= r.height;
      if (!inside) {
        if (ptr.insideBox) {
          ptr.insideBox = false;
          glassDirty = true;
        }
        return;
      }
      const moved = Math.abs(nx - lastPx) > 0.35 || Math.abs(ny - lastPy) > 0.35;
      lastPx = nx;
      lastPy = ny;
      ptr.x = nx;
      ptr.y = ny;
      ptr.insideBox = true;
      if (moved) {
        ptr.moveTimer = 0.28;
        ptr.animTimer = 0.65;
        glassDirty = true;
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
        rebuildMilkyWay();
        fitBridge();

        if (!mwStars.length) {
          const rnd = mulberry(20260707);
          for (let i = 0; i < 48; i++) {
            const t = rnd();
            const spread = (rnd() - 0.5) * 32 * (0.55 + 0.45 * Math.sin(t * Math.PI));
            mwStars.push({
              t,
              dy: spread,
              r: i % 6 === 0 ? 2.2 + rnd() * 1.6 : 0.65 + rnd() * 0.95,
              isStar: i % 6 === 0,
              colorKey: i % 4 === 0 ? "starPink" : i % 3 === 0 ? "starGold" : "starSilver",
              phase: rnd() * Math.PI * 2,
              freq: 1.2 + rnd() * 2.0,
              alpha: (0.35 + rnd() * 0.52) * (0.45 + 0.55 * Math.sin(t * Math.PI)),
            });
          }
          const specs = [
            { xFrac: 0.34, y: 118, dir: 1, sc: 0.92, vx: 7.5, phase: 0.4 },
            { xFrac: 0.43, y: 102, dir: 1, sc: 0.78, vx: 6.2, phase: 2.1 },
            { xFrac: 0.65, y: 114, dir: -1, sc: 0.88, vx: -7.2, phase: 1.3 },
            { xFrac: 0.56, y: 99, dir: -1, sc: 0.74, vx: -5.8, phase: 3.6 },
          ];
          for (const sp of specs) {
            skyMagpies.push({
              x: PAD_X + w * sp.xFrac,
              baseY: sp.y,
              dir: sp.dir,
              sc: sp.sc,
              vx: sp.vx,
              phase: sp.phase,
            });
          }
        }
      },

      onThemeChange(nd: boolean) {
        if (nd === dark) return;
        dark = nd;
        rebuildSprites();
        rebuildStaticGlass();
        rebuildMilkyWay();
      },

      onInput() {
        fitBridge();
      },

      onBurst() {
        if (isMotionPaused(host)) return;
        silkWaves.push({ age: 0, life: 1.05 });
        skyConverges.push({ age: 0, life: 1.55, bloomDone: false });
        sendBridgeAge = 0;
        if (blossomTimer) clearTimeout(blossomTimer);
        blossomTimer = setTimeout(() => {
          blossomEl.classList.add("blooming");
          blossomTimer = setTimeout(() => {
            blossomEl.classList.remove("blooming");
            blossomTimer = null;
          }, 680);
        }, 460);
        glassDirty = true;
      },

      isInteractive() {
        const target = ptr.insideBox ? 1 : 0;
        const lanternTransitioning = Math.abs(target - ptr.lanternAlpha) > 0.015;
        return (
          ptr.moveTimer > 0 ||
          lanternTransitioning ||
          sendBridgeAge >= 0 ||
          silkWaves.length > 0 ||
          skyConverges.length > 0 ||
          sparks.length > 0
        );
      },

      resetMotion() {
        sendBridgeAge = -1;
        silkWaves.length = 0;
        skyConverges.length = 0;
        sparks.length = 0;
        ptr.insideBox = false;
        ptr.lanternAlpha = 0;
        ptr.moveTimer = 0;
        ptr.animTimer = 0;
        blossomEl.classList.remove("blooming");
        if (blossomTimer) {
          clearTimeout(blossomTimer);
          blossomTimer = null;
        }
        updateDom(0, 0, true);
        for (let i = 0; i < idleWings.length; i++) {
          idleWings[i]!.removeAttribute("transform");
          lastIdleWing[i] = "";
        }
        glassDirty = true;
      },

      step(dt: number) {
        if (w < 10) return;
        const nd = getDark();
        if (nd !== dark) {
          dark = nd;
          rebuildSprites();
          rebuildStaticGlass();
          rebuildMilkyWay();
        }
        const p = dark ? PAL.dark : PAL.light;
        const paused = dt === 0 || isMotionPaused(host);
        time += dt;
        if (ptr.moveTimer > 0) ptr.moveTimer = Math.max(0, ptr.moveTimer - dt);
        if (ptr.animTimer > 0) ptr.animTimer = Math.max(0, ptr.animTimer - dt);

        const prevLantern = ptr.lanternAlpha;
        const targetAlpha = ptr.insideBox && !paused ? 1 : 0;
        ptr.lanternAlpha += (targetAlpha - ptr.lanternAlpha) * Math.min(1, dt * 7);
        if (Math.abs(targetAlpha - ptr.lanternAlpha) < 0.002) ptr.lanternAlpha = targetAlpha;
        if (Math.abs(ptr.lanternAlpha - prevLantern) > 0.001) glassDirty = true;

        let sendBridgeAlpha = 0;
        if (sendBridgeAge >= 0) {
          sendBridgeAge += dt;
          glassDirty = true;
          if (sendBridgeAge >= SEND_BRIDGE_LIFE) {
            sendBridgeAge = -1;
          } else if (sendBridgeAge > 0.12) {
            const tIn = clamp((sendBridgeAge - 0.12) / 0.36, 0, 1);
            const tOut = sendBridgeAge > 0.92 ? clamp(1 - (sendBridgeAge - 0.92) / 0.73, 0, 1) : 1;
            sendBridgeAlpha = smoothstep(tIn) * smoothstep(tOut) * 0.92;
          }
        }
        const effBridgeAlpha = Math.max(ptr.lanternAlpha, sendBridgeAlpha);
        updateDom(effBridgeAlpha, sendBridgeAlpha, paused);

        // === 1. GLASS LAYER (zero redraws at idle or parked motionless cursor!) ===
        if (glassDirty || silkWaves.length > 0) {
          glassCtx.clearRect(0, 0, w, h);
          glassCtx.drawImage(staticGlass, 0, 0, w, h);

          if (effBridgeAlpha > 0.01) {
            if (ptr.lanternAlpha > 0.01) {
              glassCtx.globalAlpha = ptr.lanternAlpha;
              glassCtx.drawImage(hoverSpotSprite, ptr.x - 172, ptr.y - 172, 344, 344);
            }
            if (sendBridgeAlpha > 0.01) {
              glassCtx.globalAlpha = sendBridgeAlpha;
              glassCtx.drawImage(sendSpotSprite, w * 0.5 - 196, h * 0.5 - 196, 392, 392);
            }
            glassCtx.globalAlpha = 1;
          }

          for (let i = silkWaves.length - 1; i >= 0; i--) {
            const sw = silkWaves[i]!;
            sw.age += dt;
            if (sw.age >= sw.life) {
              silkWaves.splice(i, 1);
              continue;
            }
            const prog = sw.age / sw.life;
            const headX = w - 24 - (w - 44) * Math.min(1, Math.pow(prog * 1.25, 0.72));
            const tailX = w - 24 - (w - 44) * Math.max(0, Math.pow(Math.max(0, prog - 0.18) * 1.22, 0.85));
            const fade = Math.sin(Math.min(1, prog) * Math.PI);
            if (tailX - headX > 4) {
              const sg = glassCtx.createLinearGradient(headX, 0, tailX, 0);
              sg.addColorStop(0, rgba(p.starGold, fade * (dark ? 0.96 : 0.8)));
              sg.addColorStop(0.28, rgba(p.spotRose, fade * (dark ? 0.84 : 0.66)));
              sg.addColorStop(0.75, rgba(p.spotLilac, fade * (dark ? 0.44 : 0.3)));
              sg.addColorStop(1, rgba(p.spotLilac, 0));
              glassCtx.strokeStyle = sg;
              glassCtx.lineWidth = 2.0;
              glassCtx.lineCap = "round";
              glassCtx.beginPath();
              const steps = 28;
              for (let k = 0; k <= steps; k++) {
                const f = k / steps;
                const x = headX + (tailX - headX) * f;
                const y = h * 0.5 + Math.sin(x * 0.036 + prog * 7.5) * 8.5 * (1 - f * 0.45);
                if (k === 0) glassCtx.moveTo(x, y);
                else glassCtx.lineTo(x, y);
              }
              glassCtx.stroke();

              glassCtx.strokeStyle = rgba(p.starSilver, fade * (dark ? 0.52 : 0.34));
              glassCtx.lineWidth = 0.9;
              glassCtx.beginPath();
              for (let k = 0; k <= steps; k++) {
                const f = k / steps;
                const x = headX + (tailX - headX) * f;
                const y = h * 0.5 - Math.sin(x * 0.036 + prog * 7.5 - 0.7) * 6.5 * (1 - f * 0.45);
                if (k === 0) glassCtx.moveTo(x, y);
                else glassCtx.lineTo(x, y);
              }
              glassCtx.stroke();

              const headY = h * 0.5 + Math.sin(headX * 0.036 + prog * 7.5) * 8.5;
              blitStar(glassCtx, starSprites.starGold, headX, headY, 5.2 * fade, fade * 0.95);
              glassCtx.globalAlpha = 1;
            }
          }

          glassDirty = silkWaves.length > 0;
        }

        // === 2. EXTERIOR SKY STAGE ===
        skyCtx.clearRect(0, 0, skyW, SKY_H);
        skyCtx.drawImage(milkyWayBuf, 0, 0, skyW, SKY_H);

        // Stardust along Milky Way arch
        for (const st of mwStars) {
          const sx = mwX(st.t);
          const sy = clamp(mwY(st.t) + st.dy, 48, ROOF_Y - 12);
          const tw = 0.48 + 0.52 * Math.sin(time * st.freq + st.phase);
          const a = st.alpha * tw * (dark ? 0.94 : 0.68);
          if (st.isStar) {
            blitStar(skyCtx, starSprites[st.colorKey], sx, sy, st.r, a);
          } else {
            skyCtx.globalAlpha = 1;
            skyCtx.fillStyle = rgba(p[st.colorKey], a);
            skyCtx.beginPath();
            skyCtx.arc(sx, sy, st.r, 0, Math.PI * 2);
            skyCtx.fill();
          }
        }
        skyCtx.globalAlpha = 1;

        // Hero Twin Stars: Altair (牵牛星) & Vega (织女星)
        const ax = mwX(0.24);
        const ay = mwY(0.24) - 6;
        const vx = mwX(0.76);
        const vy = mwY(0.76) - 8;
        const cx = (ax + vx) * 0.5;
        const cy = Math.min(ay, vy) - 18;
        const aPulse = 0.84 + 0.16 * Math.sin(time * 2.1);
        const vPulse = 0.84 + 0.16 * Math.sin(time * 2.3 + 1.5);
        let starBoost = 0;
        for (const sc of skyConverges) {
          const p0 = clamp(sc.age / sc.life, 0, 1);
          starBoost = Math.max(starBoost, Math.sin(Math.min(1, p0 * 2.2) * Math.PI) * 0.65);
        }
        blitStar(skyCtx, heroStarSprites.altair, ax, ay, (6.2 + starBoost * 3.8) * aPulse, dark ? 0.98 : 0.88);
        blitStar(skyCtx, heroStarSprites.vega, vx, vy, (6.6 + starBoost * 3.8) * vPulse, dark ? 0.98 : 0.88);
        skyCtx.globalAlpha = 1;

        // Send Convergence Ribbons from Altair & Vega meeting at crest
        const quadPt = (t: number) => ({
          x: (1 - t) * (1 - t) * ax + 2 * (1 - t) * t * cx + t * t * vx,
          y: (1 - t) * (1 - t) * ay + 2 * (1 - t) * t * cy + t * t * vy,
        });
        for (let i = skyConverges.length - 1; i >= 0; i--) {
          const sc = skyConverges[i]!;
          sc.age += dt;
          if (sc.age >= sc.life) {
            skyConverges.splice(i, 1);
            continue;
          }
          const prog = sc.age / sc.life;
          const meet = clamp(prog / 0.52, 0, 1);
          const easeM = 1 - Math.pow(1 - meet, 2.2);
          const ribbonFade = prog < 0.55 ? 1 : clamp(1 - (prog - 0.55) / 0.45, 0, 1);

          const drawBeam = (tStart: number, tEnd: number, col: RGB, width: number) => {
            const p0 = quadPt(tStart);
            const p1 = quadPt(tEnd);
            const bg = skyCtx.createLinearGradient(p0.x, p0.y, p1.x, p1.y);
            bg.addColorStop(0, rgba(col, 0));
            bg.addColorStop(0.65, rgba(col, ribbonFade * (dark ? 0.72 : 0.54)));
            bg.addColorStop(1, rgba(p.starGold, ribbonFade * (dark ? 0.96 : 0.82)));
            skyCtx.strokeStyle = bg;
            skyCtx.lineWidth = width;
            skyCtx.lineCap = "round";
            skyCtx.beginPath();
            for (let k = 0; k <= 18; k++) {
              const pt = quadPt(tStart + (tEnd - tStart) * (k / 18));
              if (k === 0) skyCtx.moveTo(pt.x, pt.y);
              else skyCtx.lineTo(pt.x, pt.y);
            }
            skyCtx.stroke();
          };
          const leftEnd = 0.5 * easeM;
          const rightEnd = 1 - 0.5 * easeM;
          drawBeam(Math.max(0, leftEnd - 0.3), leftEnd, p.altair, 2.1);
          drawBeam(Math.min(1, rightEnd + 0.3), rightEnd, p.vega, 2.1);

          if (meet < 0.99) {
            const lp = quadPt(leftEnd);
            const rp = quadPt(rightEnd);
            blitStar(skyCtx, starSprites.altair, lp.x, lp.y, 4.8 * ribbonFade, ribbonFade * 0.96);
            blitStar(skyCtx, starSprites.vega, rp.x, rp.y, 4.8 * ribbonFade, ribbonFade * 0.96);
            skyCtx.globalAlpha = 1;
          }

          if (prog >= 0.46) {
            const bp = clamp((prog - 0.46) / 0.54, 0, 1);
            const crest = quadPt(0.5);
            const bloomA = Math.sin(bp * Math.PI);
            const ringR = 6 + bp * 32;
            skyCtx.strokeStyle = rgba(p.starGold, bloomA * (dark ? 0.46 : 0.32));
            skyCtx.lineWidth = 1.1 * (1 - bp * 0.5);
            skyCtx.beginPath();
            skyCtx.ellipse(crest.x, crest.y, ringR * 1.45, ringR * 0.62, 0, 0, Math.PI * 2);
            skyCtx.stroke();
            blitStar(skyCtx, heroStarSprites.starGold, crest.x, crest.y, (8.5 + bloomA * 4.5) * (1 - bp * 0.35), bloomA * (dark ? 0.98 : 0.86));
            skyCtx.globalAlpha = 1;

            if (!sc.bloomDone) {
              sc.bloomDone = true;
              for (let k = 0; k < 8; k++) {
                const a = (k / 8) * Math.PI * 2 + 0.2;
                const spd = 14 + (k % 3) * 9;
                sparks.push({
                  x: crest.x,
                  y: crest.y,
                  vx: Math.cos(a) * spd * 1.5,
                  vy: Math.sin(a) * spd * 0.45,
                  r: 0.95 + (k % 2) * 0.5,
                  age: 0,
                  life: 0.95,
                  colorKey: k % 3 === 0 ? "starPink" : k % 3 === 1 ? "starGold" : "starSilver",
                  phase: k,
                });
              }
            }
          }
        }

        // Gliding sky magpies converging toward Milky Way crest
        for (const mp of skyMagpies) {
          if (!paused) {
            mp.x += mp.vx * dt;
            if (mp.dir > 0 && mp.x > PAD_X + w * 0.56) mp.x = PAD_X + w * 0.2;
            if (mp.dir < 0 && mp.x < PAD_X + w * 0.44) mp.x = PAD_X + w * 0.8;
          }
          const distCenter = Math.abs(mp.x - (PAD_X + w * 0.5)) / Math.max(1, w * 0.34);
          const envA = clamp(1.15 - distCenter * 0.85, 0.25, 1);
          const by = mp.baseY + Math.sin(time * 1.6 + mp.phase) * 2.6;
          drawSkyMagpie(skyCtx, mp.x, by, mp.sc, mp.dir, time * 5.2 + mp.phase, p, dark, envA * (dark ? 0.72 : 0.68));
        }

        for (let i = sparks.length - 1; i >= 0; i--) {
          const sp = sparks[i]!;
          sp.age += dt;
          if (sp.age >= sp.life) {
            sparks.splice(i, 1);
            continue;
          }
          sp.vx *= Math.max(0, 1 - dt * 1.8);
          sp.vy *= Math.max(0, 1 - dt * 1.7);
          sp.vy -= 5 * dt;
          sp.x += (sp.vx + Math.sin(time * 4 + sp.phase) * 7) * dt;
          sp.y += sp.vy * dt;
          const topFade = clamp((sp.y - 36) / 38, 0, 1);
          const fade = clamp(1 - Math.pow(sp.age / sp.life, 2.0), 0, 1) * topFade;
          blitStar(skyCtx, starSprites[sp.colorKey], sp.x, sp.y, sp.r * 2.5, fade * (dark ? 0.96 : 0.82));
        }
        skyCtx.globalAlpha = 1;
        // Gentle idle magpie wing glide (~10Hz quantized SVG transform, only while visible & uncovered)
        if (!paused && lastIdleLit) {
          idleWingTick += dt;
          if (idleWingTick >= 0.095) {
            idleWingTick = 0;
            for (let i = 0; i < idleWings.length; i++) {
              const ph = ((time + (i % 2 ? 0.3 : 0)) * Math.PI * 2) / 2.9;
              const deg = (Math.round((0.1 + 2.5 * Math.sin(ph)) * 5) / 5).toFixed(1);
              if (deg !== lastIdleWing[i]) {
                lastIdleWing[i] = deg;
                idleWings[i]!.setAttribute("transform", `rotate(${deg})`);
              }
            }
          }
        }
      },

      destroy() {
        window.removeEventListener("pointermove", onMove);
        if (blossomTimer) clearTimeout(blossomTimer);
        overlay.innerHTML = "";
        idleStage.remove();
        bridgeStage.remove();
        staticGlass.width = 0;
        staticGlass.height = 0;
        milkyWayBuf.width = 0;
        milkyWayBuf.height = 0;
      },
    };
  },
};

export default qixiScene;
