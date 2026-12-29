// A confirmation an agent's ir asked a panel for (docs/api.md "确认"): a new panel's invite, which
// must not reach the agent. Its card sits above the asking session's
// composer and on the settings' 终端 page, and the sidebar lists it under 需要你. Allowed, the
// secret goes to this panel alone, in a card where this one was (secret.tsx); the agent only learns how it went.
// A credential's: secret-set has a password box, whose value goes to the daemon and
// nowhere else; secret-use is allow, this session, or deny.
import { Check, ChevronRight, Laptop, Link2, LockKeyhole, Monitor, ShieldQuestion, Smartphone } from "lucide-react";
import { ConfirmIcon, confirmName, confirmTitle, isPair } from "./confirmname";
import { useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useApi } from "./api/useapi";
import { useQuery } from "./api/query";
import { TypeBot, TypeComputer, type App, type Need, type Session } from "./api/types.gen";
import { CardDetails, CardFrame, CardHead, Facts, MainKey, SecondKey } from "./card";
import { secretsQ, useApps, useMe, useWhoList } from "./data";
import { region } from "./devices";
import { bindGitHubsQ, GitHubChoice, githubsDiffer } from "./github";
import { Choice } from "./choice";
import { Choose } from "./choose";
import { ComputerChip, linkAsks, MemberGrant, useOwnName } from "./linkgrant";
import { Unfold } from "./rows";
import { ChannelPicker, useShownGroups } from "./guest";
import { grantOfRow, inviteRow, keepInviteRow, Rights, type Row } from "./members";
import { t, useLang } from "./i18n";
import { connectLine, type JoinOS } from "./joinline";
import { NODE_TYPE } from "./node";
import { authorizeComputer, inApp, preapproveGrant, selfComputer, useApp, type SelfComputerInfo } from "./irapp";
import { openChat } from "./route";
import { showSecret } from "./secrets";
import { rowIn, useList } from "./store";
import { errText, nameError, toast } from "./toast";
import { AGENTS, agentName, Avatar, cn, CopyKey, IrMark, Logo, Switch, TerminalIcon, titleOf } from "./ui";

export { confirmTitle, confirmName, ConfirmIcon };

/** at: where it is drawn (the asking session's id, or the settings' 请求): the secret shows there. */
export function ConfirmCard({ c, at: here, place, live = true }: { c: Need; at: string; place?: string; live?: boolean }) {
  if (c.kind === "ask") return <AskNeedCard c={c} />;
  if (c.kind === "secret_set") return <SecretSetCard c={c} />;
  if (c.kind === "secret_use") return <SecretUseCard c={c} />;
  if (c.kind === "app_make" || c.kind === "app_token") return <AppTokenCard c={c} />;
  if (c.kind === "computer_grant") return <ComputerGrantCard c={c} />;
  if (c.kind === "computer_join" || c.kind === "computer_leave") return <JoinedNeedCard c={c} />;
  if (isPair(c) || c.kind === "link_confirm") return <PairCard c={c} />;
  if (c.kind === "invite") return <InviteNeedCard c={c} at={here} />;
  if (c.kind === "link_bind") return <BindNeedCard c={c} />;
  if (c.kind === "link_access") return <LinkAccessNeedCard c={c} />;
  if (c.kind === "link_offer") return <LinkOfferNeedCard c={c} />;
  if (c.kind === "connect") return <ConnectCard c={c} />;
  if (c.kind === "computer_node") return <ComputerNodeCard c={c} />;
  if (c.kind === "computer_connect") return <ComputerConnectCard c={c} at={place ?? here} live={live} />;
  return null;
}

/** One with no login here applies, from the desktop app (docs/app.md "申请连接") or the login page
 *  (docs/web.md "申请账号"): who, by which computer or browser, for what, the code it shows; whether the login made is a Member.
 *  closed: 允许申请 is off, it can only be deleted. */
export function ConnectCard({ c, closed }: { c: Need; closed?: boolean }) {
  const api = useApi();
  const qc = useQueryClient();
  const [member, setMember] = useState(false);
  const [busy, setBusy] = useState<"allow" | "deny" | null>(null);
  const [leaving, setLeaving] = useState(false);
  const a = c.connect;
  if (!a) return null;
  const name = c.name ?? "";
  const answer = async (allow: boolean) => {
    setBusy(allow ? "allow" : "deny");
    try {
      await api.answerConfirm(c.id, allow, allow && member ? { member } : undefined);
      setLeaving(true);
      toast(allow ? t("confirm.pairDone", { name }) : t(closed ? "toast.deleted" : "toast.denied"));
      void qc.invalidateQueries({ queryKey: ["apps"] });
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: nameError(e) || errText(e) });
    } finally {
      setBusy(null);
    }
  };
  return (
    <CardFrame label={confirmTitle(c)} leaving={leaving} className="max-w-md">
      <div className="flex flex-col p-2 text-md">
        <div className="flex items-center justify-between gap-3">
          <h3 className="m-0 min-w-0 truncate text-[20px] leading-[1.35] font-semibold">{name}</h3>
          <Avatar name={name} size={44} pattern={c.id} />
        </div>
        <p className="m-0 flex justify-between gap-3 text-ink-3">
          <span>{t(a.page ? "connect.page" : `connect.${a.way as "use" | "share" | "both"}`)}</span>
          <span className="shrink-0">
            {t("connect.code")} <b className="font-semibold text-ink tabular-nums">{c.code}</b>
          </span>
        </p>
        <p className="m-0 mt-2 flex items-center gap-2 text-ink-3">
          {a.page ? (
            <PageOf browser={a.browser} place={a.place} />
          ) : (
            <>
              <ComputerChip id={a.node || a.computer} name={a.computer} os={a.os} />
              {systems[a.os ?? ""]}
            </>
          )}
        </p>
        {a.way !== "share" && (
          <div inert={closed} className={cn("grid transition-[grid-template-rows,opacity] duration-(--dur-3) ease-(--ease-out)", closed ? "grid-rows-[0fr] opacity-0" : "grid-rows-[1fr]")}>
            <div className="min-h-0 overflow-hidden">
              <MemberGrant name={name} on={member} onChange={setMember} className="mt-4 pt-3 text-md shadow-[inset_0_0.5px_0_var(--edge)]" />
            </div>
          </div>
        )}
        <Choice
          className="mt-4"
          no={{ children: t(closed ? "apply.delete" : "ask.deny"), onClick: () => void answer(false), disabled: !!busy }}
          go={{ children: t("link.accept"), onClick: () => void answer(true), disabled: closed || !!busy, busy: busy === "allow" }}
        />
      </div>
    </CardFrame>
  );
}

/** The browser an application came from, and its country. */
function PageOf({ browser, place }: { browser?: string; place?: string }) {
  const lang = useLang();
  const I = /^(iPhone|iPad|Android)/.test(browser ?? "") ? Smartphone : Laptop;
  return (
    <>
      <I size={15} aria-hidden className="shrink-0" />
      {[browser || t("connect.browser"), place && region(place, lang)].filter(Boolean).join(" · ")}
    </>
  );
}

function LinkAccessNeedCard({ c }: { c: Need }) {
  const api = useApi();
  const ask = c.linkAccess;
  const qc = useQueryClient();
  const [busy, setBusy] = useState<"allow" | "deny" | null>(null);
  const [leaving, setLeaving] = useState(false);
  if (!ask) return null;
  const answer = async (allow: boolean) => {
    setBusy(allow ? "allow" : "deny");
    try {
      const r = await api.answerConfirm(c.id, allow);
      setLeaving(true);
      if (r.state === "failed") toast(t("err.confirm"), { error: true, description: r.error });
      else {
        toast(allow ? t("toast.allowed") : t("toast.denied"));
        void qc.invalidateQueries({ queryKey: ["apps"] });
      }
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: nameError(e) });
    } finally {
      setBusy(null);
    }
  };
  const title = t("need.linkAccess");
  const kinds = (ask.harness ?? []).includes("*") ? [...AGENTS] : (ask.harness ?? []).filter((k): k is (typeof AGENTS)[number] => AGENTS.includes(k as (typeof AGENTS)[number]));
  return (
    <CardFrame label={title} leaving={leaving}>
      <CardHead
        icon={<ConfirmIcon c={c} size={16} />}
        title={`${ask.whoName || c.name || ask.who}${ask.node ? ` · ${ask.node}` : ""}`}
        tag={title}
        keys={
          <>
            <SecondKey disabled={!!busy} onClick={() => void answer(false)}>
              {t("ask.deny")}
            </SecondKey>
            <MainKey busy={busy === "allow"} disabled={!!busy} onClick={() => void answer(true)}>
              {t("confirm.allow")}
            </MainKey>
          </>
        }
        extra={
          <div className="flex flex-col gap-1.5 pt-1">
            <div className="flex flex-wrap items-center gap-1.5">
              {ask.admin && <span className="g-tag rounded-full px-2.5 py-0.5 text-xs font-medium text-ink">{t("members.adminTag")}</span>}
              {kinds.map((k) => (
                <span key={k} className="g-tag inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs text-ink">
                  <Logo agent={k} size={13} />
                  {agentName(k)}
                </span>
              ))}
              {ask.groups && <span className="g-tag rounded-full px-2.5 py-0.5 text-xs text-ink">{t("members.allGroups")}</span>}
            </div>
            {ask.note && <p className="m-0 text-xs text-ink-2">{ask.note}</p>}
          </div>
        }
      />
    </CardFrame>
  );
}

/** A linked Iridium uses the reader's computer for a third node's person: whether its word is
 *  taken there (docs/may.md "谁替人说话"). */
function ComputerNodeCard({ c }: { c: Need }) {
  const api = useApi();
  const ask = c.computerNode;
  const qc = useQueryClient();
  const [busy, setBusy] = useState<"allow" | "deny" | null>(null);
  const [leaving, setLeaving] = useState(false);
  if (!ask) return null;
  const answer = async (allow: boolean) => {
    setBusy(allow ? "allow" : "deny");
    try {
      const r = await api.answerConfirm(c.id, allow);
      setLeaving(true);
      if (r.state === "failed") toast(t("err.confirm"), { error: true, description: r.error });
      else {
        toast(allow ? t("toast.allowed") : t("toast.denied"));
        void qc.invalidateQueries({ queryKey: ["machineAccess"] });
      }
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: nameError(e) });
    } finally {
      setBusy(null);
    }
  };
  const node = ask.nodeName || ask.node;
  return (
    <CardFrame label={confirmTitle(c)} leaving={leaving}>
      <CardHead
        icon={<ConfirmIcon c={c} size={16} />}
        title={confirmTitle(c)}
        keys={
          <>
            <SecondKey disabled={!!busy} onClick={() => void answer(false)}>
              {t("ask.deny")}
            </SecondKey>
            <MainKey busy={busy === "allow"} disabled={!!busy} onClick={() => void answer(true)}>
              {t("confirm.allow")}
            </MainKey>
          </>
        }
        extra={
          <div className="flex flex-col gap-1.5 pt-1">
            <Facts
              rows={[
                [t("computerNode.via"), node],
                [t("computerNode.who"), ask.whoName ? <span title={ask.who}>{ask.whoName}</span> : <span className="font-mono text-xs break-all">{ask.who}</span>],
              ]}
            />
            <p className="m-0 text-xs text-ink-3">{t("computerNode.hint", { node })}</p>
          </div>
        }
      />
    </CardFrame>
  );
}

function LinkOfferNeedCard({ c }: { c: Need }) {
  const api = useApi();
  const offer = c.linkOffer;
  const qc = useQueryClient();
  const [busy, setBusy] = useState<"allow" | "deny" | null>(null);
  const [leaving, setLeaving] = useState(false);
  if (!offer) return null;
  const answer = async (allow: boolean) => {
    setBusy(allow ? "allow" : "deny");
    try {
      const r = await api.answerConfirm(c.id, allow);
      setLeaving(true);
      if (r.state === "failed") toast(t("err.confirm"), { error: true, description: r.error });
      else {
        toast(allow ? t("toast.allowed") : t("toast.denied"));
        void qc.invalidateQueries({ queryKey: ["apps"] });
      }
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: nameError(e) });
    } finally {
      setBusy(null);
    }
  };
  const title = t("need.linkOffer");
  const kinds = (offer.harness ?? []).includes("*") ? [...AGENTS] : (offer.harness ?? []).filter((k): k is (typeof AGENTS)[number] => AGENTS.includes(k as (typeof AGENTS)[number]));
  return (
    <CardFrame label={title} leaving={leaving}>
      <CardHead
        icon={<ConfirmIcon c={c} size={16} />}
        title={offer.node || c.name || offer.peer}
        tag={title}
        summary={offer.whoName || undefined}
        keys={
          <>
            <SecondKey disabled={!!busy} onClick={() => void answer(false)}>
              {t("ask.deny")}
            </SecondKey>
            <MainKey busy={busy === "allow"} disabled={!!busy} onClick={() => void answer(true)}>
              {t("confirm.allow")}
            </MainKey>
          </>
        }
        extra={
          <div className="flex flex-wrap items-center gap-1.5 pt-1">
            {kinds.map((k) => (
              <span key={k} className="g-tag inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs text-ink">
                <Logo agent={k} size={13} />
                {agentName(k)}
              </span>
            ))}
            {offer.all ? (
              <span className="g-tag rounded-full px-2.5 py-0.5 text-xs text-ink">{t("members.allGroups")}</span>
            ) : offer.groups?.length ? (
              <span className="g-tag rounded-full px-2.5 py-0.5 text-xs text-ink">{t("members.groupCount", { n: offer.groups.length })}</span>
            ) : null}
          </div>
        }
      />
    </CardFrame>
  );
}

/** A tier as the server names it (access.Tier), as the page writes it. */
const tierWord = (tier: string) =>
  tier === "master" ? t("access.owner") : tier === "admin_bash" || tier === "admin" ? t("access.admin") : tier === "user" || tier === "guilds" ? t("access.user") : t("access.none");

/** A login of a linked node asks to be bound to this one (docs/link.md "账号绑定"): the two faces,
 *  each its node and tier; a line for each machine whose tier changes; 拒绝, 确认. */
const nodeOf = (id: string) => id.slice(0, id.indexOf("/"));

function BindNeedCard({ c }: { c: Need }) {
  const api = useApi();
  const b = c.bind;
  const [busy, setBusy] = useState<"allow" | "deny" | null>(null);
  const [leaving, setLeaving] = useState(false);
  const gits = useQuery({ ...bindGitHubsQ(b?.there ?? ""), enabled: !!b });
  const [git, setGit] = useState("");
  if (!b) return null;
  const differ = githubsDiffer(gits.data);
  const answer = async (allow: boolean) => {
    setBusy(allow ? "allow" : "deny");
    try {
      const r = await api.answerConfirm(c.id, allow, allow && differ ? { githubNode: git } : undefined);
      setLeaving(true);
      if (r.state === "failed") toast(t("err.confirm"), { error: true, description: r.error });
      else toast(allow ? t("toast.allowed") : t("toast.denied"));
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: nameError(e) });
    } finally {
      setBusy(null);
    }
  };
  const title = t("bind.title", { node: b.node, name: b.name });
  const side = (name: string, line: string, id: string, avatar?: string) => (
    <div className="flex min-w-0 flex-col items-center gap-1 py-1 text-center">
      <Avatar src={avatar} name={name} size={40} pattern={id} />
      <span className="max-w-full truncate text-sm font-medium">{name}</span>
      <span className="max-w-full truncate text-xs text-ink-3">{line}</span>
    </div>
  );
  return (
    <CardFrame label={title} leaving={leaving}>
      <CardHead
        icon={<ConfirmIcon c={c} size={16} />}
        title={title}
        keys={
          <>
            <SecondKey disabled={!!busy} onClick={() => void answer(false)}>
              {t("ask.deny")}
            </SecondKey>
            <MainKey busy={busy === "allow"} disabled={!!busy || gits.isPending || (differ && !git)} onClick={() => void answer(true)}>
              {t("bind.confirm")}
            </MainKey>
          </>
        }
        extra={
          <>
            <div className="grid max-w-80 grid-cols-2 gap-1">
              {side(b.name, `${b.node} · ${tierWord(b.tier)}`, b.there, b.avatar)}
              {side(b.hereName, `${t("bind.here")} · ${tierWord(b.hereTier)}`, b.here, b.hereAvatar)}
            </div>
            <Unfold open={differ}>
              <div className="flex max-w-80 py-1">
                <GitHubChoice flip gits={gits.data} here={nodeOf(b.here)} there={nodeOf(b.there)} value={git} onChange={setGit} />
              </div>
            </Unfold>
            {b.changes.map((x, i) => (
              <p key={i} className="m-0 text-xs text-ink-2">
                {t("bind.at", { node: x.node, who: x.who })} <span className="font-medium text-ink">{tierWord(x.from)}</span> → <span className="font-medium text-ink">{tierWord(x.to)}</span>
              </p>
            ))}
          </>
        }
      />
    </CardFrame>
  );
}

/** An agent's ir invite (docs/access.md "成员"): the one allowing it says what the login it makes gets,
 *  as New invite does, with the channel the agent was called in (Need.channels). The link goes to
 *  this page alone, where it was allowed. */
function InviteNeedCard({ c, at: here }: { c: Need; at: string }) {
  const api = useApi();
  const { who, facts } = useAsked(c);
  const groups = useShownGroups();
  const [row, setRow] = useState<Row>(inviteRow);
  const [channels, setChannels] = useState<string[]>(() => c.channels ?? []);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState<"allow" | "deny" | null>(null);
  const [leaving, setLeaving] = useState(false);
  const answer = async (allow: boolean) => {
    setBusy(allow ? "allow" : "deny");
    try {
      const r = await api.answerConfirm(c.id, allow, allow ? { ...grantOfRow(row), channels: row.all ? [] : channels } : undefined);
      if (allow) keepInviteRow(row);
      setLeaving(true);
      if (r.invite) showSecret({ invite: r.invite, at: here });
      else if (r.state === "failed") toast(t("err.confirm"), { error: true, description: r.error });
      else toast(allow ? t("toast.allowed") : t("toast.denied"));
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: nameError(e) });
    } finally {
      setBusy(null);
    }
  };
  return (
    <CardFrame label={confirmTitle(c)} leaving={leaving}>
      <CardHead
        icon={<Link2 size={16} />}
        title={confirmTitle(c)}
        tag={c.name}
        summary={t("confirm.asked", { who })}
        open={open}
        setOpen={setOpen}
        keys={
          <>
            <SecondKey disabled={!!busy} onClick={() => void answer(false)}>
              {t("ask.deny")}
            </SecondKey>
            <MainKey busy={busy === "allow"} disabled={!!busy} onClick={() => void answer(true)}>
              {t("confirm.allow")}
            </MainKey>
          </>
        }
        extra={
          <div className="flex flex-col">
            <Rights kind="person" row={row} put={(p) => setRow((was) => ({ ...was, ...p }))} kinds={AGENTS} groups={groups} groupIds={groups.map((g) => g.id)} />
            <Unfold open={!row.all} bleed>
              <ChannelPicker picked={channels} set={setChannels} />
            </Unfold>
          </div>
        }
      />
      {open && (
        <CardDetails>
          <Facts rows={facts} />
          <p className="m-0 text-xs break-words text-ink-3">{t("confirm.inviteHint")}</p>
        </CardDetails>
      )}
    </CardFrame>
  );
}

/** Who asked, and the card's time: the asking session's title (or the terminal), and until when. */
function useAsked(c: Need) {
  const lang = useLang();
  const list = useList();
  const from = rowIn(list, c.session);
  const who = from ? titleOf(from) : c.asker;
  const until = new Date(c.expiresAt).toLocaleTimeString(lang === "zh" ? "zh-CN" : "en", { hour: "2-digit", minute: "2-digit" });
  const facts: [string, ReactNode][] = [
    [t("confirm.asker"), c.asker],
    ...(from ? ([[t("confirm.session"), <button type="button" onClick={() => openChat(from.id)} className="text-left text-ink underline decoration-ink-4 underline-offset-2">{titleOf(from)}</button>]] as [string, ReactNode][]) : []),
    [t("confirm.until"), until],
  ];
  return { who, facts };
}

/** An agent's ir secret set: the value is typed here, goes to the daemon, and is never shown again;
 *  the agent learns only that it is stored. Enter stores it. */
function SecretSetCard({ c }: { c: Need }) {
  const api = useApi();
  const qc = useQueryClient();
  const { facts } = useAsked(c);
  const [value, setValue] = useState("");
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState<"allow" | "deny" | null>(null);
  const [leaving, setLeaving] = useState(false);
  const box = useRef<HTMLInputElement>(null);
  const answer = async (allow: boolean) => {
    if (allow && !value) return box.current?.focus();
    setBusy(allow ? "allow" : "deny");
    try {
      const r = await api.answerConfirm(c.id, allow, allow ? { value } : undefined);
      setValue("");
      setLeaving(true);
      if (r.state === "failed") toast(t("err.confirm"), { error: true, description: r.error });
      else if (allow) {
        void qc.invalidateQueries({ queryKey: secretsQ.queryKey });
        toast(t("secrets.stored", { name: c.name ?? "" }));
      } else toast(t("toast.denied"));
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: nameError(e) });
    } finally {
      setBusy(null);
    }
  };
  return (
    <CardFrame label={confirmTitle(c)} leaving={leaving}>
      <CardHead
        icon={<LockKeyhole size={16} />}
        title={c.replace ? t("secrets.replaceTitle") : confirmTitle(c)}
        tag={c.name}
        // What it is for, alone: who asked is in the details (the user, 2026-11-06).
        summary={c.note}
        open={open}
        setOpen={setOpen}
        keys={
          <>
            <SecondKey disabled={!!busy} onClick={() => void answer(false)}>
              {t("ask.deny")}
            </SecondKey>
            <MainKey busy={busy === "allow"} disabled={!!busy || !value} onClick={() => void answer(true)}>
              {t("secrets.store")}
            </MainKey>
          </>
        }
      />
      <form
        className="mt-2.5 pl-6.5"
        onSubmit={(e) => {
          e.preventDefault();
          void answer(true);
        }}
      >
        <input
          ref={box}
          type="password"
          value={value}
          onChange={(e) => setValue(e.target.value)}
          autoComplete="new-password"
          spellCheck={false}
          name={`secret-${c.name}`}
          placeholder={t("secrets.valueOf", { name: c.name ?? "" })}
          aria-label={t("secrets.valueOf", { name: c.name ?? "" })}
          className="h-9 w-full rounded-md g-field px-2.5 font-mono text-sm outline-none placeholder:font-sans placeholder:text-ink-3 pointer-coarse:h-11"
        />
      </form>
      {open && (
        <CardDetails>
          <Facts rows={facts} />
          <p className="m-0 text-xs text-ink-3">{t("secrets.setHint")}</p>
        </CardDetails>
      )}
    </CardFrame>
  );
}

/** A computer turned down an agent's request (docs/exec.md "放开"): command lines off there, or a
 *  folder it does not serve. 放开 asks the computer, which asks the person at its terminal (y); the
 *  card waits for that answer, saying where it is given. */
/** An agent asks that this computer join another Iridium as a computer there, or leave it
 *  (POST, DELETE /v1/internal/joined): that Iridium's host, who asked. Allowed, the join pairs
 *  there by a card of its own (管理 › Iridium › 已接入 says its code). */
function JoinedNeedCard({ c }: { c: Need }) {
  const api = useApi();
  const { who, facts } = useAsked(c);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState<"allow" | "deny" | null>(null);
  const [leaving, setLeaving] = useState(false);
  const answer = async (allow: boolean) => {
    setBusy(allow ? "allow" : "deny");
    try {
      const r = await api.answerConfirm(c.id, allow);
      setLeaving(true);
      if (r.state === "failed") toast(t("err.confirm"), { error: true, description: r.error });
      else toast(allow ? t("toast.allowed") : t("toast.denied"));
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: nameError(e) });
    } finally {
      setBusy(null);
    }
  };
  return (
    <CardFrame label={confirmTitle(c)} leaving={leaving}>
      <CardHead
        icon={<ConfirmIcon c={c} size={16} />}
        title={confirmTitle(c)}
        tag={confirmName(c)}
        summary={t("confirm.asked", { who })}
        open={open}
        setOpen={setOpen}
        keys={
          <>
            <SecondKey disabled={!!busy} onClick={() => void answer(false)}>
              {t("ask.deny")}
            </SecondKey>
            <MainKey busy={busy === "allow"} disabled={!!busy} onClick={() => void answer(true)}>
              {t("confirm.allow")}
            </MainKey>
          </>
        }
      />
      {open && (
        <CardDetails>
          <Facts rows={[[t("manage.endpoint"), <span className="font-mono text-xs break-all">{c.name}</span>], ...facts]} />
        </CardDetails>
      )}
    </CardFrame>
  );
}

function ComputerGrantCard({ c }: { c: Need }) {
  const api = useApi();
  const { who, facts } = useAsked(c);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState<"allow" | "deny" | null>(null);
  const [leaving, setLeaving] = useState(false);
  const [self, setSelf] = useState<SelfComputerInfo | null>(null);
  const [always, setAlways] = useState(false);
  const name = c.name ?? "";
  useEffect(() => {
    let alive = true;
    void selfComputer().then((info) => {
      if (alive) setSelf(info);
    });
    return () => {
      alive = false;
    };
  }, []);
  const isSelf = !!self && !!name && self.name === name;
  const answer = async (allow: boolean) => {
    setBusy(allow ? "allow" : "deny");
    try {
      if (allow && isSelf) {
        await preapproveGrant({
          shell: !!c.shell,
          path: c.path || undefined,
          always: always && !self?.alwaysAllow,
        });
      }
      const r = await api.answerConfirm(c.id, allow);
      setLeaving(true);
      if (r.state === "failed") toast(t("err.confirm"), { error: true, description: r.error });
      else if (!allow) toast(t("toast.denied"));
      else if (r.state === "allowed") toast(t("grant.done"));
      else toast(t("grant.declined", { name }), { error: true });
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: nameError(e) });
    } finally {
      setBusy(null);
    }
  };
  const waiting = busy === "allow";
  return (
    <CardFrame label={confirmTitle(c)} leaving={leaving}>
      <CardHead
        icon={<ConfirmIcon c={c} size={16} />}
        title={confirmTitle(c)}
        summary={waiting ? (isSelf ? t("grant.allowing") : t("grant.waiting", { name })) : c.shell ? t("confirm.asked", { who }) : c.path}
        mono={!waiting && !c.shell}
        open={open}
        setOpen={setOpen}
        keys={
          <>
            <SecondKey disabled={!!busy} onClick={() => void answer(false)}>
              {t("ask.deny")}
            </SecondKey>
            <MainKey busy={waiting} disabled={!!busy} onClick={() => void answer(true)}>
              {t("grant.allow")}
            </MainKey>
          </>
        }
        extra={
          isSelf && !self?.alwaysAllow ? (
            <div className="flex min-h-8 items-center gap-2">
              <span className="min-w-0 flex-1 truncate text-sm text-ink-2">
                {t("grant.alwaysAllow")}
              </span>
              <Switch label={t("grant.alwaysAllow")} on={always} onChange={setAlways} />
            </div>
          ) : undefined
        }
      />
      {open && (
        <CardDetails>
          <Facts rows={[[t("grant.computer"), name], ...(c.path ? ([[t("grant.folder"), <span className="font-mono text-xs break-all">{c.path}</span>]] as [string, ReactNode][]) : []), ...facts]} />
          <p className="m-0 text-xs text-ink-3">{isSelf ? t("grant.hintLocal") : t("grant.hint")}</p>
        </CardDetails>
      )}
    </CardFrame>
  );
}

/** ir run in a session whose opener is gone (or of a secret confirmed every time): allow it once,
 *  for the rest of the session, or not. */
function SecretUseCard({ c }: { c: Need }) {
  const api = useApi();
  const { who, facts } = useAsked(c);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState<"allow" | "session" | "deny" | null>(null);
  const [leaving, setLeaving] = useState(false);
  const answer = async (allow: boolean, forSession = false) => {
    setBusy(!allow ? "deny" : forSession ? "session" : "allow");
    try {
      const r = await api.answerConfirm(c.id, allow, forSession ? { forSession } : undefined);
      setLeaving(true);
      if (r.state === "failed") toast(t("err.confirm"), { error: true, description: r.error });
      else toast(allow ? t("toast.allowed") : t("toast.denied"));
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: nameError(e) });
    } finally {
      setBusy(null);
    }
  };
  const names = confirmName(c);
  return (
    <CardFrame label={confirmTitle(c)} leaving={leaving}>
      <CardHead
        icon={<TerminalIcon size={16} />}
        title={confirmTitle(c)}
        tag={names}
        mono
        summary={c.command || t("confirm.asked", { who })}
        open={open}
        setOpen={setOpen}
        keys={
          <>
            <SecondKey disabled={!!busy} onClick={() => void answer(false)}>
              {t("ask.deny")}
            </SecondKey>
            {!c.always && (
              <SecondKey disabled={!!busy} onClick={() => void answer(true, true)}>
                {t("secrets.forSession")}
              </SecondKey>
            )}
            <MainKey busy={busy === "allow"} disabled={!!busy} onClick={() => void answer(true)}>
              {t("secrets.allowOnce")}
            </MainKey>
          </>
        }
      />
      {open && (
        <CardDetails>
          <Facts rows={[[t("secrets.names"), names], ...(c.command ? ([[t("secrets.command"), <code className="font-mono text-xs">{c.command}</code>]] as [string, ReactNode][]) : []), ...facts]} />
          <p className="m-0 text-xs text-ink-3">{c.always ? t("secrets.alwaysHint") : t("secrets.useHint")}</p>
        </CardDetails>
      )}
    </CardFrame>
  );
}

/** An agent's new Bot, or a Bot's new TOKEN (kumo, 2026-12-02): allowed, the TOKEN is stored
 *  as the credential it names, never shown to the agent. */
function AppTokenCard({ c }: { c: Need }) {
  const api = useApi();
  const { who, facts } = useAsked(c);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState<"allow" | "deny" | null>(null);
  const [leaving, setLeaving] = useState(false);
  const answer = async (allow: boolean) => {
    setBusy(allow ? "allow" : "deny");
    try {
      const r = await api.answerConfirm(c.id, allow);
      setLeaving(true);
      if (r.state === "failed") toast(t("err.confirm"), { error: true, description: r.error });
      else toast(allow ? t("toast.allowed") : t("toast.denied"));
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: nameError(e) });
    } finally {
      setBusy(null);
    }
  };
  const names = confirmName(c);
  return (
    <CardFrame label={confirmTitle(c)} leaving={leaving}>
      <CardHead
        icon={<ConfirmIcon c={c} size={16} />}
        title={confirmTitle(c)}
        tag={names}
        mono
        summary={t("confirm.asked", { who })}
        open={open}
        setOpen={setOpen}
        keys={
          <>
            <SecondKey disabled={!!busy} onClick={() => void answer(false)}>
              {t("ask.deny")}
            </SecondKey>
            <MainKey busy={busy === "allow"} disabled={!!busy} onClick={() => void answer(true)}>
              {t("confirm.allow")}
            </MainKey>
          </>
        }
      />
      {open && (
        <CardDetails>
          <Facts rows={[[t("need.appSecret"), names], ...facts]} />
        </CardDetails>
      )}
    </CardFrame>
  );
}

/** The Bots no program has connected to yet, the newest first. */
const useFreeBots = () => (useApps().data?.apps ?? []).filter((a) => a.type === TypeBot && !(a.hasToken && a.lastSeenAt)).sort((a, b) => (b.createdAt ?? 0) - (a.createdAt ?? 0) || a.id.localeCompare(b.id));

/** 接到's last row: no Bot's ID. */
const NEW_BOT = "+";

/** The channel a program asked for by ref (its ID, its start or its title), if ref names one. */
function askedChannel(list: Session[], ref?: string): string[] {
  if (!ref) return [];
  const named = list.filter((s) => s.id === ref || titleOf(s).toLowerCase() === ref.toLowerCase());
  const hits = named.length ? named : ref.length < 4 ? [] : list.filter((s) => s.id.startsWith(ref));
  return hits.length === 1 ? [hits[0]!.id] : [];
}

function BotName({ b }: { b: App }) {
  return (
    <span className="flex min-w-0 items-center gap-1.5">
      <Avatar src={b.avatar} name={b.name} size={18} type="bot" />
      <span className="truncate">{b.name}</span>
    </span>
  );
}

const systems: Record<string, string> = { windows: "Windows", darwin: "macOS", linux: "Linux", android: "Android" };

/** Whether command lines would run at a machine that asks to join, as it says (docs/exec.md "握手"):
 *  none, or a person's on the page and agents' (ir sh). */
const shellOf = (c: Need) => (c.pair?.shell ? "agents" : "none");

/** The machine a pairing card is for: its system and commands, e.g. "Windows · 可执行命令". */
export const machineLine = (c: Need) =>
  [
    systems[c.pair?.os ?? ""],
    t(`confirm.shell.${shellOf(c)}`),
  ]
    .filter(Boolean)
    .join(" · ");

/** Who asks to connect (草稿二「接入」): allowed when its code matches the one shown there; the TOKEN
 *  goes to it, never to this page. A computer or another Iridium by the name it asked by; a program
 *  as the Bot picked here (接到), one no program has connected to yet or a new one named here (kumo,
 *  2026-12-24), in the channels picked. */
function PairCard({ c }: { c: Need }) {
  const api = useApi();
  const computer = !!c.pair?.os;
  const { facts } = useAsked(c);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState<"allow" | "deny" | null>(null);
  const [leaving, setLeaving] = useState(false);
  // Another Iridium asks for a Link, or to use this one over a Link confirmed already.
  const incoming = c.kind === "link_confirm";
  const link = incoming || !!c.returnLink;
  const uses = !!c.returnLink || !!c.returnScope;
  const own = useOwnName();
  const [member, setMember] = useState(false);
  const m = c.pair;
  const program = !link && !computer && m?.type !== NODE_TYPE;
  const free = useFreeBots();
  // As it asked till picked otherwise: the free Bot of that name, else a new one by it.
  const [picked, setPicked] = useState("");
  const [name, setName] = useState(c.name ?? "");
  const bot = free.find((b) => (picked ? b.id === picked : !m?.make && b.name.toLowerCase() === c.name?.toLowerCase()));
  const list = useList();
  const [into, setInto] = useState<string[] | null>(null);
  const channels = into ?? askedChannel((list ?? []).filter((s) => s.grantable), m?.channel);
  const answer = async (allow: boolean) => {
    setBusy(allow ? "allow" : "deny");
    try {
      const r = await api.answerConfirm(c.id, allow, !allow ? undefined : program ? { ...(bot ? { bot: bot.id } : { make: name.trim() }), channels } : uses && member ? { member } : undefined);
      setLeaving(true);
      if (r.state === "failed") toast(t("err.confirm"), { error: true, description: r.error });
      else toast(allow ? t("confirm.pairDone", { name: r.name ?? c.name ?? "" }) : t("toast.denied"));
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: nameError(e) });
    } finally {
      setBusy(null);
    }
  };
  return (
    <CardFrame label={confirmTitle(c)} leaving={leaving}>
      <CardHead
        icon={<ConfirmIcon c={c} size={16} />}
        title={confirmTitle(c)}
        tag={link ? linkAsks(c.returnLink ? { only: true } : c.returnScope, c.name ?? "", own) : computer ? machineLine(c) : undefined}
        summary={
          link ? (
            m?.login?.name ? (
              <>
                <span>{m.login.name}</span>{" "}
                <span className="font-mono text-[11.5px] text-ink-4">{m.login.id}</span>
              </>
            ) : (
              c.returnWho || c.asker
            )
          ) : (
            t("confirm.pairCode", { code: c.code ?? "" })
          )
        }
        open={open}
        setOpen={setOpen}
        keys={
          <>
            <SecondKey disabled={!!busy} onClick={() => void answer(false)}>
              {t("ask.deny")}
            </SecondKey>
            <MainKey busy={busy === "allow"} disabled={!!busy || (program && !bot && !name.trim())} onClick={() => void answer(true)}>
              {t(link ? "link.accept" : "confirm.allow")}
            </MainKey>
          </>
        }
        extra={
          <>
            {program && (
              <>
                <div className="flex h-9 items-center gap-2 px-2.5 text-sm pointer-coarse:h-11">
                  <span className="shrink-0">{t(free.length ? "confirm.toBot" : "bot.newTitle")}</span>
                  {free.length > 0 && (
                    <Choose
                      value={bot?.id ?? NEW_BOT}
                      label={t("confirm.toBot")}
                      align="start"
                      disabled={!!busy}
                      onChange={setPicked}
                      options={[...free.map((b) => ({ value: b.id, label: <BotName b={b} /> })), { value: NEW_BOT, label: t("bot.newTitle") }]}
                    />
                  )}
                  {!bot && (
                    <form
                      className="flex min-w-0 flex-1"
                      onSubmit={(e) => {
                        e.preventDefault();
                        if (name.trim() && !busy) void answer(true);
                      }}
                    >
                      <input
                        value={name}
                        maxLength={32}
                        placeholder={t("term.name")}
                        aria-label={t("term.name")}
                        disabled={!!busy}
                        onChange={(e) => setName(e.target.value)}
                        className="no-ring g-field h-8 w-full min-w-0 rounded-md px-2.5 text-sm placeholder:text-ink-3 pointer-coarse:h-10"
                      />
                    </form>
                  )}
                </div>
                <ChannelPicker label={t("confirm.intoChannels")} picked={channels} set={setInto} />
              </>
            )}
            {uses && (
              <div className="-mx-2.5 mt-2 pt-2 shadow-[inset_0_1px_0_var(--edge)]">
                <MemberGrant name={m?.login?.name || c.returnWho || c.asker} on={member} onChange={setMember} />
              </div>
            )}
          </>
        }
      />
      {open && (
        <CardDetails>
          <Facts
            rows={[
              ...(computer ? ([[t("confirm.system"), [systems[m?.os ?? ""], m?.arch].filter(Boolean).join(" ") || "—"]] as [string, ReactNode][]) : []),
              ...(computer ? ([[t("confirm.commands"), t(`confirm.commands.${shellOf(c)}`)]] as [string, ReactNode][]) : []),
              ...(m?.program ? ([[t("confirm.program"), m.program]] as [string, ReactNode][]) : []),
              ...(m?.channel ? ([[t("confirm.askedChannel"), m.channel]] as [string, ReactNode][]) : []),
              ...facts.slice(-1),
            ]}
          />
          <p className="m-0 text-xs text-ink-3">{link ? m?.back : computer ? t("confirm.pairHint") : t("confirm.pairBotHint")}</p>
        </CardDetails>
      )}
    </CardFrame>
  );
}

/** A session's ask in the needs list (docs/api.md "需要"): one choice answers it here, through its
 *  card as the session's own panel does, when its keys fit a row (two, short); one of more choices
 *  (several questions, many or long options) opens the session. */
function AskNeedCard({ c }: { c: Need }) {
  const api = useApi();
  const list = useList();
  const who = useWhoName(c.origin);
  const card = c.card;
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);
  const [leaving, setLeaving] = useState(false);
  const from = rowIn(list, c.session);
  const fits = !!card && card.options.length <= 2 && card.options.every((o) => [...o.text].length <= 8);
  const simple = !!card && fits && (card.kind !== "question" || (card.summary.length <= 1 && !card.multi?.length));
  const answer = async (option: string) => {
    if (!card || !c.session) return;
    setBusy(option);
    try {
      await api.answer(c.session, { card: card.id, option });
      setLeaving(true);
    } catch (e) {
      toast(t("err.answer"), { error: true, description: errText(e) });
    } finally {
      setBusy(null);
    }
  };
  const go = () => c.session && openChat(c.session);
  return (
    <CardFrame label={confirmTitle(c)} leaving={leaving}>
      <CardHead
        icon={<ShieldQuestion size={16} />}
        title={confirmTitle(c)}
        tag={from ? titleOf(from) : c.name}
        summary={card?.summary[0] ?? card?.title}
        open={open}
        setOpen={setOpen}
        keys={
          simple && card ? (
            card.options.map((o) =>
              o.primary ? (
                <MainKey key={o.id} busy={busy === o.id} disabled={!!busy} onClick={() => void answer(o.id)}>
                  {o.text}
                </MainKey>
              ) : (
                <SecondKey key={o.id} disabled={!!busy} onClick={() => void answer(o.id)}>
                  {o.text}
                </SecondKey>
              ),
            )
          ) : (
            <MainKey onClick={go}>{t("need.openSession")}</MainKey>
          )
        }
      />
      {open && (
        <CardDetails>
          <Facts
            rows={[
              ...(card ? ([[card.title, card.summary.join("\n")]] as [string, ReactNode][]) : []),
              ...(who ? ([[t("need.origin"), who]] as [string, ReactNode][]) : []),
              [t("confirm.session"), <button type="button" onClick={go} className="text-left text-ink underline decoration-ink-4 underline-offset-2">{from ? titleOf(from) : c.name}</button>],
            ]}
          />
        </CardDetails>
      )}
    </CardFrame>
  );
}

/** The name of an app or login by its ID, as the list of who is there has it. */
function useWhoName(id?: string) {
  const who = useWhoList();
  if (!id) return undefined;
  return who.find((w) => w.id === id)?.name ?? id;
}

type HeldConnect = {
  need: Need;
  at: string;
  done: boolean;
  leaving: boolean;
  name?: string;
};

const heldConnects = new Map<string, HeldConnect>();
const heldTimers = new Map<string, number[]>();
const heldSubs = new Set<() => void>();
let heldTick = 0;

function bumpHeld() {
  if (typeof window === "undefined") return;
  heldTick++;
  for (const fn of heldSubs) fn();
}

function clearHeldTimers(id: string) {
  const ts = heldTimers.get(id);
  if (ts) {
    for (const id2 of ts) clearTimeout(id2);
    heldTimers.delete(id);
  }
}

function holdConnectNeed(need: Need, at: string) {
  const prev = heldConnects.get(need.id);
  if (prev?.done && prev.at === at) return;
  clearHeldTimers(need.id);
  heldConnects.set(need.id, { need, at, done: false, leaving: false, name: prev?.at === at ? prev.name : undefined });
  bumpHeld();
}

function dropHeldConnect(id: string, at?: string) {
  const cur = heldConnects.get(id);
  if (!cur) return;
  if (at !== undefined && cur.at !== at) return;
  clearHeldTimers(id);
  heldConnects.delete(id);
  bumpHeld();
}

function markConnectDone(need: Need, at: string, name?: string) {
  const prev = heldConnects.get(need.id);
  if (prev?.done && prev.at === at) return;
  clearHeldTimers(need.id);
  heldConnects.set(need.id, { need, at, done: true, leaving: false, name: name || prev?.name });
  bumpHeld();
  const t1 = window.setTimeout(() => {
    const cur = heldConnects.get(need.id);
    if (!cur || cur.at !== at) return;
    heldConnects.set(need.id, { ...cur, leaving: true });
    bumpHeld();
  }, 620);
  const t2 = window.setTimeout(() => {
    const cur = heldConnects.get(need.id);
    if (!cur || cur.at !== at) return;
    clearHeldTimers(need.id);
    if (heldConnects.delete(need.id)) bumpHeld();
  }, 780);
  heldTimers.set(need.id, [t1, t2]);
}

/** Keeps an authorized computer_connect card mounted briefly in the exact surface (at) where it was
 *  acted on when needs removes it, so the connected animation finishes there without leaking elsewhere. */
export function useHeldConfirms(confirms: Need[], at: string): Need[] {
  useSyncExternalStore(
    (fn) => (heldSubs.add(fn), () => void heldSubs.delete(fn)),
    () => heldTick,
    () => 0,
  );
  if (!at || heldConnects.size === 0) return confirms;
  const liveIds = new Set(confirms.map((c) => c.id));
  const out = [...confirms];
  for (const [id, entry] of heldConnects) {
    if (entry.at === at && !liveIds.has(id)) out.push(entry.need);
  }
  return out;
}

const isWindowsPath = (p?: string) => !!p && (/^[A-Za-z]:[\\/]/.test(p) || p.startsWith("\\\\"));
const isUnixPath = (p?: string) => !!p && p.startsWith("/") && !p.startsWith("//");

function pathMatchesOS(path?: string, os?: string): boolean {
  if (!path || !os) return true;
  if (isWindowsPath(path)) return os === "windows";
  if (isUnixPath(path)) return os === "darwin" || os === "linux";
  return true;
}

function defaultJoinOS(path?: string): JoinOS {
  if (isWindowsPath(path)) return "win";
  if (isUnixPath(path)) return "unix";
  if (typeof navigator !== "undefined" && /Windows/i.test(navigator.userAgent)) return "win";
  return "unix";
}

const DOT_DELAY_CLASSES = ["", "g-link-dot-2", "g-link-dot-3"] as const;

function ComputerConnectCard({ c, at, live = true }: { c: Need; at: string; live?: boolean }) {
  const api = useApi();
  const qc = useQueryClient();
  const ask = c.computerConnect;
  const app = useApp();
  const me = useMe().data;
  const allApps = useApps().data?.apps ?? [];
  const list = useList();
  const from = rowIn(list, c.session);

  const held = useSyncExternalStore(
    (fn) => (heldSubs.add(fn), () => void heldSubs.delete(fn)),
    () => {
      const cur = heldConnects.get(c.id);
      return cur?.at === at ? cur : undefined;
    },
    () => undefined,
  );

  const hasOrigin = !!ask?.origin && !!ask.originName;
  const [shareOrigin, setShareOrigin] = useState(true);
  const [busy, setBusy] = useState<"allow" | "deny" | "script" | null>(null);
  const [leaving, setLeaving] = useState(false);
  const [phase, setPhase] = useState<"idle" | "connecting" | "connected">("idle");
  const [connectedName, setConnectedName] = useState("");
  const [scriptOpen, setScriptOpen] = useState(false);
  const [scriptCode, setScriptCode] = useState("");
  const [scriptOS, setScriptOS] = useState<JoinOS>(() => defaultJoinOS(ask?.path));
  const [pickedID, setPickedID] = useState("");
  const abortRef = useRef<AbortController | null>(null);
  const doneRef = useRef(false);

  useEffect(() => {
    return () => {
      abortRef.current?.abort();
      dropHeldConnect(c.id, at);
    };
  }, [c.id, at]);

  useEffect(() => {
    if (held?.done && phase !== "connected") {
      setPhase("connected");
      if (held.name) setConnectedName(held.name);
    }
  }, [held?.done, held?.name, phase]);

  const inDesktop = inApp() && app?.os !== "android";
  const peer = app?.servers.find((s) => s.current);
  const desktopOS = app?.os;
  const desktopName = peer?.computer || app?.name || app?.hostName || t("computerConnect.thisComputer");
  const desktopCanHandle = inDesktop && pathMatchesOS(ask?.path, desktopOS);

  const ownedComputers = allApps.filter(
    (a): a is App =>
      a.type === TypeComputer &&
      !!me?.login &&
      a.owner?.id === me.login,
  );
  const ownedOnline = ownedComputers.filter(
    (a) => a.online && pathMatchesOS(ask?.path, a.computer?.os),
  );
  const selfPaired = desktopCanHandle
    ? ownedComputers.find((a) => a.name.toLowerCase() === desktopName.toLowerCase())
    : undefined;
  const selfOnline = selfPaired?.online ? selfPaired : undefined;
  const pickedOnline = ownedOnline.find((a) => a.id === pickedID) ?? selfOnline ?? ownedOnline[0];

  const finishConnected = (compName: string) => {
    const existing = heldConnects.get(c.id);
    if (doneRef.current || (existing?.done && existing.at === at)) return;
    doneRef.current = true;
    abortRef.current?.abort();
    const label = compName || desktopName || t("computerConnect.thisComputer");
    setConnectedName(label);
    setPhase("connected");
    setBusy(null);
    markConnectDone(c, at, label);
    if (ask) toast(t("computerConnect.done", { name: label, server: ask.server }));
    void qc.invalidateQueries({ queryKey: ["apps"] });
  };

  // When the live needs stream removes this request before waitNeed's long-poll resolves, check its
  // final state once so we either run the connected animation or drop a denied/expired hold promptly.
  useEffect(() => {
    if (live || !held || held.done) return;
    let cancelled = false;
    const fallbackName =
      desktopCanHandle && !scriptOpen
        ? desktopName
        : pickedOnline && !scriptOpen
          ? pickedOnline.name
          : t("computerConnect.ownedComputer", { name: ask?.targetName ?? "" });
    const safety = window.setTimeout(() => {
      const cur = heldConnects.get(c.id);
      if (!cancelled && cur?.at === at && !cur.done) {
        dropHeldConnect(c.id, at);
      }
    }, 1800);
    void api
      .waitNeed(c.id, 0)
      .then((st) => {
        if (cancelled) return;
        if (st.state === "allowed") {
          finishConnected(st.name || fallbackName);
        } else if (st.state !== "pending") {
          dropHeldConnect(c.id, at);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
      window.clearTimeout(safety);
    };
  }, [live, Boolean(held), Boolean(held?.done), c.id, at]);

  if (!ask) return null;

  const watchNeedUntilDone = async (fallbackName: string) => {
    abortRef.current?.abort();
    const ac = new AbortController();
    abortRef.current = ac;
    const deadline = Date.now() + 9 * 60_000;
    while (!ac.signal.aborted && Date.now() < deadline) {
      try {
        const st = await api.waitNeed(c.id, 25, ac.signal);
        if (ac.signal.aborted) return;
        if (st.state === "allowed") {
          finishConnected(st.name || fallbackName);
          return;
        }
        if (st.state === "denied" || st.state === "failed") {
          dropHeldConnect(c.id, at);
          setPhase("idle");
          setBusy(null);
          return;
        }
      } catch {
        if (ac.signal.aborted) return;
        await new Promise((r) => window.setTimeout(r, 1200));
      }
    }
  };

  const onDeny = async () => {
    abortRef.current?.abort();
    dropHeldConnect(c.id, at);
    setBusy("deny");
    try {
      await api.answerConfirm(c.id, false);
      setLeaving(true);
      toast(t("toast.denied"));
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: nameError(e) || errText(e) });
    } finally {
      setBusy(null);
    }
  };

  const openOtherScript = async () => {
    if (scriptOpen) {
      abortRef.current?.abort();
      dropHeldConnect(c.id, at);
      setScriptOpen(false);
      setPhase("idle");
      return;
    }
    setBusy("script");
    holdConnectNeed(c, at);
    try {
      const { code } = await api.joinCode({ need: c.id, shareOrigin: hasOrigin && shareOrigin });
      setScriptCode(code);
      setScriptOpen(true);
      setPhase("connecting");
      setBusy(null);
      void watchNeedUntilDone(t("computerConnect.ownedComputer", { name: ask.targetName }));
    } catch (e) {
      dropHeldConnect(c.id, at);
      setPhase("idle");
      setBusy(null);
      toast(t("err.confirm"), { error: true, description: nameError(e) || errText(e) });
    }
  };

  const onAuthorize = async () => {
    // 1. Desktop App one-click authorization for this computer.
    if (desktopCanHandle && !scriptOpen) {
      setBusy("allow");
      setPhase("connecting");
      holdConnectNeed(c, at);
      try {
        const wantShare = hasOrigin && shareOrigin;
        const { code } = await api.joinCode({
          need: c.id,
          computer: selfPaired?.id,
          shareOrigin: wantShare,
        });
        const auth = await authorizeComputer({
          code,
          shell: ask.shell,
          path: ask.path || undefined,
        });
        if (auth.canceled) {
          dropHeldConnect(c.id, at);
          setPhase("idle");
          setBusy(null);
          return;
        }
        if (!auth.ok) {
          throw new Error(auth.error || t("err.action"));
        }
        if (peer?.joined && selfOnline) {
          await preapproveGrant({
            shell: ask.shell,
            path: ask.path || undefined,
            all: !ask.path,
          });
          const r = await api.answerConfirm(c.id, true, {
            computer: selfOnline.id,
            shareOrigin: wantShare,
          });
          if (r.state === "allowed") {
            finishConnected(r.name || auth.name || selfOnline.name);
            return;
          }
        }
        void watchNeedUntilDone(auth.name || desktopName);
      } catch (e) {
        dropHeldConnect(c.id, at);
        setPhase("idle");
        setBusy(null);
        toast(t("err.confirm"), { error: true, description: nameError(e) || errText(e) });
      }
      return;
    }

    // 2. Already-connected personal computer owned by the user (browser or cross-OS desktop).
    if (pickedOnline && !scriptOpen) {
      setBusy("allow");
      setPhase("connecting");
      holdConnectNeed(c, at);
      try {
        const r = await api.answerConfirm(c.id, true, {
          computer: pickedOnline.id,
          shareOrigin: hasOrigin && shareOrigin,
        });
        if (r.state === "failed") {
          dropHeldConnect(c.id, at);
          setPhase("idle");
          setBusy(null);
          toast(t("err.confirm"), { error: true, description: r.error });
          return;
        }
        finishConnected(r.name || pickedOnline.name);
      } catch (e) {
        dropHeldConnect(c.id, at);
        setPhase("idle");
        setBusy(null);
        toast(t("err.confirm"), { error: true, description: nameError(e) || errText(e) });
      }
      return;
    }

    // 3. Browser / remote machine: mint one-time join code and unfold single-line command.
    await openOtherScript();
  };

  const activePhase = held?.done ? "connected" : phase;
  const isLeaving = leaving || !!held?.leaving;
  const shownComputer =
    connectedName ||
    (desktopCanHandle && !scriptOpen
      ? desktopName
      : pickedOnline && !scriptOpen
        ? pickedOnline.name
        : t("computerConnect.ownedComputer", { name: ask.targetName }));
  const shownOS =
    desktopCanHandle && !scriptOpen
      ? systems[desktopOS ?? ""]
      : pickedOnline && !scriptOpen
        ? systems[pickedOnline.computer?.os ?? ""]
        : isWindowsPath(ask.path)
          ? "Windows"
          : isUnixPath(ask.path)
            ? "macOS / Linux"
            : "";

  const mainLabel =
    activePhase === "connected"
      ? t("computerConnect.connected")
      : desktopCanHandle && !scriptOpen
        ? t("computerConnect.allowThis")
        : pickedOnline && !scriptOpen
          ? t("computerConnect.allowNamed", { name: pickedOnline.name })
          : t("computerConnect.allowScript");

  const scriptPathMatches =
    !ask.path ||
    (scriptOS === "win" ? isWindowsPath(ask.path) : isUnixPath(ask.path));
  const scriptRoots = ask.path && scriptPathMatches ? [ask.path] : undefined;
  const cmdLine = scriptCode
    ? connectLine(scriptOS, typeof location !== "undefined" ? location.origin : "", scriptCode, {
        shell: ask.shell,
        roots: scriptRoots,
      })
    : "";

  const requesterNode = from ? (
    <span>
      {c.asker}
      {" · "}
      <button type="button" onClick={() => openChat(from.id)} className="text-left text-ink underline decoration-ink-4 underline-offset-2">
        {titleOf(from)}
      </button>
    </span>
  ) : (
    c.asker
  );

  const manifestRows: [string, ReactNode][] = [
    [t("computerConnect.asker"), requesterNode],
    ...(ask.note ? ([[t("computerConnect.purpose"), <span className="text-ink">{ask.note}</span>]] as [string, ReactNode][]) : []),
    [t("computerConnect.target"), <span className="font-medium text-ink">{ask.server}</span>],
    [
      t("computerConnect.permissions"),
      <span className="text-ink">{t(ask.shell ? "computerConnect.permShell" : "computerConnect.permFiles")}</span>,
    ],
    [
      t("computerConnect.scope"),
      ask.path ? (
        <span>
          <code className="font-mono text-xs break-all text-ink">{ask.path}</code>
          {ask.shell && <span className="text-ink-3">{t("computerConnect.scopeShellNote")}</span>}
        </span>
      ) : (
        <span>{t("computerConnect.allFolders")}</span>
      ),
    ],
    [
      t("computerConnect.manage"),
      <span>{t(inDesktop ? "computerConnect.manageApp" : "computerConnect.manageWeb", { owner: ask.targetName })}</span>,
    ],
  ];

  const LaptopOrMonitor = desktopOS === "darwin" ? Laptop : Monitor;

  return (
    <CardFrame label={confirmTitle(c)} leaving={isLeaving}>
      <div className="flex flex-col gap-3 p-1" data-computer-connect="" data-phase={activePhase}>
        {/* Animated directional topology: Computer ── ● ● ● ▶ Server */}
        <div className="flex items-center justify-between gap-2 rounded-lg px-2.5 py-2 shadow-[inset_0_0_0_0.5px_var(--edge)]">
          <div className="flex min-w-0 items-center gap-2.5">
            <div className="relative flex size-9 shrink-0 items-center justify-center rounded-lg g-disc text-ink">
              <LaptopOrMonitor size={17} aria-hidden />
              <span
                aria-hidden
                className={cn(
                  " absolute -right-1 -bottom-1 flex size-4 items-center justify-center rounded-full bg-(--run) text-white transition-[transform,opacity] duration-(--dur-2) ease-(--ease-spring)",
                  activePhase === "connected" ? "scale-100 opacity-100" : "scale-50 opacity-0",
                )}
              >
                <Check size={10} strokeWidth={3} />
              </span>
            </div>
            <div className="flex min-w-0 flex-col">
              <span className="truncate text-sm font-semibold text-ink">{shownComputer}</span>
              <span className="truncate text-xs text-ink-3">
                {activePhase === "connected"
                  ? t("computerConnect.connected")
                  : activePhase === "connecting"
                    ? t(scriptOpen ? "computerConnect.waiting" : "computerConnect.connecting")
                    : shownOS || ask.targetName}
              </span>
            </div>
          </div>

          <div aria-hidden className="relative flex min-w-14 flex-1 items-center justify-center px-1">
            <div className="relative h-[1.5px] w-full max-w-28 overflow-hidden rounded-full bg-(--edge)">
              <div
                className={cn(
                  "h-full w-full origin-left rounded-full bg-(--run) transition-transform duration-(--dur-3) ease-(--ease-out)",
                  activePhase === "connected" ? "scale-x-100" : "scale-x-0",
                )}
              />
            </div>
            {activePhase !== "connected" && (
              <div className="pointer-events-none absolute inset-0 flex items-center justify-center overflow-hidden">
                {DOT_DELAY_CLASSES.map((delayCls, idx) => (
                  <span
                    key={idx}
                    className={cn(
                      "g-link-dot absolute size-1.5 rounded-full",
                      delayCls,
                      activePhase === "connecting" ? "bg-(--run)" : "bg-ink-3",
                    )}
                  />
                ))}
              </div>
            )}
            <ChevronRight
              size={14}
              className={cn(
                "-ml-1 shrink-0 transition-colors duration-(--dur-2)",
                activePhase === "idle" ? "text-ink-3" : "text-(--run)",
              )}
            />
          </div>

          <div className="flex min-w-0 items-center gap-2.5 text-right">
            <div className="flex min-w-0 flex-col items-end">
              <span className="truncate text-sm font-semibold text-ink">{ask.server}</span>
              <span className="truncate text-xs text-ink-3">
                {typeof location !== "undefined" && location.host ? location.host : "Iridium"}
              </span>
            </div>
            <div
              className={cn(
                "flex size-9 shrink-0 items-center justify-center rounded-lg g-disc text-ink",
                activePhase === "connecting" && "g-breathe",
              )}
            >
              <IrMark size={18} />
            </div>
          </div>
        </div>

        {/* Explicit permission disclosure (需写明) */}
        <div className="px-1 text-xs">
          <Facts rows={manifestRows} />
        </div>

        {/* Optional picker when user owns multiple matching online computers */}
        {!desktopCanHandle && !scriptOpen && ownedOnline.length > 1 && (
          <div className="flex flex-wrap items-center gap-1.5 px-1">
            {ownedOnline.map((comp) => {
              const active = pickedOnline?.id === comp.id;
              return (
                <button
                  key={comp.id}
                  type="button"
                  disabled={activePhase !== "idle"}
                  onClick={() => setPickedID(comp.id)}
                  className={cn(
                    "g-press flex h-7 items-center gap-1.5 rounded-md px-2.5 text-xs",
                    active ? "g-picked font-medium text-ink" : "text-ink-2 hover:g-picked",
                  )}
                >
                  <Monitor size={12} aria-hidden />
                  <span>{comp.name}</span>
                </button>
              );
            })}
          </div>
        )}

        {/* Turn initiator co-authorization switch when another member triggered the turn */}
        {hasOrigin && (
          <div className="flex items-center justify-between gap-3 rounded-lg px-2.5 py-2 shadow-[inset_0_0_0_0.5px_var(--edge)]">
            <div className="flex min-w-0 flex-col gap-0.5">
              <span className="truncate text-sm font-medium text-ink">
                {t("computerConnect.shareOrigin", { name: ask.originName ?? "" })}
              </span>
              <span className="text-xs leading-4 text-ink-3">
                {t("computerConnect.shareOriginHint", { name: ask.originName ?? "" })}
              </span>
            </div>
            <Switch
              label={t("computerConnect.shareOrigin", { name: ask.originName ?? "" })}
              on={shareOrigin}
              disabled={activePhase !== "idle"}
              onChange={setShareOrigin}
            />
          </div>
        )}

        {/* Single-line horizontal-scroll Lite Bash command for browser or connecting another machine */}
        <Unfold open={scriptOpen && !!cmdLine}>
          <div className="flex flex-col gap-1.5 px-1 pt-0.5">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-1">
                {(["win", "unix"] as const).map((k) => (
                  <button
                    key={k}
                    type="button"
                    onClick={() => setScriptOS(k)}
                    className={cn(
                      "g-press h-6 rounded-md px-2 text-xs",
                      scriptOS === k ? "g-picked font-medium text-ink" : "text-ink-3 hover:text-ink",
                    )}
                  >
                    {k === "win" ? "Windows" : "macOS / Linux"}
                  </button>
                ))}
              </div>
              <CopyKey text={cmdLine} />
            </div>
            <pre className="no-bar m-0 overflow-x-auto rounded-md g-field px-3 py-2 font-mono text-xs leading-5 whitespace-nowrap select-all text-ink">
              <code>{cmdLine}</code>
            </pre>
            {ask.path && !scriptPathMatches && (
              <p className="m-0 text-xs text-ink-2">{t("computerConnect.scriptCrossOS")}</p>
            )}
            <p className="m-0 text-xs text-ink-3">{t("computerConnect.scriptHint")}</p>
          </div>
        </Unfold>

        {/* Action row */}
        <div className="flex flex-wrap items-center justify-between gap-2 pt-0.5">
          <div>
            {(desktopCanHandle || !!pickedOnline) && activePhase !== "connected" && (
              <button
                type="button"
                disabled={busy === "allow" || busy === "deny"}
                onClick={() => void openOtherScript()}
                className="g-press h-8 rounded-md px-2 text-xs text-ink-3 hover:g-picked hover:text-ink"
              >
                {t(scriptOpen ? "computerConnect.hideScript" : "computerConnect.otherComputer")}
              </button>
            )}
          </div>
          <div className="flex items-center gap-1.5">
            {activePhase !== "connected" && (
              <SecondKey disabled={busy === "deny"} onClick={() => void onDeny()}>
                {t("ask.deny")}
              </SecondKey>
            )}
            {(!scriptOpen || activePhase === "connected") && (
              <MainKey
                busy={busy === "allow" || (activePhase === "connecting" && !scriptOpen)}
                disabled={!!busy || activePhase !== "idle"}
                onClick={() => void onAuthorize()}
              >
                {activePhase === "connected" && <Check size={13} strokeWidth={2.5} aria-hidden />}
                {mainLabel}
              </MainKey>
            )}
          </div>
        </div>
      </div>
    </CardFrame>
  );
}

