import dragonBoatRaw from "../assets/duanwu/dragon-boat.svg?raw";
import sachetRaw from "../assets/duanwu/sachet.svg?raw";
import zongziEmblemRaw from "../assets/duanwu/zongzi-emblem.svg?raw";
import { clamp, ditherAlphaBand, isMotionPaused, measureDraftRight, mulberry, rgba, scopeSvgIds } from "../runtime";
import type { FestivalInstance, FestivalMountContext, FestivalSceneDef, RGB } from "../types";

type Palette = {
  pocketJade: RGB;
  pocketGold: RGB;
  rimJade: RGB;
  rimGold: RGB;
  leafDeep: RGB;
  leafMid: RGB;
  leafLight: RGB;
  moteGold: RGB;
  moteJade: RGB;
  hookGold: RGB;
  hookBright: RGB;
};

const PAL: { light: Palette; dark: Palette } = {
  light: {
    pocketJade: [22, 148, 108],
    pocketGold: [222, 168, 52],
    rimJade: [28, 154, 114],
    rimGold: [204, 152, 42],
    leafDeep: [24, 118, 78],
    leafMid: [54, 164, 104],
    leafLight: [132, 206, 118],
    moteGold: [218, 162, 42],
    moteJade: [34, 168, 130],
    hookGold: [198, 146, 38],
    hookBright: [242, 204, 96],
  },
  dark: {
    pocketJade: [18, 148, 112],
    pocketGold: [248, 198, 86],
    rimJade: [92, 224, 178],
    rimGold: [252, 212, 112],
    leafDeep: [22, 128, 88],
    leafMid: [66, 192, 126],
    leafLight: [158, 232, 148],
    moteGold: [255, 222, 122],
    moteJade: [96, 234, 188],
    hookGold: [218, 166, 56],
    hookBright: [255, 232, 134],
  },
};

const PAD_X = 24;
const ROOF_Y = 168;
const SKY_H = 220;
const SEND_BOAT_LIFE = 1.38;

function makeLeafSprite(p: Palette, dark: boolean): HTMLCanvasElement {
  // Logical len=20, wid=5 -> 48x24 canvas at 2x
  const c = document.createElement("canvas");
  c.width = 48;
  c.height = 24;
  const g = c.getContext("2d");
  if (!g) return c;
  g.scale(2, 2);
  g.translate(12, 6);
  const len = 20;
  const wid = 5;
  const lg = g.createLinearGradient(-len * 0.5, 0, len * 0.5, 0);
  lg.addColorStop(0, rgba(p.leafDeep, 1));
  lg.addColorStop(0.52, rgba(p.leafMid, 1));
  lg.addColorStop(1, rgba(p.leafLight, 0.94));
  g.fillStyle = lg;
  g.beginPath();
  g.moveTo(-len * 0.52, 0);
  g.quadraticCurveTo(-len * 0.06, -wid, len * 0.52, 0);
  g.quadraticCurveTo(-len * 0.06, wid, -len * 0.52, 0);
  g.closePath();
  g.fill();
  g.strokeStyle = rgba(p.leafLight, dark ? 0.58 : 0.45);
  g.lineWidth = 0.65;
  g.beginPath();
  g.moveTo(-len * 0.42, 0);
  g.quadraticCurveTo(0, -wid * 0.08, len * 0.42, 0);
  g.stroke();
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
  rg.addColorStop(0, rgba(p.rimGold, innerA));
  rg.addColorStop(0.52, rgba(p.rimJade, midA));
  rg.addColorStop(1, rgba(p.pocketJade, 0));
  g.fillStyle = rg;
  g.fillRect(0, 0, sz, sz);
  return c;
}

function drawLeftSachetHook(g: CanvasRenderingContext2D, cornerX: number, roofY: number, p: Palette, dark: boolean) {
  g.save();
  const innerX = cornerX + 18;
  const hookX = cornerX - 0.5;
  const hookY = roofY + 6.6;

  g.strokeStyle = rgba(p.hookGold, dark ? 0.92 : 0.86);
  g.lineWidth = 1.65;
  g.lineCap = "round";
  g.beginPath();
  g.moveTo(innerX, roofY + 0.6);
  g.quadraticCurveTo(cornerX + 5.0, roofY - 0.8, hookX, hookY);
  g.stroke();

  g.strokeStyle = rgba(p.hookBright, dark ? 0.85 : 0.72);
  g.lineWidth = 0.75;
  g.beginPath();
  g.moveTo(innerX - 2, roofY + 0.3);
  g.quadraticCurveTo(cornerX + 5.2, roofY - 1.1, hookX + 0.3, hookY - 1.2);
  g.stroke();

  const pinX = cornerX + 7.2;
  const pinY = roofY + 0.3;
  g.fillStyle = rgba(p.hookBright, 0.96);
  g.beginPath();
  g.arc(pinX, pinY, 2.0, 0, Math.PI * 2);
  g.fill();
  g.fillStyle = rgba(p.rimJade, 0.95);
  g.beginPath();
  g.arc(pinX, pinY, 1.05, 0, Math.PI * 2);
  g.fill();
  g.restore();
}

type Leaf = { x: number; y: number; vx: number; vy: number; len: number; wid: number; ang: number; spin: number; fold: number; foldSpd: number; phase: number; alpha: number };
type BurstLeaf = { x: number; y: number; vx: number; vy: number; len: number; wid: number; ang: number; spin: number; fold: number; foldSpd: number; age: number; life: number };
type Mote = { x: number; y: number; vx: number; vy: number; r: number; phase: number; isGold: boolean; alpha: number };
type Droplet = { x: number; y: number; vx: number; vy: number; r: number; age: number; life: number; isGold: boolean };
type DrumBeat = { x: number; y: number; age: number; life: number };
type OarSplash = { x: number; y: number; age: number; life: number; width: number; beads: { vx: number; vy: number; r: number; gold: boolean }[] };
type SkyDrum = { x: number; y: number; age: number; life: number; maxR: number };

const duanwuScene: FestivalSceneDef = {
  id: "duanwu",
  sendEmblem(scope) {
    return scopeSvgIds(zongziEmblemRaw, scope);
  },

  mount(ctx: FestivalMountContext): FestivalInstance {
    const { host, skyCanvas, glassCanvas, clip, overlay, scope, getDark, wake } = ctx;
    const skyCtx = skyCanvas.getContext("2d")!;
    const glassCtx = glassCanvas.getContext("2d")!;

    // 1) Left-corner hanging Mugwort + Brocade Sachet (pointer-events: none in overlay)
    const sachetEl = document.createElement("div");
    sachetEl.className = "fx-dw-sachet";
    sachetEl.setAttribute("aria-hidden", "true");
    sachetEl.innerHTML = scopeSvgIds(sachetRaw, `${scope}-sc`);
    const sachetHit = document.createElement("button");
    sachetHit.type = "button";
    sachetHit.tabIndex = -1;
    sachetHit.className = "fx-dw-sachet-hit";
    sachetHit.title = "轻拨端午香囊";
    sachetHit.addEventListener("click", (e) => {
      e.stopPropagation();
      if (isMotionPaused(host)) return;
      nudgeSachet((Math.random() > 0.5 ? 1 : -1) * 3.8, true);
      wake?.(0.9);
    });
    overlay.append(sachetEl, sachetHit);
    const sachetTassel = sachetEl.querySelector<SVGElement>(".sachet-tassel");

    // 2) Clipped Dragon Boat vignette revealed under cursor spotlight & send sprint (zero inline CSS vars)
    const boatStage = document.createElement("div");
    boatStage.className = "fx-dw-boat-stage";
    boatStage.setAttribute("aria-hidden", "true");
    const boatWrap = document.createElement("div");
    boatWrap.className = "fx-dw-boat-wrap";
    const boatInner = document.createElement("div");
    boatInner.className = "fx-dw-boat-inner";
    boatInner.innerHTML = scopeSvgIds(dragonBoatRaw, `${scope}-bt`);
    boatWrap.append(boatInner);
    boatStage.append(boatWrap);
    clip.append(boatStage);

    let dark = getDark();
    let skyDpr = 1;
    let glassDpr = 1;
    let w = 0;
    let h = 48;
    let skyW = 0;
    let time = 0;
    let coverAlpha = 1;
    let sendBoatAge = -1;
    let surgeTimer: ReturnType<typeof setTimeout> | null = null;
    let glassDirty = true;
    let lastBoatOp = "";
    let lastBoatMask = "";
    let lastBoatLit = false;

    const ptr = { x: -999, y: -999, insideBox: false, lanternAlpha: 0, moveTimer: 0, animTimer: 0 };
    const sachet = { ang: -0.02, angV: 0, tasselAng: -0.02, tasselV: 0, settled: true, lastDeg: 0, lastTasselDeg: 0 };
    const leaves: Leaf[] = [];
    const burstLeaves: BurstLeaf[] = [];
    const motes: Mote[] = [];
    const droplets: Droplet[] = [];
    const drumBeats: DrumBeat[] = [];
    const oarSplashes: OarSplash[] = [];
    const skyDrums: SkyDrum[] = [];
    let drumQueue: { delay: number; idx: number }[] = [];

    // Pre-baked offscreen buffers
    const staticGlass = document.createElement("canvas");
    let leafSprite = makeLeafSprite(dark ? PAL.dark : PAL.light, dark);
    let hoverSpotSprite = makeSpotSprite(dark ? PAL.dark : PAL.light, dark ? 0.14 : 0.11, dark ? 0.09 : 0.06);
    let sendSpotSprite = makeSpotSprite(dark ? PAL.dark : PAL.light, dark ? 0.18 : 0.13, dark ? 0.12 : 0.09);

    function rebuildSprites() {
      const p = dark ? PAL.dark : PAL.light;
      leafSprite = makeLeafSprite(p, dark);
      hoverSpotSprite = makeSpotSprite(p, dark ? 0.14 : 0.11, dark ? 0.09 : 0.06);
      sendSpotSprite = makeSpotSprite(p, dark ? 0.18 : 0.13, dark ? 0.12 : 0.09);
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

      const pocket = sctx.createRadialGradient(w - 38, h * 0.5, 6, w - 72, h * 0.5, 220);
      pocket.addColorStop(0, rgba(p.pocketJade, dark ? 0.34 : 0.14));
      pocket.addColorStop(0.55, rgba(p.pocketGold, dark ? 0.1 : 0.06));
      pocket.addColorStop(1, rgba(p.pocketJade, 0));
      sctx.fillStyle = pocket;
      sctx.fillRect(0, 0, w, h);

      const leftGlow = sctx.createRadialGradient(4, h * 0.45, 2, 12, h * 0.45, 58);
      leftGlow.addColorStop(0, rgba(p.pocketJade, dark ? 0.22 : 0.09));
      leftGlow.addColorStop(1, rgba(p.pocketJade, 0));
      sctx.fillStyle = leftGlow;
      sctx.fillRect(0, 0, 74, h);

      ditherAlphaBand(sctx, Math.floor(Math.max(0, w - 295) * glassDpr), cw, ch);
      glassDirty = true;
    }

    function fitBoat() {
      if (w < 10) return;
      const right = measureDraftRight(host);
      if (right <= 0) {
        coverAlpha = 1;
        return;
      }
      const boatLeft = w * 0.5 - 81;
      coverAlpha = clamp((boatLeft - right) / 36, 0, 1);
    }

    function blitLeaf(g: CanvasRenderingContext2D, x: number, y: number, len: number, wid: number, ang: number, fold: number, alpha: number) {
      if (alpha <= 0.01) return;
      g.save();
      g.translate(x, y);
      g.rotate(ang);
      const sy = 0.36 + 0.64 * Math.abs(Math.cos(fold));
      g.scale(len / 20, (wid / 5) * sy);
      g.globalAlpha = clamp(alpha, 0, 1);
      g.drawImage(leafSprite, -12, -6, 24, 12);
      g.restore();
    }

    function updateBoatDom(effAlpha: number, sendBoatAlpha: number, paused: boolean) {
      const lit = effAlpha > 0.01 && coverAlpha > 0.01 && !paused;
      if (lit !== lastBoatLit) {
        boatStage.classList.toggle("lit", lit);
        lastBoatLit = lit;
      }
      if (effAlpha > 0.01 && coverAlpha > 0.005) {
        const opStr = coverAlpha.toFixed(3);
        if (opStr !== lastBoatOp) {
          boatStage.style.opacity = opStr;
          lastBoatOp = opStr;
        }
        const masks: string[] = [];
        if (ptr.lanternAlpha > 0.01) {
          const la = ptr.lanternAlpha;
          masks.push(
            `radial-gradient(circle 212px at ${ptr.x.toFixed(1)}px ${ptr.y.toFixed(1)}px, rgba(0,0,0,${la.toFixed(3)}) 0%, rgba(0,0,0,${(la * 0.78).toFixed(3)}) 58%, rgba(0,0,0,0) 100%)`,
          );
        }
        if (sendBoatAlpha > 0.01) {
          const sa = sendBoatAlpha;
          masks.push(
            `radial-gradient(circle 255px at 50% 50%, rgba(0,0,0,${sa.toFixed(3)}) 0%, rgba(0,0,0,${(sa * 0.88).toFixed(3)}) 66%, rgba(0,0,0,0) 100%)`,
          );
        }
        const mStr = masks.join(", ");
        if (mStr !== lastBoatMask) {
          boatStage.style.webkitMaskImage = mStr;
          boatStage.style.maskImage = mStr;
          lastBoatMask = mStr;
        }
      } else if (lastBoatOp !== "0") {
        boatStage.style.opacity = "0";
        lastBoatOp = "0";
      }
    }

    function nudgeSachet(impulse: number, withDroplets = false) {
      sachet.angV = clamp(sachet.angV + impulse, -4.5, 4.5);
      sachet.settled = false;
      if (withDroplets) {
        const ox = PAD_X + 1;
        const oy = ROOF_Y + 18;
        for (let i = 0; i < 6; i++) {
          const a = -Math.PI * 0.8 + Math.random() * Math.PI * 1.4;
          const spd = 16 + Math.random() * 24;
          droplets.push({
            x: ox,
            y: oy,
            vx: Math.cos(a) * spd,
            vy: Math.sin(a) * spd - 10,
            r: 1.0 + Math.random() * 1.1,
            age: 0,
            life: 0.55 + Math.random() * 0.35,
            isGold: i % 2 === 0,
          });
        }
      }
    }

    function fireDrumBeat(beatIdx: number) {
      const boatCx = w * 0.5 + beatIdx * 4;
      const bowX = boatCx + 52;
      drumBeats.push({ x: bowX, y: h * 0.46, age: 0, life: 0.52 });
      for (let o = 0; o < 6; o++) {
        const ox = boatCx - 42 + o * 16 + (Math.random() - 0.5) * 4;
        const oy = h * 0.78;
        const beads: { vx: number; vy: number; r: number; gold: boolean }[] = [];
        for (let b = 0; b < 4; b++) {
          beads.push({
            vx: -(16 + Math.random() * 26),
            vy: -(16 + Math.random() * 26),
            r: 0.9 + Math.random() * 1.3,
            gold: b === 0 && o % 2 === 0,
          });
        }
        oarSplashes.push({ x: ox, y: oy, age: 0, life: 0.5 + Math.random() * 0.14, beads, width: 11 + Math.random() * 6 });
      }
      skyDrums.push({ x: PAD_X + bowX, y: ROOF_Y - 10, age: 0, life: 0.62, maxR: 34 + beatIdx * 8 });
      const leafCount = beatIdx === 0 ? 8 : 5;
      for (let i = 0; i < leafCount; i++) {
        burstLeaves.push({
          x: PAD_X + w * (0.18 + Math.random() * 0.68),
          y: ROOF_Y - 6 - Math.random() * 24,
          vx: -(24 + Math.random() * 48) + (Math.random() - 0.5) * 32,
          vy: -(48 + Math.random() * 54),
          len: 9.2 + Math.random() * 6.4,
          wid: 2.5 + Math.random() * 1.4,
          ang: Math.random() * Math.PI * 2,
          spin: (Math.random() - 0.5) * 6.5,
          fold: Math.random() * Math.PI * 2,
          foldSpd: 3.6 + Math.random() * 2.5,
          age: 0,
          life: 1.15 + Math.random() * 0.6,
        });
      }
      for (let i = 0; i < 12; i++) {
        const ang = -Math.PI * (0.24 + Math.random() * 0.56);
        const spd = 42 + Math.random() * 68;
        droplets.push({
          x: PAD_X + boatCx + (Math.random() - 0.5) * 130,
          y: ROOF_Y - 2,
          vx: Math.cos(ang) * spd - 14,
          vy: Math.sin(ang) * spd - 16,
          r: 1.0 + Math.random() * 1.5,
          age: 0,
          life: 0.68 + Math.random() * 0.34,
          isGold: i % 3 === 0,
        });
      }
      glassDirty = true;
    }

    let lastPx = -999;
    let lastPy = -999;
    const onMove = (e: PointerEvent) => {
      if (isMotionPaused(host)) return;
      const r = host.getBoundingClientRect();
      const nx = e.clientX - r.left;
      const ny = e.clientY - r.top;
      const inStage = nx >= -24 && nx <= r.width + 24 && ny >= -30 && ny <= r.height + 20;
      if (!inStage) {
        if (ptr.insideBox) {
          ptr.insideBox = false;
          glassDirty = true;
        }
        return;
      }
      const vx = clamp((nx - lastPx) * 16, -180, 180);
      const moved = Math.abs(nx - lastPx) > 0.35 || Math.abs(ny - lastPy) > 0.35;
      lastPx = nx;
      lastPy = ny;
      ptr.x = nx;
      ptr.y = ny;
      ptr.insideBox = nx >= 0 && nx <= r.width && ny >= 0 && ny <= r.height;
      if (moved) {
        ptr.moveTimer = 0.28;
        if (ptr.insideBox) { ptr.animTimer = 0.65; glassDirty = true; }
      }
      if (nx > -18 && nx < 22 && ny > -4 && ny < 44 && Math.abs(vx) > 10) {
        nudgeSachet(vx * 0.015);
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
        fitBoat();

        if (!leaves.length) {
          const rnd = mulberry(20260619);
          for (let i = 0; i < 11; i++) {
            leaves.push({
              x: PAD_X + rnd() * w,
              y: 52 + rnd() * (ROOF_Y - 60),
              vx: 10 + rnd() * 14,
              vy: 3.5 + rnd() * 5.5,
              len: 9.5 + rnd() * 6.8,
              wid: 2.5 + rnd() * 1.5,
              ang: -0.5 + rnd() * 1.1,
              spin: (rnd() - 0.5) * 1.1,
              fold: rnd() * Math.PI * 2,
              foldSpd: 1.4 + rnd() * 1.4,
              phase: rnd() * Math.PI * 2,
              alpha: 0.54 + rnd() * 0.36,
            });
          }
          for (let i = 0; i < 15; i++) {
            motes.push({
              x: PAD_X + rnd() * w,
              y: 48 + rnd() * (ROOF_Y - 54),
              vx: (rnd() - 0.35) * 8,
              vy: -4 - rnd() * 7,
              r: 0.9 + rnd() * 1.35,
              phase: rnd() * Math.PI * 2,
              isGold: i % 3 === 0,
              alpha: 0.34 + rnd() * 0.44,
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
        fitBoat();
      },

      onBurst() {
        if (isMotionPaused(host)) return;
        sendBoatAge = 0;
        drumQueue = [
          { delay: 0.0, idx: 0 },
          { delay: 0.24, idx: 1 },
          { delay: 0.48, idx: 2 },
        ];
        nudgeSachet(-4.0);
        boatWrap.classList.add("surging");
        if (surgeTimer) clearTimeout(surgeTimer);
        surgeTimer = setTimeout(() => {
          boatWrap.classList.remove("surging");
          surgeTimer = null;
        }, 1320);
        glassDirty = true;
      },

      isInteractive() {
        const target = ptr.insideBox ? 1 : 0;
        const lanternTransitioning = Math.abs(target - ptr.lanternAlpha) > 0.015;
        return (
          ptr.moveTimer > 0 ||
          lanternTransitioning ||
          sendBoatAge >= 0 ||
          drumQueue.length > 0 ||
          drumBeats.length > 0 ||
          oarSplashes.length > 0 ||
          skyDrums.length > 0 ||
          burstLeaves.length > 0 ||
          droplets.length > 0 ||
          !sachet.settled
        );
      },

      resetMotion() {
        sendBoatAge = -1;
        drumQueue.length = 0;
        drumBeats.length = 0;
        oarSplashes.length = 0;
        skyDrums.length = 0;
        burstLeaves.length = 0;
        droplets.length = 0;
        ptr.insideBox = false;
        ptr.lanternAlpha = 0;
        ptr.moveTimer = 0;
        ptr.animTimer = 0;
        sachet.ang = 0;
        sachet.angV = 0;
        sachet.tasselAng = 0;
        sachet.tasselV = 0;
        sachet.settled = true;
        sachetEl.style.transform = "";
        if (sachetTassel) sachetTassel.style.transform = "";
        boatWrap.classList.remove("surging");
        if (surgeTimer) {
          clearTimeout(surgeTimer);
          surgeTimer = null;
        }
        updateBoatDom(0, 0, true);
        glassDirty = true;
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

        const prevLantern = ptr.lanternAlpha;
        const targetAlpha = ptr.insideBox && !paused ? 1 : 0;
        ptr.lanternAlpha += (targetAlpha - ptr.lanternAlpha) * Math.min(1, dt * 7);
        if (Math.abs(targetAlpha - ptr.lanternAlpha) < 0.002) ptr.lanternAlpha = targetAlpha;
        if (Math.abs(ptr.lanternAlpha - prevLantern) > 0.001) glassDirty = true;

        for (let i = drumQueue.length - 1; i >= 0; i--) {
          drumQueue[i]!.delay -= dt;
          if (drumQueue[i]!.delay <= 0) {
            const q = drumQueue.splice(i, 1)[0]!;
            fireDrumBeat(q.idx);
          }
        }

        let sendBoatAlpha = 0;
        if (sendBoatAge >= 0) {
          sendBoatAge += dt;
          glassDirty = true;
          if (sendBoatAge >= SEND_BOAT_LIFE) {
            sendBoatAge = -1;
          } else {
            const bp = sendBoatAge / SEND_BOAT_LIFE;
            const rise = clamp(bp / 0.14, 0, 1);
            const fall = bp > 0.62 ? clamp(1 - (bp - 0.62) / 0.38, 0, 1) : 1;
            sendBoatAlpha = (1 - Math.pow(1 - rise, 2.2)) * (fall * fall);
          }
        }
        const effBoatAlpha = Math.max(ptr.lanternAlpha, sendBoatAlpha);
        updateBoatDom(effBoatAlpha, sendBoatAlpha, paused);

        // === 1. GLASS LAYER (zero redraws at idle or parked motionless cursor!) ===
        if (glassDirty || drumBeats.length > 0 || oarSplashes.length > 0) {
          glassCtx.clearRect(0, 0, w, h);
          glassCtx.drawImage(staticGlass, 0, 0, w, h);

          if (effBoatAlpha > 0.01) {
            if (ptr.lanternAlpha > 0.01) {
              glassCtx.globalAlpha = ptr.lanternAlpha;
              glassCtx.drawImage(hoverSpotSprite, ptr.x - 156, ptr.y - 156, 312, 312);
            }
            if (sendBoatAlpha > 0.01) {
              glassCtx.globalAlpha = sendBoatAlpha;
              glassCtx.drawImage(sendSpotSprite, w * 0.5 - 192, h * 0.5 - 192, 384, 384);
            }
            glassCtx.globalAlpha = 1;
          }

          for (let i = drumBeats.length - 1; i >= 0; i--) {
            const db = drumBeats[i]!;
            db.age += dt;
            if (db.age >= db.life) {
              drumBeats.splice(i, 1);
              continue;
            }
            const pr = db.age / db.life;
            const r = 8 + (1 - Math.pow(1 - pr, 2.2)) * 34;
            const a = (1 - pr) * (1 - pr);
            glassCtx.lineCap = "round";
            glassCtx.strokeStyle = rgba(p.rimGold, a * (dark ? 0.85 : 0.72));
            glassCtx.lineWidth = 2.0 * (1 - pr * 0.45);
            glassCtx.beginPath();
            glassCtx.arc(db.x, db.y, r, -0.62, 0.62);
            glassCtx.stroke();
            glassCtx.strokeStyle = rgba(p.rimJade, a * (dark ? 0.64 : 0.48));
            glassCtx.lineWidth = 1.25;
            glassCtx.beginPath();
            glassCtx.arc(db.x, db.y, r * 0.68, -0.78, 0.78);
            glassCtx.stroke();
          }

          const foamCol: RGB = dark ? [216, 252, 240] : [26, 134, 110];
          for (let i = oarSplashes.length - 1; i >= 0; i--) {
            const sp = oarSplashes[i]!;
            sp.age += dt;
            if (sp.age >= sp.life) {
              oarSplashes.splice(i, 1);
              continue;
            }
            const pr = sp.age / sp.life;
            const env = Math.sin(clamp(pr, 0, 1) * Math.PI);
            const cx = sp.x - pr * 26;
            glassCtx.strokeStyle = rgba(foamCol, env * (dark ? 0.78 : 0.62));
            glassCtx.lineWidth = 1.8 * (1 - pr * 0.4);
            glassCtx.lineCap = "round";
            glassCtx.beginPath();
            glassCtx.moveTo(cx - sp.width * 0.55, sp.y + 1);
            glassCtx.quadraticCurveTo(cx, sp.y - 3.5 * env, cx + sp.width * 0.45, sp.y + 1.5);
            glassCtx.stroke();
            for (const bd of sp.beads) {
              const bx = sp.x + bd.vx * sp.age;
              const by = sp.y + bd.vy * sp.age + 46 * sp.age * sp.age;
              if (by > h + 2) continue;
              glassCtx.fillStyle = rgba(bd.gold ? p.rimGold : foamCol, env * (dark ? 0.92 : 0.78));
              glassCtx.beginPath();
              glassCtx.arc(bx, by, bd.r * (1 - pr * 0.3), 0, Math.PI * 2);
              glassCtx.fill();
            }
          }

          glassDirty = drumBeats.length > 0 || oarSplashes.length > 0;
        }

        // === 2. EXTERIOR SKY STAGE ===
        skyCtx.clearRect(0, 0, skyW, SKY_H);

        for (const m of motes) {
          if (!paused) {
            m.x += (m.vx + Math.sin(time * 1.2 + m.phase) * 5) * dt;
            m.y += m.vy * dt;
            if (m.y < 36) {
              m.y = ROOF_Y - 2;
              m.x = PAD_X + Math.random() * w;
            }
            if (m.x < PAD_X - 10) m.x = PAD_X + w + 8;
            if (m.x > PAD_X + w + 10) m.x = PAD_X - 8;
          }
          const topF = clamp((m.y - 24) / 38, 0, 1);
          const botF = clamp((ROOF_Y - m.y) / 16, 0, 1);
          const tw = 0.55 + 0.45 * Math.sin(time * 3.1 + m.phase);
          const a = m.alpha * topF * botF * tw;
          skyCtx.fillStyle = rgba(m.isGold ? p.moteGold : p.moteJade, a * (dark ? 0.85 : 0.68));
          skyCtx.beginPath();
          skyCtx.arc(m.x, m.y, m.r, 0, Math.PI * 2);
          skyCtx.fill();
        }

        for (const lf of leaves) {
          if (!paused) {
            lf.x += (lf.vx + Math.sin(time * 1.1 + lf.phase) * 6) * dt;
            lf.y += (lf.vy + Math.cos(time * 1.4 + lf.phase) * 2.5) * dt;
            lf.ang += lf.spin * dt;
            lf.fold += lf.foldSpd * dt;
            if (lf.x > PAD_X + w + 18 || lf.y > ROOF_Y + 4) {
              lf.x = PAD_X - 12 + Math.random() * (w * 0.65);
              lf.y = 38 + Math.random() * 24;
            }
          }
          const topF = clamp((lf.y - 24) / 36, 0, 1);
          const botF = clamp((ROOF_Y - lf.y) / 14, 0, 1);
          const edgeF = clamp(Math.min(lf.x - (PAD_X - 12), PAD_X + w + 12 - lf.x) / 28, 0, 1);
          blitLeaf(skyCtx, lf.x, lf.y, lf.len, lf.wid, lf.ang, lf.fold, lf.alpha * topF * botF * edgeF);
        }

        for (let i = skyDrums.length - 1; i >= 0; i--) {
          const sd = skyDrums[i]!;
          sd.age += dt;
          if (sd.age >= sd.life) {
            skyDrums.splice(i, 1);
            continue;
          }
          const pr = sd.age / sd.life;
          const r = 10 + (1 - Math.pow(1 - pr, 2.3)) * sd.maxR;
          const a = (1 - pr) * (1 - pr);
          skyCtx.strokeStyle = rgba(p.rimGold, a * (dark ? 0.58 : 0.46));
          skyCtx.lineWidth = 1.4 * (1 - pr * 0.4);
          skyCtx.lineCap = "round";
          skyCtx.beginPath();
          skyCtx.arc(sd.x, sd.y, r, -Math.PI * 0.82, -Math.PI * 0.18);
          skyCtx.stroke();
        }

        for (let i = burstLeaves.length - 1; i >= 0; i--) {
          const lf = burstLeaves[i]!;
          lf.age += dt;
          if (lf.age >= lf.life) {
            burstLeaves.splice(i, 1);
            continue;
          }
          lf.vx *= Math.max(0, 1 - dt * 1.9);
          lf.vy *= Math.max(0, 1 - dt * 1.8);
          lf.vy += 26 * dt;
          lf.x += (lf.vx + Math.sin(time * 5 + lf.fold) * 8) * dt;
          lf.y += lf.vy * dt;
          lf.ang += lf.spin * dt;
          lf.fold += lf.foldSpd * dt;
          const fade = clamp(1 - Math.pow(lf.age / lf.life, 2.2), 0, 1);
          const topF = clamp((lf.y - 20) / 36, 0, 1);
          const rimF = clamp((ROOF_Y + 8 - lf.y) / 14, 0, 1);
          blitLeaf(skyCtx, lf.x, lf.y, lf.len, lf.wid, lf.ang, lf.fold, fade * topF * rimF * 0.94);
        }

        for (let i = droplets.length - 1; i >= 0; i--) {
          const d = droplets[i]!;
          d.age += dt;
          if (d.age >= d.life) {
            droplets.splice(i, 1);
            continue;
          }
          d.vx *= Math.max(0, 1 - dt * 2.2);
          d.vy += 58 * dt;
          d.x += d.vx * dt;
          d.y += d.vy * dt;
          const fade = (1 - d.age / d.life) * clamp((d.y - 20) / 36, 0, 1);
          skyCtx.fillStyle = rgba(d.isGold ? p.moteGold : p.moteJade, fade * fade * 0.92);
          skyCtx.beginPath();
          skyCtx.arc(d.x, d.y, d.r, 0, Math.PI * 2);
          skyCtx.fill();
        }

        drawLeftSachetHook(skyCtx, PAD_X + 1.5, ROOF_Y, p, dark);

        // 2-stage damped pendulum with gentle idle breeze (matches duanwu-v11, pauses when hidden by read-back)
        if (!paused && !host.closest("[data-read-back]")) {
          const breeze = Math.sin(time * 1.45) * 0.032 + Math.sin(time * 2.3) * 0.014;
          sachet.angV += (-22 * (sachet.ang - breeze) - 3.6 * sachet.angV) * dt;
          sachet.ang = clamp(sachet.ang + sachet.angV * dt, -0.44, 0.44);
          sachet.tasselV += (-28 * (sachet.tasselAng - sachet.ang * 1.32) - 4.4 * sachet.tasselV) * dt;
          sachet.tasselAng = clamp(sachet.tasselAng + sachet.tasselV * dt, -0.62, 0.62);
          if (!sachet.settled && Math.abs(sachet.ang - breeze) < 0.015 && Math.abs(sachet.angV) < 0.04) {
            sachet.settled = true;
          }
          const deg = Math.round(((sachet.ang * 180) / Math.PI) * 20) / 20;
          if (deg !== sachet.lastDeg) {
            sachet.lastDeg = deg;
            sachetEl.style.transform = `rotate(${deg.toFixed(2)}deg)`;
          }
          if (sachetTassel) {
            const tdeg = Math.round(((((sachet.tasselAng - sachet.ang) * 180) / Math.PI) * 1.45) * 20) / 20;
            if (tdeg !== sachet.lastTasselDeg) {
              sachet.lastTasselDeg = tdeg;
              sachetTassel.style.transform = `rotate(${tdeg.toFixed(2)}deg)`;
            }
          }
        }
      },

      destroy() {
        window.removeEventListener("pointermove", onMove);
        if (surgeTimer) clearTimeout(surgeTimer);
        overlay.innerHTML = "";
        boatStage.remove();
        staticGlass.width = 0;
        staticGlass.height = 0;
      },
    };
  },
};

export default duanwuScene;
