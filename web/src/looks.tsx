// The sizes in 设置 (kumo, 2026-12-07; 外观 and 风味外观 are rows of their own there): a row
// a layer of the sizes (chat/size.ts): 正文, 对话, each its value and a joined − +, ends held; at a
// layer's own size the keys' tips say 标准.
import { Minus, Plus } from "lucide-react";
import type { ComponentType, ReactNode } from "react";
import { LAYERS, RANGE, setLayer, useSteps, type Layer } from "./chat/size";
import { FACE_CLASSES, setFaceShape, useFaceShape, type FaceClass, type FaceShape } from "./faceshape";
import { t } from "./i18n";
import { SEG_BOX, SEG_KEY, SEG_ON, Segmented } from "./me";
import { cn, Tip } from "./ui";

const LABEL: Record<Layer, Parameters<typeof t>[0]> = { body: "me.sizeBody", chat: "me.sizeChat" };
/** A layer's step as said: the words' in px, the conversation's as a scale. */
export const stepText = (l: Layer, n: number) => (l === "body" ? `${n} px` : `×${(n / RANGE[l].unit).toFixed(2)}`);

/** The sizes, a row a layer, drawn by the page's own Row. */
export function SizeRows({ Row }: { Row: ComponentType<{ label: ReactNode; children: ReactNode }> }) {
  const steps = useSteps();
  return (
    <>
      {LAYERS.map((l) => {
        const n = steps[l];
        const r = RANGE[l];
        const said = n === r.base ? t("me.sizeStandard") : stepText(l, n);
        return (
          <Row key={l} label={t(LABEL[l])}>
            <span className="flex items-center gap-2">
              <span className="min-w-12 text-right text-sm text-ink-2 tabular-nums">{stepText(l, n)}</span>
              <span className={SEG_BOX}>
                <Key label={`${t("me.sizeDown")} · ${said}`} disabled={n <= r.min} onClick={() => setLayer(l, n - 1)}>
                  <Minus size={15} />
                </Key>
                <Key label={`${t("me.sizeUp")} · ${said}`} disabled={n >= r.max} onClick={() => setLayer(l, n + 1)}>
                  <Plus size={15} />
                </Key>
              </span>
            </span>
          </Row>
        );
      })}
    </>
  );
}

const FACE_LABEL: Record<FaceClass, Parameters<typeof t>[0]> = { channel: "me.faceChannel", user: "me.faceUser" };

/** The faces' shapes (faceshape.ts), a row a class: 频道头像, 用户头像, each 圆形 or 方形, its keys
 *  the shapes themselves. */
export function FaceShapeRows({ Row }: { Row: ComponentType<{ label: ReactNode; children: ReactNode }> }) {
  return (
    <>
      {FACE_CLASSES.map((c) => (
        <FaceShapeRow key={c} c={c} Row={Row} />
      ))}
    </>
  );
}

function FaceShapeRow({ c, Row }: { c: FaceClass; Row: ComponentType<{ label: ReactNode; children: ReactNode }> }) {
  const shape = useFaceShape(c);
  const mark = (radius: string) => <span aria-hidden className="block size-3.5 border-[1.5px] border-current" style={{ borderRadius: radius }} />;
  return (
    <Row label={t(FACE_LABEL[c])}>
      <Segmented
        label={t(FACE_LABEL[c])}
        value={shape}
        onChange={(v) => setFaceShape(c, v as FaceShape)}
        items={[
          { v: "round", label: t("me.faceRound"), icon: mark("50%") },
          { v: "square", label: t("me.faceSquare"), icon: mark("22%") },
        ]}
      />
    </Row>
  );
}

/** A key of a pill: as Segmented's, chosen while pressed is on. label: its tip; name: what it
 *  is read as (the tip, unless given). */
function Key({ label, name = label, disabled, pressed, onClick, children }: { label: string; name?: string; disabled?: boolean; pressed?: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <Tip label={label}>
      <button type="button" aria-label={name} aria-pressed={pressed} disabled={disabled} onClick={onClick} className={cn(SEG_KEY, pressed ? SEG_ON : "text-ink-3 hover:text-ink", "disabled:opacity-40 disabled:hover:text-ink-3")}>
        {children}
      </button>
    </Tip>
  );
}
