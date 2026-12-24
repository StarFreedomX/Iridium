import chongyangPeaksRaw from "../assets/chongyang/chongyang-peaks.svg?raw";
import chrysanthemumRaw from "../assets/chongyang/chrysanthemum.svg?raw";
import geeseFlockRaw from "../assets/chongyang/geese-flock.svg?raw";
import zhuyuBranchRaw from "../assets/chongyang/zhuyu-branch.svg?raw";
import { clamp, ditherAlphaBand, isMotionPaused, measureDraftRight, mulberry, rgba, scopeSvgIds, smoothstep } from "../runtime";
import type { FestivalInstance, FestivalMountContext, FestivalSceneDef, RGB } from "../types";

type Palette = {
  pocketAmber: RGB;
  pocketMaple: RGB;
  spotGold: RGB;
  spotOchre: RGB;
  hillInk: RGB;
  mapleA: RGB;
  mapleB: RGB;
  ginkgoA: RGB;
  ginkgoB: RGB;
  petalGold: RGB;
  petalCream: RGB;
  sunBeam: RGB;
  sunCore: RGB;
  mote: RGB;
};

const PAL: { light: Palette; dark: Palette } = {
  light: {
    pocketAmber: [224, 174, 96],
    pocketMaple: [204, 98, 66],
    spotGold: [224, 176, 94],
    spotOchre: [192, 126, 72],
    hillInk: [138, 108, 78],
    mapleA: [198, 56, 38],
    mapleB: [222, 104, 48],
    ginkgoA: [228, 178, 56],
    ginkgoB: [206, 144, 38],
    petalGold: [236, 184, 62],
    petalCream: [252, 232, 166],
    sunBeam: [242, 194, 102],
    sunCore: [255, 240, 198],
    mote: [216, 166, 84],
  },
  dark: {
    pocketAmber: [214, 154, 68],
    pocketMaple: [196, 82, 52],
    spotGold: [238, 186, 96],
    spotOchre: [204, 122, 66],
    hillInk: [194, 158, 114],
    mapleA: [218, 68, 48],
    mapleB: [238, 122, 58],
    ginkgoA: [244, 198, 76],
    ginkgoB: [218, 158, 48],
    petalGold: [248, 204, 86],
    petalCream: [255, 240, 194],
    sunBeam: [248, 198, 104],
    sunCore: [255, 242, 206],
    mote: [242, 196, 112],
  },
};

const PAD_X = 24;
const ROOF_Y = 168;
const SKY_H = 220;
const SEND_SCROLL_LIFE = 2.05;

function makeMapleSprite(p: Palette): HTMLCanvasElement {
  // Logical sz = 10 -> 48x48 canvas at 2x
  const c = document.createElement("canvas");
  c.width = 48;
  c.height = 48;
  const g = c.getContext("2d");
  if (!g) return c;
  g.scale(2, 2);
  g.translate(12, 12);
  const sz = 10;
  const gr = g.createLinearGradient(-sz, -sz, sz, sz);
  gr.addColorStop(0, rgba(p.mapleB, 1));
  gr.addColorStop(1, rgba(p.mapleA, 0.96));
  g.fillStyle = gr;
  g.beginPath();
  g.moveTo(0, sz * 0.52);
  g.lineTo(-sz * 0.16, sz * 0.24);
  g.lineTo(-sz * 0.78, sz * 0.34);
  g.lineTo(-sz * 0.48, sz * 0.02);
  g.lineTo(-sz * 0.88, -sz * 0.26);
  g.lineTo(-sz * 0.34, -sz * 0.32);
  g.lineTo(0, -sz * 0.94);
  g.lineTo(sz * 0.34, -sz * 0.32);
  g.lineTo(sz * 0.88, -sz * 0.26);
  g.lineTo(sz * 0.48, sz * 0.02);
  g.lineTo(sz * 0.78, sz * 0.34);
  g.lineTo(sz * 0.16, sz * 0.24);
  g.closePath();
  g.fill();
  g.strokeStyle = rgba(p.mapleA, 0.75);
  g.lineWidth = 0.75;
  g.beginPath();
  g.moveTo(0, sz * 0.46);
  g.lineTo(0, sz * 0.95);
  g.stroke();
  return c;
}

function makeGinkgoSprite(p: Palette): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = 48;
  c.height = 48;
  const g = c.getContext("2d");
  if (!g) return c;
  g.scale(2, 2);
  g.translate(12, 12);
  const sz = 10;
  const gr = g.createLinearGradient(0, -sz, 0, sz * 0.7);
  gr.addColorStop(0, rgba(p.ginkgoA, 1));
  gr.addColorStop(1, rgba(p.ginkgoB, 0.94));
  g.fillStyle = gr;
  g.beginPath();
  g.moveTo(0, sz * 0.52);
  g.quadraticCurveTo(-sz * 0.86, sz * 0.08, -sz * 0.74, -sz * 0.56);
  g.quadraticCurveTo(-sz * 0.36, -sz * 0.86, -sz * 0.05, -sz * 0.56);
  g.lineTo(0, -sz * 0.36);
  g.lineTo(sz * 0.05, -sz * 0.56);
  g.quadraticCurveTo(sz * 0.36, -sz * 0.86, sz * 0.74, -sz * 0.56);
  g.quadraticCurveTo(sz * 0.86, sz * 0.08, 0, sz * 0.52);
  g.closePath();
  g.fill();
  g.strokeStyle = rgba(p.ginkgoB, 0.8);
  g.lineWidth = 0.75;
  g.beginPath();
  g.moveTo(0, sz * 0.48);
  g.lineTo(0, sz * 0.96);
  g.stroke();
  return c;
}

function makeChrysPetalSprite(p: Palette): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = 36;
  c.height = 18;
  const g = c.getContext("2d");
  if (!g) return c;
  g.scale(2, 2);
  g.translate(9, 4.5);
  const len = 14;
  const gr = g.createLinearGradient(-len * 0.5, 0, len * 0.5, 0);
  gr.addColorStop(0, rgba(p.petalGold, 0.85));
  gr.addColorStop(0.6, rgba(p.petalCream, 1));
  gr.addColorStop(1, rgba(p.petalGold, 0.9));
  g.fillStyle = gr;
  g.beginPath();
  g.moveTo(-len * 0.52, 0);
  g.quadraticCurveTo(0, -len * 0.28, len * 0.52, -len * 0.05);
  g.quadraticCurveTo(0, len * 0.22, -len * 0.52, 0);
  g.closePath();
  g.fill();
  return c;
}

function makeMoteSprite(p: Palette): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = 24;
  c.height = 24;
  const g = c.getContext("2d");
  if (!g) return c;
  const mg = g.createRadialGradient(12, 12, 0.5, 12, 12, 11);
  mg.addColorStop(0, rgba(p.sunCore, 1));
  mg.addColorStop(0.5, rgba(p.mote, 0.6));
  mg.addColorStop(1, rgba(p.mote, 0));
  g.fillStyle = mg;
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
  rg.addColorStop(0, rgba(p.spotGold, innerA));
  rg.addColorStop(0.55, rgba(p.spotOchre, midA));
  rg.addColorStop(1, rgba(p.pocketAmber, 0));
  g.fillStyle = rg;
  g.fillRect(0, 0, sz, sz);
  return c;
}

type Leaf = { x: number; y: number; vx: number; vy: number; sz: number; rot: number; spin: number; tilt: number; tiltSpd: number; phase: number; isGinkgo: boolean; alpha: number };
type BurstLeaf = { x: number; y: number; vx: number; vy: number; sz: number; rot: number; spin: number; tilt: number; tiltSpd: number; isGinkgo: boolean; age: number; life: number };
type Mote = { x: number; y: number; vx: number; vy: number; r: number; phase: number; alpha: number };
type ScrollSweep = { age: number; life: number; petals: { u: number; y: number; vx: number; vy: number; len: number; rot: number; spin: number }[] };

const chongyangScene: FestivalSceneDef = {
  id: "chongyang",
  sendEmblem(scope) {
    return scopeSvgIds(chrysanthemumRaw, scope);
  },

  mount(ctx: FestivalMountContext): FestivalInstance {
    const { host, skyCanvas, glassCanvas, clip, overlay, scope, getDark } = ctx;
    const skyCtx = skyCanvas.getContext("2d")!;
    const glassCtx = glassCanvas.getContext("2d")!;

    // 1) Upper-left rim Zhuyu sprig (overlay, pointer-events: none)
    const zhuyuEl = document.createElement("div");
    zhuyuEl.className = "fx-cy-zhuyu";
    zhuyuEl.setAttribute("aria-hidden", "true");
    zhuyuEl.innerHTML = scopeSvgIds(zhuyuBranchRaw, `${scope}-zy`);
    overlay.append(zhuyuEl);
    const zhuyuTwig = zhuyuEl.querySelector<SVGGElement>(".zhuyu-twig");
    let zhuyuTick = 0;
    let lastZhuyuDeg = "";

    // 2) Left -> Right V-formation wild geese flyover stage (overlay)
    const geeseStage = document.createElement("div");
    geeseStage.className = "fx-cy-geese-stage";
    geeseStage.setAttribute("aria-hidden", "true");
    const geeseRunner = document.createElement("div");
    geeseRunner.className = "fx-cy-geese-runner";
    geeseRunner.innerHTML = scopeSvgIds(geeseFlockRaw, `${scope}-gf`);
    geeseStage.append(geeseRunner);
    overlay.append(geeseStage);

    // 3) Clipped Shan-Shui mountain handscroll centerpiece (zero inline CSS vars)
    const peaksStage = document.createElement("span");
    peaksStage.className = "fx-cy-peaks-stage";
    peaksStage.setAttribute("aria-hidden", "true");
    const peaksWrap = document.createElement("span");
    peaksWrap.className = "fx-cy-peaks-wrap";
    const peaksInner = document.createElement("span");
    peaksInner.className = "fx-cy-peaks-inner";
    peaksInner.innerHTML = scopeSvgIds(chongyangPeaksRaw, `${scope}-pk`);
    peaksWrap.append(peaksInner);
    peaksStage.append(peaksWrap);
    clip.append(peaksStage);

    let dark = getDark();
    let skyDpr = 1;
    let glassDpr = 1;
    let w = 0;
    let h = 48;
    let skyW = 0;
    let time = 0;
    let coverAlpha = 1;
    let sendScrollAge = -1;
    let autumnBreeze = 0;
    let gustTimer: ReturnType<typeof setTimeout> | null = null;
    let lastPeaksOp = "";
    let lastPeaksMask = "";

    const leaves: Leaf[] = [];
    const burstLeaves: BurstLeaf[] = [];
    const motes: Mote[] = [];
    const scrollSweeps: ScrollSweep[] = [];
    const geese = { active: false, age: 0, life: 2.35 };
    const ptr = { x: -999, y: -999, insideBox: false, lanternAlpha: 0, moveTimer: 0 };

    // Pre-baked offscreen buffers
    const staticGlass = document.createElement("canvas");
    const idleHillBuf = document.createElement("canvas");
    let mapleSprite = makeMapleSprite(dark ? PAL.dark : PAL.light);
    let ginkgoSprite = makeGinkgoSprite(dark ? PAL.dark : PAL.light);
    let chrysSprite = makeChrysPetalSprite(dark ? PAL.dark : PAL.light);
    let moteSprite = makeMoteSprite(dark ? PAL.dark : PAL.light);
    let hoverSpotSprite = makeSpotSprite(dark ? PAL.dark : PAL.light, dark ? 0.16 : 0.14, dark ? 0.09 : 0.07);
    let sendSpotSprite = makeSpotSprite(dark ? PAL.dark : PAL.light, dark ? 0.18 : 0.16, dark ? 0.1 : 0.08);

    function rebuildSprites() {
      const p = dark ? PAL.dark : PAL.light;
      mapleSprite = makeMapleSprite(p);
      ginkgoSprite = makeGinkgoSprite(p);
      chrysSprite = makeChrysPetalSprite(p);
      moteSprite = makeMoteSprite(p);
      hoverSpotSprite = makeSpotSprite(p, dark ? 0.16 : 0.14, dark ? 0.09 : 0.07);
      sendSpotSprite = makeSpotSprite(p, dark ? 0.18 : 0.16, dark ? 0.1 : 0.08);
    }

    function rebuildStaticGlass() {
      if (w < 10 || h < 10) return;
      const cw = Math.max(1, Math.round(w * glassDpr));
      const ch = Math.max(1, Math.round(h * glassDpr));
      staticGlass.width = cw;
      staticGlass.height = ch;
      const sctx = staticGlass.getContext("2d");
      if (sctx) {
        sctx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);
        const p = dark ? PAL.dark : PAL.light;

        const pocket = sctx.createRadialGradient(w - 34, h * 0.5, 6, w - 76, h * 0.5, 215);
        pocket.addColorStop(0, rgba(p.pocketAmber, dark ? 0.28 : 0.2));
        pocket.addColorStop(0.55, rgba(p.pocketMaple, dark ? 0.1 : 0.07));
        pocket.addColorStop(1, rgba(p.pocketAmber, 0));
        sctx.fillStyle = pocket;
        sctx.fillRect(0, 0, w, h);

        const leftGlow = sctx.createRadialGradient(46, 4, 2, 46, 8, 66);
        leftGlow.addColorStop(0, rgba(p.pocketMaple, dark ? 0.16 : 0.09));
        leftGlow.addColorStop(1, rgba(p.pocketAmber, 0));
        sctx.fillStyle = leftGlow;
        sctx.fillRect(0, 0, 120, h);

        ditherAlphaBand(sctx, Math.floor(Math.max(0, w - 295) * glassDpr), cw, ch);
      }

      // Pre-bake right-pocket faint distant autumn hill silhouette (160x32)
      idleHillBuf.width = Math.round(140 * glassDpr);
      idleHillBuf.height = Math.round(28 * glassDpr);
      const hctx = idleHillBuf.getContext("2d");
      if (hctx) {
        hctx.setTransform(glassDpr, 0, 0, glassDpr, 0, 0);
        const p = dark ? PAL.dark : PAL.light;
        const hg = hctx.createLinearGradient(0, 28, 128, 28);
        hg.addColorStop(0, rgba(p.hillInk, 0));
        hg.addColorStop(0.45, rgba(p.hillInk, dark ? 0.16 : 0.12));
        hg.addColorStop(0.85, rgba(p.pocketAmber, dark ? 0.14 : 0.11));
        hg.addColorStop(1, rgba(p.hillInk, 0));
        hctx.fillStyle = hg;
        hctx.beginPath();
        hctx.moveTo(0, 28);
        hctx.quadraticCurveTo(38, 10, 68, 16);
        hctx.quadraticCurveTo(92, 6, 122, 21);
        hctx.lineTo(128, 28);
        hctx.closePath();
        hctx.fill();
      }
    }

    function fitPeaks() {
      if (w < 10) return;
      const right = measureDraftRight(host);
      if (right <= 0) {
        coverAlpha = 1;
        return;
      }
      const centerLeft = w * 0.5 - 88;
      coverAlpha = clamp((centerLeft - right) / 36, 0, 1);
    }

    function blitLeaf(g: CanvasRenderingContext2D, isGinkgo: boolean, x: number, y: number, sz: number, rot: number, tilt: number, alpha: number) {
      if (alpha <= 0.015) return;
      g.save();
      g.translate(x, y);
      g.rotate(rot);
      g.scale(1, (isGinkgo ? 0.44 : 0.42) + (isGinkgo ? 0.56 : 0.58) * Math.abs(Math.cos(tilt)));
      g.globalAlpha = clamp(alpha, 0, 1);
      const half = (sz / 10) * 12;
      g.drawImage(isGinkgo ? ginkgoSprite : mapleSprite, -half, -half, half * 2, half * 2);
      g.restore();
    }

    function updatePeaksDom(effAlpha: number, sendScrollAlpha: number, scrollRevealX: number) {
      if (effAlpha > 0.01 && coverAlpha > 0.005) {
        const opStr = coverAlpha.toFixed(3);
        if (opStr !== lastPeaksOp) {
          peaksStage.style.opacity = opStr;
          lastPeaksOp = opStr;
        }
        const masks: string[] = [];
        if (ptr.lanternAlpha > 0.01) {
          const la = ptr.lanternAlpha;
          masks.push(
            `radial-gradient(circle 224px at ${ptr.x.toFixed(1)}px ${ptr.y.toFixed(1)}px, rgba(0,0,0,${la.toFixed(3)}) 0%, rgba(0,0,0,${(la * 0.8).toFixed(3)}) 58%, rgba(0,0,0,0) 100%)`,
          );
        }
        if (sendScrollAlpha > 0.01) {
          const sa = sendScrollAlpha;
          masks.push(
            `radial-gradient(circle 270px at ${scrollRevealX.toFixed(1)}px 50%, rgba(0,0,0,${sa.toFixed(3)}) 0%, rgba(0,0,0,${(sa * 0.88).toFixed(3)}) 68%, rgba(0,0,0,0) 100%)`,
          );
        }
        const mStr = masks.join(", ");
        if (mStr !== lastPeaksMask) {
          peaksStage.style.webkitMaskImage = mStr;
          peaksStage.style.maskImage = mStr;
          lastPeaksMask = mStr;
        }
      } else if (lastPeaksOp !== "0") {
        peaksStage.style.opacity = "0";
        lastPeaksOp = "0";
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
        ptr.insideBox = false;
        return;
      }
      const moved = Math.abs(nx - lastPx) > 0.35 || Math.abs(ny - lastPy) > 0.35;
      lastPx = nx;
      lastPy = ny;
      ptr.x = nx;
      ptr.y = ny;
      ptr.insideBox = true;
      if (moved) ptr.moveTimer = 0.28;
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
        fitPeaks();

        if (!leaves.length) {
          const rnd = mulberry(20261018);
          for (let i = 0; i < 14; i++) {
            leaves.push({
              x: PAD_X + rnd() * w,
              y: 36 + rnd() * (ROOF_Y - 40),
              vx: 10 + rnd() * 14,
              vy: 9 + rnd() * 11,
              sz: 4.5 + rnd() * 3.0,
              rot: rnd() * Math.PI * 2,
              spin: (rnd() - 0.5) * 2.1,
              tilt: rnd() * Math.PI * 2,
              tiltSpd: 1.5 + rnd() * 2.0,
              phase: rnd() * Math.PI * 2,
              isGinkgo: i % 2 === 1,
              alpha: 0.62 + rnd() * 0.32,
            });
          }
          for (let i = 0; i < 16; i++) {
            motes.push({
              x: PAD_X + rnd() * w,
              y: 42 + rnd() * (ROOF_Y - 46),
              vx: 4 + rnd() * 8,
              vy: -(4 + rnd() * 7),
              r: 0.8 + rnd() * 1.15,
              phase: rnd() * Math.PI * 2,
              alpha: 0.28 + rnd() * 0.36,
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
        fitPeaks();
      },

      onBurst() {
        if (isMotionPaused(host)) return;
        geese.active = true;
        geese.age = 0;
        geeseRunner.classList.add("flying");
        autumnBreeze = Math.min(1.5, autumnBreeze + 0.95);
        const baseX = PAD_X + w * 0.36;
        const baseY = ROOF_Y - 62;
        for (let i = 0; i < 16; i++) {
          burstLeaves.push({
            x: baseX + (Math.random() - 0.45) * w * 0.84,
            y: baseY + (Math.random() - 0.5) * 48,
            vx: 36 + Math.random() * 58,
            vy: -(16 + Math.random() * 32),
            sz: 4.8 + Math.random() * 3.4,
            rot: Math.random() * Math.PI * 2,
            spin: (Math.random() - 0.5) * 4.8,
            tilt: Math.random() * Math.PI * 2,
            tiltSpd: 2.2 + Math.random() * 2.4,
            isGinkgo: i % 2 === 0,
            age: 0,
            life: 1.35 + Math.random() * 0.65,
          });
        }
        zhuyuEl.classList.remove("gust");
        void zhuyuEl.offsetWidth;
        zhuyuEl.classList.add("gust");
        if (gustTimer) clearTimeout(gustTimer);
        gustTimer = setTimeout(() => {
          zhuyuEl.classList.remove("gust");
          gustTimer = null;
        }, 1700);

        const cPetals = [];
        for (let i = 0; i < 16; i++) {
          cPetals.push({
            u: 0.08 + (i / 15) * 0.84 + (Math.random() - 0.5) * 0.04,
            y: 7 + Math.random() * Math.max(12, h - 14),
            vx: 14 + Math.random() * 24,
            vy: 5 + Math.random() * 12,
            len: 5.5 + Math.random() * 3.6,
            rot: (Math.random() - 0.5) * 1.6,
            spin: (Math.random() - 0.5) * 4.5,
          });
        }
        scrollSweeps.push({ age: 0, life: 1.48, petals: cPetals });
        sendScrollAge = 0;
      },

      isInteractive() {
        const target = ptr.insideBox ? 1 : 0;
        const lanternTransitioning = Math.abs(target - ptr.lanternAlpha) > 0.015;
        return (
          ptr.moveTimer > 0 ||
          lanternTransitioning ||
          geese.active ||
          sendScrollAge >= 0 ||
          scrollSweeps.length > 0 ||
          burstLeaves.length > 0 ||
          autumnBreeze > 0.02
        );
      },

      resetMotion() {
        geese.active = false;
        geese.age = 0;
        geeseRunner.style.opacity = "0";
        geeseRunner.classList.remove("flying");
        sendScrollAge = -1;
        autumnBreeze = 0;
        scrollSweeps.length = 0;
        burstLeaves.length = 0;
        ptr.insideBox = false;
        ptr.lanternAlpha = 0;
        ptr.moveTimer = 0;
        zhuyuEl.classList.remove("gust");
        if (zhuyuTwig) zhuyuTwig.removeAttribute("transform");
        lastZhuyuDeg = "";
        if (gustTimer) {
          clearTimeout(gustTimer);
          gustTimer = null;
        }
        updatePeaksDom(0, 0, w * 0.5);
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

        const targetAlpha = ptr.insideBox && !paused ? 1 : 0;
        ptr.lanternAlpha += (targetAlpha - ptr.lanternAlpha) * Math.min(1, dt * 7);
        if (Math.abs(targetAlpha - ptr.lanternAlpha) < 0.002) ptr.lanternAlpha = targetAlpha;
        autumnBreeze = Math.max(0, autumnBreeze - dt * 0.82);

        let sendScrollAlpha = 0;
        let scrollRevealX = w * 0.5;
        if (sendScrollAge >= 0) {
          sendScrollAge += dt;
          if (sendScrollAge >= SEND_SCROLL_LIFE) {
            sendScrollAge = -1;
          } else if (sendScrollAge > 0.08) {
            const tIn = clamp((sendScrollAge - 0.08) / 0.44, 0, 1);
            const tOut = sendScrollAge > 1.22 ? clamp(1 - (sendScrollAge - 1.22) / 0.83, 0, 1) : 1;
            sendScrollAlpha = smoothstep(tIn) * smoothstep(tOut) * 0.94;
            scrollRevealX = w * (0.34 + 0.16 * smoothstep(tIn));
          }
        }
        const effAlpha = Math.max(ptr.lanternAlpha, sendScrollAlpha);

        // === 1. GLASS LAYER ===
        glassCtx.clearRect(0, 0, w, h);
        glassCtx.drawImage(staticGlass, 0, 0, w, h);

        const idleA = Math.max(0, 1 - 1.25 * effAlpha);
        if (idleA > 0.02 && w > 240) {
          glassCtx.globalAlpha = idleA;
          glassCtx.drawImage(idleHillBuf, w - 156, h - 28, 140, 28);
          glassCtx.globalAlpha = 1;
          blitLeaf(glassCtx, true, w - 76 + Math.sin(time * 1.1) * 3, h * 0.38 + Math.cos(time * 1.4) * 2, 4.2, time * 0.35 + 0.4, time * 1.0, idleA * 0.72);
          blitLeaf(glassCtx, false, w - 110 + Math.cos(time * 1.0) * 3, h * 0.62 + Math.sin(time * 1.3) * 2, 3.8, -time * 0.3 + 1.1, time * 1.1 + 0.7, idleA * 0.62);
        }

        if (effAlpha > 0.01) {
          if (ptr.lanternAlpha > 0.01) {
            glassCtx.globalAlpha = ptr.lanternAlpha;
            glassCtx.drawImage(hoverSpotSprite, ptr.x - 168, ptr.y - 168, 336, 336);
          }
          if (sendScrollAlpha > 0.01) {
            glassCtx.globalAlpha = sendScrollAlpha;
            glassCtx.drawImage(sendSpotSprite, w * 0.5 - 206, h * 0.5 - 206, 412, 412);
          }
          glassCtx.globalAlpha = 1;
        }
        updatePeaksDom(effAlpha, sendScrollAlpha, scrollRevealX);

        for (let i = scrollSweeps.length - 1; i >= 0; i--) {
          const sw = scrollSweeps[i]!;
          sw.age += dt;
          if (sw.age >= sw.life) {
            scrollSweeps.splice(i, 1);
            continue;
          }
          const pr = sw.age / sw.life;
          const ease = 1 - Math.pow(1 - pr, 2.0);
          const beamX = -60 + ease * (w + 150);
          const env = Math.sin(clamp(pr, 0, 1) * Math.PI);

          const bg = glassCtx.createLinearGradient(beamX - 110, 0, beamX + 70, 0);
          bg.addColorStop(0, rgba(p.sunBeam, 0));
          bg.addColorStop(0.42, rgba(p.sunBeam, env * (dark ? 0.24 : 0.22)));
          bg.addColorStop(0.74, rgba(p.sunCore, env * (dark ? 0.3 : 0.26)));
          bg.addColorStop(1, rgba(p.sunCore, 0));
          glassCtx.fillStyle = bg;
          glassCtx.fillRect(Math.max(0, beamX - 110), 0, 180, h);

          for (const cp of sw.petals) {
            const px0 = cp.u * w;
            const dist = beamX - px0;
            if (dist > -14 && dist < 210) {
              const lp = clamp((dist + 14) / 224, 0, 1);
              const pa = Math.sin(lp * Math.PI) * env * (dark ? 0.92 : 0.85);
              if (pa <= 0.015) continue;
              const px = px0 + cp.vx * lp * 0.7;
              const py = cp.y + cp.vy * lp * 0.8 + Math.sin(lp * Math.PI * 2 + cp.rot) * 3;
              const sc = cp.len / 14;
              glassCtx.save();
              glassCtx.translate(px, py);
              glassCtx.rotate(cp.rot + lp * cp.spin);
              glassCtx.globalAlpha = clamp(pa, 0, 1);
              glassCtx.drawImage(chrysSprite, -9 * sc, -4.5 * sc, 18 * sc, 9 * sc);
              glassCtx.restore();
            }
          }
          glassCtx.globalAlpha = 1;
        }

        // === 2. OVERHEAD SKY STAGE ===
        skyCtx.clearRect(0, 0, skyW, SKY_H);

        for (const m of motes) {
          if (!paused) {
            m.x += (m.vx + autumnBreeze * 28 + Math.sin(time * 1.1 + m.phase) * 5) * dt;
            m.y += m.vy * dt;
            if (m.y < 28) {
              m.y = ROOF_Y - 4;
              m.x = PAD_X + Math.random() * w;
            }
            if (m.x > PAD_X + w + 14) m.x = PAD_X - 10;
          }
          const topF = clamp((m.y - 22) / 36, 0, 1);
          const botF = clamp((ROOF_Y - m.y) / 16, 0, 1);
          const tw = 0.55 + 0.45 * Math.sin(time * 2.8 + m.phase);
          const a = m.alpha * topF * botF * tw;
          if (a <= 0.01) continue;
          const r = m.r * 2.4;
          skyCtx.globalAlpha = a;
          skyCtx.drawImage(moteSprite, m.x - r, m.y - r, r * 2, r * 2);
        }
        skyCtx.globalAlpha = 1;

        for (const lf of leaves) {
          if (!paused) {
            lf.x += (lf.vx + autumnBreeze * 42 + Math.sin(time * 1.3 + lf.phase) * 10) * dt;
            lf.y += (lf.vy + Math.cos(time * 1.1 + lf.phase) * 3.5) * dt;
            lf.rot += lf.spin * dt;
            lf.tilt += lf.tiltSpd * dt;
            if (lf.x > PAD_X + w + 20 || lf.y > ROOF_Y + 5) {
              lf.x = PAD_X - 12 + Math.random() * (w * 0.72);
              lf.y = 26 + Math.random() * 24;
            }
          }
          const topF = clamp((lf.y - 22) / 36, 0, 1);
          const botF = clamp((ROOF_Y + 4 - lf.y) / 14, 0, 1);
          blitLeaf(skyCtx, lf.isGinkgo, lf.x, lf.y, lf.sz, lf.rot, lf.tilt, lf.alpha * topF * botF);
        }

        for (let i = burstLeaves.length - 1; i >= 0; i--) {
          const bl = burstLeaves[i]!;
          bl.age += dt;
          if (bl.age >= bl.life) {
            burstLeaves.splice(i, 1);
            continue;
          }
          bl.vx *= Math.max(0, 1 - dt * 0.95);
          bl.vy += 24 * dt;
          bl.x += (bl.vx + Math.sin(time * 4.5 + bl.tilt) * 12) * dt;
          bl.y += bl.vy * dt;
          bl.rot += bl.spin * dt;
          bl.tilt += bl.tiltSpd * dt;
          const pr = bl.age / bl.life;
          const topF = clamp((bl.y - 20) / 36, 0, 1);
          const botF = clamp((ROOF_Y + 6 - bl.y) / 14, 0, 1);
          const a = clamp(pr * 5, 0, 1) * (1 - pr * pr) * topF * botF * 0.94;
          blitLeaf(skyCtx, bl.isGinkgo, bl.x, bl.y, bl.sz, bl.rot, bl.tilt, a);
        }

        if (geese.active) {
          geese.age += dt;
          const pr = geese.age / geese.life;
          if (pr >= 1) {
            geese.active = false;
            geeseRunner.style.opacity = "0";
            geeseRunner.classList.remove("flying");
          } else {
            const easeX = pr * 0.92 + 0.08 * (1 - Math.pow(1 - pr, 2));
            const gx = -56 + easeX * (skyW + 128);
            const climb = Math.sin(pr * Math.PI * 0.72) * 48 + pr * 18;
            const bob = Math.sin(pr * Math.PI * 4.5) * 1.8;
            const gy = ROOF_Y - 52 - climb + bob;
            const pitch = -5.5 + pr * 6.0;
            const edgeA = clamp(pr / 0.11, 0, 1) * clamp((1 - pr) / 0.16, 0, 1);
            geeseRunner.style.opacity = edgeA.toFixed(3);
            geeseRunner.style.transform = `translate3d(${(gx - 63).toFixed(1)}px, ${(gy - 20).toFixed(1)}px, 0) rotate(${pitch.toFixed(2)}deg)`;
          }
        }
        // Gentle zhuyu sprig breeze (~10Hz quantized SVG transform; pauses on read-back / gust)
        if (!paused && zhuyuTwig && !gustTimer && !host.closest("[data-read-back]")) {
          zhuyuTick += dt;
          if (zhuyuTick >= 0.095) {
            zhuyuTick = 0;
            const deg = (Math.round((0.3 + 1.8 * Math.sin((time * Math.PI * 2) / 4.6)) * 5) / 5).toFixed(1);
            if (deg !== lastZhuyuDeg) {
              lastZhuyuDeg = deg;
              zhuyuTwig.setAttribute("transform", `rotate(${deg})`);
            }
          }
        }
      },

      destroy() {
        window.removeEventListener("pointermove", onMove);
        if (gustTimer) clearTimeout(gustTimer);
        overlay.innerHTML = "";
        peaksStage.remove();
        staticGlass.width = 0;
        staticGlass.height = 0;
        idleHillBuf.width = 0;
        idleHillBuf.height = 0;
      },
    };
  },
};

export default chongyangScene;
