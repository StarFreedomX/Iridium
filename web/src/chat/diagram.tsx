// A Mermaid diagram, drawn as a picture (an <img> of the SVG: its links and scripts inert). The
// renderer is a chunk of its own (test/build.test.ts), fetched once the page is idle as soon as a
// mermaid fence or file is seen (wantDiagrams), so a finished fence is drawn soon after; until it
// is, the source shows. Drawn diagrams are kept by theme and source: one drawn again (a message
// drawn again, history, a remount) is the picture from its first frame, at its size (width and
// height from the viewBox, so nothing moves as it decodes). Colours follow the page's theme: drawn
// again when it changes, the old picture shown till then.
import { useEffect, useState, useSyncExternalStore, type ReactNode } from "react";
import { t } from "../i18n";
import { settled } from "../prefetch";

const MAX_DIAGRAM_LENGTH = 16_384;

type Mermaid = typeof import("mermaid").default;
let renderer: Promise<Mermaid> | undefined;
const loadRenderer = () => (renderer ??= import("mermaid").then(({ default: mermaid }) => mermaid));

let wanted = false;
/** Fetches the renderer once the page is idle: a mermaid fence or file was seen. */
export function wantDiagrams() {
  if (wanted || renderer) return;
  wanted = true;
  void settled().then(() => {
    const go = () => void loadRenderer().catch(() => ((renderer = undefined), (wanted = false)));
    if (typeof requestIdleCallback === "function") requestIdleCallback(go, { timeout: 2_000 });
    else setTimeout(go, 100);
  });
}

type Theme = "light" | "dark";
const themeNow = (): Theme => (document.documentElement.dataset.theme === "dark" ? "dark" : "light");
function onTheme(fn: () => void) {
  const mo = new MutationObserver(fn);
  mo.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
  return () => mo.disconnect();
}

type Drawn = { svg: string; title: string; width?: number; height?: number };
/** theme NUL source → its picture; null: it cannot be drawn. At most KEEP, the oldest go first. */
const drawn = new Map<string, Drawn | null>();
const drawing = new Map<string, Promise<Drawn | null>>();
const KEEP = 64;
let queue: Promise<unknown> = Promise.resolve();
let serial = 0;

/** Draws source in theme, one at a time: the renderer's settings are global. */
function draw(source: string, theme: Theme): Promise<Drawn | null> {
  const key = theme + "\0" + source;
  const had = drawing.get(key);
  if (had) return had;
  const p: Promise<Drawn | null> = queue.then(async () => {
    const mermaid = await loadRenderer();
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: "strict",
      theme: theme === "dark" ? "dark" : "neutral",
      htmlLabels: false,
      suppressErrorRendering: true,
      maxTextSize: MAX_DIAGRAM_LENGTH,
      maxEdges: 200,
      secure: [
        "secure", "securityLevel", "startOnLoad", "htmlLabels", "suppressErrorRendering",
        "maxTextSize", "maxEdges", "themeCSS", "themeVariables", "fontFamily", "altFontFamily",
      ],
    });
    const stage = document.createElement("div");
    stage.style.cssText = "position:fixed;inset:0;visibility:hidden;pointer-events:none";
    document.body.append(stage);
    try {
      const { svg } = await mermaid.render(`ir-diagram-${++serial}`, source, stage);
      const root = new DOMParser().parseFromString(svg, "image/svg+xml").documentElement;
      if (root.localName !== "svg") return null;
      const [, , w = 0, h = 0] = (root.getAttribute("viewBox") ?? "").trim().split(/[\s,]+/).map(Number);
      return {
        svg: `data:image/svg+xml,${encodeURIComponent(svg)}`,
        title: root.querySelector("title")?.textContent ?? "",
        ...(w > 0 && h > 0 ? { width: Math.ceil(w), height: Math.ceil(h) } : {}),
      };
    } finally {
      stage.remove();
    }
  }).catch(() => null); // Malformed diagrams, or no renderer: the source stays.
  queue = p;
  drawing.set(key, p);
  void p.then((d) => {
    drawing.delete(key);
    drawn.delete(key);
    drawn.set(key, d);
    if (drawn.size > KEEP) drawn.delete(drawn.keys().next().value!);
  });
  return p;
}

/** The diagram of source, or fallback (its source) until it is drawn, or if it cannot be. */
export function Diagram({ source, fallback }: { source: string; fallback: ReactNode }) {
  const theme = useSyncExternalStore(onTheme, themeNow, (): Theme => "light");
  const key = theme + "\0" + source;
  const ok = !!source.trim() && source.length <= MAX_DIAGRAM_LENGTH;
  // What shows: this source's picture in this theme or, till that is drawn, in the last.
  const [shown, setShown] = useState<{ source: string; image: Drawn | null } | undefined>(() =>
    drawn.has(key) ? { source, image: drawn.get(key)! } : undefined,
  );
  useEffect(() => {
    if (!ok) return;
    if (drawn.has(key)) return setShown({ source, image: drawn.get(key)! });
    let current = true;
    void draw(source, theme).then((image) => current && setShown({ source, image }));
    return () => {
      current = false;
    };
  }, [key, source, theme, ok]);

  const image = shown?.source === source ? shown.image : null;
  if (!ok || !image) return fallback;
  return (
    <div className="overflow-x-auto p-3" tabIndex={0}>
      <img alt={image.title || t("msg.diagram")} className="block h-auto max-w-none" src={image.svg} width={image.width} height={image.height} />
    </div>
  );
}
