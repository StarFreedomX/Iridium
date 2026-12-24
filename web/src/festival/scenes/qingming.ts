import apricotSwallowsRaw from "../assets/qingming/apricot-swallows.svg?raw";
import cornerWillowRaw from "../assets/qingming/corner-willow.svg?raw";
import kiteEmblemRaw from "../assets/qingming/kite-emblem.svg?raw";
import kiteFlyRaw from "../assets/qingming/kite-fly.svg?raw";
import { clamp, ditherAlphaBand, isMotionPaused, measureDraftRight, mulberry, rgba, scopeSvgIds, smoothstep } from "../runtime";
import type { FestivalInstance, FestivalMountContext, FestivalSceneDef, RGB } from "../types";

type Palette = {
  pocketJade: RGB;
  pocketBlush: RGB;
  spotCeladon: RGB;
  spotBlush: RGB;
  rain: RGB;
  rainHi: RGB;
  ripple: RGB;
  rippleInner: RGB;
  petalA: RGB;
  petalB: RGB;
  petalCore: RGB;
  catkin: RGB;
  stringCol: RGB;
  stringHi: RGB;
};

const PAL: { light: Palette; dark: Palette } = {
  light: {
    pocketJade: [122, 182, 166],
    pocketBlush: [236, 184, 190],
    spotCeladon: [104, 174, 156],
    spotBlush: [236, 178, 186],
    rain: [96, 142, 134],
    rainHi: [148, 198, 188],
    ripple: [86, 154, 138],
    rippleInner: [212, 162, 168],
    petalA: [246, 212, 218],
    petalB: [238, 174, 186],
    petalCore: [214, 134, 148],
    catkin: [214, 232, 226],
    stringCol: [142, 128, 108],
    stringHi: [204, 178, 132],
  },
  dark: {
    pocketJade: [82, 168, 152],
    pocketBlush: [212, 146, 158],
    spotCeladon: [118, 214, 194],
    spotBlush: [236, 176, 188],
    rain: [158, 218, 206],
    rainHi: [218, 248, 240],
    ripple: [138, 224, 206],
    rippleInner: [244, 196, 204],
    petalA: [252, 224, 228],
    petalB: [240, 176, 190],
    petalCore: [218, 142, 158],
    catkin: [224, 244, 238],
    stringCol: [214, 228, 222],
    stringHi: [252, 234, 186],
  },
};

const PAD_X = 24;
const ROOF_Y = 168;
const SKY_H = 220;
const SEND_REVEAL_LIFE = 1.95;

function makePetalSprite(p: Palette, dark: boolean): HTMLCanvasElement {
  // Logical unit size = 10 -> 40x40 canvas at 2x
  const c = document.createElement("canvas");
  c.width = 40;
  c.height = 40;
  const g = c.getContext("2d");
  if (!g) return c;
  g.scale(2, 2);
  g.translate(10, 10);
  const sz = 9;
  const gr = g.createRadialGradient(-sz * 0.15, -sz * 0.1, 0.4, 0, 0, sz);
  gr.addColorStop(0, rgba(p.petalA, 1));
  gr.addColorStop(0.68, rgba(p.petalB, dark ? 0.92 : 0.88));
  gr.addColorStop(1, rgba(p.petalCore, 0.72));
  g.fillStyle = gr;
  g.beginPath();
  g.moveTo(0, -sz * 0.82);
  g.bezierCurveTo(sz * 0.78, -sz * 0.65, sz * 0.85, sz * 0.45, 0, sz * 0.88);
  g.bezierCurveTo(-sz * 0.85, sz * 0.45, -sz * 0.78, -sz * 0.65, 0, -sz * 0.82);
  g.closePath();
  g.fill();
  return c;
}

function makeCatkinSprite(p: Palette, dark: boolean): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = 24;
  c.height = 24;
  const g = c.getContext("2d");
  if (!g) return c;
  const cg = g.createRadialGradient(12, 12, 0.5, 12, 12, 11);
  cg.addColorStop(0, rgba(p.catkin, dark ? 0.72 : 0.85));
  cg.addColorStop(1, rgba(p.catkin, 0));
  g.fillStyle = cg;
  g.fillRect(0, 0, 24, 24);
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
  rg.addColorStop(0, rgba(p.spotCeladon, innerA));
  rg.addColorStop(0.55, rgba(p.spotBlush, midA));
  rg.addColorStop(1, rgba(p.pocketJade, 0));
  g.fillStyle = rg;
  g.fillRect(0, 0, sz, sz);
  return c;
}

type RainDrop = { x: number; y: number; len: number; spd: number; alpha: number; w: number };
type RimRipple = { x: number; y: number; age: number; life: number; maxR: number };
type Petal = { x: number; y: number; vx: number; vy: number; sz: number; rot: number; spin: number; tilt: number; tiltSpd: number; phase: number; alpha: number };
type Catkin = { x: number; y: number; vx: number; vy: number; r: number; phase: number; alpha: number };
type BurstPetal = { x: number; y: number; vx: number; vy: number; sz: number; rot: number; spin: number; tilt: number; tiltSpd: number; age: number; life: number; isCatkin: boolean };
type GlassRipple = { x: number; y: number; age: number; life: number; maxR: number; blush: boolean };
type GlassRippleQueued = { delay: number; x: number; y: number; maxR: number; life: number; blush: boolean };

const qingmingScene: FestivalSceneDef = {
  id: "qingming",
  sendEmblem(scope) {
    return scopeSvgIds(kiteEmblemRaw, scope);
  },

  mount(ctx: FestivalMountContext): FestivalInstance {
    const { host, skyCanvas, glassCanvas, clip, overlay, scope, getDark } = ctx;
    const skyCtx = skyCanvas.getContext("2d")!;
    const glassCtx = glassCanvas.getContext("2d")!;

    // 1) Top-left bevel-hugging weeping willow & apricot blossoms (overlay, pointer-events: none)
    const willowEl = document.createElement("div");
    willowEl.className = "fx-qm-willow";
    willowEl.setAttribute("aria-hidden", "true");
    willowEl.innerHTML = scopeSvgIds(cornerWillowRaw, `${scope}-wl`);
    overlay.append(willowEl);
    const willowTwig1 = willowEl.querySelector<SVGGElement>(".willow-twig-1");
    const willowTwig2 = willowEl.querySelector<SVGGElement>(".willow-twig-2");
    let willowTick = 0;
    let lastWillow1 = "";
    let lastWillow2 = "";

    // 2) Ascending sand-swallow kite stage (overlay, matches 220px sky headroom)
    const kiteStage = document.createElement("div");
    kiteStage.className = "fx-qm-kite-stage";
    kiteStage.setAttribute("aria-hidden", "true");
    const kiteRunner = document.createElement("div");
    kiteRunner.className = "fx-qm-kite-runner";
    kiteRunner.innerHTML = scopeSvgIds(kiteFlyRaw, `${scope}-kf`);
    kiteStage.append(kiteRunner);
    overlay.append(kiteStage);

    // 3) Clipped Song-painting centerpiece: 杏花双燕 (no unregistered inline CSS vars)
    const swallowStage = document.createElement("span");
    swallowStage.className = "fx-qm-swallow-stage";
    swallowStage.setAttribute("aria-hidden", "true");
    const swallowWrap = document.createElement("span");
    swallowWrap.className = "fx-qm-swallow-wrap";
    const swallowInner = document.createElement("span");
    swallowInner.className = "fx-qm-swallow-inner";
    swallowInner.innerHTML = scopeSvgIds(apricotSwallowsRaw, `${scope}-sw`);
    swallowWrap.append(swallowInner);
    swallowStage.append(swallowWrap);
    clip.append(swallowStage);

    let dark = getDark();
    let skyDpr = 1;
    let glassDpr = 1;
    let w = 0;
    let h = 48;
    let skyW = 0;
    let time = 0;
    let coverAlpha = 1;
    let sendRevealAge = -1;
    let windGust = 0;
    let gustTimer: ReturnType<typeof setTimeout> | null = null;
    let lastSwallowOp = "";
    let lastSwallowMask = "";
    let lastSwallowLit = false;

    const rain: RainDrop[] = [];
    const rimRipples: RimRipple[] = [];
    const petals: Petal[] = [];
    const catkins: Catkin[] = [];
    const burstPetals: BurstPetal[] = [];
    const glassRipples: GlassRipple[] = [];
    const glassRippleQueue: GlassRippleQueued[] = [];
    const kite = { active: false, age: 0, life: 2.15 };
    const ptr = { x: -999, y: -999, insideBox: false, lanternAlpha: 0, moveTimer: 0, animTimer: 0 };

    // Pre-baked offscreen buffers
    const staticGlass = document.createElement("canvas");
    let petalSprite = makePetalSprite(dark ? PAL.dark : PAL.light, dark);
    let catkinSprite = makeCatkinSprite(dark ? PAL.dark : PAL.light, dark);
    let hoverSpotSprite = makeSpotSprite(dark ? PAL.dark : PAL.light, dark ? 0.14 : 0.11, dark ? 0.08 : 0.07);
    let sendSpotSprite = makeSpotSprite(dark ? PAL.dark : PAL.light, dark ? 0.16 : 0.12, dark ? 0.1 : 0.08);

    function rebuildSprites() {
      const p = dark ? PAL.dark : PAL.light;
      petalSprite = makePetalSprite(p, dark);
      catkinSprite = makeCatkinSprite(p, dark);
      hoverSpotSprite = makeSpotSprite(p, dark ? 0.14 : 0.11, dark ? 0.08 : 0.07);
      sendSpotSprite = makeSpotSprite(p, dark ? 0.16 : 0.12, dark ? 0.1 : 0.08);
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

      const pocket = sctx.createRadialGradient(w - 34, h * 0.5, 6, w - 76, h * 0.5, 215);
      pocket.addColorStop(0, rgba(p.pocketJade, dark ? 0.28 : 0.16));
      pocket.addColorStop(0.55, rgba(p.pocketBlush, dark ? 0.08 : 0.07));
      pocket.addColorStop(1, rgba(p.pocketJade, 0));
      sctx.fillStyle = pocket;
      sctx.fillRect(0, 0, w, h);

      const leftMist = sctx.createRadialGradient(14, 14, 2, 18, 18, 66);
      leftMist.addColorStop(0, rgba(p.pocketJade, dark ? 0.18 : 0.1));
      leftMist.addColorStop(1, rgba(p.pocketJade, 0));
      sctx.fillStyle = leftMist;
      sctx.fillRect(0, 0, 90, h);

      ditherAlphaBand(sctx, Math.floor(Math.max(0, w - 295) * glassDpr), cw, ch);
    }

    function fitSwallows() {
      if (w < 10) return;
      const right = measureDraftRight(host);
      if (right <= 0) {
        coverAlpha = 1;
        return;
      }
      const centerLeft = w * 0.5 - 88;
      coverAlpha = clamp((centerLeft - right) / 36, 0, 1);
    }

    function blitPetal(g: CanvasRenderingContext2D, x: number, y: number, sz: number, rot: number, tilt: number, alpha: number) {
      if (alpha <= 0.015) return;
      g.save();
      g.translate(x, y);
      g.rotate(rot);
      g.scale(1, 0.45 + 0.55 * Math.abs(Math.cos(tilt)));
      g.globalAlpha = clamp(alpha, 0, 1);
      const half = (sz / 9) * 10;
      g.drawImage(petalSprite, -half, -half, half * 2, half * 2);
      g.restore();
    }

    function updateSwallowDom(effAlpha: number, sendRevealAlpha: number, paused: boolean) {
      const lit = effAlpha > 0.01 && coverAlpha > 0.01 && !paused;
      if (lit !== lastSwallowLit) {
        swallowStage.classList.toggle("lit", lit);
        lastSwallowLit = lit;
      }
      if (effAlpha > 0.01 && coverAlpha > 0.005) {
        const opStr = coverAlpha.toFixed(3);
        if (opStr !== lastSwallowOp) {
          swallowStage.style.opacity = opStr;
          lastSwallowOp = opStr;
        }
        const masks: string[] = [];
        if (ptr.lanternAlpha > 0.01) {
          const la = ptr.lanternAlpha;
          masks.push(
            `radial-gradient(circle 224px at ${ptr.x.toFixed(1)}px ${ptr.y.toFixed(1)}px, rgba(0,0,0,${la.toFixed(3)}) 0%, rgba(0,0,0,${(la * 0.8).toFixed(3)}) 58%, rgba(0,0,0,0) 100%)`,
          );
        }
        if (sendRevealAlpha > 0.01) {
          const sa = sendRevealAlpha;
          masks.push(
            `radial-gradient(circle 262px at 50% 50%, rgba(0,0,0,${sa.toFixed(3)}) 0%, rgba(0,0,0,${(sa * 0.88).toFixed(3)}) 66%, rgba(0,0,0,0) 100%)`,
          );
        }
        const mStr = masks.join(", ");
        if (mStr !== lastSwallowMask) {
          swallowStage.style.webkitMaskImage = mStr;
          swallowStage.style.maskImage = mStr;
          lastSwallowMask = mStr;
        }
      } else {
        if (lastSwallowOp !== "0") {
          swallowStage.style.opacity = "0";
          lastSwallowOp = "0";
        }
      }
    }

    function triggerWillowGust() {
      if (isMotionPaused(host)) return;
      willowEl.classList.remove("gust");
      void willowEl.offsetWidth;
      willowEl.classList.add("gust");
      if (gustTimer) clearTimeout(gustTimer);
      gustTimer = setTimeout(() => {
        willowEl.classList.remove("gust");
        gustTimer = null;
      }, 1750);
    }

    function spawnApricotGust(ox: number | null, oy: number, count = 14) {
      windGust = Math.min(1.5, windGust + 1.0);
      const baseX = ox ?? PAD_X + w * 0.62;
      for (let i = 0; i < count; i++) {
        const spread = ox != null ? (Math.random() - 0.5) * 48 : (Math.random() - 0.45) * w * 0.84;
        burstPetals.push({
          x: baseX + spread,
          y: oy + (Math.random() - 0.5) * 52,
          vx: -(36 + Math.random() * 58),
          vy: -(20 + Math.random() * 40),
          sz: 3.2 + Math.random() * 2.6,
          rot: Math.random() * Math.PI * 2,
          spin: (Math.random() - 0.5) * 5.2,
          tilt: Math.random() * Math.PI * 2,
          tiltSpd: 2.8 + Math.random() * 2.6,
          age: 0,
          life: 1.25 + Math.random() * 0.65,
          isCatkin: i % 4 === 0,
        });
      }
      triggerWillowGust();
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
        ptr.insideBox = false;
        return;
      }
      const moved = Math.abs(nx - lastPx) > 0.35 || Math.abs(ny - lastPy) > 0.35;
      lastPx = nx;
      lastPy = ny;
      ptr.x = nx;
      ptr.y = ny;
      ptr.insideBox = true;
      if (moved) { ptr.moveTimer = 0.28; ptr.animTimer = 0.65; }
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
        fitSwallows();

        if (!rain.length) {
          const rnd = mulberry(20260405);
          for (let i = 0; i < 36; i++) {
            rain.push({
              x: PAD_X + rnd() * (w + 44) - 10,
              y: 26 + rnd() * (ROOF_Y - 26),
              len: 12 + rnd() * 14,
              spd: 145 + rnd() * 95,
              alpha: 0.16 + rnd() * 0.24,
              w: 0.65 + rnd() * 0.45,
            });
          }
          for (let i = 0; i < 12; i++) {
            petals.push({
              x: PAD_X + rnd() * w,
              y: 36 + rnd() * (ROOF_Y - 40),
              vx: -(10 + rnd() * 14),
              vy: 8 + rnd() * 11,
              sz: 3.1 + rnd() * 2.2,
              rot: rnd() * Math.PI * 2,
              spin: (rnd() - 0.5) * 2.4,
              tilt: rnd() * Math.PI * 2,
              tiltSpd: 1.8 + rnd() * 2.0,
              phase: rnd() * Math.PI * 2,
              alpha: 0.56 + rnd() * 0.36,
            });
          }
          for (let i = 0; i < 10; i++) {
            catkins.push({
              x: PAD_X + rnd() * w,
              y: 34 + rnd() * (ROOF_Y - 40),
              vx: -(7 + rnd() * 10),
              vy: -2.5 + rnd() * 6,
              r: 0.8 + rnd() * 0.75,
              phase: rnd() * Math.PI * 2,
              alpha: 0.22 + rnd() * 0.24,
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
        fitSwallows();
      },

      onBurst() {
        if (isMotionPaused(host)) return;
        kite.active = true;
        kite.age = 0;
        kiteRunner.classList.add("flying");
        spawnApricotGust(null, ROOF_Y - 46, 16);
        const spots = [0.82, 0.66, 0.46, 0.28, 0.58, 0.16];
        spots.forEach((u, idx) => {
          glassRippleQueue.push({
            delay: idx * 0.085,
            x: w * u + (Math.random() - 0.5) * 26,
            y: 11 + Math.random() * Math.max(14, h - 22),
            maxR: 20 + Math.random() * 14,
            life: 0.92 + Math.random() * 0.22,
            blush: idx % 3 === 1,
          });
        });
        sendRevealAge = 0;
      },

      isInteractive() {
        const target = ptr.insideBox ? 1 : 0;
        const lanternTransitioning = Math.abs(target - ptr.lanternAlpha) > 0.015;
        return (
          ptr.moveTimer > 0 ||
          lanternTransitioning ||
          kite.active ||
          sendRevealAge >= 0 ||
          glassRipples.length > 0 ||
          glassRippleQueue.length > 0 ||
          burstPetals.length > 0 ||
          windGust > 0.02
        );
      },

      resetMotion() {
        kite.active = false;
        kite.age = 0;
        kiteRunner.style.opacity = "0";
        kiteRunner.classList.remove("flying");
        sendRevealAge = -1;
        windGust = 0;
        burstPetals.length = 0;
        rimRipples.length = 0;
        glassRipples.length = 0;
        glassRippleQueue.length = 0;
        ptr.insideBox = false;
        ptr.lanternAlpha = 0;
        ptr.moveTimer = 0;
        ptr.animTimer = 0;
        willowEl.classList.remove("gust");
        if (willowTwig1) willowTwig1.removeAttribute("transform");
        if (willowTwig2) willowTwig2.removeAttribute("transform");
        lastWillow1 = "";
        lastWillow2 = "";
        if (gustTimer) {
          clearTimeout(gustTimer);
          gustTimer = null;
        }
        updateSwallowDom(0, 0, true);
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
        if (ptr.animTimer > 0) ptr.animTimer = Math.max(0, ptr.animTimer - dt);

        const targetAlpha = ptr.insideBox && !paused ? 1 : 0;
        ptr.lanternAlpha += (targetAlpha - ptr.lanternAlpha) * Math.min(1, dt * 7);
        if (Math.abs(targetAlpha - ptr.lanternAlpha) < 0.002) ptr.lanternAlpha = targetAlpha;
        windGust = Math.max(0, windGust - dt * 0.85);

        for (let i = glassRippleQueue.length - 1; i >= 0; i--) {
          glassRippleQueue[i]!.delay -= dt;
          if (glassRippleQueue[i]!.delay <= 0) {
            const q = glassRippleQueue.splice(i, 1)[0]!;
            glassRipples.push({ x: q.x, y: q.y, age: 0, life: q.life, maxR: q.maxR, blush: q.blush });
          }
        }

        let sendRevealAlpha = 0;
        if (sendRevealAge >= 0) {
          sendRevealAge += dt;
          if (sendRevealAge >= SEND_REVEAL_LIFE) {
            sendRevealAge = -1;
          } else if (sendRevealAge > 0.1) {
            const tIn = clamp((sendRevealAge - 0.1) / 0.44, 0, 1);
            const tOut = sendRevealAge > 1.15 ? clamp(1 - (sendRevealAge - 1.15) / 0.8, 0, 1) : 1;
            sendRevealAlpha = smoothstep(tIn) * smoothstep(tOut) * 0.92;
          }
        }
        const effAlpha = Math.max(ptr.lanternAlpha, sendRevealAlpha);

        // === 1. GLASS LAYER ===
        glassCtx.clearRect(0, 0, w, h);
        glassCtx.drawImage(staticGlass, 0, 0, w, h);

        // Idle right-pocket silk kite string + 2 dainty floating apricot petals
        const idleA = Math.max(0, 1 - 1.25 * effAlpha);
        if (idleA > 0.02 && w > 240) {
          const sx = w - 34;
          const sy = h * 0.54;
          const ex = w - 134;
          const ey = h * 0.62 + Math.sin(time * 1.4) * 2.2;
          const cx1 = w - 68;
          const cy1 = h * 0.36 + Math.cos(time * 1.6) * 2.6;
          const cx2 = w - 104;
          const cy2 = h * 0.76 - Math.sin(time * 1.3) * 2.4;
          glassCtx.save();
          glassCtx.strokeStyle = rgba(p.stringHi, idleA * (dark ? 0.44 : 0.38));
          glassCtx.lineWidth = 1.05;
          glassCtx.lineCap = "round";
          glassCtx.beginPath();
          glassCtx.moveTo(sx, sy);
          glassCtx.bezierCurveTo(cx1, cy1, cx2, cy2, ex, ey);
          glassCtx.stroke();
          glassCtx.restore();

          blitPetal(glassCtx, w - 74 + Math.sin(time * 1.2) * 3.5, h * 0.34 + Math.cos(time * 1.5) * 2.0, 3.4, time * 0.5, time * 1.1, idleA * 0.76);
          blitPetal(glassCtx, w - 108 + Math.cos(time * 1.1) * 3.0, h * 0.68 + Math.sin(time * 1.4) * 1.8, 2.7, -time * 0.4 + 1.2, time * 1.3 + 0.8, idleA * 0.62);
        }

        if (effAlpha > 0.01) {
          if (ptr.lanternAlpha > 0.01) {
            glassCtx.globalAlpha = ptr.lanternAlpha;
            glassCtx.drawImage(hoverSpotSprite, ptr.x - 168, ptr.y - 168, 336, 336);
          }
          if (sendRevealAlpha > 0.01) {
            glassCtx.globalAlpha = sendRevealAlpha;
            glassCtx.drawImage(sendSpotSprite, w * 0.5 - 198, h * 0.5 - 198, 396, 396);
          }
          glassCtx.globalAlpha = 1;
        }
        updateSwallowDom(effAlpha, sendRevealAlpha, paused);

        // Staggered spring-raindrop concentric windowpane ripples on Send
        for (let i = glassRipples.length - 1; i >= 0; i--) {
          const rp = glassRipples[i]!;
          rp.age += dt;
          if (rp.age >= rp.life) {
            glassRipples.splice(i, 1);
            continue;
          }
          const pr = rp.age / rp.life;
          const ease = 1 - Math.pow(1 - pr, 2.3);
          const a = (1 - pr) * (1 - pr);
          const r1 = 3.5 + ease * rp.maxR;
          const col = rp.blush ? p.rippleInner : p.ripple;
          glassCtx.strokeStyle = rgba(col, a * (dark ? 0.68 : 0.56));
          glassCtx.lineWidth = 1.35 * (1 - pr * 0.45);
          glassCtx.beginPath();
          glassCtx.ellipse(rp.x, rp.y, r1, r1 * 0.62, 0, 0, Math.PI * 2);
          glassCtx.stroke();
          if (pr > 0.14) {
            const r2 = Math.max(1.5, r1 * 0.58);
            glassCtx.strokeStyle = rgba(p.rainHi, a * (dark ? 0.5 : 0.38));
            glassCtx.lineWidth = 0.85;
            glassCtx.beginPath();
            glassCtx.ellipse(rp.x, rp.y, r2, r2 * 0.62, 0, 0, Math.PI * 2);
            glassCtx.stroke();
          }
          if (pr < 0.25) {
            glassCtx.fillStyle = rgba(p.rainHi, (1 - pr / 0.25) * (dark ? 0.85 : 0.7));
            glassCtx.beginPath();
            glassCtx.arc(rp.x, rp.y, 1.5, 0, Math.PI * 2);
            glassCtx.fill();
          }
        }

        // === 2. OVERHEAD SKY STAGE ===
        skyCtx.clearRect(0, 0, skyW, SKY_H);

        // 2a. Delicate slanted spring drizzle (2-segment tapered strokes, zero per-frame gradients)
        const slant = -(0.22 + windGust * 0.2);
        skyCtx.lineCap = "round";
        for (const rd of rain) {
          if (!paused) {
            rd.x += rd.spd * slant * dt;
            rd.y += rd.spd * dt;
            if (rd.y >= ROOF_Y + 1) {
              if (rd.x > PAD_X + 16 && rd.x < PAD_X + w - 16 && rimRipples.length < 12 && Math.random() < 0.34) {
                rimRipples.push({ x: rd.x, y: ROOF_Y + 0.5, age: 0, life: 0.58 + Math.random() * 0.22, maxR: 8 + Math.random() * 6 });
              }
              rd.y = 18 + Math.random() * 24;
              rd.x = PAD_X + Math.random() * (w + 68) - 10;
            }
          }
          const topF = clamp((rd.y - 16) / 42, 0, 1);
          const botF = clamp((ROOF_Y + 2 - rd.y) / 14, 0, 1);
          const a = rd.alpha * topF * botF * (dark ? 0.92 : 0.85);
          if (a <= 0.01) continue;
          const dx = rd.len * slant;
          const dy = rd.len;
          const mx = rd.x - dx * 0.35;
          const my = rd.y - dy * 0.35;
          skyCtx.lineWidth = rd.w;
          skyCtx.strokeStyle = rgba(p.rain, a * 0.52);
          skyCtx.beginPath();
          skyCtx.moveTo(rd.x - dx, rd.y - dy);
          skyCtx.lineTo(mx, my);
          skyCtx.stroke();
          skyCtx.strokeStyle = rgba(p.rainHi, a * 1.15);
          skyCtx.beginPath();
          skyCtx.moveTo(mx, my);
          skyCtx.lineTo(rd.x, rd.y);
          skyCtx.stroke();
        }

        // 2b. Rim raindrop ripples
        for (let i = rimRipples.length - 1; i >= 0; i--) {
          const rr = rimRipples[i]!;
          rr.age += dt;
          if (rr.age >= rr.life) {
            rimRipples.splice(i, 1);
            continue;
          }
          const pr = rr.age / rr.life;
          const rx = 2 + (1 - Math.pow(1 - pr, 2)) * rr.maxR;
          const a = (1 - pr) * (1 - pr);
          skyCtx.strokeStyle = rgba(p.rainHi, a * (dark ? 0.62 : 0.48));
          skyCtx.lineWidth = 0.95;
          skyCtx.beginPath();
          skyCtx.ellipse(rr.x, rr.y, rx, rx * 0.28, 0, 0, Math.PI * 2);
          skyCtx.stroke();
        }

        // 2c. Drifting willow catkins (pre-baked sprite)
        for (const ct of catkins) {
          if (!paused) {
            ct.x += (ct.vx - windGust * 36 + Math.sin(time * 1.3 + ct.phase) * 8) * dt;
            ct.y += (ct.vy + Math.cos(time * 1.1 + ct.phase) * 5) * dt;
            if (ct.x < PAD_X - 12) {
              ct.x = PAD_X + w + 10;
              ct.y = 36 + Math.random() * (ROOF_Y - 46);
            }
            if (ct.y < 24) ct.y = ROOF_Y - 12;
            if (ct.y > ROOF_Y + 2) ct.y = 32;
          }
          const topF = clamp((ct.y - 22) / 36, 0, 1);
          const botF = clamp((ROOF_Y - ct.y) / 14, 0, 1);
          const a = ct.alpha * topF * botF;
          if (a <= 0.01) continue;
          const rx = ct.r * 2.4;
          const ry = ct.r * 1.5;
          skyCtx.globalAlpha = a;
          skyCtx.drawImage(catkinSprite, ct.x - rx, ct.y - ry, rx * 2, ry * 2);
        }
        skyCtx.globalAlpha = 1;

        // 2d. Ambient drifting apricot blossom petals (pre-baked sprite)
        for (const pt of petals) {
          if (!paused) {
            pt.x += (pt.vx - windGust * 46 + Math.sin(time * 1.5 + pt.phase) * 10) * dt;
            pt.y += (pt.vy + Math.cos(time * 1.2 + pt.phase) * 4) * dt;
            pt.rot += pt.spin * dt;
            pt.tilt += pt.tiltSpd * dt;
            if (pt.x < PAD_X - 16 || pt.y > ROOF_Y + 5) {
              pt.x = PAD_X + w * (0.28 + Math.random() * 0.8);
              pt.y = 26 + Math.random() * 24;
            }
          }
          const topF = clamp((pt.y - 22) / 36, 0, 1);
          const botF = clamp((ROOF_Y + 4 - pt.y) / 14, 0, 1);
          blitPetal(skyCtx, pt.x, pt.y, pt.sz, pt.rot, pt.tilt, pt.alpha * topF * botF);
        }

        // 2e. Send gust burst petals & catkins
        for (let i = burstPetals.length - 1; i >= 0; i--) {
          const bp = burstPetals[i]!;
          bp.age += dt;
          if (bp.age >= bp.life) {
            burstPetals.splice(i, 1);
            continue;
          }
          bp.vx *= Math.max(0, 1 - dt * 1.05);
          bp.vy += (bp.isCatkin ? 8 : 24) * dt;
          bp.x += (bp.vx + Math.sin(time * 5 + bp.tilt) * 10) * dt;
          bp.y += bp.vy * dt;
          bp.rot += bp.spin * dt;
          bp.tilt += bp.tiltSpd * dt;
          const pr = bp.age / bp.life;
          const topF = clamp((bp.y - 20) / 36, 0, 1);
          const botF = clamp((ROOF_Y + 6 - bp.y) / 14, 0, 1);
          const a = clamp(pr * 5, 0, 1) * (1 - pr * pr) * topF * botF;
          if (bp.isCatkin) {
            const rx = bp.sz * 0.78;
            const ry = bp.sz * 0.48;
            skyCtx.globalAlpha = a * 0.82;
            skyCtx.drawImage(catkinSprite, bp.x - rx, bp.y - ry, rx * 2, ry * 2);
            skyCtx.globalAlpha = 1;
          } else {
            blitPetal(skyCtx, bp.x, bp.y, bp.sz, bp.rot, bp.tilt, a * 0.94);
          }
        }

        // 2f. Sky Hero Send Ritual: Ascending Swallow Kite + live billowing silk kite-string locked to (20.79, 20.12)
        if (kite.active) {
          kite.age += dt;
          const pr = kite.age / kite.life;
          if (pr >= 1) {
            kite.active = false;
            kiteRunner.style.opacity = "0";
            kiteRunner.classList.remove("flying");
          } else {
            const kx0 = PAD_X + w - 26;
            const ky0 = ROOF_Y - 12;
            const kx1 = PAD_X + w * 0.16;
            const ky1 = ROOF_Y - 124;
            const easeX = 1 - Math.pow(1 - pr, 1.65);
            const easeY = 1 - Math.pow(1 - pr, 1.85);
            const tug = Math.sin(pr * Math.PI * 3.8);
            const kx = kx0 + (kx1 - kx0) * easeX + tug * 7.5;
            const ky = ky0 + (ky1 - ky0) * easeY + Math.cos(pr * Math.PI * 5.0) * 3.2;
            const pitch = -6 + tug * 5.8;
            const sc = 0.56 + 0.44 * clamp(pr / 0.18, 0, 1);
            const edgeA = clamp(pr / 0.09, 0, 1) * clamp((1 - pr) / 0.24, 0, 1);

            kiteRunner.style.opacity = edgeA.toFixed(3);
            kiteRunner.style.transform = `translate3d(${(kx - 20.79).toFixed(1)}px, ${(ky - 20.12).toFixed(1)}px, 0) rotate(${pitch.toFixed(2)}deg) scale(${sc.toFixed(3)})`;

            const ax = PAD_X + w - 24;
            const ay = ROOF_Y + 2;
            const cx = (ax + kx) * 0.5 - 12 + Math.sin(time * 5.4) * 5;
            const cy = (ay + ky) * 0.5 + 24 + Math.cos(time * 4.2) * 4;
            const sg = skyCtx.createLinearGradient(ax, ay, kx, ky);
            sg.addColorStop(0, rgba(p.stringCol, 0));
            sg.addColorStop(0.22, rgba(p.stringCol, edgeA * (dark ? 0.52 : 0.44)));
            sg.addColorStop(0.85, rgba(p.stringHi, edgeA * (dark ? 0.86 : 0.72)));
            sg.addColorStop(1, rgba(p.stringHi, edgeA * (dark ? 0.94 : 0.82)));
            skyCtx.strokeStyle = sg;
            skyCtx.lineWidth = 0.88;
            skyCtx.lineCap = "round";
            skyCtx.beginPath();
            skyCtx.moveTo(ax, ay);
            skyCtx.quadraticCurveTo(cx, cy, kx, ky);
            skyCtx.stroke();
          }
        }
        // Gentle willow breeze (~10Hz quantized SVG transform, avoids 60Hz CSS layout thrash; pauses on read-back / gust)
        if (!paused && !gustTimer && !host.closest("[data-read-back]")) {
          willowTick += dt;
          if (willowTick >= 0.095) {
            willowTick = 0;
            const d1 = (Math.round((0.3 + 2.1 * Math.sin((time * Math.PI * 2) / 4.2)) * 5) / 5).toFixed(1);
            const d2 = (Math.round((-0.3 - 1.9 * Math.sin(((time + 1.4) * Math.PI * 2) / 4.9)) * 5) / 5).toFixed(1);
            if (willowTwig1 && d1 !== lastWillow1) {
              lastWillow1 = d1;
              willowTwig1.setAttribute("transform", `rotate(${d1})`);
            }
            if (willowTwig2 && d2 !== lastWillow2) {
              lastWillow2 = d2;
              willowTwig2.setAttribute("transform", `rotate(${d2})`);
            }
          }
        }
      },

      destroy() {
        window.removeEventListener("pointermove", onMove);
        if (gustTimer) clearTimeout(gustTimer);
        overlay.innerHTML = "";
        swallowStage.remove();
        staticGlass.width = 0;
        staticGlass.height = 0;
      },
    };
  },
};

export default qingmingScene;
