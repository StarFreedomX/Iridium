// lucide's icons as the page draws them: in the build this takes the place of the library's
// createLucideIcon (vite.config.ts, iconsInOne). The library draws an icon's every stroke as an element
// of its own, through two components: two in five of a channel's elements were these, each a dozen
// objects in WebKit. Here the strokes are one path, by one component; the picture is the same.
import { createElement, type ReactNode, type Ref, type SVGProps } from "react";

type Node = [tag: string, attrs: Record<string, string>];
export type IconData = { name: string; size?: number; node: Node[]; aliases?: string[] };

const NUM = /^m\s*([-+]?(?:\d+\.?\d*|\.\d+)(?:e[-+]?\d+)?)[\s,]*([-+]?(?:\d+\.?\d*|\.\d+)(?:e[-+]?\d+)?)[\s,]*/i;
/** What only says a shape; a node with more (a fill of its own) stays by itself. */
const SHAPE = new Set(["key", "d", "cx", "cy", "r", "rx", "ry", "x", "y", "width", "height", "x1", "y1", "x2", "y2", "points"]);

const round = (cx: number, cy: number, rx: number, ry: number) => `M${cx - rx} ${cy}a${rx} ${ry} 0 1 0 ${2 * rx} 0a${rx} ${ry} 0 1 0 ${-2 * rx} 0z`;

/** The node's outline as a path that may follow another; null: it cannot be one. */
export function outline([tag, a]: Node): string | null {
  if (Object.keys(a).some((k) => !SHAPE.has(k))) return null;
  const n = (k: string) => Number(a[k] ?? 0);
  switch (tag) {
    case "path": {
      // A path's first move is from the corner whichever way it is written; after another's end it would not be.
      const m = NUM.exec(a.d!);
      if (!m) return null;
      const rest = a.d!.slice(m[0].length), on = /^[-+.\d]/.test(rest) ? (a.d![0] === "m" ? "l" : "L") : "";
      return `M${m[1]} ${m[2]}${on}${rest}`;
    }
    case "circle":
      return round(n("cx"), n("cy"), n("r"), n("r"));
    case "ellipse":
      return round(n("cx"), n("cy"), n("rx"), n("ry"));
    case "line":
      return `M${n("x1")} ${n("y1")}L${n("x2")} ${n("y2")}`;
    case "polyline":
    case "polygon":
      return `M${a.points!.trim()}${tag === "polygon" ? "z" : ""}`;
    case "rect": {
      const [x, y, w, h] = [n("x"), n("y"), n("width"), n("height")], rx = Math.min(w / 2, Number(a.rx ?? a.ry ?? 0)), ry = Math.min(h / 2, Number(a.ry ?? a.rx ?? 0));
      if (!rx || !ry) return `M${x} ${y}h${w}v${h}h${-w}z`;
      const turn = (dx: number, dy: number) => `a${rx} ${ry} 0 0 1 ${dx} ${dy}`;
      return `M${x + rx} ${y}h${w - 2 * rx}${turn(rx, ry)}v${h - 2 * ry}${turn(-rx, ry)}h${2 * rx - w}${turn(-rx, -ry)}v${2 * ry - h}${turn(rx, -ry)}z`;
    }
  }
  return null;
}

/** The nodes, those that are shapes alone in one path. */
export function inOne(node: Node[]): Node[] {
  const left: Node[] = [];
  let d = "";
  for (const n of node) {
    const o = outline(n);
    o ? (d += o) : left.push(n);
  }
  return d ? [["path", { d, key: "one" }], ...left] : left;
}

type Props = SVGProps<SVGSVGElement> & { size?: number | string; ref?: Ref<SVGSVGElement>; children?: ReactNode };

/** The library's own, its attributes the same. */
export default function createLucideIcon({ name, size: box = 24, node, aliases = [] }: IconData) {
  const own = ["lucide", ...[name, ...aliases].map((n) => `lucide-${n}`)].join(" ");
  const inner = inOne(node).map(([tag, attrs]) => createElement(tag, attrs));
  const Icon = ({ color = "currentColor", size = 24, width = size, height = size, strokeWidth = 2, className, children, ...rest }: Props) => {
    const said = children || "role" in rest || "title" in rest || Object.keys(rest).some((k) => k.startsWith("aria-"));
    return createElement(
      "svg",
      {
        xmlns: "http://www.w3.org/2000/svg",
        viewBox: `0 0 ${box} ${box}`,
        width,
        height,
        fill: "none",
        stroke: color,
        strokeWidth,
        strokeLinecap: "round",
        strokeLinejoin: "round",
        className: className ? `${own} ${className}` : own,
        "aria-hidden": said ? undefined : true,
        ...rest,
      },
      inner,
      children,
    );
  };
  Icon.displayName = name;
  return Icon;
}
