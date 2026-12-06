// 名字字号、正文字号 (chat/size.ts): a row each, in 设置 and the manage page's Iridium row, as the
// page given draws its rows. A stepper: − and + by half a pixel, the number between them typed in
// at will (kumo, 2026-12-07: the browser's own spin box, grey, and px outside it, not ours). A
// valid number is taken as it is typed; Esc, or one left invalid, back to the size before.
import { Minus, Plus } from "lucide-react";
import { useId, useRef, useState, type ComponentType, type ReactNode } from "react";
import { t } from "../i18n";
import { IconKey } from "../ui";
import { chatSizeLimits, setChatSize, useChatSizes, type ChatSizeKind } from "./size";

type RowComponent = ComponentType<{ label: ReactNode; children: ReactNode }>;

/** The two rows, drawn with Row. */
export function ChatSizeRows({ Row }: { Row: RowComponent }) {
  const sizes = useChatSizes();
  return (
    <>
      <SizeRow Row={Row} kind="sender" label={t("me.senderSize")} value={sizes.sender} />
      <SizeRow Row={Row} kind="body" label={t("me.bodySize")} value={sizes.body} />
    </>
  );
}

const STEP = 0.5;

function SizeRow({ Row, kind, label, value }: { Row: RowComponent; kind: ChatSizeKind; label: string; value: number }) {
  const id = useId();
  const [draft, setDraft] = useState<string>();
  const beforeEdit = useRef(value);
  const { min, max } = chatSizeLimits[kind];
  const valid = (n: number) => Number.isFinite(n) && n >= min && n <= max;
  const step = (d: number) => setChatSize(kind, Math.min(max, Math.max(min, Math.round((value + d) / STEP) * STEP)));

  return (
    <Row label={<label htmlFor={id}>{label}</label>}>
      <span className="flex items-center gap-0.5">
        <IconKey label={t("me.sizeDown")} disabled={value <= min} onClick={() => step(-STEP)}>
          <Minus size={14} />
        </IconKey>
        <span className="flex h-8 w-16 items-baseline justify-center rounded-md border border-transparent text-sm tabular-nums focus-within:border-edge pointer-coarse:h-10">
          <input
            id={id}
            type="text"
            inputMode="decimal"
            autoComplete="off"
            value={draft ?? String(value)}
            onFocus={(e) => {
              beforeEdit.current = value;
              e.currentTarget.select();
            }}
            onChange={(e) => {
              setDraft(e.currentTarget.value);
              const n = Number(e.currentTarget.value);
              if (e.currentTarget.value.trim() && valid(n)) setChatSize(kind, n);
            }}
            onBlur={(e) => {
              if (!valid(Number(e.currentTarget.value))) setChatSize(kind, beforeEdit.current);
              setDraft(undefined);
            }}
            onKeyDown={(e) => {
              if (e.nativeEvent.isComposing) return;
              if (e.key === "Enter") {
                e.preventDefault();
                e.currentTarget.blur();
              } else if (e.key === "Escape") {
                e.preventDefault();
                e.stopPropagation();
                setChatSize(kind, beforeEdit.current);
                e.currentTarget.blur();
              } else if (e.key === "ArrowUp" || e.key === "ArrowDown") {
                e.preventDefault();
                setDraft(undefined);
                step(e.key === "ArrowUp" ? STEP : -STEP);
              }
            }}
            className="no-ring h-full w-9 min-w-0 bg-transparent text-right text-ink outline-none"
          />
          <span className="pl-0.5 text-xs text-ink-3">px</span>
        </span>
        <IconKey label={t("me.sizeUp")} disabled={value >= max} onClick={() => step(STEP)}>
          <Plus size={14} />
        </IconKey>
      </span>
    </Row>
  );
}
