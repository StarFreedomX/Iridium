// A channel's members as the page asks for them (docs/channels.md), apart from what draws them:
// a chat needs them to know whether the one looking is of its people.
import { useQueryClient, type QueryClient } from "@tanstack/react-query";
import { useQuery } from "../../api/query";
import { useEffect, useRef, useState } from "react";
import { api } from "../../api/client";
import type { ChannelMembers, Memory, Profile, SessionState } from "../../api/types.gen";
import { hostPersonasQ } from "../../persona";
import { prefetchRoles } from "../../roles";
import { getCarried, onCarried, useCarried } from "../../store";
import { useApps, useMe } from "../../data";
import { userOf } from "./lib";
import { isFar, nodeOf, type Nodes } from "../../node";
import { agentOfRecord } from "../../who";

/** A member's card as the daemon has it (GET members/{who}), the one query of it for whoever
 *  reads it or asks it ahead: who, an agent's "agent:<session>", a person's login or app id. None
 *  for a node's user or agent (docs/node.md "目标"): its card is the node's, drawn from what the
 *  channel gave (enabled false; cardAhead skips it). */
export const cardQ = (who: string, apps?: Nodes) => ({ queryKey: ["card", who], queryFn: () => api.memberCard(who), staleTime: 5_000, retry: false, enabled: !!who && !nodeOf(who, apps) });
/** who's card asked ahead, as cardQ says (not a node's member's). */
export function cardAhead(qc: QueryClient, who: string, apps?: Nodes) {
  const q = cardQ(who, apps);
  if (q.enabled) void qc.prefetchQuery(q);
}

/** The states of these sessions, as carried; drawn again as any of them changes. */
export function useStates(ids: string[]): (SessionState | undefined)[] {
  const [, redraw] = useState(0);
  const key = ids.join(" ");
  useEffect(() => onCarried((k) => k.startsWith("session:") && ids.includes(k.slice(8)) && redraw((n) => n + 1)), [key]);
  return ids.map((id) => getCarried<SessionState>(`session:${id}`));
}

/** A channel's members (GET …/members), asked again whenever any channel's members change (the
 *  carried "channels") or sig does (what its agents run as). */
export function useMembers(id: string, sig = "") {
  const seq = useCarried<number>("channels");
  // An app or a login come, gone or renamed (data.ts useApps): the apps and logins among its
  // people are read with its members.
  const terminals = useCarried<number>("terminals");
  const qc = useQueryClient();
  // Those just asked for (by another part of the page, or come with the first screen) are not
  // asked for again as each part that reads them is drawn.
  const q = useQuery({ queryKey: ["members", id], queryFn: () => api.members(id), staleTime: 5_000, retry: false });
  const first = useRef(true);
  useEffect(() => {
    if (first.current) return void (first.current = false);
    void qc.invalidateQueries({ queryKey: ["members", id] });
  }, [seq, terminals, sig, id, qc]);
  // Its members' cards asked ahead, its agents' and its people's (and the one looking's, the
  // face of what is said from here): a card pressed open at a face is drawn whole, its intro,
  // background and keys not come a moment after, the card grown (docs/前端设计规范.md "弹窗、页面
  // 打开时就是完整的").
  const data = q.data as ChannelMembers | undefined;
  const self = useMe().data?.id;
  const apps = useApps().data?.apps;
  // A node's channel: its members' cards are the node's, none asked here.
  const who = data ? [...(self ? [self] : []), ...(isFar(id) ? [] : data.members.map((m) => (m.session ? m.member : userOf(m.member))))].join(" ") : "";
  useEffect(() => {
    for (const w of who ? new Set(who.split(" ")) : []) cardAhead(qc, w, apps);
  }, [who, apps, qc]);
  return q.data as ChannelMembers | undefined;
}

/** Whether the one looking may speak, answer and change the members: not while the members say it
 *  is not one of the people. Not known yet: it may (the server refuses what it may not). */
export const mayAct = (m?: Pick<ChannelMembers, "joined">) => m?.joined !== false;

/** 编辑资料's profile of a channel (agent: of its agent there): an agent's is its card, the one its
 *  face opens (["card", "agent:<session>"]), had already. */
export const profileQ = (channel: string, agent?: string) => ({
  queryKey: ["profile", channel, agent ?? ""],
  queryFn: () => (agent ? api.memberCard(agentOfRecord(agent)).then((c): Profile => c) : (api.channelProfile(channel) as unknown as Promise<Profile>)),
  retry: false,
});
export const memoryQ = (session: string) => ({ queryKey: ["memory", session], queryFn: (): Promise<Memory[]> => api.memory(session), retry: false });

/** What 编辑资料 draws (edit.tsx EditBody), asked before it is pressed: as the card it is a key of
 *  opens, and as that key is pointed at (prefetch.ts useAhead). session: the agent's, or the
 *  session the channel is. */
export function prefetchEdit(qc: QueryClient, channel: string, session?: string, agent?: boolean) {
  const card = agent && session ? qc.getQueryData<Profile>(cardQ(agentOfRecord(session)).queryKey) : undefined;
  if (card && !qc.getQueryData(profileQ(channel, session).queryKey)) qc.setQueryData(profileQ(channel, session).queryKey, card);
  void qc.prefetchQuery({ ...profileQ(channel, agent ? session : undefined), staleTime: 5_000 });
  if (session) void qc.prefetchQuery({ ...memoryQ(session), staleTime: 5_000 });
  prefetchRoles();
  if (agent) void qc.prefetchQuery(hostPersonasQ);
}
