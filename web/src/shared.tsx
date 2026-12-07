// What other Iridiums share with this one over a Link (docs/link.md "共享"): the folder groups
// each shares, the channels in them. Listed under that Iridium in 管理 (manage.tsx LinkDetail,
// AppDetail); a channel pressed opens its messages in a window over 管理 (the file browser's,
// file-window.tsx), as a forward is drawn (forwardpage.tsx): an agent's words its mark, name and
// Markdown; a person's its bubble, on the left. Words are said there from the box at its foot
// (kumo, 2026-12-07); nothing there is changed. What it draws is fetched ahead: the list once the
// page is idle and as 管理's Link rows are pointed at; a channel's newest page as its row is drawn
// (idle), pointed at and pressed; the window opens once it is here (WAIT at most), and reads it
// again every few seconds while open.
import { Dialog } from "@base-ui/react/dialog";
import { ArrowUp, LoaderCircle } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { api, queryClient } from "./api/client";
import { useQuery } from "./api/query";
import type { Session, Shared, SharedMessage } from "./api/types.gen";
import { FileWindow } from "./file-window";
import { t, useLang } from "./i18n";
import { Files } from "./chat/files";
import { Markdown } from "./chat/markdown";
import { MsgRow, Run, YouBubble } from "./chat/said";
import { chatLogoSize, useChatFace } from "./chat/size";
import { insertNick, matchAgents, type AgentRow } from "./chat/channel/lib";
import { NickList } from "./chat/channel/nicklist";
import { atWord } from "./chat/refs";
import { errText, toast } from "./toast";
import { cn, fine, Logo, PeerFace, PHONE, SHELL, SHELL_LINE, Tip, useMedia } from "./ui";
import { mergeShared, pageAhead, SHARED_POLL, sharedNames, sharedPageQ, sharedQ } from "./sharedq";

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

/** Its body: the head (that Iridium, the channel), the messages from the newest page up, older
 *  ones by the key at the top, the box to say something there at its foot. Every message read
 *  is kept while it is open: the newest page, read again, moves on past them. */
function SharedReader({ r }: { r: Reading }) {
  useLang();
  const q = useQuery({ ...sharedPageQ(r.app, r.id), refetchInterval: SHARED_POLL });
  const [held, setHeld] = useState<SharedMessage[]>([]);
  const [olderMore, setOlderMore] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);
  const msgs = mergeShared(held, q.data?.messages ?? []);
  useEffect(() => {
    const got = q.data?.messages;
    if (got) setHeld((h) => mergeShared(h, got));
  }, [q.data]);
  const more = olderMore ?? !!q.data?.more;
  const scroller = useRef<HTMLDivElement>(null);
  // From its newest at first, as a conversation opens; older ones come in over it, the place
  // kept; newer ones followed while it is at its foot, else left below.
  const first = msgs[0]?.seq;
  const was = useRef<{ height: number; first?: number }>({ height: 0 });
  useLayoutEffect(() => {
    const el = scroller.current;
    if (!el) return;
    const w = was.current;
    if (!w.height) el.scrollTop = el.scrollHeight;
    else if (first !== w.first) el.scrollTop += el.scrollHeight - w.height;
    else if (w.height - el.scrollTop - el.clientHeight < 48) el.scrollTop = el.scrollHeight;
    was.current = { height: el.scrollHeight, first };
  }, [msgs.length, first]);
  const earlier = async () => {
    const top = msgs[0];
    if (!top || busy) return;
    setBusy(true);
    try {
      const p = await api.sharedPage(r.app, r.id, top.seq);
      setHeld((h) => mergeShared(p.messages, h));
      setOlderMore(p.more);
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
      </header>
      <div ref={scroller} className="no-bar min-h-0 flex-1 overflow-y-auto">
        <div className="chat-scope flex w-full flex-col gap-4 px-4 pt-2 pb-6">
          {more && (
            <button type="button" disabled={busy} onClick={() => void earlier()} className="self-center rounded-md px-2 py-1 text-xs text-ink-3 hover:g-picked-in disabled:opacity-50">
              {t("shared.older")}
            </button>
          )}
          {q.error && !msgs.length ? <p className="m-0 pt-24 text-center text-sm text-ink-3">{errText(q.error)}</p> : msgs.map((m) => <SharedMsg key={m.seq} m={m} at={api.sharedAt(r.app, r.id)} />)}
        </div>
      </div>
      <SharedBox r={r} msgs={msgs} />
    </div>
  );
}

/** What is said there: the channel composer's shell, box and send key (composer.tsx), its words
 *  alone. An @ offers who spoke in what is read (sharedNames). Enter sends on a computer (Ctrl or
 *  ⌘ with it on a phone); sent, the newest page is read at once. */
function SharedBox({ r, msgs }: { r: Reading; msgs: SharedMessage[] }) {
  const [text, setText] = useState("");
  const [caret, setCaret] = useState<number | null>(null);
  const [at, setAt] = useState(0);
  const [shut, setShut] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const box = useRef<HTMLTextAreaElement>(null);
  const word = caret !== null && text !== shut ? atWord(text, caret) : null;
  const rows: AgentRow[] = word
    ? matchAgents(
        sharedNames(msgs).map((n) => ({ session: "", member: n.name, agent: n.agent ?? "claude", nick: n.name, name: "", status: "idle" as const, on: [], person: !n.agent })),
        word.q,
      )
    : [];
  const sel = rows.length ? Math.min(at, rows.length - 1) : 0;
  const type = (v: string) => (setText(v), setAt(0), setShut(null));
  const call = (row: AgentRow) => {
    if (!word) return;
    const next = insertNick(text, word.from, caret ?? word.from, row.nick);
    type(next.text);
    setCaret(next.caret);
    requestAnimationFrame(() => (box.current?.focus(), box.current?.setSelectionRange(next.caret, next.caret)));
  };
  // As tall as its words, at most 220px, as the composer's box (composer.tsx grow).
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    el.style.overflowY = "hidden";
    el.style.height = "auto";
    const need = el.scrollHeight;
    el.style.height = `${Math.min(need, 220)}px`;
    el.style.overflowY = need > 220 ? "auto" : "hidden";
  }, [text]);
  const empty = !text.trim();
  const go = async () => {
    if (empty || busy) return;
    setBusy(true);
    try {
      await api.sharedSay(r.app, r.id, { text });
      type("");
      await queryClient.invalidateQueries({ queryKey: ["shared", r.app, r.id], exact: true });
    } catch (e) {
      toast(errText(e));
    } finally {
      setBusy(false);
    }
  };
  const label = t("composer.send");
  return (
    <div className="relative shrink-0 px-3 pb-3">
      <NickList open={rows.length > 0} rows={rows} at={sel} point={setAt} pick={call} />
      <div className={cn(SHELL, SHELL_LINE, "relative flex min-w-0 items-end gap-0.5 p-2 pl-3")}>
        <div className="min-w-0 flex-1 py-[1.5px] pointer-coarse:py-[5.5px]">
          <div className="chat-input relative">
            <textarea
              ref={box}
              rows={1}
              value={text}
              aria-label={t("composer.placeholder")}
              onChange={(e) => (type(e.target.value), setCaret(e.target.selectionStart))}
              onSelect={(e) => setCaret(e.currentTarget.selectionStart === e.currentTarget.selectionEnd ? e.currentTarget.selectionStart : null)}
              onBlur={() => setCaret(null)}
              onKeyDown={(e) => {
                if (e.nativeEvent.isComposing || e.keyCode === 229) return;
                const move = rows.length ? { ArrowDown: 1, ArrowUp: -1 }[e.key] : undefined;
                if (move) setAt((sel + move + rows.length) % rows.length);
                else if (rows.length && (e.key === "Enter" || e.key === "Tab") && !e.shiftKey) call(rows[sel]!);
                else if (rows.length && e.key === "Escape") setShut(text);
                else if (e.key === "Enter" && !e.shiftKey && (fine() || e.ctrlKey || e.metaKey)) void go();
                else return;
                e.preventDefault();
              }}
              className="no-ring relative block max-h-55 min-h-7.25 w-full resize-none bg-transparent px-0.5 py-1 text-md leading-5.25 placeholder:text-ink-3"
            />
          </div>
        </div>
        <Tip label={label}>
          <button type="button" aria-label={label} disabled={empty || busy} onClick={() => void go()} className="group/send g-press grid size-8 shrink-0 place-items-center pointer-coarse:size-10">
            <span className="grid size-7 place-items-center rounded-[calc(9px*var(--s))] bg-ink text-on-ink transition-opacity duration-(--dur-1) group-disabled/send:opacity-25 pointer-coarse:size-8 pointer-coarse:rounded-[calc(10px*var(--s))]">
              {busy ? <LoaderCircle size={14} className="animate-spin" /> : <ArrowUp size={16} strokeWidth={2.25} />}
            </span>
          </button>
        </Tip>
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
