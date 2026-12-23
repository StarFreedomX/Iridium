// The faces the home page's planets wear (kumo, 2026-12-22): one a planet, kept while the page is
// open, so going to a chat and back finds them where they were.
import type { Stuck } from "../../../internal/webapp/web/planet.js";
import type { Walker } from "./balls";

export type Worn = Stuck & { walker: Walker; pic: ImageBitmap };
export const worn = new Map<string, Worn>();

const PX = 256;

/** A walker's face as a picture for the stage and the planet (WebGL takes no other site's: none then).
 *  bare: a logo as it is, with no ground. */
export async function pictureOf(el: HTMLElement, bare = false): Promise<ImageBitmap | null> {
  try {
    const c = document.createElement("canvas"), x = c.getContext("2d");
    if (!x) return null;
    c.width = c.height = PX;
    const body = el.querySelector<HTMLElement>("img, canvas, svg");
    if (body instanceof SVGSVGElement) {
      const s = body.cloneNode(true) as SVGSVGElement, logo = !body.classList.contains("rounded-face");
      s.setAttribute("xmlns", "http://www.w3.org/2000/svg");
      s.setAttribute("width", String(PX));
      s.setAttribute("height", String(PX));
      s.style.color = getComputedStyle(body).color;
      const img = new Image();
      img.src = `data:image/svg+xml,${encodeURIComponent(new XMLSerializer().serializeToString(s))}`;
      await img.decode();
      if (bare) x.drawImage(img, 0, 0, PX, PX);
      // A logo has no ground of its own: on a pale disc.
      else if (logo) ((x.fillStyle = "#f4f4f2"), x.fillRect(0, 0, PX, PX), x.drawImage(img, PX * 0.2, PX * 0.2, PX * 0.6, PX * 0.6));
      else x.drawImage(img, 0, 0, PX, PX);
    } else if (body) {
      const img = el.querySelector("img"), of = img?.complete && img.naturalWidth ? img : (body as HTMLCanvasElement);
      const w = of instanceof HTMLImageElement ? of.naturalWidth : of.width, h = of instanceof HTMLImageElement ? of.naturalHeight : of.height;
      if (!w || !h) return null;
      // Cut square from its middle, as it is drawn; closer still for a glyph's (stage.tsx).
      const near = el.querySelector("[data-glyph]") ? 1.55 : 1, k = Math.min(w, h) / near;
      x.drawImage(of, (w - k) / 2, (h - k) / 2, k, k, 0, 0, PX, PX);
    } else {
      // A letter.
      const at = [...el.querySelectorAll<HTMLElement>("span")].filter((e) => e.textContent?.trim()).at(-1);
      if (!at) return null;
      const of = getComputedStyle(at);
      x.fillStyle = of.backgroundColor;
      x.fillRect(0, 0, PX, PX);
      x.fillStyle = of.color;
      x.font = `600 ${PX * 0.46}px ${of.fontFamily}`;
      x.textAlign = "center";
      x.textBaseline = "middle";
      x.fillText(at.textContent!.trim(), PX / 2, PX * 0.53);
    }
    x.getImageData(0, 0, 1, 1); // throws for a picture of another site's
    return await createImageBitmap(c);
  } catch {
    return null;
  }
}
