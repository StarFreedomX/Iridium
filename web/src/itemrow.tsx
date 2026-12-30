// A row of a list in a login's detail in 管理 (its devices, its passkeys): the
// sidebar's row, as 管理's own lists and FoldRow are (manage.tsx; kumo, 2026-12-02): a face as
// tall as its two lines, its name, one faint line, its keys at the right.
import { Plus } from "lucide-react";
import type { ReactNode } from "react";
import { t } from "./i18n";
import { Row } from "./sidebar";
import { ago, cn } from "./ui";

/** Online, or when last seen. */
export function Seen({ online, at }: { online: boolean; at: number }) {
  return online ? (
    <>
      <span className="size-1.5 shrink-0 rounded-full bg-run" aria-hidden />
      {t("term.online")}
    </>
  ) : (
    <>{at ? ago(at) : ""}</>
  );
}

/** A row's face, as 管理's lists have it: a mark on a disc as tall as the row's two lines. */
export function Disc({ children, faint }: { children: ReactNode; faint?: boolean }) {
  return <span className={cn("g-disc grid size-9 place-items-center rounded-full", faint ? "text-ink-3" : "text-ink-2")}>{children}</span>;
}

/** A row of a list in a login's detail: the sidebar's row, as 管理's FoldRow is (face, name, one
 *  faint line, its keys at the right). */
/** extra: the row's own props besides (a key's fetches ahead, prefetch.ts ahead). */
export function ItemRow({ id, face, name, line, end, faded, selected, onClick, option, extra }: { id: string; face: ReactNode; name: ReactNode; line?: ReactNode; end?: ReactNode; faded?: boolean; selected?: boolean; onClick?: () => void; option?: string; extra?: Record<string, unknown> }) {
  return (
    <Row
      depth={0}
      bare
      flip={`item:${id}`}
      face
      faded={faded}
      selected={selected}
      option={option}
      icon={face}
      label={<span className="flex min-w-0 items-baseline gap-2">{name}</span>}
      sub={line === undefined ? undefined : <span className="inline-flex max-w-full items-center gap-1.5 align-top whitespace-pre tabular-nums">{line}</span>}
      end={end}
      onClick={onClick}
      extra={extra}
    />
  );
}

/** The + of a list in a login's detail: a faint row, its face a + on a disc.
 *  compact: inside a FoldCard's 32px-avatar member list (+ 新建邀请, + 添加成员), aligned with MemberCard. */
export function AddItemRow({ id, label, onClick, compact, extra }: { id: string; label: string; onClick: () => void; compact?: boolean; extra?: Record<string, unknown> }) {
  if (compact)
    return (
      <button
        type="button"
        data-flip={`item:${id}`}
        onClick={onClick}
        className="flex min-h-[46px] w-full cursor-pointer items-center gap-2.5 rounded-xl px-2.5 py-1.5 text-left transition-[background-color,box-shadow] duration-(--dur-2) select-none hover:g-picked"
        {...extra}
      >
        <span className="g-disc grid size-8 shrink-0 place-items-center rounded-full text-ink-3">
          <Plus size={16} aria-hidden />
        </span>
        <span className="min-w-0 flex-1 truncate text-sm text-ink-3">{label}</span>
      </button>
    );
  return <ItemRow id={id} face={<Disc faint><Plus size={20} /></Disc>} name={<span className="text-ink-3">{label}</span>} onClick={onClick} extra={extra} />;
}

