// What other Iridiums share with this one over a Link (docs/link.md "共享"): the folder groups
// each shares, the channels in them, read only. Listed under that Iridium in 管理 (manage.tsx
// LinkDetail, AppDetail); a channel pressed opens its messages in a window over 管理 (the
// file browser's, file-window.tsx), as a forward is drawn (forwardpage.tsx): an agent's words its
// mark, name and Markdown; a person's its bubble, on the left. Nothing in it is sent or changed.
// What it draws is fetched ahead: the list once the page is idle and as 管理's Link rows are
// pointed at; a channel's newest page as its row is drawn (idle), pointed at and pressed; the window
// opens once it is here (WAIT at most).
import { Dialog } from "@base-ui/react/dialog";
import { useLayoutEffect, useRef, useState } from "react";
import { api } from "./api/client";
import { useQuery } from "./api/query";
import type { Session, Shared, SharedMessage } from "./api/types.gen";
import { FileWindow } from "./file-window";
import { t, useLang } from "./i18n";
import { Files } from "./chat/files";
import { Markdown } from "./chat/markdown";
import { MsgRow, Run, YouBubble } from "./chat/said";
import { chatLogoSize, useChatFace } from "./chat/size";
import { errText } from "./toast";
import { Logo, PeerFace, PHONE, useMedia } from "./ui";
import { pageAhead, sharedPageQ, sharedQ } from "./sharedq";

export { pageAhead, sharedAhead } from "./sharedq";

/** What Iridium app shares here, as last heard; undefined, nothing. */
export function useShared(app: string | undefined): Shared | undefined {
  const all = useQuery(sharedQ).data;
  return app ? all?.find((x) => x.app === app) : undefined;
}

/** The channels of a shared folder group as the sidebar lists them: the latest first (kumo,
 *  2026-12-07: by name, old ones of weeks ago came first). */
export const inGroup = (sh: Shared, group: number): Session[] => sh.sessions.filter((s) => s.workspace === group).sort((a, b) => b.updatedAt - a.updatedAt);

/** How long a press waits for a page still coming before the window opens without it. */
const WAIT = 1_000;

/** A channel shared, open in the window, or opening: which Iridium (its name and face), which
 *  channel. */
export type Reading = { app: string; peer: string; face?: string; id: string; name: string };

/** The window's state: open opens one once its page is here. */
export function useReading() {
  const [at, setAt] = useState<Reading | null>(null);
  const asked = useRef(0);
  const open = (r: Reading) => {
    const n = ++asked.current;
    void Promise.race([pageAhead(r.app, r.id), new Promise((ok) => setTimeout(ok, WAIT))]).then(() => n === asked.current && setAt(r));
  };
  const shut = () => (asked.current++, setAt(null));
  return { at, open, shut };
}

/** The window, shut till a channel is read; what it showed kept as it shuts. */
export function SharedWindow({ at, shut }: { at: Reading | null; shut: () => void }) {
  const last = useRef(at);
  if (at) last.current = at;
  const phone = useMedia(PHONE);
  const r = last.current;
  return (
    <Dialog.Root open={!!at} onOpenChange={(o) => !o && shut()}>
      <FileWindow className={phone ? "h-[min(calc(640px*var(--s)),86dvh)]" : "h-[min(calc(720px*var(--s)),90dvh)]"}>{r && <SharedReader key={`${r.app}/${r.id}`} r={r} />}</FileWindow>
    </Dialog.Root>
  );
}

/** Its body: the head (that Iridium, the channel, 只读), the messages from the newest page up,
 *  older ones by the key at the top. */
function SharedReader({ r }: { r: Reading }) {
  useLang();
  const q = useQuery(sharedPageQ(r.app, r.id));
  const [older, setOlder] = useState<{ msgs: SharedMessage[]; more: boolean } | null>(null);
  const [busy, setBusy] = useState(false);
  const msgs = [...(older?.msgs ?? []), ...(q.data?.messages ?? [])];
  const more = older ? older.more : !!q.data?.more;
  const scroller = useRef<HTMLDivElement>(null);
  // From its newest at first, as a conversation opens; older ones come in over it, the place kept.
  const height = useRef(0);
  useLayoutEffect(() => {
    const el = scroller.current;
    if (!el) return;
    el.scrollTop = height.current ? el.scrollTop + el.scrollHeight - height.current : el.scrollHeight;
    height.current = el.scrollHeight;
  }, [msgs.length]);
  const earlier = async () => {
    const first = msgs[0];
    if (!first || busy) return;
    setBusy(true);
    try {
      const p = await api.sharedPage(r.app, r.id, first.seq);
      setOlder({ msgs: [...p.messages, ...(older?.msgs ?? [])], more: p.more });
    } catch {
      // Not read now: the key stays, to be pressed again.
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <header className="flex h-12 shrink-0 items-center gap-1 px-3 pointer-coarse:h-13">
        <Dialog.Title className="flex min-w-0 flex-1 items-center gap-2 px-1 text-sm font-medium text-ink-2">
          <PeerFace src={r.face} size={18} />
          <span className="min-w-0 shrink truncate text-ink-3">{r.peer}</span>
          <span className="min-w-0 flex-1 truncate">{r.name}</span>
        </Dialog.Title>
        <span className="shrink-0 px-1 text-xs text-ink-3">{t("shared.readOnly")}</span>
      </header>
      <div ref={scroller} className="no-bar min-h-0 flex-1 overflow-y-auto">
        <div className="chat-scope flex w-full flex-col gap-4 px-4 pt-2 pb-6">
          {more && (
            <button type="button" disabled={busy} onClick={() => void earlier()} className="self-center rounded-md px-2 py-1 text-xs text-ink-3 hover:g-picked-in disabled:opacity-50">
              {t("shared.older")}
            </button>
          )}
          {q.error ? <p className="m-0 pt-24 text-center text-sm text-ink-3">{errText(q.error)}</p> : msgs.map((m) => <SharedMsg key={m.seq} m={m} at={api.sharedAt(r.app, r.id)} />)}
        </div>
      </div>
    </div>
  );
}

/** One message, as a forward draws one (forwardpage.tsx ForwardMsg): an agent's its kind's mark,
 *  its name over its words; a person's its bubble, on the left. The files its words name are read
 *  at at (api.sharedAt): an agent's where its words put them, a person's under the bubble. */
function SharedMsg({ m, at }: { m: SharedMessage; at: string }) {
  const size = useChatFace();
  if (!m.agent) {
    return (
      <Run>
        <YouBubble text={m.text} who={{ kind: "you", name: m.who || "?", device: "none" }} left>
          {m.files?.length ? <Files session={at} files={m.files} /> : undefined}
        </YouBubble>
      </Run>
    );
  }
  return (
    <MsgRow className="flex min-w-0 items-start gap-2.5">
      <span className="grid shrink-0 place-items-center rounded-full bg-fill" style={{ width: size, height: size }}>
        <Logo agent={m.agent} size={chatLogoSize(size)} />
      </span>
      <Run className="flex min-w-0 flex-1 flex-col gap-1.5">
        <div className="flex min-h-(--text-xs--line-height) min-w-0 items-center">
          <span className="chat-sender-name truncate font-medium text-ink-2">{m.who || "?"}</span>
        </div>
        {m.text && <Markdown text={m.text} session={at} files={m.files ?? []} className="chat-body-text w-full" />}
      </Run>
    </MsgRow>
  );
}
