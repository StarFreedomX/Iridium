import dumplingPlateRaw from "../assets/dongzhi/dumpling-plate.svg?raw";
import hearthStoveRaw from "../assets/dongzhi/hearth-stove.svg?raw";
import plumBirdRaw from "../assets/dongzhi/plum-bird.svg?raw";
import tangyuanBowlRaw from "../assets/dongzhi/tangyuan-bowl.svg?raw";
import { clamp, ditherAlphaBand, isMotionPaused, measureDraftRight, mulberry, rgba, scopeSvgIds, smoothstep } from "../runtime";
import type { FestivalInstance, FestivalMountContext, FestivalSceneDef, RGB } from "../types";

type Palette = {
  pocketWarm: RGB;
  pocketPlum: RGB;
  hearthGlow: RGB;
  emberCore: RGB;
  frostHi: RGB;
  snow: RGB;
  snowCore: RGB;
  steam: RGB;
  plumA: RGB;
  plumB: RGB;
};

const PAL: { light: Palette; dark: Palette } = {
  light: {
    pocketWarm: [236, 178, 148],
    pocketPlum: [212, 92, 106],
    hearthGlow: [242, 134, 68],
    emberCore: [255, 224, 152],
    frostHi: [188, 212, 238],
    snow: [164, 184, 208],
    snowCore: [255, 255, 255],
    steam: [142, 162, 184],
    plumA: [212, 54, 72],
    plumB: [238, 114, 128],
  },
  dark: {
    pocketWarm: [228, 142, 86],
    pocketPlum: [204, 72, 92],
    hearthGlow: [255, 142, 66],
    emberCore: [255, 234, 174],
    frostHi: [232, 246, 255],
    snow: [212, 228, 246],
    snowCore: [255, 255, 255],
    steam: [232, 240, 248],
    plumA: [224, 66, 86],
    plumB: [248, 132, 146],
  },
};

const PAD_X = 24;
const ROOF_Y = 168;
const SKY_H = 220;
const SEND_PLUM_LIFE = 2.05;

function makePlumPetalSprite(p: Palette): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = 24;
  c.height = 24;
  const g = c.getContext("2d");
  if (!g) return c;
  g.scale(2, 2);
  g.translate(6, 6);
  const sz = 5;
  const gr = g.createRadialGradient(-sz * 0.15, -sz * 0.15, 0.3, 0, 0, sz);
  gr.addColorStop(0, rgba(p.plumB, 1));
  gr.addColorStop(1, rgba(p.plumA, 0.94));
  g.fillStyle = gr;
  g.beginPath();
  g.arc(0, 0, sz * 0.72, 0, Math.PI * 2);
  g.fill();
  return c;
}

function makeSnowSprite(p: Palette, dark: boolean): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = 24;
  c.height = 24;
  const g = c.getContext("2d");
  if (!g) return c;
  const sg = g.createRadialGradient(12, 12, 0.4, 12, 12, 11);
  sg.addColorStop(0, rgba(p.snowCore, dark ? 0.94 : 0.85));
  sg.addColorStop(0.55, rgba(p.snow, dark ? 0.58 : 0.65));
  sg.addColorStop(1, rgba(p.snow, 0));
  g.fillStyle = sg;
  g.fillRect(0, 0, 24, 24);
  return c;
}

function makeSteamSprite(p: Palette): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = 32;
  c.height = 32;
  const g = c.getContext("2d");
  if (!g) return c;
  const sg = g.createRadialGradient(16, 16, 0.6, 16, 16, 15);
  sg.addColorStop(0, rgba(p.steam, 1));
  sg.addColorStop(1, rgba(p.steam, 0));
  g.fillStyle = sg;
  g.fillRect(0, 0, 32, 32);
  return c;
}

function makeEmberSprite(p: Palette, dark: boolean): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = 24;
  c.height = 24;
  const g = c.getContext("2d");
  if (!g) return c;
  const sg = g.createRadialGradient(12, 12, 0.5, 12, 12, 11);
  sg.addColorStop(0, rgba(p.emberCore, 0.98));
  sg.addColorStop(0.5, rgba(p.hearthGlow, dark ? 0.68 : 0.48));
  sg.addColorStop(1, rgba(p.hearthGlow, 0));
  g.fillStyle = sg;
  g.fillRect(0, 0, 24, 24);
  g.fillStyle = rgba(p.emberCore, 0.95);
  g.beginPath();
  g.arc(12, 12, 3.2, 0, Math.PI * 2);
  g.fill();
  return c;
}

function makeRadialSprite(inner: RGB, mid: RGB, outer: RGB, a0: number, a1: number, sz = 160): HTMLCanvasElement {
  const c = document.createElement("canvas");
  c.width = sz;
  c.height = sz;
  const g = c.getContext("2d");
  if (!g) return c;
  const r = sz * 0.5;
  const rg = g.createRadialGradient(r, r, r * 0.03, r, r, r);
  rg.addColorStop(0, rgba(inner, a0));
  rg.addColorStop(0.56, rgba(mid, a1));
  rg.addColorStop(1, rgba(outer, 0));
  g.fillStyle = rg;
  g.fillRect(0, 0, sz, sz);
  return c;
}

function drawMiniCrystal(g: CanvasRenderingContext2D, x: number, y: number, r: number, rot: number, col: RGB, alpha: number) {
  if (alpha <= 0.015) return;
  g.save();
  g.translate(x, y);
  g.rotate(rot);
  g.strokeStyle = rgba(col, alpha);
  g.lineWidth = 0.7;
  g.lineCap = "round";
  for (let k = 0; k < 3; k++) {
    const a = (k * Math.PI) / 3;
    const dx = Math.cos(a) * r;
    const dy = Math.sin(a) * r;
    g.beginPath();
    g.moveTo(-dx, -dy);
    g.lineTo(dx, dy);
    g.stroke();
  }
  g.restore();
}

function drawCurvedSteamRibbon(
  g: CanvasRenderingContext2D,
  bx: number,
  by: number,
  height: number,
  swayX: number,
  phase: number,
  col: RGB,
  alpha: number,
  width = 1.6,
) {
  if (alpha <= 0.012) return;
  g.save();
  g.lineCap = "round";
  g.strokeStyle = rgba(col, alpha * 0.76);
  g.lineWidth = width;
  const s1 = Math.sin(phase) * 3.8;
  const s2 = Math.cos(phase * 0.85) * 4.5;
  g.beginPath();
  g.moveTo(bx, by);
  g.bezierCurveTo(
    bx + swayX * 0.35 + s1,
    by - height * 0.36,
    bx + swayX * 0.72 - s2,
    by - height * 0.7,
    bx + swayX + s1 * 0.7,
    by - height,
  );
  g.stroke();
  g.restore();
}

type SnowFlake = { x: number; y: number; vx: number; vy: number; r: number; phase: number; alpha: number };
type PlumPetal = { x: number; y: number; vx: number; vy: number; sz: number; rot: number; spin: number; tilt: number; tiltSpd: number; phase: number; alpha: number };
type SteamPuff = { x: number; y: number; vx: number; vy: number; r: number; grow: number; phase: number; age: number; life: number; alpha: number };
type HearthSpark = { x: number; y: number; vx: number; vy: number; r: number; phase: number; age: number; life: number };
type BurstPetal = { x: number; y: number; vx: number; vy: number; sz: number; rot: number; spin: number; tilt: number; tiltSpd: number; age: number; life: number };
type ThawWave = { age: number; life: number };

const dongzhiScene: FestivalSceneDef = {
  id: "dongzhi",
  sendEmblem(scope, variant) {
    return scopeSvgIds(variant === "tangyuan" ? tangyuanBowlRaw : dumplingPlateRaw, scope);
  },

  mount(ctx: FestivalMountContext): FestivalInstance {
    const { host, skyCanvas, glassCanvas, clip, overlay, scope, getDark, getQuiet } = ctx;
    const skyCtx = skyCanvas.getContext("2d")!;
    const glassCtx = glassCanvas.getContext("2d")!;

    // 1) Perched upper-left Red-Clay Hearth Stove + Celadon Kettle (overlay, pointer-events: none)
    const hearthEl = document.createElement("div");
    hearthEl.className = "fx-dz-hearth";
    hearthEl.setAttribute("aria-hidden", "true");
    hearthEl.innerHTML = scopeSvgIds(hearthStoveRaw, `${scope}-hr`);
    overlay.append(hearthEl);

    // 2) Clipped Snow-Plum & Winter Bird centerpiece (zero inline CSS vars)
    const plumStage = document.createElement("span");
    plumStage.className = "fx-dz-plum-stage";
    plumStage.setAttribute("aria-hidden", "true");
    const plumWrap = document.createElement("span");
    plumWrap.className = "fx-dz-plum-wrap";
    const plumInner = document.createElement("span");
    plumInner.className = "fx-dz-plum-inner";
    plumInner.innerHTML = scopeSvgIds(plumBirdRaw, `${scope}-pb`);
    plumWrap.append(plumInner);
    plumStage.append(plumWrap);
    clip.append(plumStage);
    const plumFlowers = [...plumInner.querySelectorAll<SVGElement>(".plum-flower")];

    let dark = getDark();
    let skyDpr = 1;
    let glassDpr = 1;
    let w = 0;
    let h = 48;
    let skyW = 0;
    let time = 0;
    let coverAlpha = 1;
    let hearthGlow = 0;
    let sendPlumAge = -1;
    let steamAccum = 0;
    let flowerTimers: ReturnType<typeof setTimeout>[] = [];
    let chirpTimer: ReturnType<typeof setTimeout> | null = null;
    let stokeTimer: ReturnType<typeof setTimeout> | null = null;
    let lastPlumOp = "";
    let lastPlumMask = "";
    let lastPlumLit = false;

    const snow: SnowFlake[] = [];
    const skyPetals: PlumPetal[] = [];
    const steam: SteamPuff[] = [];
    const hearthSparks: HearthSpark[] = [];
    const burstPetals: BurstPetal[] = [];
    const thawWaves: ThawWave[] = [];
    const ptr = { x: -999, y: -999, insideBox: false, lanternAlpha: 0, moveTimer: 0, animTimer: 0 };

    // Pre-baked offscreen buffers
    const staticGlass = document.createElement("canvas");
    let plumSprite = makePlumPetalSprite(dark ? PAL.dark : PAL.light);
    let snowSprite = makeSnowSprite(dark ? PAL.dark : PAL.light, dark);
    let steamSprite = makeSteamSprite(dark ? PAL.dark : PAL.light);
    let emberSprite = makeEmberSprite(dark ? PAL.dark : PAL.light, dark);
    let hearthSkyGlow = makeRadialSprite((dark ? PAL.dark : PAL.light).hearthGlow, (dark ? PAL.dark : PAL.light).hearthGlow, (dark ? PAL.dark : PAL.light).hearthGlow, dark ? 0.34 : 0.16, dark ? 0.12 : 0.06, 96);
    let hoverSpotSprite = makeRadialSprite((dark ? PAL.dark : PAL.light).hearthGlow, (dark ? PAL.dark : PAL.light).pocketPlum, (dark ? PAL.dark : PAL.light).pocketWarm, dark ? 0.13 : 0.09, dark ? 0.09 : 0.06, 160);
    let sendSpotSprite = makeRadialSprite((dark ? PAL.dark : PAL.light).hearthGlow, (dark ? PAL.dark : PAL.light).pocketPlum, (dark ? PAL.dark : PAL.light).pocketWarm, dark ? 0.16 : 0.12, dark ? 0.11 : 0.08, 160);

    function rebuildSprites() {
      const p = dark ? PAL.dark : PAL.light;
      plumSprite = makePlumPetalSprite(p);
      snowSprite = makeSnowSprite(p, dark);
      steamSprite = makeSteamSprite(p);
      emberSprite = makeEmberSprite(p, dark);
      hearthSkyGlow = makeRadialSprite(p.hearthGlow, p.hearthGlow, p.hearthGlow, dark ? 0.34 : 0.16, dark ? 0.12 : 0.06, 96);
      hoverSpotSprite = makeRadialSprite(p.hearthGlow, p.pocketPlum, p.pocketWarm, dark ? 0.13 : 0.09, dark ? 0.09 : 0.06, 160);
      sendSpotSprite = makeRadialSprite(p.hearthGlow, p.pocketPlum, p.pocketWarm, dark ? 0.16 : 0.12, dark ? 0.11 : 0.08, 160);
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

      const pocket = sctx.createRadialGradient(w - 34, h * 0.5, 6, w - 76, h * 0.5, 210);
      pocket.addColorStop(0, rgba(p.pocketWarm, dark ? 0.24 : 0.14));
      pocket.addColorStop(0.55, rgba(p.pocketPlum, dark ? 0.1 : 0.06));
      pocket.addColorStop(1, rgba(p.pocketWarm, 0));
      sctx.fillStyle = pocket;
      sctx.fillRect(0, 0, w, h);

      const leftHearth = sctx.createRadialGradient(41, 0, 2, 41, 6, 78);
      leftHearth.addColorStop(0, rgba(p.hearthGlow, dark ? 0.28 : 0.14));
      leftHearth.addColorStop(0.55, rgba(p.pocketPlum, dark ? 0.1 : 0.05));
      leftHearth.addColorStop(1, rgba(p.hearthGlow, 0));
      sctx.fillStyle = leftHearth;
      sctx.fillRect(0, 0, 140, h);

      ditherAlphaBand(sctx, Math.floor(Math.max(0, w - 295) * glassDpr), cw, ch);
    }

    function fitPlum() {
      if (w < 10) return;
      const right = measureDraftRight(host);
      if (right <= 0) {
        coverAlpha = 1;
        return;
      }
      const centerLeft = w * 0.5 - 88;
      coverAlpha = clamp((centerLeft - right) / 36, 0, 1);
    }

    function blitPlumPetal(g: CanvasRenderingContext2D, x: number, y: number, sz: number, rot: number, tilt: number, alpha: number) {
      if (alpha <= 0.015) return;
      g.save();
      g.translate(x, y);
      g.rotate(rot);
      g.scale(1, 0.48 + 0.52 * Math.abs(Math.cos(tilt)));
      g.globalAlpha = clamp(alpha, 0, 1);
      const half = (sz / 5) * 6;
      g.drawImage(plumSprite, -half, -half, half * 2, half * 2);
      g.restore();
    }

    function spawnSteamPuff(fromSpout = true, strong = false) {
      const sx = PAD_X + 22 + (fromSpout ? 35.0 : 18.7);
      const sy = ROOF_Y - 27.5 + (fromSpout ? 4.4 : 1.8);
      steam.push({
        x: sx + (Math.random() - 0.5) * 1.8,
        y: sy,
        vx: (fromSpout ? 11.5 : 4.0) + (Math.random() - 0.35) * 6,
        vy: -(18 + Math.random() * (strong ? 15 : 9)),
        r: (strong ? 2.4 : 1.8) + Math.random() * 1.4,
        grow: 7.5 + Math.random() * 4.5,
        phase: Math.random() * Math.PI * 2,
        age: 0,
        life: (strong ? 1.55 : 1.35) + Math.random() * 0.45,
        alpha: strong ? 0.24 : 0.16,
      });
    }

    function updatePlumDom(effAlpha: number, sendPlumAlpha: number, paused: boolean) {
      const lit = effAlpha > 0.01 && coverAlpha > 0.01 && !paused;
      if (lit !== lastPlumLit) {
        plumStage.classList.toggle("lit", lit);
        lastPlumLit = lit;
      }
      if (effAlpha > 0.01 && coverAlpha > 0.005) {
        const opStr = coverAlpha.toFixed(3);
        if (opStr !== lastPlumOp) {
          plumStage.style.opacity = opStr;
          lastPlumOp = opStr;
        }
        const masks: string[] = [];
        if (ptr.lanternAlpha > 0.01) {
          const la = ptr.lanternAlpha;
          masks.push(
            `radial-gradient(circle 224px at ${ptr.x.toFixed(1)}px ${ptr.y.toFixed(1)}px, rgba(0,0,0,${la.toFixed(3)}) 0%, rgba(0,0,0,${(la * 0.8).toFixed(3)}) 58%, rgba(0,0,0,0) 100%)`,
          );
        }
        if (sendPlumAlpha > 0.01) {
          const sa = sendPlumAlpha;
          masks.push(
            `radial-gradient(circle 268px at 50% 50%, rgba(0,0,0,${sa.toFixed(3)}) 0%, rgba(0,0,0,${(sa * 0.88).toFixed(3)}) 66%, rgba(0,0,0,0) 100%)`,
          );
        }
        const mStr = masks.join(", ");
        if (mStr !== lastPlumMask) {
          plumStage.style.webkitMaskImage = mStr;
          plumStage.style.maskImage = mStr;
          lastPlumMask = mStr;
        }
      } else if (lastPlumOp !== "0") {
        plumStage.style.opacity = "0";
        lastPlumOp = "0";
      }
    }

    function clearTimers() {
      for (const tm of flowerTimers) clearTimeout(tm);
      flowerTimers = [];
      if (chirpTimer) {
        clearTimeout(chirpTimer);
        chirpTimer = null;
      }
      if (stokeTimer) {
        clearTimeout(stokeTimer);
        stokeTimer = null;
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
        fitPlum();

        if (!snow.length) {
          const rnd = mulberry(20261221);
          for (let i = 0; i < 34; i++) {
            snow.push({
              x: PAD_X + rnd() * w,
              y: 34 + rnd() * (ROOF_Y - 36),
              vx: -(4 + rnd() * 9),
              vy: 9 + rnd() * 14,
              r: 0.9 + rnd() * 1.65,
              phase: rnd() * Math.PI * 2,
              alpha: 0.36 + rnd() * 0.44,
            });
          }
          for (let i = 0; i < 7; i++) {
            skyPetals.push({
              x: PAD_X + rnd() * w,
              y: 38 + rnd() * (ROOF_Y - 42),
              vx: -(8 + rnd() * 10),
              vy: 8 + rnd() * 9,
              sz: 2.8 + rnd() * 1.8,
              rot: rnd() * Math.PI * 2,
              spin: (rnd() - 0.5) * 2.2,
              tilt: rnd() * Math.PI * 2,
              tiltSpd: 1.8 + rnd() * 1.8,
              phase: rnd() * Math.PI * 2,
              alpha: 0.62 + rnd() * 0.3,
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
        fitPlum();
      },

      onBurst() {
        if (isMotionPaused(host)) return;
        hearthGlow = 1.0;
        const hx = PAD_X + 22 + 19;
        const hy = ROOF_Y - 8;
        for (let i = 0; i < 12; i++) {
          const dir = Math.random() - 0.25;
          hearthSparks.push({
            x: hx + (Math.random() - 0.5) * 24,
            y: hy - Math.random() * 12,
            vx: dir * (22 + Math.random() * 34) + 14,
            vy: -(24 + Math.random() * 42),
            r: 0.65 + Math.random() * 0.72,
            phase: Math.random() * Math.PI * 2,
            age: 0,
            life: 0.9 + Math.random() * 0.65,
          });
        }
        for (let i = 0; i < 4; i++) spawnSteamPuff(true, true);
        const bx = PAD_X + w * 0.5;
        const by = ROOF_Y - 48;
        for (let i = 0; i < 14; i++) {
          burstPetals.push({
            x: bx + (Math.random() - 0.5) * w * 0.78,
            y: by + (Math.random() - 0.5) * 46,
            vx: (Math.random() - 0.5) * 44,
            vy: -(18 + Math.random() * 34),
            sz: 2.9 + Math.random() * 2.2,
            rot: Math.random() * Math.PI * 2,
            spin: (Math.random() - 0.5) * 4.8,
            tilt: Math.random() * Math.PI * 2,
            tiltSpd: 2.4 + Math.random() * 2.4,
            age: 0,
            life: 1.35 + Math.random() * 0.65,
          });
        }
        hearthEl.classList.add("stoked");
        if (stokeTimer) clearTimeout(stokeTimer);
        stokeTimer = setTimeout(() => {
          hearthEl.classList.remove("stoked");
          stokeTimer = null;
        }, 1250);

        thawWaves.push({ age: 0, life: 1.65 });
        sendPlumAge = 0;

        for (const tm of flowerTimers) clearTimeout(tm);
        flowerTimers = [];
        for (const el of plumFlowers) el.classList.remove("lit");
        plumFlowers.forEach((el, idx) => {
          flowerTimers.push(setTimeout(() => el.classList.add("lit"), 140 + idx * 65));
          flowerTimers.push(setTimeout(() => el.classList.remove("lit"), 1180 + idx * 55));
        });
        plumWrap.classList.remove("chirping");
        void plumWrap.offsetWidth;
        plumWrap.classList.add("chirping");
        if (chirpTimer) clearTimeout(chirpTimer);
        chirpTimer = setTimeout(() => {
          plumWrap.classList.remove("chirping");
          chirpTimer = null;
        }, 1500);
      },

      isInteractive() {
        const target = ptr.insideBox ? 1 : 0;
        const lanternTransitioning = Math.abs(target - ptr.lanternAlpha) > 0.015;
        return (
          ptr.moveTimer > 0 ||
          lanternTransitioning ||
          sendPlumAge >= 0 ||
          thawWaves.length > 0 ||
          hearthSparks.length > 0 ||
          burstPetals.length > 0 ||
          hearthGlow > 0.02
        );
      },

      resetMotion() {
        clearTimers();
        sendPlumAge = -1;
        hearthGlow = 0;
        steam.length = 0;
        hearthSparks.length = 0;
        burstPetals.length = 0;
        thawWaves.length = 0;
        ptr.insideBox = false;
        ptr.lanternAlpha = 0;
        ptr.moveTimer = 0;
        ptr.animTimer = 0;
        hearthEl.classList.remove("stoked");
        plumWrap.classList.remove("chirping");
        for (const el of plumFlowers) el.classList.remove("lit");
        updatePlumDom(0, 0, true);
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
        hearthGlow = Math.max(0, hearthGlow - dt * 0.85);

        if (!paused) {
          steamAccum += dt * (2.6 + hearthGlow * 4.5);
          while (steamAccum >= 1) {
            steamAccum -= 1;
            spawnSteamPuff(Math.random() < 0.72, hearthGlow > 0.35);
          }
        }

        let sendPlumAlpha = 0;
        if (sendPlumAge >= 0) {
          sendPlumAge += dt;
          if (sendPlumAge >= SEND_PLUM_LIFE) {
            sendPlumAge = -1;
          } else if (sendPlumAge > 0.1) {
            const tIn = clamp((sendPlumAge - 0.1) / 0.44, 0, 1);
            const tOut = sendPlumAge > 1.24 ? clamp(1 - (sendPlumAge - 1.24) / 0.81, 0, 1) : 1;
            sendPlumAlpha = smoothstep(tIn) * smoothstep(tOut) * 0.94;
          }
        }
        const effAlpha = Math.max(ptr.lanternAlpha, sendPlumAlpha);

        // === 1. GLASS LAYER ===
        glassCtx.clearRect(0, 0, w, h);
        glassCtx.drawImage(staticGlass, 0, 0, w, h);

        if (hearthGlow > 0.02) {
          glassCtx.globalAlpha = hearthGlow;
          glassCtx.drawImage(sendSpotSprite, 41 - 104, 6 - 104, 208, 208);
          glassCtx.globalAlpha = 1;
        }

        const idleA = Math.max(0, 1 - 1.25 * effAlpha);
        if (idleA > 0.02 && w > 240) {
          blitPlumPetal(glassCtx, w - 58 + Math.sin(time * 1.0) * 2.5, h * 0.36 + Math.cos(time * 1.2) * 1.8, 2.8, time * 0.35, time * 1.0, idleA * 0.7);
          blitPlumPetal(glassCtx, w - 88 + Math.cos(time * 0.9) * 2.5, h * 0.66 + Math.sin(time * 1.1) * 1.6, 2.3, -time * 0.28 + 1.1, time * 1.1, idleA * 0.54);
        }

        if (effAlpha > 0.01) {
          if (ptr.lanternAlpha > 0.01) {
            glassCtx.globalAlpha = ptr.lanternAlpha;
            glassCtx.drawImage(hoverSpotSprite, ptr.x - 168, ptr.y - 168, 336, 336);
          }
          if (sendPlumAlpha > 0.01) {
            glassCtx.globalAlpha = sendPlumAlpha;
            glassCtx.drawImage(sendSpotSprite, w * 0.5 - 206, h * 0.5 - 206, 412, 412);
          }
          glassCtx.globalAlpha = 1;
        }
        updatePlumDom(effAlpha, sendPlumAlpha, paused);

        let maxThawFront = -1;
        for (let i = thawWaves.length - 1; i >= 0; i--) {
          const tw = thawWaves[i]!;
          tw.age += dt;
          if (tw.age >= tw.life) {
            thawWaves.splice(i, 1);
            continue;
          }
          const pr = tw.age / tw.life;
          const ease = 1 - Math.pow(1 - pr, 1.85);
          const frontX = 34 + ease * (w - 28);
          maxThawFront = Math.max(maxThawFront, frontX);
          const env = Math.sin(clamp(pr, 0, 1) * Math.PI);

          const wg = glassCtx.createRadialGradient(frontX, h * 0.44, 6, frontX, h * 0.48, 152);
          wg.addColorStop(0, rgba(p.emberCore, env * (dark ? 0.28 : 0.2)));
          wg.addColorStop(0.42, rgba(p.hearthGlow, env * (dark ? 0.22 : 0.14)));
          wg.addColorStop(0.75, rgba(p.pocketPlum, env * (dark ? 0.11 : 0.07)));
          wg.addColorStop(1, rgba(p.hearthGlow, 0));
          glassCtx.fillStyle = wg;
          glassCtx.fillRect(0, 0, w, h);

          const lineG = glassCtx.createLinearGradient(frontX, 2, frontX, h - 2);
          lineG.addColorStop(0, rgba(p.emberCore, 0));
          lineG.addColorStop(0.5, rgba(p.emberCore, env * (dark ? 0.42 : 0.34)));
          lineG.addColorStop(1, rgba(p.emberCore, 0));
          glassCtx.strokeStyle = lineG;
          glassCtx.lineWidth = 1.6;
          glassCtx.beginPath();
          glassCtx.moveTo(frontX - 10, 3);
          glassCtx.quadraticCurveTo(frontX + 10, h * 0.5, frontX - 8, h - 3);
          glassCtx.stroke();

          for (let s = 0; s < 5; s++) {
            const sx = frontX - 12 - s * 16 + Math.sin(time * 4 + s * 1.9) * 4;
            const sy = 8 + ((s * 17 + 7) % 32);
            if (sx > 48 && sx < w - 42) {
              const sa = env * (0.45 + 0.45 * Math.sin(time * 11 + s * 2.3)) * (dark ? 0.65 : 0.5);
              glassCtx.fillStyle = rgba(p.emberCore, sa);
              glassCtx.beginPath();
              glassCtx.arc(sx, sy, 1.05, 0, Math.PI * 2);
              glassCtx.fill();
            }
          }
        }

        const rimeSpots: readonly [number, number, number, number][] = [
          [w * 0.24, 5.5, 2.8, 0.2],
          [w * 0.36, 4.5, 2.3, 0.8],
          [w * 0.66, 4.8, 2.6, 0.4],
          [w * 0.78, 5.2, 3.0, 1.1],
          [w - 64, 5.5, 2.5, 0.5],
          [w - 52, h - 5.5, 2.4, 0.9],
        ];
        for (const [rx, ry, rr, rot] of rimeSpots) {
          const melted = maxThawFront > 0 ? clamp((maxThawFront - rx + 40) / 80, 0, 1) : 0;
          const rimeA = (1 - melted) * (dark ? 0.34 : 0.38) * (0.75 + 0.25 * Math.sin(time * 1.8 + rot * 4));
          drawMiniCrystal(glassCtx, rx, ry, rr, rot, p.frostHi, rimeA);
        }

        // === 2. OVERHEAD SKY STAGE ===
        skyCtx.clearRect(0, 0, skyW, SKY_H);

        // 2a. Soft hearth glow beneath the clay stove (pre-baked sprite)
        const gr = 32 + hearthGlow * 14;
        skyCtx.globalAlpha = clamp(0.75 + hearthGlow * 0.5, 0, 1);
        skyCtx.drawImage(hearthSkyGlow, PAD_X + 41 - gr, ROOF_Y - 12 - gr, gr * 2, gr * 2);
        skyCtx.globalAlpha = 1;

        // 2b. Gentle winter snowflakes (pre-baked sprite)
        for (const fl of snow) {
          if (!paused) {
            fl.x += (fl.vx + Math.sin(time * 1.1 + fl.phase) * 7) * dt;
            fl.y += fl.vy * dt;
            if (fl.y > ROOF_Y + 3) {
              fl.y = 24 + Math.random() * 18;
              fl.x = PAD_X + Math.random() * (w + 30);
            }
            if (fl.x < PAD_X - 14) fl.x = PAD_X + w + 10;
          }
          const topF = clamp((fl.y - 20) / 38, 0, 1);
          const botF = clamp((ROOF_Y + 4 - fl.y) / 14, 0, 1);
          const a = fl.alpha * topF * botF;
          if (a <= 0.01) continue;
          const r = fl.r * 2.1;
          skyCtx.globalAlpha = a;
          skyCtx.drawImage(snowSprite, fl.x - r, fl.y - r, r * 2, r * 2);
        }
        skyCtx.globalAlpha = 1;

        // 2c. Kettle steam ribbons & drifting steam puffs
        const spX = PAD_X + 22 + 35.0;
        const spY = ROOF_Y - 27.5 + 4.4;
        const stBoost = 1 + hearthGlow * 0.85;
        drawCurvedSteamRibbon(skyCtx, spX, spY, 28 + hearthGlow * 18, 12 + hearthGlow * 8, time * 2.1, p.steam, (dark ? 0.34 : 0.36) * stBoost, 1.55);
        drawCurvedSteamRibbon(skyCtx, spX - 1.5, spY + 1, 20 + hearthGlow * 14, 7 + hearthGlow * 5, time * 2.5 + 2.2, p.steam, (dark ? 0.22 : 0.24) * stBoost, 1.15);

        for (let i = steam.length - 1; i >= 0; i--) {
          const st = steam[i]!;
          st.age += dt;
          if (st.age >= st.life) {
            steam.splice(i, 1);
            continue;
          }
          const pr = st.age / st.life;
          st.vx *= Math.max(0, 1 - dt * 1.15);
          st.x += (st.vx + Math.sin(time * 2.4 + st.phase) * 7) * dt;
          st.y += st.vy * dt;
          const rad = st.r + pr * st.grow;
          const topF = clamp((st.y - 20) / 36, 0, 1);
          const a = Math.sin(pr * Math.PI) * (1 - pr * 0.5) * st.alpha * topF * (dark ? 0.75 : 0.7);
          if (a <= 0.008) continue;
          skyCtx.globalAlpha = a;
          skyCtx.drawImage(steamSprite, st.x - rad, st.y - rad, rad * 2, rad * 2);
        }
        skyCtx.globalAlpha = 1;

        // 2c-2. Warm soup steam above right-side dumpling/tangyuan emblem when empty (not quiet)
        if (!getQuiet()) {
          const bx = PAD_X + w - 24;
          const by = ROOF_Y + 2;
          const bowlBoost = 1 + hearthGlow * 0.45;
          drawCurvedSteamRibbon(skyCtx, bx - 3.5, by, 20 + hearthGlow * 6, 4.5, time * 1.65 + 0.4, p.steam, (dark ? 0.26 : 0.28) * bowlBoost, 1.15);
          drawCurvedSteamRibbon(skyCtx, bx + 3.0, by - 1, 16 + hearthGlow * 5, 6.0, time * 1.9 + 2.4, p.steam, (dark ? 0.2 : 0.22) * bowlBoost, 0.95);
        }

        // 2d. Crisp charcoal sparks on Send (pre-baked sprite)
        for (let i = hearthSparks.length - 1; i >= 0; i--) {
          const sp = hearthSparks[i]!;
          sp.age += dt;
          if (sp.age >= sp.life) {
            hearthSparks.splice(i, 1);
            continue;
          }
          sp.vx *= Math.max(0, 1 - dt * 1.25);
          sp.x += (sp.vx + Math.sin(time * 7 + sp.phase) * 9) * dt;
          sp.y += sp.vy * dt;
          const pr = sp.age / sp.life;
          const tw = 0.65 + 0.35 * Math.sin(time * 18 + sp.phase);
          const topF = clamp((sp.y - 20) / 36, 0, 1);
          const a = (1 - pr * pr) * tw * topF;
          const r = sp.r * 2.1;
          skyCtx.globalAlpha = a;
          skyCtx.drawImage(emberSprite, sp.x - r, sp.y - r, r * 2, r * 2);
        }
        skyCtx.globalAlpha = 1;

        // 2e. Ambient & Send swirling crimson plum blossom petals
        for (const pt of skyPetals) {
          if (!paused) {
            pt.x += (pt.vx + Math.sin(time * 1.3 + pt.phase) * 9) * dt;
            pt.y += pt.vy * dt;
            pt.rot += pt.spin * dt;
            pt.tilt += pt.tiltSpd * dt;
            if (pt.x < PAD_X - 16 || pt.y > ROOF_Y + 5) {
              pt.x = PAD_X + w * (0.25 + Math.random() * 0.8);
              pt.y = 26 + Math.random() * 22;
            }
          }
          const topF = clamp((pt.y - 22) / 36, 0, 1);
          const botF = clamp((ROOF_Y + 4 - pt.y) / 14, 0, 1);
          blitPlumPetal(skyCtx, pt.x, pt.y, pt.sz, pt.rot, pt.tilt, pt.alpha * topF * botF);
        }
        for (let i = burstPetals.length - 1; i >= 0; i--) {
          const bp = burstPetals[i]!;
          bp.age += dt;
          if (bp.age >= bp.life) {
            burstPetals.splice(i, 1);
            continue;
          }
          bp.vx *= Math.max(0, 1 - dt * 1.1);
          bp.vy += 20 * dt;
          bp.x += (bp.vx + Math.sin(time * 5 + bp.tilt) * 10) * dt;
          bp.y += bp.vy * dt;
          bp.rot += bp.spin * dt;
          bp.tilt += bp.tiltSpd * dt;
          const pr = bp.age / bp.life;
          const topF = clamp((bp.y - 20) / 36, 0, 1);
          const botF = clamp((ROOF_Y + 6 - bp.y) / 14, 0, 1);
          const a = clamp(pr * 5, 0, 1) * (1 - pr * pr) * topF * botF * 0.94;
          blitPlumPetal(skyCtx, bp.x, bp.y, bp.sz, bp.rot, bp.tilt, a);
        }
      },

      destroy() {
        window.removeEventListener("pointermove", onMove);
        clearTimers();
        overlay.innerHTML = "";
        plumStage.remove();
        staticGlass.width = 0;
        staticGlass.height = 0;
      },
    };
  },
};

export default dongzhiScene;
