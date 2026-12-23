// The faces the home page's planets wear (kumo, 2026-12-22): one a planet, kept while the page is
// open, so going to a chat and back finds them where they were.
import type { Stuck } from "../../../internal/webapp/web/planet.js";
import type { Walker } from "./balls";

export type Worn = Stuck & { walker: Walker; pic: ImageBitmap };
export const worn = new Map<string, Worn>();

const PX = 256;

export type LoadedPic =
  | { status: "ok"; pic: ImageBitmap }
  | { status: "blocked" }
  | { status: "failed" };

async function captureCanvas(draw: (x: CanvasRenderingContext2D) => boolean): Promise<LoadedPic> {
  const c = document.createElement("canvas"), x = c.getContext("2d");
  if (!x) return { status: "failed" };
  c.width = c.height = PX;
  let ok = false;
  try {
    ok = draw(x);
  } catch {
    return { status: "failed" };
  }
  if (!ok) return { status: "failed" };
  try {
    x.getImageData(0, 0, 1, 1); // throws for a picture of another site's
  } catch {
    return { status: "blocked" };
  }
  try {
    return { status: "ok", pic: await createImageBitmap(c) };
  } catch {
    return { status: "failed" };
  }
}

function drawCover(x: CanvasRenderingContext2D, img: HTMLImageElement, glyph: boolean): boolean {
  // Server glyph SVGs have viewBox without root width/height, so naturalWidth can be 0 on detached Images.
  const w = img.naturalWidth || img.width;
  const h = img.naturalHeight || img.height;
  if (!w || !h) return false;
  // Cut square from its middle, as it is drawn; closer still for a glyph's (stage.tsx).
  const scale = (PX * (glyph ? 1.55 : 1)) / Math.min(w, h);
  const dw = w * scale, dh = h * scale;
  x.drawImage(img, (PX - dw) / 2, (PX - dh) / 2, dw, dh);
  return true;
}

/** Load an image directly from src (without crossOrigin so same-origin cookies are sent) and crop
 *  it to a PX square bitmap. Distinguishes network failure ("failed") from tainted canvas ("blocked"). */
export async function loadPictureFromSrc(src: string, glyph: boolean): Promise<LoadedPic> {
  const img = await new Promise<HTMLImageElement | null>((resolve) => {
    const el = new Image(PX, PX);
    el.onload = () => {
      const finish = () => resolve(el);
      el.decode().then(finish, finish);
    };
    el.onerror = () => resolve(null);
    el.src = src;
  });
  if (!img) return { status: "failed" };
  return captureCanvas((x) => drawCover(x, img, glyph));
}

/** A walker's face as a picture for the stage and the planet (WebGL takes no other site's: none then).
 *  bare: a logo as it is, with no ground. Only used for walkers without an avatar URL. */
export async function pictureOf(el: HTMLElement, bare = false): Promise<ImageBitmap | null> {
  try {
    const body = el.querySelector<HTMLElement>("img, svg");
    let res: LoadedPic;
    if (body instanceof SVGSVGElement) {
      const s = body.cloneNode(true) as SVGSVGElement, logo = !body.classList.contains("rounded-face");
      s.setAttribute("xmlns", "http://www.w3.org/2000/svg");
      s.setAttribute("width", String(PX));
      s.setAttribute("height", String(PX));
      s.style.color = getComputedStyle(body).color;
      const img = new Image();
      img.src = `data:image/svg+xml,${encodeURIComponent(new XMLSerializer().serializeToString(s))}`;
      await img.decode();
      res = await captureCanvas((x) => {
        if (bare) x.drawImage(img, 0, 0, PX, PX);
        // A logo has no ground of its own: on a pale disc.
        else if (logo) ((x.fillStyle = "#f4f4f2"), x.fillRect(0, 0, PX, PX), x.drawImage(img, PX * 0.2, PX * 0.2, PX * 0.6, PX * 0.6));
        else x.drawImage(img, 0, 0, PX, PX);
        return true;
      });
    } else if (body instanceof HTMLImageElement) {
      // Antigravity's mark is a data-URI SVG <img>: wait until it has finished loading.
      if (!body.complete) return null;
      res = await captureCanvas((x) => (x.drawImage(body, 0, 0, PX, PX), true));
    } else {
      // A letter.
      const at = [...el.querySelectorAll<HTMLElement>("span")].filter((e) => e.textContent?.trim()).at(-1);
      if (!at) return null;
      const of = getComputedStyle(at);
      res = await captureCanvas((x) => {
        x.fillStyle = of.backgroundColor;
        x.fillRect(0, 0, PX, PX);
        x.fillStyle = of.color;
        x.font = `600 ${PX * 0.46}px ${of.fontFamily}`;
        x.textAlign = "center";
        x.textBaseline = "middle";
        x.fillText(at.textContent!.trim(), PX / 2, PX * 0.53);
        return true;
      });
    }
    return res.status === "ok" ? res.pic : null;
  } catch {
    return null;
  }
}
