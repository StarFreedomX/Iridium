// 设置 (kumo, 2026-12-07: the settings and 管理 one window; 管理 since 2026-11-27): one window over
// the page, drawn as the usage is (usage.tsx), the same on a phone and a computer. No parts along
// its top (kumo: too many): one list at the left, a row each, in three groups: about the one
// looking (你, 外观, 这个浏览器); this Iridium's, for one who manages (请求 while one waits,
// Iridium, 电脑); its agents (a row a kind, kumo 2026-12-07: all of a kind's settings in one
// place; then 角色, 凭据); its connections (Link, 应用, 成员). A guest's, the first three
// alone (its own passkeys and GitHub in 你). The row chosen at the right; what it lists (a
// computer, a member, an app, a request) opens in its place, its way back to that row's detail;
// a narrow window shows one half at a time, the chosen one sliding in with its way back. Each list
// ends in a line that makes one. Changed is saved at once.
import { Dialog } from "@base-ui/react/dialog";
import { useQueryClient } from "@tanstack/react-query";
import { AppWindow, Blocks, ChevronLeft, FolderOpen, Hash, Inbox, KeyRound, Link2, Monitor, Network, Palette, PencilLine, Plus, RefreshCw, Server, Trash2, Share2, Ellipsis, Users, VenetianMask, type LucideIcon } from "lucide-react";
import { FOLD_STEP, foldMore } from "./tree";
import { createContext, useContext, useEffect, useLayoutEffect, useState, type ReactNode } from "react";
import { useWindowBack } from "./file-window";
import { api } from "./api/client";
import type { Agent, App, Computer, ExecAgent, Joined, Login, Need, PendingInvite, Role, ServerLink, Session } from "./api/types.gen";
import { AddComputer, joinCodeAhead, clock, ofWeb, OpenFolder, PasskeyList, passkeysQ, Rename, usePasskeys, revoke, setOwner, systems, useFacePick, useGrant } from "./apps";
import { MainKey, SecondKey } from "./card";
import { ConfirmCard, ConfirmIcon, confirmName, confirmTitle } from "./confirms";
import { useLinkName, useOffers } from "./offers";
import { isPair } from "./confirmname";
import { SecretsPane, secretsQ } from "./credentials";
import { isSeat } from "./chat/channel/setup";
import { isComputer, manages as managesApps, NO_ME, useAgents, useApps, useMe, useSettings, useUpdate } from "./data";
import { mayShell } from "./tty/open";
import { TermRows } from "./tty/rows";
import { AuthenticatorFold, AuthenticatorState, DevicesCount, DevicesFold, devicesQ } from "./devices";
import { AddItemRow, Disc, ItemRow } from "./itemrow";
import { InstallItem, SignOut, UpdateItem } from "./system";
import { GitHubFold, GitHubWho, githubQ } from "./github";
import { t, useLang } from "./i18n";
import { modeName } from "./modes";
import { Pills } from "./pills";
import { PublicLine, usePublic } from "./publicaccess";
import { RoleFace, RoleLine, useRoles } from "./roles";
import { NewRoleFold, RoleFold } from "./rolespage";
import { HERE as ASKED_HERE } from "./chat/choices";
import { Field, SureFoot, Unfold } from "./rows";
import { AccountsQuota } from "./chat/meters";
import { ahead, useAhead } from "./prefetch";
import { quotaRead, useQuota, useRefreshQuota } from "./quota";
import { type SettingsTab } from "./route";
import { showSecret, useSecret } from "./secrets";
import { useConfirms } from "./store";
import { errText, nameError, toast } from "./toast";
import { agentName, AGENTS, ago, Avatar, AvatarKey, cn, CopyKey, FaceChangeOver, fine, IconKey, Logo, PeerFace, ServerFace, SureKey, Switch, Tip, titleOf, tokens } from "./ui";
import { useQuery } from "./api/query";
import { FolderPicker, GroupPicker, GuestField, GuestLines, NOTHING, sendable, useGuest, type Given } from "./guest";
import { inGroup, pageAhead, SharedWindow, sharedAhead, useReading, useShared } from "./shared";
import { Row as ListRow } from "./sidebar";
import { CacheTotal } from "./device/total";
import { CacheRows } from "./device/page";
import { DeviceKey } from "./profile";
import { LangSwitch, ThemeSwitch, type ThemePref } from "./me";
import { SizeRows } from "./looks";
import { setFun, useFun } from "./fun";

/** Where a secret made here (an invite's link) shows. */
const HERE = "manage";
/** Two halves from this width of the window on (the usage's). */
const WIDE = 640;

function useWide() {
  const [el, setEl] = useState<HTMLDivElement | null>(null);
  const [wide, setWide] = useState(false);
  useLayoutEffect(() => {
    if (!el) return;
    setWide(el.clientWidth >= WIDE);
    const ro = new ResizeObserver(() => setWide(el.clientWidth >= WIDE));
    ro.observe(el);
    return () => ro.disconnect();
  }, [el]);
  return [setEl, wide] as const;
}

/** The rows of the list. What a row's detail lists, chosen, is "l:" a login, "i:" an invite, "p:"
 *  an app, "k:" a Link out to another Iridium, "c:" a computer, "q:" a request, or a row being made
 *  (NEW_*); what is under one of those unfolds in its detail. */
type Top = "me" | "looks" | "browser" | "requests" | "ir" | "computers" | AgentRow | "roles" | "secrets" | "links" | "apps" | "members";
/** A kind of agent's row. */
type AgentRow = `agent-${Agent}`;
const agentRow = (a: Agent): AgentRow => `agent-${a}`;
const NEW_INVITE = "new:invite";
const NEW_COMPUTER = "new:computer";
const NEW_APP = "new:app";
const NEW_LINK = "new:link";

/** A row's mark, where it has no face of its own. */
const MARKS: Record<Exclude<Top, "me" | "ir" | AgentRow>, LucideIcon> = { looks: Palette, browser: AppWindow, requests: Inbox, computers: Monitor, roles: VenetianMask, secrets: KeyRound, links: Network, apps: Blocks, members: Users };
function Mark({ of, size }: { of: keyof typeof MARKS; size: number }) {
  const M = MARKS[of];
  return (
    <span className="g-disc grid shrink-0 place-items-center rounded-full text-ink-2" style={{ width: size, height: size }}>
      <M size={Math.round(size / 2)} />
    </span>
  );
}

export function SettingsWindow({ tab, theme, setTheme }: { tab: SettingsTab; theme: ThemePref; setTheme: (v: ThemePref) => void }) {
  const lang = useLang();
  const [root, wide] = useWide();
  const q = useApps();
  const data = q.data;
  const me = useMe().data;
  const manages = managesApps(me);
  // Every kind the agents list has, installed or not (kumo, 2026-12-07).
  const kinds = useAgents().data ?? [];
  const now = useUpdate().data?.current;
  const version = now ? `${t("settings.version")} ${now}` : "";
  const needs = useConfirms();
  const all = useComputers();
  // A guest's: its own alone (kumo, 2026-12-02: a guest has computers of its own too).
  const computers = manages ? all : all.filter((a) => !a.host && !!me?.login && a.owner?.id === me.login);
  const ownedBy = (id: string) => computers.filter((a) => !a.host && a.owner?.id === id);
  const unowned = computers.filter((a) => !a.host && !a.owner);
  // One's own login (你); the others' are among the members, one who manages.
  const own = (data?.logins ?? []).find((l) => ofWeb(l) && l.id === me?.login);
  const logins = manages ? (data?.logins ?? []).filter(ofWeb) : [];
  // The Links out to other Iridiums (docs/link.md): each a row of its own; the other Iridium as
  // an app here is that row, not one more.
  const links = manages ? (data?.links ?? []) : [];
  const others = manages ? (data?.apps ?? []).filter((a) => !isComputer(a) && !a.web && !a.host && !links.some((l) => l.app === a.id)) : [];
  // Link is the Iridiums alone, 应用 the Bots (kumo, 2026-12-05: not one group of both). An
  // Iridium that is an app here with no Link of this one's (it linked here before there were
  // Links both ways, or the Link was taken away) is among the Links.
  const peers = others.filter((a) => a.type === "iridium");
  const apps = others.filter((a) => a.type !== "iridium");
  const invites = manages ? (data?.invites ?? []) : [];
  const appLogins = (id: string) => (data?.logins ?? []).filter((l) => l.app === id);
  // The credentials: this machine's own way in alone (docs/api.md "身份": GET secrets).
  const local = manages && !!me?.local;
  const secrets = useQuery({ ...secretsQ, enabled: local }).data?.secrets;
  const roles = useRoles();
  // The kinds' versions and quota where they run: Iridium's own computer (kumo, 2026-12-04).
  const hostAgents = all.find((a) => a.host)?.computer?.agents;
  const hostVersion = (a: Agent) => hostAgents?.find((x) => x.agent === a)?.version;
  const refreshHost = useRefreshQuota(hostAgents);
  const tops: Top[] = ["me", "looks", "browser", ...(manages ? ([...(needs.length ? ["requests"] : []), "ir", "computers", ...kinds.map((x) => agentRow(x.agent)), "roles", ...(local ? ["secrets"] : []), "links", "apps", "members"] as Top[]) : [])];
  // The rows a route's tab stands for (the cache: 这个浏览器's, unfolded; the agents: the first
  // kind's); one not there, 你.
  const pathOf = (x: SettingsTab): string[] => {
    const top: Top | "" = x === "cache" ? "browser" : x === "agents" ? (kinds[0] ? agentRow(kinds[0].agent) : "") : x;
    return top && tops.includes(top) ? [top] : ["me"];
  };
  // Nothing chosen yet: the row the route stands for (a narrow window: the list, but for a row asked
  // for by name, till the way back is taken). path: the row, then what was opened from its detail.
  const [path, setPath] = useState<string[]>([]);
  const [asked, setAsked] = useState(tab !== "me");
  const [was, setWas] = useState(tab);
  if (tab !== was) (setWas(tab), setPath([]), setAsked(true));
  const at = path.length ? path : wide || asked ? pathOf(tab) : [];
  const cur = at[at.length - 1] ?? "";
  const lit = at[0] ?? "";
  const [k, id] = /^[a-z]:/.test(cur) ? [cur.slice(0, 1), cur.slice(2)] : [cur, ""];
  const login = k === "l" ? logins.find((l) => l.id === id) : undefined;
  const invite = k === "i" ? invites.find((i) => i.id === id) : undefined;
  const app = k === "p" ? others.find((a) => a.id === id) : undefined;
  const link = k === "k" ? links.find((l) => l.id === id) : undefined;
  const computer = k === "c" ? computers.find((a) => a.id === id) : undefined;
  const need = k === "q" ? needs.find((c) => c.id === id) : undefined;
  // One removed or answered (here or elsewhere): back to the detail it was opened from; a row gone
  // (the last request answered), back to none chosen.
  if (path.length && id && data && !login && !invite && !app && !link && !computer && !need) setPath(path.slice(0, -1));
  else if (path.length && me && !tops.includes(path[0] as Top)) setPath([]);
  // Which way the right half slides in on a narrow window: back, as the way back was taken.
  const [back, setBack] = useState(false);
  // A row of the list; what a detail lists; a row made, in the place of its form (none: back).
  const pick = (x: Top) => (setBack(false), setPath([x]));
  const open = (x: string) => (setBack(false), setPath([...at, x]));
  const made = (x?: string) => (setBack(false), setPath(x ? [...at.slice(0, -1), x] : at.slice(0, -1)));
  // 添加电脑: its page alone; pairing is always open (kumo, 2026-12-02).
  const addComputer = () => open(NEW_COMPUTER);
  const count = (n: number) => (n ? t("manage.count", { n }) : t("manage.none"));
  const row = (x: Top, face: ReactNode, name: ReactNode, line: ReactNode, more?: { end?: ReactNode; extra?: Record<string, unknown> }) => <Row key={x} id={x} face={face} name={name} line={line} on={lit === x} onClick={() => pick(x)} end={more?.end} extra={more?.extra} />;
  const list = (
    <>
      <Group title={t("settings.you")} hide>
        {row("me", <Avatar src={me?.avatar} name={me?.name ?? ""} size={FACE} pattern={me?.id} />, me?.name, t("term.today", { n: tokens(me?.usedToday ?? 0) }))}
        {row("looks", <Mark of="looks" size={FACE} />, t("settings.looks"), (
          <>
            <span>{t(theme === "light" ? "me.light" : theme === "dark" ? "me.dark" : "me.auto")}</span>
            <span>{lang === "zh" ? "中文" : "English"}</span>
          </>
        ))}
        {row("browser", <Mark of="browser" size={FACE} />, t("settings.browser"), <CacheTotal />)}
      </Group>
      {manages && (
        <Group title={t("settings.thisIridium")}>
          {/* While something waits on a person, its dot as the me key has (kumo, 2026-11-27). */}
          {needs.length > 0 && row("requests", <Mark of="requests" size={FACE} />, t("manage.requests"), t("manage.count", { n: needs.length }), { end: <span className="mr-2 size-2 shrink-0 rounded-full bg-need" aria-label={t("nav.needsYou")} /> })}
          {row("ir", <ServerFace size={FACE} />, "Iridium", version)}
          {row("computers", <Mark of="computers" size={FACE} />, t("manage.computers"), t("manage.computerCount", { n: computers.length }), { extra: ahead(joinCodeAhead) })}
        </Group>
      )}
      {/* A row a kind of agent, its state in a word; then the roles, the credentials. */}
      {manages && (
        <Group title={t("manage.agents")}>
          {kinds.map((x) => row(agentRow(x.agent), <AgentFace a={x.agent} size={FACE} />, agentName(x.agent), <AgentState x={x} version={hostVersion(x.agent)} />, { extra: ahead(refreshHost) }))}
          {row("roles", <Mark of="roles" size={FACE} />, t("manage.roles"), count(roles.length))}
          {local && row("secrets", <Mark of="secrets" size={FACE} />, t("manage.secrets"), secrets ? count(secrets.length) : "")}
        </Group>
      )}
      {manages && (
        <Group title={t("settings.connections")}>
          {row("links", <Mark of="links" size={FACE} />, "Link", count(links.length + peers.length), { extra: ahead(sharedAhead) })}
          {row("apps", <Mark of="apps" size={FACE} />, t("settings.apps"), count(apps.length))}
          {row("members", <Mark of="members" size={FACE} />, t("manage.members"), count(logins.length))}
        </Group>
      )}
    </>
  );

  const detail =
    cur === "me" ? (
      <MeDetail own={own} computers={own && !manages ? ownedBy(own.id) : []} open={open} add={own && !manages ? addComputer : undefined} />
    ) : cur === "looks" ? (
      <LooksDetail theme={theme} setTheme={setTheme} />
    ) : cur === "browser" ? (
      <BrowserDetail cache={tab === "cache"} />
    ) : cur === "requests" ? (
      <RequestsDetail needs={needs} open={open} />
    ) : cur === "ir" ? (
      <IrDetail />
    ) : cur === "computers" ? (
      <ComputersDetail computers={computers.filter((a) => a.host || !!a.owner)} unowned={unowned} joined={data?.joined ?? []} open={open} add={addComputer} />
    ) : cur.startsWith("agent-") ? (
      <AgentDetail key={cur} a={cur.slice(6) as Agent} host={hostAgents?.find((x) => x.agent === cur.slice(6))} />
    ) : cur === "roles" ? (
      <RolesDetail kinds={kinds.filter((x) => !x.missing || roles.some((r) => r.agent === x.agent)).map((x) => x.agent)} />
    ) : cur === "secrets" ? (
      <SecretsDetail />
    ) : cur === "links" ? (
      <LinksDetail links={links} peers={peers} apps={data?.apps} open={open} />
    ) : cur === "apps" ? (
      <AppsDetail apps={apps} logins={(a) => appLogins(a).length} open={open} />
    ) : cur === "members" ? (
      <MembersDetail logins={logins} invites={invites} open={open} invite={!!me?.public} />
    ) : cur === NEW_APP ? (
      <NewApp done={(x) => made(x || undefined)} />
    ) : cur === NEW_LINK ? (
      <NewLink done={(x) => made(x || undefined)} />
    ) : cur === NEW_INVITE ? (
      <NewInvite done={(x) => made(x ? `i:${x}` : undefined)} />
    ) : cur === NEW_COMPUTER ? (
      <div className="-mx-3">
        <AddComputer onBack={() => goBack()} />
      </div>
    ) : login ? (
      <LoginDetail key={login.id} l={login} computers={ownedBy(login.id)} open={(x) => open(`c:${x}`)} add={login.id === me?.login ? addComputer : undefined} />
    ) : invite ? (
      <InviteDetail key={invite.id} i={invite} gone={() => made()} />
    ) : app ? (
      <AppDetail key={app.id} a={app} logins={appLogins(app.id)} />
    ) : link ? (
      <LinkDetail key={link.id} l={link} peer={peerOf(link, data?.apps)} theirs={link.app ? appLogins(link.app).filter((x) => !isSeat(x.id) && (peerOf(link, data?.apps)?.shares?.includes(x.id) ?? true)) : []} />
    ) : computer ? (
      <ComputerDetail key={computer.id} a={computer} />
    ) : need ? (
      <NeedDetail key={need.id} c={need} />
    ) : null;

  // A detail's way back: to the detail it was opened from, else (a narrow window) the list.
  function goBack() {
    setBack(true);
    if (at.length > 1) setPath(at.slice(0, -1));
    else (setPath([]), setAsked(false));
  }
  // A press beside the window shuts it too; in the phone's layout the blank over the window is a
  // way back (file-window.tsx).
  useWindowBack(!wide && at.length ? goBack : undefined);
  // The back key in a detail's head: a narrow window's always; a wide one's in what a row's detail
  // opened (the list has a row for the detail it came from, not for it).
  const inline = !wide || at.length > 1 ? { back: goBack } : null;
  return (
    <div ref={root} className="relative flex min-h-0 flex-1 flex-col">
      {/* No title at its top left (kumo, 2026-11-27); no close key and no row of keys over the
          pages (kumo, 2026-12-06: a press beside it shuts it; a row at the top sticks out). Wide:
          no band of its own over the halves. Narrow: a detail's back key at the left of its own
          head, its face at the head's right (Head); the list right at the top. */}
      <Dialog.Title className="sr-only">{t("nav.me")}</Dialog.Title>
      {wide ? (
        <div className="grid min-h-0 flex-1 grid-cols-[16rem_minmax(0,1fr)] gap-2">
          <div className="no-bar flex min-h-0 flex-col overflow-y-auto border-r border-rail-edge bg-rail px-2 pt-3 pb-4">{list}</div>
          <Inline.Provider value={inline}>
            <div className="no-bar flex min-h-0 flex-col overflow-y-auto pt-3 pr-5 pb-6 pl-2">{detail}</div>
          </Inline.Provider>
        </div>
      ) : at.length ? (
        <div key={at.join(" ")} className="g-slide flex min-h-0 flex-1 flex-col" data-dir={back ? "back" : undefined}>
          <Inline.Provider value={inline}>
            <div className="no-bar flex min-h-0 flex-1 flex-col overflow-y-auto px-4 pt-1 pb-6">{detail}</div>
          </Inline.Provider>
        </div>
      ) : (
        <div className="no-bar min-h-0 flex-1 overflow-y-auto px-3 pb-6" data-dir="back">
          {list}
        </div>
      )}
    </div>
  );
}

/** On a narrow window, a detail's way back (to its list or its row's owner), drawn in its head
 *  (Head, InlineRow). null on a wide one. */
const Inline = createContext<{ back: () => void } | null>(null);

function BackKey({ back }: { back: () => void }) {
  return (
    <IconKey label={t("nav.back")} onClick={back} className="-ml-1.5 size-8 shrink-0">
      <ChevronLeft size={17} />
    </IconKey>
  );
}

/** For a detail with no Head: its back key on a row of its own. */
function InlineRow() {
  const k = useContext(Inline);
  if (!k) return null;
  return (
    <div className="flex h-12 items-center">
      <BackKey back={k.back} />
    </div>
  );
}

/** A group of the list, its name small and faint over it (成列的对象 get a title; hide: named
 *  for a reader alone, Iridium's one row). Its rows a tree's, as the sidebar's are. */
function Group({ title, hide, children }: { title: string; hide?: boolean; children: ReactNode }) {
  return (
    <section className="flex flex-col pt-3">
      {!hide && <span className="pb-1 text-[length:calc(11px*var(--s))] leading-4 text-ink-4">{title}</span>}
      <div role="tree" aria-label={title} className="flex flex-col">
        {children}
      </div>
    </section>
  );
}

/** A row's face here: as tall as its two lines, as a session's in the sidebar. */
const FACE = 36;

/** A row being made: a plus in a faint circle. */
function Draft({ size = 24 }: { size?: number }) {
  return (
    <span className="grid place-items-center rounded-full g-disc text-ink-3" style={{ width: size, height: size }}>
      <Plus size={Math.round(size * 0.55)} />
    </span>
  );
}

function AgentFace({ a, size }: { a: Agent; size: number }) {
  return (
    <span className="grid place-items-center rounded-full g-disc" style={{ width: size, height: size }}>
      <Logo agent={a} size={Math.round(size / 2)} />
    </span>
  );
}

/** A row of a list here: the sidebar's session row (sidebar.tsx Row; kumo, 2026-12-02), its face,
 *  its name, one faint line under it (its state); chosen, raised as the sidebar's open row, and
 *  the one under the pointer beside it a card of its own. line undefined: one line (a group's +). */
function Row({ id, face, name, line, on, onClick, faint, end, extra }: { id: string; face: ReactNode; name: ReactNode; line?: ReactNode; on: boolean; onClick: () => void; faint?: boolean; end?: ReactNode; extra?: Record<string, unknown> }) {
  return <ListRow depth={0} bare flip={`manage:${id}`} face icon={face} label={<span className={cn("min-w-0 truncate", faint && "text-ink-3")}>{name}</span>} sub={line === undefined ? undefined : <Line>{line}</Line>} end={end} selected={on} onClick={onClick} extra={extra} />;
}

/** A row's faint line: its parts spaced, never "·"; its height kept with nothing in it. */
function Line({ children }: { children: ReactNode }) {
  return <span className="inline-flex max-w-full items-center gap-1.5 align-top tabular-nums">{children}</span>;
}

/** Online, or when last seen. */
function Seen({ online, at }: { online: boolean; at: number }) {
  return online ? (
    <>
      <span className="size-1.5 shrink-0 rounded-full bg-run" aria-hidden />
      {t("term.online")}
    </>
  ) : (
    <>{at ? ago(at) : ""}</>
  );
}

/** The right half's head: the name large, its figures on the same line, its keys after them, the
 *  face at its right end (kumo, 2026-12-06); on a narrow window the way back before the name. */
function Head({ face, name, figures, keys }: { face: ReactNode; name: ReactNode; figures?: ReactNode; keys?: ReactNode }) {
  const k = useContext(Inline);
  return (
    <div className="flex min-h-16 items-center gap-3 pb-3">
      {k && <BackKey back={k.back} />}
      <span className="min-w-0 flex-1 truncate text-2xl font-semibold">{name}</span>
      {figures && <span className="flex shrink-0 items-center gap-3 text-xs text-ink-3 tabular-nums">{figures}</span>}
      {keys}
      <span className="grid shrink-0 place-items-center">{face}</span>
    </div>
  );
}

/** One of a list in a detail (an app's login, an agent's computer or role): the sidebar's row as
 *  the list's (Row), its chevron at the left as a folder's there; pressed, what it holds unfolds
 *  under it. onClick none: nothing under it, the chevron's column empty. line undefined: one line
 *  (the + of a list). */
// plain: no chevron, as the other rows that add one (新建, 添加电脑) have none.
function FoldRow({ id, face, name, line, open, onClick, plain }: { id: string; face: ReactNode; name: ReactNode; line?: ReactNode; open?: boolean; onClick?: () => void; plain?: boolean }) {
  return <ListRow depth={0} bare={!onClick} flip={`fold:${id}`} chevron={onClick && !plain ? (open ? "open" : "closed") : undefined} face icon={face} label={<span className="min-w-0 truncate">{name}</span>} sub={line === undefined ? undefined : <Line>{line}</Line>} onClick={onClick} />;
}

/** A block of fields: apart from the next by its room alone, no line between (kumo, 2026-12-05). */
function Block({ title, children }: { title?: string; children: ReactNode }) {
  return (
    <section className="flex flex-col py-2">
      {title && <span className="pt-1 text-[length:calc(11px*var(--s))] leading-4 text-ink-4">{title}</span>}
      {children}
    </section>
  );
}

/** A need's face: its icon on a round ground. */
function NeedFace({ c, size }: { c: Need; size: number }) {
  return (
    <span className="g-disc grid shrink-0 place-items-center rounded-full text-ink-2" style={{ width: size, height: size }}>
      <ConfirmIcon c={c} size={Math.round(size * 0.55)} />
    </span>
  );
}

/** A request chosen: an app asking to join drawn as the window draws the rest; another kind, its
 *  card as the chat has it. */
function NeedDetail({ c }: { c: Need }) {
  if (c.kind === "app_join") return <PairDetail c={c} />;
  return (
    <div className="@container pt-2">
      <InlineRow />
      <ConfirmCard c={c} at="terminals" />
    </div>
  );
}

/** An app or a computer asking to join: its code to check against the one it shows; 拒绝 or 允许
 *  at the foot. The TOKEN goes to it, never here. */
function PairDetail({ c }: { c: Need }) {
  const m = c.pair;
  const [busy, setBusy] = useState<"" | "allow" | "deny">("");
  // Another Iridium that said where it is: allowed, this one links back to it (docs/link.md
  // "双向"), offering the kinds of agent chosen here; none chosen, linked all the same.
  const back = m?.type === "iridium" && !!m.back;
  const { chosen, groups, rows: offerRows, picker } = useOffers();
  const answer = async (allow: boolean) => {
    setBusy(allow ? "allow" : "deny");
    try {
      const r = await api.answerConfirm(c.id, allow, allow && back ? { offered: chosen, groups } : undefined);
      if (r.state === "failed") toast(t("err.confirm"), { error: true, description: r.error });
      else toast(allow ? t("confirm.pairDone", { name: r.name ?? c.name ?? "" }) : t("toast.denied"));
    } catch (e) {
      toast(t("err.confirm"), { error: true, description: errText(e) });
    } finally {
      setBusy("");
    }
  };
  return (
    <div className="flex flex-col">
      <Head
        face={<NeedFace c={c} size={40} />}
        name={c.name}
        figures={
          <>
            <span>{m?.os ? (systems[m.os] ?? m.os) : m?.program || m?.type || t("term.channel")}</span>
            {c.expiresAt ? <span>{t("term.until", { time: clock(c.expiresAt) })}</span> : null}
          </>
        }
      />
      <Block>
        <Field label={t("manage.pairCode")}>
          <span className="font-mono text-2xl font-semibold tracking-[0.3em] text-ink tabular-nums">{c.code}</span>
        </Field>
        {m?.login && <Field label={t("manage.logins")}>{m.login.name || m.login.id}</Field>}
        {/* What another Iridium offers (docs/link.md): its logins, approved with it. */}
        {!!m?.logins?.length && (
          <Field label={t("manage.logins")}>
            <span className="min-w-0 truncate">{m.logins.map((l) => l.name || l.id).join("  ")}</span>
          </Field>
        )}
      </Block>
      {back && (
        <Block title={t("manage.shared")}>
          <div className="px-2">{offerRows}</div>
          {picker}
        </Block>
      )}
      <div className="flex justify-end gap-2 pt-3">
        <SecondKey disabled={!!busy} onClick={() => void answer(false)}>
          {t("ask.deny")}
        </SecondKey>
        <MainKey busy={busy === "allow"} disabled={!!busy} onClick={() => void answer(true)}>
          {t("confirm.allow")}
        </MainKey>
      </div>
    </div>
  );
}

/** An agent's row making a new role for it, among its roles. */
const NEW_ROLE_HERE = "\u0000new";

// --- the rows' details ---

/** 你: one's own login as a member's detail draws it (its face and name changed there, its
 *  devices, passkeys, authenticator, GitHub; a guest's, its computers too); none known yet, its
 *  face and name. */
function MeDetail({ own, computers, open, add }: { own?: Login; computers: App[]; open: (id: string) => void; add?: () => void }) {
  const me = useMe().data ?? NO_ME;
  if (own) return <LoginDetail key={own.id} l={own} computers={computers} open={(id) => open(`c:${id}`)} add={add} />;
  return <Head face={<Avatar src={me.avatar} name={me.name} size={40} pattern={me.id} />} name={me.name} />;
}

/** 外观: what this page looks like, kept on this device (the language told to the agents too). */
function LooksDetail({ theme, setTheme }: { theme: ThemePref; setTheme: (v: ThemePref) => void }) {
  const lang = useLang();
  const fun = useFun();
  return (
    <div className="flex flex-col">
      <Head face={<Mark of="looks" size={40} />} name={t("settings.looks")} />
      <Block>
        <Field label={t("settings.theme")}>
          <ThemeSwitch theme={theme} setTheme={setTheme} />
        </Field>
        <Field label={t("me.fun")}>
          <Switch on={fun} onChange={setFun} label={t("me.fun")} />
        </Field>
        <SizeRows Row={Field} />
        <Field label={t("me.lang")}>
          <LangSwitch lang={lang} />
        </Field>
      </Block>
    </div>
  );
}

/** 这个浏览器: its cache (unfolded, cache: asked for by its address), installing the page as an app,
 *  signing out at the foot. */
function BrowserDetail({ cache }: { cache: boolean }) {
  const me = useMe().data;
  const [open, setOpen] = useState(cache);
  return (
    <div className="flex flex-1 flex-col">
      <Head face={<Mark of="browser" size={40} />} name={t("settings.browser")} />
      <Block>
        <Field label={t("cache.title")} onClick={() => setOpen((o) => !o)} open={open}>
          <CacheTotal />
        </Field>
        <Unfold open={open}>
          <div className="flex flex-col px-2">
            <CacheRows />
          </div>
        </Unfold>
        <div className="flex flex-col px-2">
          <InstallItem />
        </div>
      </Block>
      {me && (!me.local || !!me.login) && (
        <div className="mt-auto flex flex-col pt-6">
          <SignOut local={me.local} />
        </div>
      )}
    </div>
  );
}

/** 请求: what waits on a person, a row each; pressed, its detail. */
function RequestsDetail({ needs, open }: { needs: Need[]; open: (x: string) => void }) {
  return (
    <div className="flex flex-col">
      <Head face={<Mark of="requests" size={40} />} name={t("manage.requests")} />
      <Block>
        {needs.map((c) => (
          <ItemRow key={c.id} id={`q:${c.id}`} face={<NeedFace c={c} size={FACE} />} name={<span className="truncate">{confirmTitle(c)}</span>} line={isPair(c) && c.code ? t("confirm.pairCode", { code: c.code }) : confirmName(c)} onClick={() => open(`q:${c.id}`)} />
        ))}
      </Block>
    </div>
  );
}

/** The Iridium this page talks to: its face, its version and update, 公网访问 read only (kumo,
 *  2026-12-07: ir public turns it on or off). */
function IrDetail() {
  const me = useMe().data;
  const irFace = useFacePick((b) => api.serverFace(b), t("apps.serverFace"));
  return (
    <div className="flex flex-col">
      {/* Iridium's face: the picture set for it, else its mark; the key to change it, as 电脑 ›
          Iridium's (one implementation: api.serverFace; otae-c, 2026-11-30). */}
      <Head
        face={
          <Tip label={t("apps.serverFace")}>
            <button type="button" aria-label={t("apps.serverFace")} onClick={irFace.open} className="group g-press grid shrink-0 rounded-full">
              <ServerFace size={40} over={<FaceChangeOver size={40} />} />
            </button>
          </Tip>
        }
        name="Iridium"
      />
      {irFace.crop}
      {irFace.input}
      <Block>
        <div className="flex flex-col px-2">
          <UpdateItem manages={managesApps(me)} shown />
        </div>
        <Field label={t("public.title")}>
          <PublicLine />
        </Field>
      </Block>
    </div>
  );
}

/** 电脑: Iridium's own and each person's (kumo, 2026-12-02), 添加电脑, the Iridiums this one is a
 *  computer of, and those of nobody (paired before computers were a person's: 归属 and removal in
 *  their detail). */
function ComputersDetail({ computers, unowned, joined, open, add }: { computers: App[]; unowned: App[]; joined: Joined[]; open: (x: string) => void; add: () => void }) {
  // 添加电脑's line has a join code in it: asked for ahead of that page.
  const codeAhead = useAhead(joinCodeAhead, []);
  const to = (id: string) => open(`c:${id}`);
  return (
    <div className="flex flex-col">
      <Head face={<Mark of="computers" size={40} />} name={t("manage.computers")} />
      <Block>
        <ComputerRows computers={computers} open={to} owners />
        <AddItemRow id="computer-add" label={t("manage.addComputer")} onClick={add} extra={codeAhead} />
      </Block>
      <JoinedRows list={joined} />
      {unowned.length > 0 && (
        <Block title={t("manage.unowned")}>
          <ComputerRows computers={unowned} open={to} />
        </Block>
      )}
    </div>
  );
}

/** How long an idle agent is kept before it is stopped ("0" never). */
const IDLE = ["0", "30m", "1h", "4h"] as const;
const idleName = (v: string) => (v === "0" ? t("manage.off") : v === "30m" ? t("manage.minutes", { n: 30 }) : v.endsWith("h") ? t("manage.hours", { n: Number(v.slice(0, -1)) }) : v);

/** A kind of agent's state in its row: not installed, else its version where it runs. */
function AgentState({ x, version }: { x: { missing?: boolean }; version?: string }) {
  return <span>{x.missing ? t("home.notInstalled") : version || t("home.installed")}</span>;
}

/** A kind of agent (kumo, 2026-12-07: all of its settings in one place): installed or not and its
 *  version, the approval a new session starts in, the idle stop (one for all kinds, the same line
 *  in each), at Iridium's computer syncing new sessions and its program's path, its quota read as
 *  it opens. host: the kind as Iridium's computer has it. */
function AgentDetail({ a, host }: { a: Agent; host?: ExecAgent }) {
  const qc = useQueryClient();
  const me = useMe().data;
  const s = useSettings().data;
  const info = useAgents().data?.find((x) => x.agent === a);
  const mode = s?.modes?.[a] ?? "";
  const setMode = (v: string) =>
    void api.putSettings({ modes: { [a]: v } }).then(
      (got) => qc.setQueryData(["settings"], got),
      (e) => toast(t("manage.approval"), { error: true, description: errText(e) }),
    );
  const idle = s?.idleReap ?? "1h";
  const setIdle = (v: string) =>
    void api.putSettings({ idleReap: v }).then(
      (got) => qc.setQueryData(["settings"], got),
      (e) => toast(t("manage.idle"), { error: true, description: errText(e) }),
    );
  // Its quota (kumo, 2026-12-04): what was read, read again as it opens.
  const quota = quotaRead(useQuota()).some((q) => q.agent === a);
  const refresh = useRefreshQuota(host ? [host] : undefined);
  useEffect(() => void refresh(), [a]); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <div className="flex flex-col">
      <Head face={<AgentFace a={a} size={40} />} name={agentName(a)} figures={host?.version ? <span>{host.version}</span> : undefined} />
      <Block>
        <Field label={t("manage.state")}>{info?.missing ? <span className="text-ink-3">{t("home.notInstalled")}</span> : t("home.installed")}</Field>
        {me?.local && s && info && info.modes.length > 1 && (
          <Field label={t("manage.approval")}>
            <span className="no-bar -my-1 min-w-0 overflow-x-auto overflow-y-hidden py-1 [&_button]:whitespace-nowrap">
              <Pills label={t("manage.approval")} value={mode} onChange={setMode} options={[{ value: "", label: t("manage.default") }, ...info.modes.map((m) => ({ value: m, label: modeName({ id: m }) }))]} />
            </span>
          </Field>
        )}
        {me?.local && s && (
          <Field label={t("manage.idle")}>
            <Pills label={t("manage.idle")} value={idle} onChange={setIdle} options={[...new Set([...IDLE, idle])].map((v) => ({ value: v, label: idleName(v) }))} />
          </Field>
        )}
        {host && (host.sync !== undefined || !!host.pathNeeded) && <AgentComputerFold agent={a} info={host} />}
      </Block>
      {/* Read for the first time as it opens: slides open, pushing nothing at once. */}
      <div className={cn("grid transition-[grid-template-rows,opacity] duration-(--dur-3) ease-(--ease-out)", quota ? "grid-rows-[1fr]" : "grid-rows-[0fr] opacity-0")}>
        <div className="min-h-0 overflow-hidden">
          <section className="flex flex-col py-2">
            <span className="pt-1 text-[length:calc(11px*var(--s))] leading-4 text-ink-4">{t("quota.title")}</span>
            <AccountsQuota agent={a} className="px-2 pt-2 pb-1" />
          </section>
        </div>
      </div>
    </div>
  );
}

/** 角色 (kumo, 2026-12-07: a row of its own): a block a kind of agent, its roles (each unfolding
 *  what it is) and the line making a new one of it. kinds: those installed, or with roles. */
function RolesDetail({ kinds }: { kinds: Agent[] }) {
  const roles = useRoles();
  const [role, setRole] = useState("");
  return (
    <div className="flex flex-col">
      <Head face={<Mark of="roles" size={40} />} name={t("manage.roles")} />
      {kinds.map((a) => {
        const fresh = `${NEW_ROLE_HERE}:${a}`;
        return (
          <Block key={a} title={agentName(a)}>
            {roles
              .filter((r) => r.agent === a)
              .map((r) => (
                <div key={r.id} className="flex flex-col">
                  <FoldRow id={r.id} face={<RoleFace role={r} size={FACE} />} name={r.name} line={<RoleLine role={r} at={ASKED_HERE} className="truncate" />} open={role === r.id} onClick={() => setRole(role === r.id ? "" : r.id)} />
                  <Unfold open={role === r.id}>
                    <RoleFold role={r} gone={() => setRole("")} />
                  </Unfold>
                </div>
              ))}
            <div className="flex flex-col">
              <FoldRow id={fresh} plain face={<Draft size={FACE} />} name={<span className="text-ink-3">{t("role.new")}</span>} open={role === fresh} onClick={() => setRole(role === fresh ? "" : fresh)} />
              <Unfold open={role === fresh}>
                <NewRoleFold key={String(role === fresh)} agent={a} made={(r: Role) => setRole(r.id)} />
              </Unfold>
            </div>
          </Block>
        );
      })}
    </div>
  );
}

/** 凭据 (docs/api.md "身份": this machine's own way in alone): what waits on top, then each, a
 *  line making a new one. */
function SecretsDetail() {
  const [adding, setAdding] = useState(false);
  return (
    <div className="flex flex-col">
      <Head face={<Mark of="secrets" size={40} />} name={t("manage.secrets")} />
      <div className="flex flex-col gap-2 py-2">
        <SecretsPane adding={adding} done={() => setAdding(false)} />
        {!adding && (
          <button type="button" onClick={() => setAdding(true)} className="g-press flex min-h-10 items-center gap-2 rounded-md px-2 text-left text-sm text-ink-2 hover:g-picked">
            <Plus size={15} className="text-ink-3" />
            {t("manage.newSecret")}
          </button>
        )}
      </div>
    </div>
  );
}

/** Link: the other Iridiums linked here, a row each, then the line making one. */
function LinksDetail({ links, peers, apps, open }: { links: ServerLink[]; peers: App[]; apps?: App[]; open: (x: string) => void }) {
  return (
    <div className="flex flex-col">
      <Head face={<Mark of="links" size={40} />} name="Link" />
      <Block>
        {links.map((l) => (
          <ItemRow key={l.id} id={`k:${l.id}`} face={<PeerFace src={peerOf(l, apps)?.avatar} size={FACE} />} name={<span className="truncate">{l.name}</span>} line={<LinkState l={l} />} onClick={() => open(`k:${l.id}`)} extra={ahead(sharedAhead)} />
        ))}
        {peers.map((a) => (
          <ItemRow key={a.id} id={`p:${a.id}`} face={<PeerFace src={a.avatar} size={FACE} />} name={<span className="truncate">{a.name}</span>} line={<Seen online={a.online} at={a.lastSeenAt || a.createdAt || 0} />} onClick={() => open(`p:${a.id}`)} extra={ahead(sharedAhead)} />
        ))}
        <AddItemRow id="link-new" label={t("manage.new")} onClick={() => open(NEW_LINK)} />
      </Block>
    </div>
  );
}

/** 应用: the Satori Bots, a row each, then the line making one (kumo, 2026-12-02: a Bot connecting
 *  by Satori, its TOKEN filled in there). logins: how many logins an app has. */
function AppsDetail({ apps, logins, open }: { apps: App[]; logins: (id: string) => number; open: (x: string) => void }) {
  return (
    <div className="flex flex-col">
      <Head face={<Mark of="apps" size={40} />} name={t("settings.apps")} />
      <Block>
        {apps.map((a) => {
          const n = logins(a.id);
          return <ItemRow key={a.id} id={`p:${a.id}`} face={<Avatar src={a.avatar} name={a.name} size={FACE} />} name={<span className="truncate">{a.name}</span>} line={n > 1 ? t("apps.loginCount", { n }) : <Seen online={a.online} at={a.lastSeenAt || a.createdAt || 0} />} onClick={() => open(`p:${a.id}`)} />;
        })}
        <AddItemRow id="app-new" label={t("manage.new")} onClick={() => open(NEW_APP)} />
      </Block>
    </div>
  );
}

/** 成员: the web logins, the invites not used yet, then 邀请 (where there is a public address). */
function MembersDetail({ logins, invites, open, invite }: { logins: Login[]; invites: PendingInvite[]; open: (x: string) => void; invite: boolean }) {
  return (
    <div className="flex flex-col">
      <Head face={<Mark of="members" size={40} />} name={t("manage.members")} />
      <Block>
        {logins.map((l) => (
          <ItemRow key={l.id} id={`l:${l.id}`} face={<Avatar src={l.avatar} name={l.name} size={FACE} />} name={<span className="truncate">{l.name}</span>} line={<><Seen online={l.online} at={l.lastSeenAt || l.createdAt || 0} />{l.guest && <span>{t("guest.tag")}</span>}{!l.approvedAt && <span>{t("apps.pending")}</span>}</>} onClick={() => open(`l:${l.id}`)} />
        ))}
        {invites.map((i) => (
          <ItemRow key={i.id} id={`i:${i.id}`} face={<Pending size={FACE} />} name={<span className="truncate text-ink-3">{i.setup ? t("term.setup") : i.name || t("manage.unusedInvite")}</span>} line={i.expiresAt ? t("term.until", { time: clock(i.expiresAt) }) : ""} onClick={() => open(`i:${i.id}`)} />
        ))}
        {invite && <AddItemRow id="invite-new" label={t("manage.invite")} onClick={() => open(NEW_INVITE)} />}
      </Block>
    </div>
  );
}

/** This computer as a computer of other Iridiums (kumo, 2026-12-04): each it is joined to, how
 *  its join stands, and its removal. It is joined by that Iridium's own line (添加电脑 there),
 *  run here: no adding on this page. None joined: no block. The list comes with the apps; while
 *  one is not connected yet (its code to be allowed there), it is read again every few seconds. */
function JoinedRows({ list }: { list: Joined[] }) {
  const qc = useQueryClient();
  const waiting = list.some((j) => !j.connected);
  useEffect(() => {
    if (!waiting) return;
    const id = setInterval(() => void qc.invalidateQueries({ queryKey: ["apps"] }), 4000);
    return () => clearInterval(id);
  }, [waiting, qc]);
  if (!list.length) return null;
  const leave = async (host: string) => {
    try {
      await api.leaveJoined(host);
      await qc.invalidateQueries({ queryKey: ["apps"] });
    } catch (e) {
      toast(t("manage.leave"), { error: true, description: errText(e) });
    }
  };
  return (
    <Block title={t("manage.joined")}>
      {list.map((j) => (
        <ItemRow
          key={j.url}
          id={`joined:${j.host}`}
          face={
            <Disc>
              <Server size={18} />
            </Disc>
          }
          name={<span className="truncate">{j.host}</span>}
          line={<JoinedState j={j} />}
          end={
            <SureKey label={t("manage.leave")} sure={t("manage.leaveSure")} run={() => void leave(j.host)}>
              <Trash2 size={14} />
            </SureKey>
          }
        />
      ))}
    </Block>
  );
}

/** How a join stands, in a word: connected; the code a person there checks and allows; else what
 *  the join last said, its first clause. */
function JoinedState({ j }: { j: Joined }) {
  if (j.connected)
    return (
      <>
        <span className="size-1.5 shrink-0 rounded-full bg-run" aria-hidden />
        {t("link.connected")}
      </>
    );
  const said = (j.status ?? "").split("：")[0];
  const code = /^配对码 (\S+)/.exec(said)?.[1];
  return <>{code ? t("confirm.pairCode", { code }) : said || t("top.connecting")}</>;
}

// --- agents as lines ---

/** An agent as a line of its own (kumo, 2026-11-27: side by side there was no room for more):
 *  its mark and name. */
function AgentLine({ a }: { a: string }) {
  return (
    <span className="flex h-9 items-center gap-2 pointer-coarse:h-11">
      <span className="grid">
        <Logo agent={a as Agent} size={15} />
      </span>
      <span className="min-w-0 flex-1 truncate text-ink">{agentName(a as Agent)}</span>
    </span>
  );
}

/** The agents, one a line, with no name over them: their marks say what they are. */
function AgentLines({ children }: { children: ReactNode }) {
  return <div className="flex flex-col py-1 text-sm">{children}</div>;
}

/** A name in the head, its pencil after it renaming it in place. self: one's own (its profile's). */
function Name({ id, name, fixed, self }: { id: string; name: string; fixed?: boolean; self?: boolean }) {
  const [renaming, setRenaming] = useState(false);
  if (renaming) return <Rename id={id} name={name} self={self} done={() => setRenaming(false)} />;
  return (
    <span className="group flex min-w-0 items-center gap-1.5">
      <span className="truncate">{name}</span>
      {!fixed && (
        <IconKey label={t("term.renameIt")} onClick={() => setRenaming(true)} className="size-7 text-base opacity-0 group-hover:opacity-100 focus-visible:opacity-100 pointer-coarse:opacity-100">
          <PencilLine size={14} />
        </IconKey>
      )}
    </span>
  );
}

// --- 成员 ---

/** An invite's face: a link's mark in a faint circle. */
function Pending({ size = 24 }: { size?: number }) {
  return (
    <span className="grid place-items-center rounded-full g-disc text-ink-3" style={{ width: size, height: size }}>
      <Link2 size={Math.round(size / 2)} />
    </span>
  );
}

/** A new invite: its name, 访客模式 (off at first, as an invite with none said was before
 *  2026-11-30: kumo's choice to confirm), a guest's folder groups; not made while a guest has none. */
export function NewInvite({ done }: { done: (id?: string) => void }) {
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const [guest, setGuest] = useState(false);
  const [given, setGiven] = useState<Given>(NOTHING);
  const [busy, setBusy] = useState(false);
  const ok = sendable(guest, given);
  const make = async () => {
    if (!ok) return;
    setBusy(true);
    try {
      const inv = await api.invite(name.trim(), guest, given.guilds);
      showSecret({ invite: inv, at: HERE });
      await qc.invalidateQueries({ queryKey: ["apps"] });
      done(inv.id);
    } catch (e) {
      toast(t("err.invite"), { error: true, description: nameError(e) });
      setBusy(false);
    }
  };
  return (
    <form
      className="flex flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        void make();
      }}
    >
      <Head face={<Pending />} name={t("manage.newInvite")} />
      <Block>
        <Field label={t("term.name")}>
          <input autoFocus={fine()} value={name} maxLength={12} onChange={(e) => setName(e.target.value)} aria-label={t("term.name")} className="no-ring h-9 w-full min-w-0 rounded-md bg-fill px-2.5 text-sm placeholder:text-ink-3" />
        </Field>
        <GuestField on={guest} onChange={setGuest} />
        <Unfold open={guest} bleed>
          <FolderPicker given={given} set={setGiven} />
        </Unfold>
      </Block>
      <div className="flex justify-end gap-2 pt-3">
        <SecondKey onClick={() => done()}>{t("me.cancel")}</SecondKey>
        <MainKey type="submit" busy={busy} disabled={!ok}>
          {t("manage.makeLink")}
        </MainKey>
      </div>
    </form>
  );
}

function InviteDetail({ i, gone }: { i: PendingInvite; gone: () => void }) {
  const qc = useQueryClient();
  const name = i.setup ? t("term.setup") : i.name || t("manage.unusedInvite");
  return (
    <div className="flex flex-1 flex-col">
      <Head
        face={<Pending />}
        name={name}
        figures={i.expiresAt ? <span>{t("term.until", { time: clock(i.expiresAt) })}</span> : undefined}
      />
      <InviteLink id={i.id} />
      <SureFoot label={t("term.revoke")} sure={t("term.revokeSure")} run={() => void revoke(qc, i.id, name).then(gone)} />
    </div>
  );
}

/** An invite's link, as the window draws a line: its copy key at the right of its name, the link
 *  on one line under it (sideways when long). Shown only where it was just
 *  made (the server keeps no link): after that, the state alone. */
function InviteLink({ id }: { id: string }) {
  const secret = useSecret();
  const inv = secret && "invite" in secret && secret.at === HERE && secret.invite.id === id ? secret.invite : null;
  if (!inv)
    return (
      <Block>
        <Field label={t("manage.link")}>
          <span className="text-ink-3">{t("manage.linkHidden")}</span>
        </Field>
      </Block>
    );
  return (
    <Block>
      <Field label={t("manage.link")}>
        <CopyKey text={inv.url} />
      </Field>
      <code data-secret className="no-bar block overflow-x-auto rounded-md bg-fill px-3 py-2 font-mono text-xs leading-5 whitespace-nowrap text-ink select-all">
        {inv.url}
      </code>
    </Block>
  );
}

export function LoginDetail({ l, computers = [], open: openComputer = () => {}, add }: { l: Login; computers?: App[]; open?: (id: string) => void; add?: () => void }) {
  const qc = useQueryClient();
  const me = useMe().data;
  // Not a guest: anyone's, all of it. A guest sees its own alone (ManagePage): no 访客模式 to
  // change, nothing removed, its name and face its profile's (PUT me/profile).
  const full = managesApps(me);
  const gh = useQuery(githubQ).data?.bindings.find((b) => b.member === l.id);
  // 添加电脑's line has a join code in it: asked for ahead of that page.
  const codeAhead = useAhead(add ? joinCodeAhead : undefined, []);
  const [open, setOpen] = useState<"" | "passkeys" | "github" | "devices" | "auth">("");
  const flip = (x: "passkeys" | "github" | "devices" | "auth") => setOpen((o) => (o === x ? "" : x));
  useQuery({ ...passkeysQ(l.id), enabled: !!me?.public }); // asked ahead: it unfolds whole
  useQuery({ ...devicesQ(l.id), enabled: !!me?.public || !!me?.local });
  const mine = l.id === me?.login;
  const face = useFacePick((b) => api.profile({ avatar: b }, full ? l.id : undefined).then(() => Promise.all([qc.invalidateQueries({ queryKey: ["apps"] }), mine && qc.invalidateQueries({ queryKey: ["me"] })])));
  // 访客模式, and a guest's folder groups: changed at once, what the server says of it under it.
  // Not one's own (kumo, 2026-12-07: making oneself a guest is never meant).
  const gst = useGuest(l);
  return (
    <div className="flex flex-1 flex-col">
      <Head
        face={
          mine ? (
            // One's own: on its corner the device this page runs on, its messages' badge (profile.tsx).
            <span className="relative grid">
              <AvatarKey label={t("term.avatar")} onClick={face.open} src={l.avatar} name={l.name} size={40} pattern={me?.id} />
              <DeviceKey />
            </span>
          ) : (
            <AvatarKey label={t("term.avatar")} onClick={face.open} src={l.avatar} name={l.name} size={40} />
          )
        }
        name={<Name id={l.id} name={l.name} fixed={!full && !mine} self={mine && !full} />}
        figures={
          <>
            {!l.approvedAt && <span>{t("apps.pending")}</span>}
            <span className="flex items-center gap-1.5"><Seen online={l.online} at={l.lastSeenAt || l.createdAt || 0} /></span>
          </>
        }
      />
      {face.crop}
      {face.input}
      {full && !mine && (
        <Block>
          <GuestField on={gst.now.guest} onChange={(on) => on !== gst.now.guest && void gst.put({ guest: on, ...NOTHING })} />
          <GuestLines note={{ error: gst.note.error }} />
          <Unfold open={gst.now.guest} bleed>
            <FolderPicker given={gst.now} set={(g) => void gst.put({ guest: true, ...g })} />
          </Unfold>
        </Block>
      )}
      <Block>
        {me?.public && (
          <>
            <Field label={t("manage.passkeys")} onClick={() => flip("passkeys")} open={open === "passkeys"}>
              {l.passkeys ? t("manage.count", { n: l.passkeys }) : <span className="text-ink-3">{t("manage.none")}</span>}
            </Field>
            <Unfold open={open === "passkeys"}>
              <PasskeysFold login={l} />
            </Unfold>
          </>
        )}
        {/* Its devices: a browser's, and this machine's own window's and ir's (本机登录). */}
        {(me?.public || me?.local) && (
          <>
            <Field label={t("devices.title")} onClick={() => flip("devices")} open={open === "devices"}>
              <DevicesCount login={l} />
            </Field>
            <Unfold open={open === "devices"}>
              <DevicesFold login={l} />
            </Unfold>
          </>
        )}
        {me?.public && (
          <>
            <Field label={t("auth.title")} onClick={() => flip("auth")} open={open === "auth"}>
              <AuthenticatorState login={l} />
            </Field>
            <Unfold open={open === "auth"}>
              <AuthenticatorFold login={l} />
            </Unfold>
          </>
        )}
        {(gh || mine) && (
          <>
          <Field label="GitHub" onClick={() => flip("github")} open={open === "github"}>
            {gh ? (
              <GitHubWho login={gh.login} avatar={gh.avatar} />
            ) : (
              <span className="text-ink-3">{t("manage.unbound")}</span>
            )}
          </Field>
          <Unfold open={open === "github"}>
            <GitHubFold member={l.id} mine={mine} />
          </Unfold>
          </>
        )}
      </Block>
      {/* Its computers (kumo, 2026-12-02), each opening its detail; one's own ends in 添加电脑. */}
      {(computers.length > 0 || add) && (
        <Block title={t("manage.computers")}>
          <ComputerRows computers={computers} open={openComputer} />
          {add && <AddItemRow id={`computer-add:${l.id}`} label={t("manage.addComputer")} onClick={add} extra={codeAhead} />}
        </Block>
      )}
      {/* Its removal at its foot, never one's own (kumo, 2026-12-03: a trash key by the name was
          odd, and offered for oneself). */}
      {full && !mine && (
        <SureFoot label={t("apps.removeLogin")} sure={t("term.revokeSure")} run={() => void revoke(qc, l.id, l.name)} />
      )}
    </div>
  );
}

/** A login's passkeys under their line: a new device's link first, then each one. */
function PasskeysFold({ login }: { login: Login }) {
  const { add } = usePasskeys(login);
  const mayBind = useQuery(devicesQ(login.id)).data?.mayBind;
  return (
    <div className="flex flex-col">
      <PasskeyList login={login} />
      {mayBind && <AddItemRow id={`passkey-add:${login.id}`} label={t("passkey.add")} onClick={() => void add()} />}
    </div>
  );
}


/** 新建 of Satori: a Satori Bot, an app made here by a name, its TOKEN for the Bot's adapter
 *  (kumo, 2026-12-02); made, its row chosen, its address and TOKEN shown there once (AppToken).
 *  done: the row made ("p:…"). */
function NewApp({ done }: { done: (row?: string) => void }) {
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  // Its face, picked (and cropped) before it is made: given to it as it is made.
  const [face, setFace] = useState<{ blob: Blob; url: string } | null>(null);
  const pick = useFacePick(async (b) => setFace((old) => (old && URL.revokeObjectURL(old.url), { blob: b, url: URL.createObjectURL(b) })));
  const ready = !!name.trim();
  const make = async () => {
    if (!ready) return;
    setBusy(true);
    try {
      // A face still being cropped: as it is framed (not lost for want of 完成).
      const avatar = (await pick.finish()) ?? face?.blob;
      const tok = await api.makeApp(name.trim());
      if (avatar) await api.profile({ avatar }, tok.app.id).catch((e) => toast(t("term.avatar"), { error: true, description: errText(e) }));
      showSecret({ token: tok, at: HERE });
      await qc.invalidateQueries({ queryKey: ["apps"] });
      done(`p:${tok.app.id}`);
    } catch (e) {
      toast(t("manage.create"), { error: true, description: nameError(e) });
      setBusy(false);
    }
  };
  return (
    <form
      className="flex flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        void make();
      }}
    >
      <Head face={<AvatarKey label={t("term.avatar")} onClick={pick.open} src={face?.url} name={name.trim() || "?"} size={40} />} name="Satori Bot" />
      {pick.crop}
      {pick.input}
      <Block>
        <Field label={t("term.name")}>
          <input autoFocus={fine()} value={name} maxLength={32} onChange={(e) => setName(e.target.value)} aria-label={t("term.name")} className="no-ring h-9 w-full min-w-0 rounded-md bg-fill px-2.5 text-sm" />
        </Field>
      </Block>
      <div className="flex justify-end gap-2 pt-3">
        <SecondKey onClick={() => done()}>{t("me.cancel")}</SecondKey>
        <MainKey type="submit" busy={busy} disabled={!ready}>
          {t("manage.create")}
        </MainKey>
      </div>
    </form>
  );
}

/** A box typed in on a field's line (新建's address and name). */
const FIELD_BOX = "no-ring h-9 w-full min-w-0 rounded-md bg-fill px-2.5 text-sm placeholder:text-ink-3";

/** 新建 of Link: a Link to another Iridium: its address, and the kinds of agent of this one
 *  offered there (none: linked all the same, kumo, 2026-12-05). It pairs there by a code, no
 *  TOKEN copied; who allows it there picks what that Iridium offers here in turn, and both are
 *  linked. done: the row made ("k:…"). */
function NewLink({ done }: { done: (row?: string) => void }) {
  const qc = useQueryClient();
  const [url, setUrl] = useState("");
  const [busy, setBusy] = useState(false);
  const { chosen, groups, rows: offerRows, picker } = useOffers();
  // What that Iridium is called here; none, its own name once paired.
  const named = useLinkName(t("link.ownName"), FIELD_BOX);
  // What this one asks by there; none, its own name (taken there: changed on its page, 重试).
  const [as, setAs] = useState("");
  const own = useApps().data?.ownName ?? "";
  const ready = !!hostOf(url);
  const make = async () => {
    if (!ready) return;
    setBusy(true);
    try {
      const l = await api.newLink({ url: address(url), offered: chosen, groups, ...(named.name ? { name: named.name } : {}), ...(as.trim() ? { as: as.trim() } : {}) });
      await qc.invalidateQueries({ queryKey: ["apps"] });
      done(`k:${l.id}`);
    } catch (e) {
      if (!named.refused(e)) toast(t("manage.create"), { error: true, description: errText(e) });
      setBusy(false);
    }
  };
  return (
    <form
      className="flex flex-col"
      onSubmit={(e) => {
        e.preventDefault();
        void make();
      }}
    >
      <Head face={<PeerFace size={40} />} name={t("manage.new")} />
      <Block>
        <Field label={t("manage.endpoint")}>
          <input autoFocus={fine()} value={url} onChange={(e) => setUrl(e.target.value)} aria-label={t("manage.endpoint")} placeholder="https://" inputMode="url" autoCapitalize="none" autoCorrect="off" spellCheck={false} className={FIELD_BOX} />
        </Field>
        <Field label={t("term.name")}>{named.input}</Field>
        <div className="px-2">{named.said}</div>
        <Field label={t("link.as")}>
          <AsBox value={as} set={setAs} hint={own} />
        </Field>
      </Block>
      <Block title={t("manage.shared")}>
        <div className="px-2">{offerRows}</div>
        {picker}
      </Block>
      <div className="flex justify-end gap-2 pt-3">
        <SecondKey onClick={() => done()}>{t("me.cancel")}</SecondKey>
        <MainKey type="submit" busy={busy} disabled={!ready}>
          {t("manage.create")}
        </MainKey>
      </div>
    </form>
  );
}

/** This Iridium's name at the other, typed (none: hint, what it asks by then). */
function AsBox({ value, set, hint }: { value: string; set: (v: string) => void; hint?: string }) {
  return <input value={value} maxLength={12} onChange={(e) => set(e.target.value)} placeholder={hint} aria-label={t("link.as")} autoCapitalize="none" autoCorrect="off" spellCheck={false} className={FIELD_BOX} />;
}

/** An address as typed, with its scheme: https unless it says. */
const address = (v: string) => (/^https?:\/\//i.test(v.trim()) ? v.trim() : `https://${v.trim()}`);
/** The host of an address being typed ("" none yet). */
const hostOf = (v: string) => {
  try {
    return v.trim() ? new URL(address(v)).hostname : "";
  } catch {
    return "";
  }
};
/** The other Iridium of a Link as an app here, once there is one. */
const peerOf = (l: ServerLink, apps?: App[]) => (l.app ? apps?.find((a) => a.id === l.app) : undefined);

/** How a Link stands, in a word: connected, its pairing (the code both sides show while a person
 *  there is to allow it), or cut off. */
function LinkState({ l }: { l: ServerLink }) {
  if (l.pairing === "pending") return <>{t("confirm.pairCode", { code: l.code ?? "" })}</>;
  // Its name refused there, or the other's here another app's: said as it is, never taken over.
  if (l.pairing === "refused" && l.refusal === "name_taken") return <span className="truncate text-err">{t("link.takenThere", { name: l.as ?? "" })}</span>;
  if (l.pairing === "refused" && l.refusal === "bad_name") return <span className="truncate text-err">{t("link.badThere", { name: l.as ?? "" })}</span>;
  if (l.pairing) return <>{t(l.pairing === "denied" ? "github.denied" : l.pairing === "expired" ? "github.expired" : l.pairing === "refused" ? "link.refused" : "top.connecting")}</>;
  if (l.taken) return <span className="truncate text-err">{t("link.takenHere", { name: l.name })}</span>;
  if (!l.connected) return <>{t(l.error ? "status.offline" : "top.connecting")}</>;
  return (
    <>
      <span className="size-1.5 shrink-0 rounded-full bg-run" aria-hidden />
      {t("link.connected")}
    </>
  );
}

/** A Link out to another Iridium: its address; while it pairs, the code to read to who allows it
 *  there, and once that ended without a TOKEN, 重试; the agents offered there, each as its login
 *  stands there; its removal at the foot (the channels kept here stay). */
export function LinkDetail({ l, peer, theirs }: { l: ServerLink; peer?: App; theirs: Login[] }) {
  const qc = useQueryClient();
  // The name it asks by there, changed before it asks again (taken there, say).
  const [as, setAs] = useState(l.as ?? "");
  const again = () =>
    void api.pairLink(l.id, as.trim() && as.trim() !== l.as ? as.trim() : undefined).then(
      () => qc.invalidateQueries({ queryKey: ["apps"] }),
      (e) => toast(t("public.retry"), { error: true, description: errText(e) }),
    );
  const remove = () =>
    void api.removeLink(l.id).then(
      () => qc.invalidateQueries({ queryKey: ["apps"] }),
      (e) => toast(t("apps.delete"), { error: true, description: errText(e) }),
    );
  const ended = !!l.pairing && l.pairing !== "pending" && l.pairing !== "asking";
  const [shared, setShared] = useState(false);
  // The folder groups shared there (docs/link.md "共享"), changed at once: drawn as picked, put
  // back if refused; changed elsewhere (another page), taken as the list says.
  const said = (l.groups ?? []).join(",");
  const [seen, setSeen] = useState(said);
  const [groups, setGroups] = useState<number[]>(l.groups ?? []);
  if (said !== seen) (setSeen(said), setGroups(l.groups ?? []));
  const putGroups = (gs: number[]) => {
    const before = groups;
    setGroups(gs);
    void api.patchLink(l.id, { groups: gs }).then(
      (v) => (setGroups(v.groups ?? gs), void qc.invalidateQueries({ queryKey: ["apps"] })),
      (e) => (setGroups(before), toast(t("guest.failed"), { error: true, description: errText(e) })),
    );
  };
  const offered = l.offered ?? [];
  // A kind of agent shared by its name, not its login's letters.
  const kinds = new Map<Agent, typeof offered>();
  for (const o of offered) {
    const a = (o.agent || "claude") as Agent;
    kinds.set(a, [...(kinds.get(a) ?? []), o]);
  }
  // The code last shown, drawn still while its line folds away.
  const [code, setCode] = useState(l.code ?? "");
  if (l.code && l.code !== code) setCode(l.code);
  return (
    <div className="flex flex-1 flex-col">
      {/* Its name here is its app's, this side's to choose (docs/link.md "名字"): renamed as any
          app is, once it is one. */}
      <Head
        face={<PeerFace src={peer?.avatar} size={40} />}
        name={peer ? <Name id={peer.id} name={peer.name} /> : l.name}
        figures={
          <span className="flex items-center gap-1.5">
            <LinkState l={l} />
          </span>
        }
      />
      <Block>
        <Field label={t("manage.endpoint")}>
          <span className="min-w-0 truncate select-all">{l.url}</span>
        </Field>
        <Unfold open={l.pairing === "pending"}>
          <Field label={t("manage.pairCode")}>
            <span className="font-mono text-2xl font-semibold tracking-[0.3em] text-ink tabular-nums">{code}</span>
          </Field>
        </Unfold>
        <Unfold open={ended}>
          <Field label={t("manage.pairing")}>
            <LinkState l={l} />
            <IconKey label={t("public.retry")} onClick={again} className="size-8">
              <RefreshCw size={15} />
            </IconKey>
          </Field>
          <Field label={t("link.as")}>
            <AsBox value={as} set={setAs} hint={l.as} />
          </Field>
          {l.pairing === "refused" && l.refusal !== "name_taken" && l.refusal !== "bad_name" && l.error && <p className="m-0 px-2 text-xs break-words text-err">{l.error}</p>}
        </Unfold>
      </Block>
      {/* Under its name, what it shares here (kumo, 2026-12-05: a page headed by the other Iridium
          lists what is the other's): its logins as an app here, a kind of agent by its mark. */}
      {theirs.length > 0 && (
        <Block title={t("manage.agents")}>
          {theirs.map((x) => {
            const kind = !x.avatar && AGENTS.includes(x.name as Agent) ? (x.name as Agent) : undefined;
            return <ItemRow key={x.id} id={`${l.id}/their/${x.id}`} face={kind ? <AgentFace a={kind} size={FACE} /> : <Avatar src={x.avatar} name={x.name} size={FACE} />} name={<span className="truncate">{kind ? agentName(kind) : x.name}</span>} line={x.approvedAt ? undefined : t("apps.pending")} />;
          })}
        </Block>
      )}
      {/* What it shares with this one (docs/link.md "共享"): its folder groups, each a block of
          its channels, read only. */}
      <SharedFrom app={l.app} peer={peer?.name ?? l.name} face={peer?.avatar} />
      {/* What this Iridium shares there, folded away under 共享: the kinds of agent (never a role:
          kumo, 2026-12-06), each as its login stands there; under them the folder groups (none
          at first). */}
      <Block>
        {/* Its own key, after a folder's of the sidebar in this alone (kumo, 2026-12-05): a small
            mark and the word, shut or open by the mark (its dots filled, the word in full ink);
            no chevron, no line under it. */}
        <button type="button" aria-expanded={shared} onClick={() => setShared(!shared)} className="no-ring flex h-8 items-center gap-2 self-start rounded-md px-2 text-sm pointer-coarse:h-10">
          <Share2 size={14} className={cn("transition-colors duration-(--dur-2)", shared ? "fill-current text-ink" : "text-ink-3")} />
          <span className={cn("transition-colors duration-(--dur-2)", shared ? "text-ink" : "text-ink-3")}>{t("manage.shared")}</span>
        </button>
        <Unfold open={shared}>
          {[...kinds].map(([agent, os]) => {
            // One row a kind (docs/node.md: what is offered is kinds of agent): logins of before
            // under other names (a role's, kumo 2026-12-07: Claude twice, Fable with Claude's
            // mark) folded into their kind's. Said only when not yet usable there.
            const pending = os.some((o) => o.state === "pending");
            const other = os.find((o) => o.state && o.state !== "ok" && o.state !== "pending")?.state;
            return <ItemRow key={agent} id={`${l.id}/${agent}`} face={<AgentFace a={agent} size={FACE} />} name={<span className="truncate">{agentName(agent)}</span>} line={pending ? t("apps.pending") : other} />;
          })}
          <GroupPicker picked={groups} set={putGroups} />
        </Unfold>
      </Block>
      <SureFoot label={t("apps.delete")} sure={t("term.revokeSure")} run={remove} />
    </div>
  );
}

/** What another Iridium (app, an app here) shares with this one over a Link (docs/link.md
 *  "共享"): a block a folder group, titled by its name, its channels in it; one pressed opens its
 *  messages, read only, in a window over this one (shared.tsx). Nothing shared, nothing drawn. */
function SharedFrom({ app, peer, face }: { app?: string; peer: string; face?: string }) {
  const sh = useShared(app);
  const reading = useReading();
  // How many more each group shows, opened by hand (FOLD_STEP a press).
  const [more, setMore] = useState<Record<number, number>>({});
  if (!sh || !app) return null;
  return (
    <>
      {sh.groups.map((g) => {
        const rows = inGroup(sh, g.id);
        // As a folder of the sidebar: the latest few, the rest under "还有 N 个" (foldMore).
        const f = foldMore(rows, () => false, more[g.id] ?? 0);
        return (
          <Block key={g.id} title={g.name}>
            {rows.length ? f.shown.map((s) => <SharedRow key={s.id} app={app} s={s} open={() => reading.open({ app, peer, face, id: s.id, name: titleOf(s) })} />) : <p className="m-0 flex h-9 items-center px-2 text-sm text-ink-3">{t("shared.none")}</p>}
            {(f.rest > 0 || f.less) && (
              <ItemRow
                id={`shared/${app}/${g.id}/more`}
                face={
                  <Disc>
                    <Ellipsis size={16} className="text-ink-3" />
                  </Disc>
                }
                name={<span className="text-ink-3">{f.rest ? t("nav.more", { n: f.rest }) : t("nav.less")}</span>}
                onClick={() => setMore({ ...more, [g.id]: f.rest ? (more[g.id] ?? 0) + FOLD_STEP : 0 })}
              />
            )}
          </Block>
        );
      })}
      <SharedWindow at={reading.at} shut={reading.shut} />
    </>
  );
}

/** A channel shared here: its agent's mark (none: a channel's), its name, when it last changed;
 *  its newest page fetched as it is drawn (idle), pointed at and pressed. */
function SharedRow({ app, s, open }: { app: string; s: Session; open: () => void }) {
  const kind = (s.agents?.[0]?.agent || s.agent || undefined) as Agent | undefined;
  const get = useAhead(() => void pageAhead(app, s.id), [app, s.id]);
  const face = kind ? (
    <AgentFace a={kind} size={FACE} />
  ) : (
    <Disc>
      <Hash size={16} />
    </Disc>
  );
  return <ItemRow id={`shared/${app}/${s.id}`} face={face} name={<span className="truncate">{titleOf(s)}</span>} line={ago(s.updatedAt)} onClick={open} extra={get} />;
}

/** One line to copy: its name and copy key, the text under it on one line (sideways when long),
 *  as an invite's link is drawn. */
function CopyLine({ label, text, secret, keys }: { label: string; text: string; secret?: boolean; keys?: ReactNode }) {
  return (
    <>
      <Field label={label}>
        <span className="flex-1" />
        <CopyKey text={text} />
        {keys}
      </Field>
      <code data-secret={secret ? "" : undefined} className="no-bar block overflow-x-auto rounded-md bg-fill px-3 py-2 font-mono text-xs leading-5 whitespace-nowrap text-ink select-all">
        {text}
      </code>
    </>
  );
}

/** An app's address and TOKEN (kumo, 2026-12-02: a Bot fills them in its Satori adapter): the
 *  address always, the public origin when there is one, else this page's; the TOKEN only as it was
 *  just made or renewed, once (the server keeps none to show); 重新生成 as a SureKey. */
function AppToken({ a }: { a: App }) {
  const secret = useSecret();
  const origin = usePublic()?.origin || location.origin;
  const tok = secret && "token" in secret && secret.at === HERE && secret.token.app.id === a.id ? secret.token.token : "";
  const renew = () =>
    void api.renewAppToken(a.id).then(
      (r) => showSecret({ token: { app: a, token: r.token }, at: HERE }),
      (e) => toast(t("manage.renewToken"), { error: true, description: errText(e) }),
    );
  const key = (
    <SureKey label={t("manage.renewToken")} sure={t("manage.renewSure")} run={renew} className="size-8">
      <RefreshCw size={15} />
    </SureKey>
  );
  return (
    <Block>
      <CopyLine label={t("manage.endpoint")} text={origin} />
      {tok ? (
        <>
          <CopyLine label={t("manage.token")} text={tok} secret keys={key} />
          <p className="m-0 pt-1 text-xs text-ink-3">{t("manage.once")}</p>
        </>
      ) : (
        <Field label={t("manage.token")}>
          <span className="flex-1 text-right text-ink-3">{t("manage.linkHidden")}</span>
          {key}
        </Field>
      )}
    </Block>
  );
}

export function AppDetail({ a, logins }: { a: App; logins: Login[] }) {
  const qc = useQueryClient();
  const face = useFacePick((b) => api.profile({ avatar: b }, a.id).then(() => qc.invalidateQueries({ queryKey: ["apps"] })));
  return (
    <div className="flex flex-1 flex-col">
      <Head
        face={<AvatarKey label={t("term.avatar")} onClick={face.open} src={a.avatar} name={a.name} size={40} />}
        name={<Name id={a.id} name={a.name} />}
        figures={
          <span className="flex items-center gap-1.5">
            <Seen online={a.online} at={a.lastSeenAt || a.createdAt || 0} />
          </span>
        }
      />
      {face.crop}
      {face.input}
      <AppToken a={a} />
      {a.type === "iridium" && <SharedFrom app={a.id} peer={a.name} face={a.avatar} />}
      {/* One login: the app is one bot, its face and name the head's (kumo, 2026-12-02). Several
          (an app that brought them): each a row, its face changed by pressing it, removed by its
          trash key. */}
      {logins.length > 1 && (
        <Block title={t("manage.logins")}>
          {logins.map((l) => (
            <AppLoginRow key={l.id} a={a} l={l} />
          ))}
        </Block>
      )}
      <SureFoot label={t("apps.delete")} sure={t("term.revokeSure")} run={() => void revoke(qc, a.id, a.name)} />
    </div>
  );
}

/** A login of an app (not ir_web's) among several in its app's detail, a row as the identity
 *  page's (ItemRow): its face, changed as any face is (useFacePick, PUT …/logins/{login}/avatar);
 *  its removal (by "<app>/<login>": its bare id named an app of that name, or none) at the right. */
function AppLoginRow({ a, l }: { a: App; l: Login }) {
  const qc = useQueryClient();
  const face = useFacePick((b) => api.loginFace(a.id, l.id, b).then(() => qc.invalidateQueries({ queryKey: ["apps"] })));
  return (
    <>
      <ItemRow
        id={`${a.id}/${l.id}`}
        face={<AvatarKey label={t("term.avatar")} onClick={face.open} src={l.avatar} name={l.name} size={FACE} />}
        name={<span className="truncate">{l.name}</span>}
        line={<Seen online={l.online} at={l.lastSeenAt || l.createdAt || 0} />}
        end={
          <SureKey label={t("apps.removeLogin")} sure={t("term.revokeSure")} run={() => void revoke(qc, `${a.id}/${l.id}`, l.name)} className="size-8">
            <Trash2 size={15} />
          </SureKey>
        }
      />
      {face.crop}
      {face.input}
    </>
  );
}

// --- 电脑 ---

/** The computers, the host first: each pairing one of its own (docs/node.md "名字"). */
function useComputers(): App[] {
  const apps = useApps().data?.apps ?? [];
  return [...apps.filter((a) => a.host), ...apps.filter((a) => !a.host && isComputer(a))];
}

const osName = (m?: Computer) => (m?.os ? (systems[m.os] ?? m.os) : "");

/** Computers as rows of a detail (a person's, Iridium's): face, name, online or last seen and the
 *  system, no version (docs/前端设计规范.md "电脑列表"); pressed, its detail. */
function ComputerRows({ computers, open, owners }: { computers: App[]; open: (id: string) => void; owners?: boolean }) {
  return computers.map((a) => <ComputerRow key={a.id} a={a} open={open} owner={owners} />);
}

/** A computer's row. Iridium's: pointed at or pressed, its quota read again for its detail
 *  (useRefreshQuota). owner: whose it is in its line (the 电脑 row's list, everyone's). */
function ComputerRow({ a, open, owner }: { a: App; open: (id: string) => void; owner?: boolean }) {
  const refreshQuota = useRefreshQuota(a.computer?.agents);
  const refresh = () => a.host && refreshQuota();
  return (
    <ItemRow
      id={`computer:${a.id}`}
      face={<ComputerFace a={a} size={FACE} />}
      name={<span className="truncate">{a.host ? "Iridium" : a.name}</span>}
      line={
        <>
          {!a.host && <Seen online={a.online} at={Math.max(a.computer?.seenAt ?? 0, a.lastSeenAt ?? 0) || a.createdAt || 0} />}
          <span>{osName(a.computer)}</span>
          {owner && a.owner && <span>{a.owner.name}</span>}
        </>
      }
      onClick={() => open(a.id)}
      extra={ahead(refresh)}
    />
  );
}

function ComputerFace({ a, size }: { a: App; size: number }) {
  return a.host ? <ServerFace size={size} /> : <Avatar src={a.avatar} name={a.name} size={size} />;
}

function ComputerDetail({ a }: { a: App }) {
  const qc = useQueryClient();
  const me = useMe().data;
  const logins = useApps().data?.logins;
  const owner = logins?.find((l) => ofWeb(l) && l.id === a.owner?.id);
  const grant = useGrant(a);
  const [folders, setFolders] = useState(false);
  const face = useFacePick((b) => api.profile({ avatar: b }, a.id).then(() => qc.invalidateQueries({ queryKey: ["apps"] })));
  const hostFace = useFacePick((b) => api.serverFace(b), t("apps.serverFace"));
  const m = a.computer;
  const may = !a.host && !!m?.grant && a.online;
  // Iridium's accounts' quota (kumo, 2026-12-04): what was read, read again as it opens.
  const quota = quotaRead(useQuota()).length > 0 && !!a.host;
  const refresh = useRefreshQuota(m?.agents);
  useEffect(() => void (a.host && refresh()), [a.id]); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <div className="flex flex-1 flex-col">
      <Head
        face={
          a.host ? (
            <Tip label={t("apps.serverFace")}>
              <button type="button" aria-label={t("apps.serverFace")} onClick={hostFace.open} className="group g-press grid shrink-0 rounded-full">
                <ServerFace size={40} over={<FaceChangeOver size={40} />} />
              </button>
            </Tip>
          ) : (
            <AvatarKey label={t("term.avatar")} onClick={face.open} src={a.avatar} name={a.name} size={40} />
          )
        }
        name={a.host ? "Iridium" : <Name id={a.id} name={a.name} />}
        figures={
          <>
            {a.id === me?.app && !a.host && <span>{t("term.this")}</span>}
            {!a.host && (
              <span className="flex items-center gap-1.5">
                <Seen online={a.online} at={Math.max(m?.seenAt ?? 0, a.lastSeenAt ?? 0) || a.createdAt || 0} />
              </span>
            )}
            {m?.latency ? <span>{m.latency} ms</span> : null}
            <span>{osName(m)}</span>
            {/* Its executor older than this Iridium (api.Computer.stale): it follows as what runs
                there ends; one before v0.2.91 with no terminal never does. */}
            {m?.stale && <span>{t("computer.stale", { v: m.stale })}</span>}
          </>
        }
      />
      {face.crop}
      {hostFace.crop}
      {face.input}
      {hostFace.input}
      <Block>
        {m && m.agents.length > 0 && (
          <AgentLines>
            {m.agents.map((x) => (
              <AgentLine key={x.agent} a={x.agent} />
            ))}
          </AgentLines>
        )}
        {!a.host && m && (
          <Field label={t("apps.shell")}>
            {may ? <Switch label={t("apps.shell")} on={!!m.shell} onChange={(on) => void grant({ shell: on })} /> : <span className={m.shell ? "" : "text-ink-3"}>{m.shell ? t("manage.on") : t("manage.off")}</span>}
          </Field>
        )}
        {!a.host && m && (
          <Field label={t("manage.folders")}>
            <span className="min-w-0 truncate">{m.roots?.length ? m.roots.join("、") : t("grant.allFolders")}</span>
            {may && (
              <IconKey label={t("grant.addFolder")} onClick={() => setFolders(true)} className="size-7">
                <FolderOpen size={14} />
              </IconKey>
            )}
          </Field>
        )}
        {folders && m && <OpenFolder a={a} m={m} grant={grant} done={() => setFolders(false)} />}
      </Block>
      {/* Read for the first time as it opens: slides open, pushing nothing at once. */}
      <div className={cn("grid transition-[grid-template-rows,opacity] duration-(--dur-3) ease-(--ease-out)", quota ? "grid-rows-[1fr]" : "grid-rows-[0fr] opacity-0")}>
        <div className="min-h-0 overflow-hidden">
          <section className="flex flex-col py-2">
            <span className="pt-1 text-[length:calc(11px*var(--s))] leading-4 text-ink-4">{t("quota.title")}</span>
            {a.host && <AccountsQuota className="px-2 pt-2 pb-1" />}
          </section>
        </div>
      </div>
      {/* Its terminals (docs/term.md): a shell opened where command lines run, by who may. */}
      <TermRows computer={a.id} may={mayShell(a, me)} />
      <Block>
        {!a.host && m && (
          <Field label={t("manage.owner")}>
            <span className="min-w-0 truncate">{a.owner ? (owner?.name ?? a.owner.name) : <span className="text-ink-3">{t("manage.none")}</span>}</span>
            {me?.login && (
              <SecondKey onClick={() => void setOwner(qc, a.id, a.owner?.id === me.login ? { clear: true } : {})}>{a.owner?.id === me.login ? t("apps.notMine") : t("apps.mine")}</SecondKey>
            )}
          </Field>
        )}
      </Block>
      {!a.host && (
        <SureFoot label={t("apps.deleteComputer")} sure={t("term.revokeSure")} run={() => void revoke(qc, a.id, a.name)} />
      )}
    </div>
  );
}

// --- Agent ---

/** An agent's settings at Iridium's computer, in its kind's detail: "sync new sessions" toggle
 *  (bidirectional with the host app) and, only when the local host app is neither connected nor
 *  auto-discovered, the manual install path fallback. */
function AgentComputerFold({ agent, info }: { agent: Agent; info: ExecAgent }) {
  const qc = useQueryClient();
  const [syncOn, setSyncOn] = useState(!!info.sync);
  const [savingSync, setSavingSync] = useState(false);
  const [pathVal, setPathVal] = useState(info.path ?? "");
  const [savingPath, setSavingPath] = useState(false);

  // Follow live updates from the host app (e.g. toggled on Desktop).
  const [seenSync, setSeenSync] = useState(info.sync);
  if (info.sync !== seenSync) {
    setSeenSync(info.sync);
    setSyncOn(!!info.sync);
  }
  const [seenPath, setSeenPath] = useState(info.path);
  if (info.path !== seenPath) {
    setSeenPath(info.path);
    setPathVal(info.path ?? "");
  }

  const toggleSync = async (next: boolean) => {
    setSyncOn(next);
    setSavingSync(true);
    try {
      const got = await api.putAgentConfig(agent, { sync: next });
      if (got.sync !== undefined) setSyncOn(got.sync);
      void qc.invalidateQueries({ queryKey: ["apps"] });
    } catch (e) {
      setSyncOn(!next);
      toast(t("err.config"), { error: true, description: errText(e) });
    } finally {
      setSavingSync(false);
    }
  };

  const dirty = pathVal.trim() !== (info.path ?? "").trim();
  const savePath = async () => {
    if (!dirty || savingPath) return;
    setSavingPath(true);
    try {
      const got = await api.putAgentConfig(agent, { path: pathVal.trim() });
      setPathVal(got.path ?? "");
      void qc.invalidateQueries({ queryKey: ["apps"] });
      toast(t("manage.saved"));
    } catch (e) {
      toast(t("err.config"), { error: true, description: errText(e) });
    } finally {
      setSavingPath(false);
    }
  };

  return (
    <>
      {info.sync !== undefined && (
        <Field label={t("manage.syncNew")}>
          <Switch on={syncOn} disabled={savingSync} onChange={(v) => void toggleSync(v)} label={t("manage.syncNew")} />
        </Field>
      )}
      {info.pathNeeded && (
        <div className="flex flex-col gap-1.5 px-2 py-2 sm:flex-row sm:items-center sm:gap-3">
          <label htmlFor={`path-${agent}`} className="shrink-0 text-sm whitespace-nowrap">
            {t("manage.desktopPath")}
          </label>
          <div className="flex min-w-0 flex-1 items-center gap-1.5 sm:justify-end">
            <input
              id={`path-${agent}`}
              type="text"
              value={pathVal}
              disabled={savingPath}
              placeholder={t("manage.desktopPathPlaceholder")}
              onChange={(e) => setPathVal(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && void savePath()}
              className="h-8 min-w-0 flex-1 rounded-md bg-fill px-2.5 font-mono text-xs text-ink placeholder:text-ink-3 sm:max-w-77.5"
            />
            {dirty && (
              <button
                type="button"
                disabled={savingPath}
                onClick={() => void savePath()}
                className="g-press h-8 shrink-0 rounded-md bg-ink px-2.5 text-xs font-medium text-paper disabled:opacity-50"
              >
                {t("manage.save")}
              </button>
            )}
          </div>
        </div>
      )}
    </>
  );
}

