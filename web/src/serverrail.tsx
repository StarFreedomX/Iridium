// The phone's sheet has a coloured top (kumo #55, #59): folded to its grip's line at first, its arrow
// opens a row of the Iridiums over the list, and it stays as it was left on this device. In the
// phone app it is what the rail is on a computer (internal/desktop/rail.go): the app's Iridiums
// (irapp.ts AppState.servers), one pressed shown by the app in this page's place, swiped or paged
// through where they are many; at the right the rail's own keys in one menu. Elsewhere this
// Iridium alone, and at the right the app's download.
import { Menu } from "@base-ui/react/menu";
import { ArrowUp, ChevronDown, Download, Ellipsis, Inbox, Plus, SlidersHorizontal } from "lucide-react";
import { appDownload, RELEASES_URL } from "./appdownload";
import { useApps } from "./data";
import { deviceSetting } from "./devicesetting";
import { GitHubMark } from "./github";
import { t } from "./i18n";
import { ask, inApp, useApp, useChrome, type AppServer, type AppState } from "./irapp";
import { PagedRow } from "./pagedrow";
import { MenuItems } from "./sidebar";
import { cn, MenuPortal, PeerFace, ServerFace } from "./ui";

/** The row's height, px: the sheet's head is as much taller while it is out (app.tsx). */
export const SERVERS_H = 48;
const out = deviceSetting<"" | "out">("servers", (v) => (v === "out" ? v : ""), "");
export const useServersOut = () => out.use() === "out";

const label = (s: AppServer) => s.title || s.host;
const SOFT = "bg-[color-mix(in_oklch,currentColor_20%,transparent)]";
const Asks = ({ n, className }: { n: number | string; className?: string }) => <span className={cn("grid h-4 min-w-4 place-items-center rounded-full bg-need px-1 text-[10px] leading-none font-semibold text-[#fff] tabular-nums", className)}>{n}</span>;
const HERE = cn("flex h-10 min-w-0 shrink-0 items-center gap-2 rounded-full pr-3.5 pl-1", SOFT);
const Name = ({ children }: { children: string }) => <span className="max-w-32 truncate text-base font-semibold">{children}</span>;

/** An Iridium in the app's list; the one shown has its name by its face. */
function Server({ s }: { s: AppServer }) {
  const size = s.current ? 32 : 36;
  const face = !s.face && s.current ? <ServerFace size={size} badge={false} /> : <PeerFace src={s.face} id={s.url} name={label(s)} size={size} />;
  return (
    <button type="button" aria-label={label(s)} aria-pressed={s.current} aria-current={s.current || undefined} onClick={() => ask("switch", s.url)} className={cn("g-press outline-none", s.current ? HERE : "relative grid h-10 shrink-0 place-items-center rounded-full")}>
      <span className={cn("grid rounded-full", s.loggedIn === false && "opacity-50 grayscale")}>{face}</span>
      {s.current ? <Name>{label(s)}</Name> : s.asks ? <Asks n={s.asks} className="absolute right-0 bottom-0 ring-2 ring-(--wave-deep)" /> : s.running && <span className="absolute right-0 bottom-0.5 size-2 rounded-full bg-run ring-2 ring-(--wave-deep)" />}
    </button>
  );
}

/** The rail's own keys in one menu, its icons as there, the servers left the row (kumo, 2026-12-23): 添加,
 *  the app's update once there is one, 收件箱与收藏 with what waits, 应用设置. On the key: what waits, a dot for an update. */
function RailKeys({ app }: { app: AppState }) {
  const todo = !!app.todo && (app.todo > 9 ? "9+" : app.todo);
  return (
    <Menu.Root>
      <Menu.Trigger aria-label={t("rail.more")} className="g-press relative -mr-1 grid size-10 shrink-0 place-items-center rounded-full outline-none">
        <Ellipsis size={20} />
        {todo ? <Asks n={todo} className="absolute right-0 bottom-0 ring-2 ring-(--wave-deep)" /> : app.update && <span className="absolute top-1.5 right-1.5 size-2 rounded-full bg-current" />}
      </Menu.Trigger>
      <MenuPortal>
        <Menu.Positioner side="bottom" align="end" sideOffset={4} collisionPadding={8} className="z-50">
          <MenuItems
            label={t("rail.more")}
            items={[
              { icon: <Plus size={15} />, label: t("rail.add"), run: () => ask("add") },
              ...(app.update ? [{ icon: <ArrowUp size={15} />, label: t("rail.update", { v: app.update }), run: () => ask("update", "restart") }] : []),
              { icon: <Inbox size={15} />, label: t("rail.hub"), detail: todo && <Asks n={todo} className="ml-auto self-center" />, run: () => ask("hub") },
              { icon: <SlidersHorizontal size={15} />, label: t("rail.settings"), run: () => ask("console") },
            ]}
          />
        </Menu.Positioner>
      </MenuPortal>
    </Menu.Root>
  );
}

/** The app's download, in light words on the ground (kumo #68), GitHub at the right end (#77): from the browser of
 *  a computer it fits at once, else its page. */
function Get({ onDownload }: { onDownload: () => void }) {
  const direct = appDownload();
  const key = {
    className: "g-press flex h-9 items-center gap-1.5 rounded-full px-2 text-sm outline-none",
    "aria-label": t("settings.downloadApp"),
    children: (
      <>
        APP
        <Download size={16} aria-hidden />
      </>
    ),
  };
  return (
    <span className="-mr-1.5 ml-auto flex shrink-0 items-center gap-1 opacity-80">
      {direct ? <a href={direct.url} {...key} /> : <button type="button" onClick={onDownload} {...key} />}
      <a href={RELEASES_URL} target="_blank" rel="noreferrer" aria-label={t("app.githubReleases")} className="g-press grid size-9 place-items-center rounded-full outline-none">
        <GitHubMark size={17} />
      </a>
    </span>
  );
}

export function ServerHead({ onDownload }: { onDownload: () => void }) {
  const open = useServersOut();
  const app = useApp();
  const own = useApps().data?.ownName || t("settings.local");
  // A computer's app has its rail beside the page already, and a phone's unfolded: there, this Iridium alone.
  const beside = useChrome()?.rail;
  const phoneApp = app?.os === "android" && !beside ? app : null;
  const asks = phoneApp?.servers.reduce((n, s) => n + (s.current ? 0 : (s.asks ?? 0)), 0) ?? 0;
  return (
    <div className="text-(--wave-on,#fff)">
      <button type="button" aria-label={t(open ? "menu.fold" : "menu.unfold")} aria-expanded={open} data-servers-fold="" onClick={() => out.set(open ? "" : "out")} className="g-press absolute top-0 right-0 flex h-7 min-w-14 items-center justify-end gap-1.5 pr-4 outline-none">
        {!open && asks > 0 && <Asks n={asks} />}
        <ChevronDown size={16} className={cn("transition-[rotate] duration-(--dur-2) ease-(--ease-out)", open && "rotate-180")} />
      </button>
      <div inert={!open} className={cn("overflow-hidden transition-[height,opacity] duration-(--dur-2) ease-(--ease-out)", !open && "opacity-0")} style={{ height: open ? SERVERS_H : 0 }}>
        <nav aria-label="Iridium" data-server-rail="" className="flex items-center gap-1.5 px-3 pb-2" style={{ height: SERVERS_H }}>
          {phoneApp ? (
            <>
              <PagedRow whole className="-my-1 min-w-0 flex-1 [&>button]:top-1/2 [&>button]:-translate-y-1/2 [&>button]:text-current" row="items-center gap-2 overscroll-contain py-1" picked={phoneApp.servers.find((s) => s.current)?.url} labels={{ back: t("rail.prev"), on: t("rail.next") }}>
                {phoneApp.servers.map((s) => (
                  <Server key={s.url} s={s} />
                ))}
              </PagedRow>
              <RailKeys app={phoneApp} />
            </>
          ) : (
            <>
              <span aria-current className={HERE}>
                <ServerFace here size={32} badge={false} />
                <Name>{own}</Name>
              </span>
              {!inApp() && <Get onDownload={onDownload} />}
            </>
          )}
        </nav>
      </div>
    </div>
  );
}
