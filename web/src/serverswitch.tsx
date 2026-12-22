// 切换服务器 (kumo, 2026-12-22): at the top of the settings, whose they are: this Iridium's, or a
// linked one's, looked at in a frame (at.ts) as this login's row on that Iridium's Link lets it.
import { Menu } from "@base-ui/react/menu";
import { Check, ChevronsUpDown } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { WinKeys } from "./appkey";
import { AT, FAR, type FrameWord } from "./at";
import { api } from "./api/client";
import { useQuery } from "./api/query";
import type { Apps } from "./api/types.gen";
import { useApps, useSettings } from "./data";
import { t } from "./i18n";
import { useApp } from "./irapp";
import { orderByLink } from "./linkorder";
import { NODE_TYPE } from "./node";
import { SETTINGS_TABS, type SettingsTab } from "./route";
import { cn, MENU_ITEM, MenuPortal, PeerFace, ServerFace } from "./ui";

/** A server the settings may be of. id: "" this Iridium. member: this login is a Member there. */
export type Server = { id: string; name: string; avatar?: string; online: boolean; member: boolean; current: boolean };

const listed = (d?: Apps | null, order?: string[]): Server[] => [
  { id: "", name: d?.ownName || t("settings.local"), online: true, member: true, current: !AT },
  ...orderByLink((d?.apps ?? []).filter((a) => a.type === NODE_TYPE), order, (a) => a.id).map((a) => ({
    id: a.id,
    name: a.name,
    ...(a.avatar ? { avatar: a.avatar } : {}),
    online: !!a.online,
    member: !!(a.linkGrant?.admin && a.linkGrant.bash),
    current: a.id === AT,
  })),
];

/** This Iridium's own list of them, for the frame's page, whose own apps are the other's. */
export const serversQ = {
  queryKey: ["servers"],
  queryFn: async () => {
    const [apps, settings] = await Promise.all([api.appsHere(), api.settingsHere().catch(() => null)]);
    return { apps, order: settings?.linkOrder };
  },
  staleTime: 10_000,
};

export function useServers(): Server[] {
  const own = useApps().data;
  const order = useSettings().data?.linkOrder;
  const here = useQuery({ ...serversQ, enabled: FAR }).data;
  return FAR ? listed(here?.apps, here?.order) : listed(own, order);
}

const face = (s: Server, size: number) => (s.id ? <PeerFace src={s.avatar} id={s.id} name={s.name} size={size} /> : <ServerFace here size={size} />);

/** The key at the list's top: whose settings these are; pressed, the servers. None with no Link. */
export function ServerPick({ onServer }: { onServer: (node: string, tab?: SettingsTab) => void }) {
  const servers = useServers();
  const now = servers.find((s) => s.current);
  if (servers.length < 2 || !now) return null;
  return (
    <Menu.Root>
      <Menu.Trigger
        aria-label={t("server.pick")}
        data-server-pick=""
        className="g-press g-field flex h-10 w-full min-w-0 items-center gap-2 rounded-lg px-2 text-left hover:g-picked data-popup-open:g-picked pointer-coarse:h-11"
      >
        {face(now, 24)}
        <span className="min-w-0 flex-1 truncate text-md font-medium text-ink">{now.name}</span>
        <ChevronsUpDown size={14} className="shrink-0 text-ink-3" aria-hidden />
      </Menu.Trigger>
      <MenuPortal>
        <Menu.Positioner side="bottom" align="start" sideOffset={4} collisionPadding={8} className="z-50">
          <Menu.Popup className="g-unfold glass thick float no-bar max-h-(--available-height) w-[max(14rem,var(--anchor-width))] overflow-y-auto rounded-lg p-1.5 text-ink outline-none">
            {servers.map((s) => {
              const off = !s.online ? t("server.offline") : !s.member ? t("server.noMember") : "";
              return (
                <Menu.Item key={s.id} disabled={!!off} aria-current={s.current || undefined} onClick={() => !s.current && onServer(s.id)} className={cn(MENU_ITEM, "h-10 gap-2")}>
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

/** How long a server's page may take before it is shown as it is (it says why it is not whole). */
const LATE = 6_000;

/** A linked Iridium's settings over this one's, shown once drawn, the one before it kept till then. */
export function ServerFrame({ node, tab, onServer, onClose }: { node: string; tab?: string; onServer: (node: string, tab?: SettingsTab) => void; onClose?: () => void }) {
  const app = useApp();
  const [shown, setShown] = useState("");
  const [was, setWas] = useState("");
  const frame = useRef<HTMLIFrameElement>(null);
  const [asked, setAsked] = useState(node);
  if (asked !== node) {
    setWas(shown);
    setAsked(node);
  }
  useEffect(() => {
    const show = () => (setShown(node), setWas(""), frame.current?.focus());
    const late = setTimeout(show, LATE);
    const on = (e: MessageEvent) => {
      if (e.origin !== location.origin || e.source !== frame.current?.contentWindow) return;
      const w = e.data as FrameWord;
      if (w?.ir !== "server") return;
      if (w.ready) (clearTimeout(late), show());
      if (w.close) onClose?.();
      if (w.pick) onServer(w.pick.node, SETTINGS_TABS.find((x) => x === w.pick!.tab));
    };
    addEventListener("message", on);
    return () => (clearTimeout(late), removeEventListener("message", on));
  }, [node, onServer, onClose]);
  const src = (n: string) => `/server.html?node=${n}#/settings${tab ? `/${tab}` : ""}`;
  return (
    <div data-server-frame={node} className={cn("absolute inset-0 z-20 flex flex-col transition-opacity duration-(--dur-2) motion-reduce:transition-none", shown ? "bg-paper opacity-100" : "pointer-events-none opacity-0")}>
      {/* The desktop app's window keys and its strip to drag by: the frame's page has none. */}
      {app?.os && (
        <div data-app-drag="" className="flex h-9 shrink-0 justify-end">
          <WinKeys />
        </div>
      )}
      <div className="relative min-h-0 flex-1">
        {[...new Set([was, node])].filter(Boolean).map((n) => (
          <iframe key={n} ref={n === node ? frame : undefined} title={t("nav.me")} src={src(n)} className={cn("absolute inset-0 size-full border-0", n === node && shown !== node && "opacity-0")} />
        ))}
      </div>
    </div>
  );
}
