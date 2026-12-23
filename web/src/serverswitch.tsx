// 切换服务器 (kumo, 2026-12-22): at the top of the settings, whose they are: this Iridium's, or a
// linked one's (server.tsx), as this login's row on that Iridium's Link lets it, or a computer of
// one's own with no Link (kumo, 2026-12-23: every machine is here, Link or no Link).
import { Menu } from "@base-ui/react/menu";
import { Check, ChevronsUpDown, LoaderCircle } from "lucide-react";
import { use, useRef, useState } from "react";
import { ComputerCtx, useServer } from "./at";
import { queryClient } from "./api/client";
import { useQuery } from "./api/query";
import type { App, Apps, Me } from "./api/types.gen";
import { appsQ, isComputer, meQ, settingsQ } from "./data";
import { t } from "./i18n";
import { orderByLink } from "./linkorder";
import { accessQ } from "./machineroster";
import { ComputerFace } from "./machines";
import { NODE_TYPE } from "./node";
import { ahead } from "./prefetch";
import { isMember, serverAhead, serversAhead } from "./server";
import { cn, MENU_ITEM, MenuPortal, PeerFace, ServerFace } from "./ui";

/** A server the settings may be of. id: "" this Iridium; a computer with no Link, "c:<its app>".
 *  member: this login is a Member there. inOnly: linked from its side alone, not to be asked. computer: the one of this login's own at that machine. */
export type Server = { id: string; name: string; avatar?: string; online: boolean; member: boolean; inOnly?: boolean; current: boolean; computer?: App };

/** The computer an entry's ID names ("" a server's). */
export const computerOf = (id: string) => (id.startsWith("c:") ? id.slice(2) : "");

/** at: the entry shown. A machine linked and connected as a computer too is one entry: the
 *  Iridium's while its settings may be read, else the computer's. */
function listed(at: string, d?: Apps | null, me?: Me | null, order?: string[]): Server[] {
  const own = (d?.apps ?? []).filter((a) => isComputer(a) && !a.host && !!me?.login && a.owner?.id === me.login);
  const nodes = orderByLink((d?.apps ?? []).filter((a) => a.type === NODE_TYPE), order, (a) => a.id).map((a) => ({ a, computer: own.find((c) => c.node === a.id), open: !!a.online && isMember(a) && !a.inOnly }));
  const joined = new Set(nodes.flatMap((n) => (n.computer && (n.open || n.a.id === at) ? [n.computer.id] : [])));
  return [
    { id: "", name: d?.ownName || t("settings.local"), online: true, member: true, current: !at },
    ...nodes
      .filter((n) => !n.computer || joined.has(n.computer.id))
      .map(({ a, computer }) => ({
        id: a.id,
        name: a.name,
        ...(a.avatar ? { avatar: a.avatar } : {}),
        online: !!a.online,
        member: isMember(a),
        ...(a.inOnly ? { inOnly: true } : {}),
        current: a.id === at,
        ...(computer ? { computer } : {}),
      })),
    ...own.filter((c) => !joined.has(c.id)).map((c) => ({ id: `c:${c.id}`, name: c.name, online: true, member: true, current: `c:${c.id}` === at, computer: c })),
  ];
}

/** Why its settings are not to be shown; "" they are. */
export const serverOff = (s: Server) => (!s.online ? t("server.offline") : s.inOnly ? t("server.inOnly") : !s.member ? t("server.noMember") : "");

/** Always this Iridium's own list, in a linked one's settings (server.tsx) too. */
export function useServers(): Server[] {
  const server = useServer();
  const computer = use(ComputerCtx);
  const apps = useQuery(appsQ, queryClient).data;
  const me = useQuery(meQ, queryClient).data;
  const order = useQuery(settingsQ, queryClient).data?.linkOrder;
  return listed(computer ? `c:${computer}` : server, apps, me, order);
}

/** Entry id is a computer's that is no longer this login's own, or no longer connected here at all. */
export function useGone(id: string): boolean {
  const computer = computerOf(id);
  const apps = useQuery({ ...appsQ, enabled: !!computer }, queryClient).data;
  const me = useQuery({ ...meQ, enabled: !!computer }, queryClient).data;
  return !!computer && !!apps && !!me && !apps.apps.some((a) => a.id === computer && a.owner?.id === me.login);
}

const face = (s: Server, size: number) => (computerOf(s.id) && s.computer ? <ComputerFace a={s.computer} size={size} /> : s.id ? <PeerFace src={s.avatar} id={s.id} name={s.name} size={size} /> : <ServerFace here size={size} />);

/** The settings' first row (kumo, 2026-12-22: the server switched to and its own page are one row):
 *  the server they are of, its name opening its page (page), the arrows at its right the servers.
 *  With no page (one not let see it), the whole row is the servers' key. No Link: no arrows. */
export function ServerPick({ onServer, page }: { onServer?: (node: string) => void | Promise<void>; page?: { selected: boolean; open: () => void; update?: boolean; extra?: Record<string, unknown> } }) {
  const servers = useServers();
  const row = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const pick = (id: string) => {
    setBusy(true);
    void Promise.resolve(onServer?.(id)).finally(() => setBusy(false));
  };
  const now = servers.find((s) => s.current);
  const more = !!onServer && servers.length > 1;
  if (!now || (!page && !more)) return null;
  const who = (
    <>
      {face(now, 24)}
      <span className="min-w-0 flex-1 truncate text-md leading-5 font-medium text-ink">{now.name}</span>
      {page?.update && <span className="size-1.5 shrink-0 rounded-full bg-err" aria-label={t("settings.updateReady")} />}
    </>
  );
  const whole = "flex h-9.5 w-full min-w-0 cursor-default items-center gap-2 rounded-md px-2 text-left transition-colors select-none pointer-coarse:h-11";
  const arrows = busy ? <LoaderCircle size={14} className="shrink-0 animate-spin text-ink-3" aria-hidden /> : <ChevronsUpDown size={14} className="shrink-0 text-ink-3" aria-hidden />;
  return (
    <Menu.Root open={open} onOpenChange={setOpen}>
      <div ref={row} className="relative mb-0.5">
        {page && (
          <button
            type="button"
            role="treeitem"
            data-flip="settings:ir"
            aria-selected={page.selected}
            aria-label={now.name}
            onClick={page.open}
            className={cn(whole, more && "pr-10", page.selected ? "g-picked-row [--row-bg:var(--picked)]" : "hover:g-picked-row hover:[--row-bg:var(--picked)]")}
            {...page.extra}
          >
            {who}
          </button>
        )}
        {more && (
          <Menu.Trigger
            aria-label={t("server.pick")}
            data-server-pick=""
            {...ahead(() => serversAhead(queryClient.getQueryData<Apps>(appsQ.queryKey)))}
            className={
              page
                ? "g-press absolute top-1/2 right-1 grid size-7.5 -translate-y-1/2 place-items-center rounded-md hover:bg-fill data-popup-open:bg-fill pointer-coarse:size-9"
                : cn(whole, "hover:g-picked-row hover:[--row-bg:var(--picked)] data-popup-open:g-picked-row data-popup-open:[--row-bg:var(--picked)]")
            }
          >
            {!page && who}
            {arrows}
          </Menu.Trigger>
        )}
      </div>
      <MenuPortal>
        <Menu.Positioner anchor={row} side="bottom" align="start" sideOffset={4} collisionPadding={8} className="z-50">
          <Menu.Popup className="g-unfold glass thick float no-bar max-h-(--available-height) w-[max(14rem,var(--anchor-width))] overflow-y-auto rounded-lg p-1.5 text-ink outline-none">
            {servers.map((s) => {
              const off = serverOff(s);
              return (
                <Menu.Item key={s.id} disabled={!!off} aria-current={s.current || undefined} onClick={() => !s.current && pick(s.id)} {...ahead(() => (s.computer && void queryClient.prefetchQuery(accessQ(s.computer.id)), !off && !computerOf(s.id) && void serverAhead(s.id, true)))} className={cn(MENU_ITEM, "h-10 gap-2")}>
                  <span className={cn("inline-flex shrink-0", off && "opacity-50 grayscale")}>{face(s, 22)}</span>
                  <span className={cn("min-w-0 flex-1 truncate", off && "text-ink-3")}>{s.name}</span>
                  {off ? <span className="shrink-0 text-xs text-ink-3">{off}</span> : s.current && <Check size={14} className="shrink-0" aria-hidden />}
                </Menu.Item>
              );
            })}
          </Menu.Popup>
        </Menu.Positioner>
      </MenuPortal>
    </Menu.Root>
  );
}
