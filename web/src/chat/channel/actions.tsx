// Quick-action buttons (<button type="send">) and wait/handoff status footer
// (<iridium:next> / <at ... wait="..."/>) attached directly below an agent's reply. Handed to an
// agent (its to, docs/channels.md "唤醒"): one line "→ face name" each, nothing for a person to
// press or tick; ink while pending, dimmed once that agent replies, struck with 未唤醒 where it
// was not woken.
import { useQueryClient } from "@tanstack/react-query";
import { ArrowRight, Check, CornerDownRight, LoaderCircle, Pencil } from "lucide-react";
import { useState } from "react";
import { api, currentMemberID, escapeSatori, type ReplyButton, type WaitNote, type WaitWho } from "../../api/client";
import type { ChannelMembers, Color } from "../../api/types.gen";
import type { Sent } from "../../chats";
import { useAgentColor } from "../../agentcolor";
import { Marked } from "../../marked";
import { useMe } from "../../data";
import { t } from "../../i18n";
import { clearChannelNeed, optimisticClearNeed } from "../../pending";
import { useListRow } from "../../store";
import { isColor } from "../../tagcolor";
import { errText, toast } from "../../toast";
import { cn, focusIn, needForMe, Tip } from "../../ui";
import { uuid } from "../../uuid";
import { agentID, oneID, who } from "../../who";
import { ChoiceMark } from "../said";
import { MemberFace } from "./face";
import { atWords, nickSpans, type AgentRow, type Msg } from "./lib";
import { fromOf, wakesFor } from "./scripts";

const replyText = (b: ReplyButton) => (b.text || b.label).trim();

export const agentMemberKey = (id: string) => {
  const w = who(id);
  return w.session ? agentID({ session: w.session, node: w.node }) : id;
};

export function targetKeyOf(wt: Pick<WaitWho, "id" | "name" | "kind">): string {
  if (wt.id) {
    return wt.kind === "agent" ? `a:${agentMemberKey(wt.id)}` : `p:${oneID(wt.id)}`;
  }
  return `${wt.kind === "agent" ? "an" : "pn"}:${wt.name.trim().toLowerCase()}`;
}

/** Per-message active and per-target answered state derived from subsequent messages in the log. */
export function replyStatesOf(
  msgs: readonly Msg[],
  sent: readonly Sent[] = [],
  viewerId?: string,
  viewerName?: string,
  busyAgents?: ReadonlySet<string>,
): { active: Set<number>; answered: Map<number, ReadonlySet<string>>; sigs: Map<number, string> } {
  const active = new Set<number>();
  const answered = new Map<number, ReadonlySet<string>>();
  const sigs = new Map<number, string>();

  const peopleIds = new Set<string>();
  const peopleNames = new Set<string>();
  let anyPerson = false;
  const agentDone = new Set<string>();
  const agentDoneNames = new Set<string>();
  const agentSpoke = new Set<string>();
  const pausedSeqs = new Set<number>();
  const chosen = new Set<number>();

  for (const x of sent) {
    if (x.leaving || x.failed !== undefined) continue;
    if (x.choice !== undefined) chosen.add(x.choice);
    if (!x.to) {
      anyPerson = true;
      if (viewerId) peopleIds.add(oneID(viewerId));
      if (viewerName?.trim()) peopleNames.add(viewerName.trim().toLowerCase());
    }
  }

  for (let i = msgs.length - 1; i >= 0; i--) {
    const m = msgs[i]!;
    if (m.wait || m.buttons?.length) {
      const selfAgent = m.author.kind === "agent" ? agentID(m.author) : "";
      const pickedChoice = chosen.has(m.n);
      const pausedHere = pausedSeqs.has(m.n);
      const targets = m.wait?.targets ?? [];
      const people = targets.filter((x) => x.kind !== "agent");
      const toAgents = targets.filter((x) => x.kind === "agent");
      const doneKeys: string[] = [];

      if (m.wait?.working && !!selfAgent && agentSpoke.has(selfAgent)) {
        doneKeys.push("working");
      }
      let donePeople = 0;
      for (const wt of people) {
        const spoke = wt.id ? peopleIds.has(oneID(wt.id)) : peopleNames.has(wt.name.trim().toLowerCase());
        if (pickedChoice || spoke) {
          doneKeys.push(targetKeyOf(wt));
          donePeople++;
        }
      }
      let pendingAgents = 0;
      for (const wt of toAgents) {
        if (wt.woken === false) continue;
        const settled =
          pausedHere ||
          (wt.id ? agentDone.has(agentMemberKey(wt.id)) : agentDoneNames.has(wt.name.trim().toLowerCase()));
        if (settled) doneKeys.push(targetKeyOf(wt));
        else pendingAgents++;
      }

      let isActive = false;
      if (m.wait?.working && !m.buttons?.length) {
        isActive = !doneKeys.includes("working");
      } else if (people.length > 0) {
        isActive = !pickedChoice && donePeople < people.length;
      } else if (toAgents.length > 0) {
        isActive = pendingAgents > 0;
      } else {
        isActive = !pickedChoice && !anyPerson;
      }
      if (isActive) active.add(m.n);
      if (doneKeys.length > 0) {
        answered.set(m.n, new Set(doneKeys));
        sigs.set(m.n, doneKeys.join("\x00"));
      }
    }

    if (m.choice !== undefined) chosen.add(m.choice);
    if (m.event) {
      const ev = m.event;
      if (ev.type === "silent" || ev.type === "leave" || ev.type === "undelivered") {
        if (ev.member) agentDone.add(agentMemberKey(ev.member));
        if (ev.nick?.trim()) agentDoneNames.add(ev.nick.trim().toLowerCase());
      } else if (ev.type === "stopped" && typeof ev.seq === "number") {
        pausedSeqs.add(ev.seq);
      }
    }
    if (m.author.kind === "person" && !m.far && m.kind !== "event") {
      anyPerson = true;
      if (m.author.id) peopleIds.add(oneID(m.author.id));
      if (m.author.name.trim()) peopleNames.add(m.author.name.trim().toLowerCase());
    } else if (m.author.kind === "agent") {
      const aid = agentID(m.author);
      const isFinalReply = !m.writing && (m.kind === "reply" || (!m.kind && !m.work && !m.ask && !m.asked && !!m.text.trim()));
      const isEndedTurn =
        isFinalReply ||
        m.kind === "error" ||
        (!m.writing &&
          !m.work?.running &&
          (m.kind === "progress" || m.kind === "work" || !!m.work) &&
          busyAgents !== undefined &&
          !busyAgents.has(aid));
      if (isEndedTurn) {
        agentDone.add(aid);
        if (m.author.nick.trim()) agentDoneNames.add(m.author.nick.trim().toLowerCase());
      }
      if (isFinalReply || m.kind === "progress" || m.kind === "error" || (!!m.text.trim() && m.kind !== "ask" && m.kind !== "event")) {
        agentSpoke.add(aid);
      }
    }
  }

  return { active, answered, sigs };
}

function needsMention(members: ChannelMembers | undefined, author: string, text: string, viewer?: string): boolean {
  if (!members) return false;
  const target = members.members.find((m) => m.member === author);
  const nick = target?.nick || target?.name;
  return !!target && !wakesFor(fromOf(target.on ?? []), members.me ?? viewer) && !(nick && nickSpans(text, [nick]).length);
}

function WaitTargetTag({ target, agents, asleep, done }: { target: WaitWho; agents: AgentRow[]; asleep?: boolean; done?: boolean }) {
  const isAgentTarget = target.kind === "agent";
  const matched = isAgentTarget && target.id ? agents.find((a) => a.member === target.id) : undefined;
  const parsed = target.id ? who(target.id) : undefined;
  const liveColor = useAgentColor(
    isAgentTarget && target.id
      ? {
          session: matched?.session ?? parsed?.session ?? "",
          member: target.id,
          ...(matched?.node ? { node: matched.node } : parsed?.node ? { node: parsed.node } : {}),
        }
      : undefined,
  );
  const color: Color | undefined = liveColor ?? (isColor(target.color) ? target.color : undefined);
  const label = matched?.nick || target.name;
  return (
    <span
      data-target-done={done && !asleep ? "" : undefined}
      className={cn(
        "inline-flex min-w-0 items-center transition-opacity duration-(--dur-1)",
        isAgentTarget ? "gap-1" : "gap-1.5",
        done && !asleep && "opacity-45",
      )}
    >
      {target.id ? (
        <span className={cn("inline-flex shrink-0", !isAgentTarget && "size-[15px] items-center justify-center", asleep && "opacity-45")}>
          <MemberFace
            member={target.id}
            name={label}
            agent={matched?.agent}
            node={matched?.node ?? parsed?.node}
            avatar={target.avatar}
            size={14}
          />
        </span>
      ) : !isAgentTarget && <span className="size-[15px] shrink-0" aria-hidden />}
      {asleep ? (
        <span className="truncate font-medium text-ink-4 line-through">{label}</span>
      ) : isAgentTarget && color ? (
        <Marked color={color} className={cn("truncate font-medium", done ? "text-ink-3" : "text-ink")}>
          {label}
        </Marked>
      ) : (
        <span className={cn("truncate font-medium", done ? "text-ink-3" : "text-ink")}>{label}</span>
      )}
    </span>
  );
}

export function ReplyActions({
  channel,
  author,
  seq,
  wait,
  buttons,
  active,
  answered,
  may,
  agents,
  onFill,
  onQuote,
  onSent,
  onSentDone,
}: {
  channel: string;
  author: string;
  seq?: number;
  wait?: WaitNote;
  buttons?: ReplyButton[];
  active: boolean;
  answered?: ReadonlySet<string>;
  may: boolean;
  agents: AgentRow[];
  onFill?: (words: string) => void;
  onQuote?: () => void;
  onSent?: (sent: Sent) => void;
  onSentDone?: (sent: Sent) => void;
}) {
  const qc = useQueryClient();
  const me = useMe();
  const row = useListRow(channel);
  const [sentIdx, setSentIdx] = useState<number | null>(null);
  const [sendingIdx, setSendingIdx] = useState<number | null>(null);

  const targets = wait?.targets ?? [];
  const toAgents = targets.filter((x) => x.kind === "agent");
  const people = targets.filter((x) => x.kind !== "agent");
  // Handed to agents alone: nothing here for a person to press.
  const hasPersonTarget = targets.length === 0 || people.length > 0;
  const list = hasPersonTarget ? (buttons ?? []).filter((b) => b.type === "send") : [];
  const workingShown = !!wait?.working && (answered ? !answered.has("working") : active);
  // Working is shown only while it is the agent's latest word.
  if ((!wait || (wait.working && !workingShown)) && !list.length) return null;

  const viewer = (me.data ? (me.data.login ? me.data.id : me.data.app ? `${me.data.app}/*` : me.data.id) : undefined) || currentMemberID() || undefined;
  const waitActive = !!wait && active && !!row?.needs && hasPersonTarget;
  // Who it waits on, faces and names as everyone sees them, the viewer's own too (kumo #473: its
  // face, not 你); none named, a need for the viewer: the viewer's.
  const shownPeople: WaitWho[] =
    people.length > 0
      ? people
      : waitActive && viewer && needForMe(row, viewer)
        ? [{ id: viewer, name: me.data?.name ?? "", avatar: me.data?.avatar, kind: "person" }]
        : [];
  const isPersonDone = (wt: WaitWho) => !active || !!answered?.has(targetKeyOf(wt));
  const distinctPersonTexts = new Set(shownPeople.map((p) => (p.text ?? "").trim()).filter(Boolean));
  const splitPersonRows = shownPeople.length > 1 && distinctPersonTexts.size > 1;
  const firstPendingPersonIdx = shownPeople.findIndex((wt) => !isPersonDone(wt));

  // Read the current subscription at click time. A linked agent may have
  // no local session row, so address the button's author by full member ID.
  const post = async (text: string, input?: string) => {
    const members = await qc.ensureQueryData<ChannelMembers>({ queryKey: ["members", channel], queryFn: () => api.members(channel) });
    const mention = needsMention(members, author, text, viewer);
    const go = () =>
      seq !== undefined
        ? mention
          ? api.command(channel, author, text, input, seq)
          : api.send(channel, text, undefined, input, undefined, undefined, undefined, seq)
        : mention
          ? api.command(channel, author, text)
          : api.send(channel, text);
    return row?.needs ? optimisticClearNeed(channel, go, undefined, members.me ?? viewer) : go();
  };

  const sendReply = async (idx: number, b: ReplyButton) => {
    if (!may || !active || sendingIdx !== null || sentIdx !== null) return;
    const text = replyText(b);
    if (!text) return;
    if (onSent) {
      const cached = qc.getQueryData<ChannelMembers>(["members", channel]);
      const mention = needsMention(cached, author, text, viewer);
      const sent: Sent = {
        key: uuid(),
        made: Date.now(),
        text: mention ? `${atWords(author)} ${text}` : text,
        ...(mention ? { content: `<at id="${escapeSatori(author)}"/> ${escapeSatori(text)}` } : {}),
        files: [],
        from: 0,
        input: uuid(),
        ...(seq !== undefined ? { choice: seq } : {}),
      };
      setSentIdx(idx);
      onSent(sent);
      try {
        const ms = cached ?? (await qc.ensureQueryData<ChannelMembers>({ queryKey: ["members", channel], queryFn: () => api.members(channel) }));
        const needAt = cached ? mention : needsMention(ms, author, text, viewer);
        if (needAt && !mention) {
          sent.text = `${atWords(author)} ${text}`;
          sent.content = `<at id="${escapeSatori(author)}"/> ${escapeSatori(text)}`;
        }
        const go = () =>
          needAt
            ? api.command(channel, author, text, sent.input, seq)
            : api.send(channel, text, undefined, sent.input, undefined, undefined, undefined, seq);
        const r = await (row?.needs ? optimisticClearNeed(channel, go, undefined, ms.me ?? viewer) : go());
        sent.input = r.input || sent.input;
        sent.queued = r.queued;
        sent.seq = r.seq;
      } catch (e) {
        setSentIdx(null);
        sent.failed = errText(e);
      }
      onSentDone?.(sent);
      return;
    }
    setSendingIdx(idx);
    try {
      await post(text);
      setSentIdx(idx);
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    } finally {
      setSendingIdx(null);
    }
  };

  const markDoneKey = waitActive && may && (
    <Tip label={t("menu.markDone")}>
      <button
        type="button"
        data-need-done=""
        aria-label={t("menu.markDone")}
        onClick={() =>
          void clearChannelNeed(channel).catch((err) =>
            toast(t("err.action"), { error: true, description: errText(err) }),
          )
        }
        className="g-press -my-0.5 ml-0.5 inline-flex shrink-0 items-center gap-0.5 rounded px-1.5 py-0.5 text-[11px] text-ink-3 opacity-0 transition-[opacity,background-color,color] duration-(--dur-1) outline-none group-hover/wait:opacity-100 hover:g-picked hover:text-ink focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:opacity-100"
      >
        <Check size={10} strokeWidth={2.5} aria-hidden />
        <span>{t("reply.done")}</span>
      </button>
    </Tip>
  );

  return (
    <div data-reply-actions="" className="mt-2.5 flex flex-col gap-0.5">
      {list.map((b, i) => {
        const busy = sendingIdx === i;
        const picked = sentIdx === i;
        const enabled = may && active && sentIdx === null && sendingIdx === null;
        const preview = b.text && b.text !== b.label ? b.text : undefined;
        const btn = (
          <button
            type="button"
            disabled={!enabled}
            onClick={() => void sendReply(i, b)}
            className={cn(
              "relative inline-flex min-w-0 items-start gap-1.5 rounded-l-sm px-1.5 py-[3px] last:rounded-r-sm text-left text-sm leading-[1.55] transition-[color,opacity] duration-(--dur-1) outline-none focus-visible:ring-2 focus-visible:ring-ink/25",
              enabled
                ? "cursor-pointer text-ink pointer-coarse:before:absolute pointer-coarse:before:inset-x-0 pointer-coarse:before:-inset-y-px"
                : picked
                  ? "cursor-default text-ink-2"
                  : "cursor-default text-ink-3 opacity-45",
            )}
          >
            <span className="mt-[2.5px] grid size-4 shrink-0 place-items-center">
              {busy ? (
                <LoaderCircle size={13} className="animate-spin text-ink-3" aria-hidden />
              ) : picked ? (
                <ChoiceMark small />
              ) : (
                <CornerDownRight
                  size={13}
                  className={cn(
                    "text-ink-4 transition-[color,translate] duration-(--dur-1)",
                    enabled && "group-hover/cb:translate-x-[1.5px] group-hover/cb:text-ink-2",
                  )}
                  aria-hidden
                />
              )}
            </span>
            <span className="min-w-0 break-words">{b.label}</span>
          </button>
        );
        return (
          <div
            key={`send-${i}-${b.label}`}
            {...focusIn}
            className={cn(
              "group/cb -mx-1.5 flex w-fit max-w-full rounded-md transition-colors duration-(--dur-1)",
              enabled && "hover:g-picked",
            )}
          >
            {preview ? <Tip label={preview}>{btn}</Tip> : btn}
            {enabled && onFill && (
              <Tip label={t("reply.edit")}>
                <button
                  type="button"
                  data-reply-edit=""
                  aria-label={t("reply.edit")}
                  onClick={() => {
                    const text = replyText(b);
                    if (!text) return;
                    // Keep focus in the tap that opens the keyboard. The channel already has its members.
                    const members = qc.getQueryData<ChannelMembers>(["members", channel]);
                    const mention = needsMention(members, author, text, viewer);
                    onQuote?.();
                    onFill(mention ? `${atWords(author)} ${text}` : text);
                  }}
                  className="g-press inline-flex w-6 shrink-0 items-start justify-center rounded-r-sm pt-[7px] text-ink-3 opacity-0 transition-[opacity,background-color,color] duration-(--dur-1) outline-none group-hover/cb:opacity-100 group-data-in/cb:opacity-100 hover:g-picked hover:text-ink focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-ink/25 pointer-coarse:opacity-100"
                >
                  <Pencil size={12} aria-hidden />
                </button>
              </Tip>
            )}
          </div>
        );
      })}

      {workingShown && (
        <div
          data-working-footer=""
          className={cn("flex min-w-0 items-center gap-1.5 text-xs text-ink-3", list.length ? "py-[3px] leading-[1.55]" : "leading-snug")}
        >
          <CornerDownRight size={12} className={cn("shrink-0 text-ink-4", list.length > 0 && "size-[15px] p-[1.5px]")} aria-hidden />
          <span className="min-w-0 truncate">{t("reply.working")}</span>
        </div>
      )}

      {wait && !wait.working && hasPersonTarget && (
        splitPersonRows ? (
          shownPeople.map((wt, i) => {
            const done = isPersonDone(wt);
            const showMarkDone = firstPendingPersonIdx >= 0 ? i === firstPendingPersonIdx : i === 0;
            return (
              <div
                key={`${wt.id ?? wt.name}-${i}`}
                data-wait-footer=""
                data-done={done || undefined}
                className="group/wait flex min-w-0 items-center gap-1.5 py-[3px] text-xs leading-[1.55] text-ink-3"
              >
                <span className="inline-flex min-w-0 shrink-0 items-center gap-1">
                  <WaitTargetTag target={wt} agents={agents} done={done} />
                </span>
                <span className={cn("min-w-0 truncate transition-opacity duration-(--dur-1)", done && "opacity-45")}>
                  {wt.text || wait.text}
                </span>
                {showMarkDone && markDoneKey}
              </div>
            );
          })
        ) : (
          <div
            data-wait-footer=""
            data-done={!active || undefined}
            className="group/wait flex min-w-0 items-center gap-1.5 py-[3px] text-xs leading-[1.55] text-ink-3"
          >
            {shownPeople.length > 0 ? (
              <span className="inline-flex min-w-0 shrink-0 flex-wrap items-center gap-x-1 gap-y-0.5">
                {shownPeople.map((wt, i) => (
                  <span key={`${wt.id ?? wt.name}-${i}`} className="inline-flex min-w-0 items-center gap-1">
                    {i > 0 && <span className="text-ink-4">、</span>}
                    <WaitTargetTag target={wt} agents={agents} done={isPersonDone(wt)} />
                  </span>
                ))}
              </span>
            ) : (
              <span className="size-[15px] shrink-0" aria-hidden />
            )}
            <span className={cn("min-w-0 truncate transition-opacity duration-(--dur-1)", !active && "opacity-45")}>{wait.text}</span>
            {markDoneKey}
          </div>
        )
      )}
      {toAgents.map((wt, i) => {
        const asleep = wt.woken === false;
        const done = !asleep && !!answered?.has(targetKeyOf(wt));
        return (
          <div
            key={`${wt.id ?? wt.name}-${i}`}
            data-to-agent=""
            data-asleep={asleep || undefined}
            data-done={done || undefined}
            className={cn("flex min-w-0 items-center gap-1.5 py-[3px] text-xs leading-[1.55]", asleep ? "text-ink-4" : "text-ink-3")}
          >
            <span className="grid size-[15px] shrink-0 place-items-center">
              <ArrowRight size={12} className={cn("transition-colors duration-(--dur-1)", asleep || done ? "text-ink-4" : "text-ink-3")} aria-hidden />
            </span>
            <WaitTargetTag target={wt} agents={agents} asleep={asleep} done={done} />
            {asleep && <span className="shrink-0">{t("reply.notWoken")}</span>}
          </div>
        );
      })}
    </div>
  );
}
