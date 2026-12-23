// The phone's sheet has a coloured top (kumo #55, #59): folded to its grip's line at first, its arrow
// opens a row of the Iridiums over the list, and it stays as it was left on this device. In the
// phone app they are the app's (irapp.ts AppState.servers), one pressed shown by the app in this
// page's place; elsewhere this Iridium alone, and at the right the app's download.
import { ChevronDown, Download, Plus } from "lucide-react";
import type { ReactNode } from "react";
import { appDownload, RELEASES_URL } from "./appdownload";
import { useApps } from "./data";
import { deviceSetting } from "./devicesetting";
import { GitHubMark } from "./github";
import { t } from "./i18n";
import { ask, inApp, useApp, type AppServer } from "./irapp";
import { cn, PeerFace, ServerFace } from "./ui";

/** The row's height, px: the sheet's head is as much taller while it is out (app.tsx). */
export const SERVERS_H = 48;
const out = deviceSetting<"" | "out">("servers", (v) => (v === "out" ? v : ""), "");
export const useServersOut = () => out.use() === "out";

const label = (s: AppServer) => s.title || s.host;
const SOFT = "bg-[color-mix(in_oklch,currentColor_20%,transparent)]";
const Asks = ({ n, className }: { n: number; className?: string }) => <span className={cn("grid h-4 min-w-4 place-items-center rounded-full bg-need px-1 text-[10px] leading-none font-semibold text-white tabular-nums", className)}>{n}</span>;
const Here = ({ face, name }: { face: ReactNode; name: string }) => (
  <span aria-current className={cn("flex h-10 min-w-0 shrink-0 items-center gap-2 rounded-full pr-3.5 pl-1", SOFT)}>
    {face}
    <span className="max-w-32 truncate text-base font-semibold">{name}</span>
  </span>
);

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
  // A computer's app has its rail beside the page already: there, this Iridium alone.
  const servers = app?.os === "android" ? app.servers : null;
  const asks = servers?.reduce((n, s) => n + (s.current ? 0 : (s.asks ?? 0)), 0) ?? 0;
  return (
    <div className="text-(--wave-on,#fff)">
      <button type="button" aria-label={t(open ? "menu.fold" : "menu.unfold")} aria-expanded={open} data-servers-fold="" onClick={() => out.set(open ? "" : "out")} className="g-press absolute top-0 right-0 flex h-7 min-w-14 items-center justify-end gap-1.5 pr-4 outline-none">
        {!open && asks > 0 && <Asks n={asks} />}
        <ChevronDown size={16} className={cn("transition-[rotate] duration-(--dur-2) ease-(--ease-out)", open && "rotate-180")} />
      </button>
      <div inert={!open} className={cn("overflow-hidden transition-[height,opacity] duration-(--dur-2) ease-(--ease-out)", !open && "opacity-0")} style={{ height: open ? SERVERS_H : 0 }}>
        <nav aria-label="Iridium" data-server-rail="" className="no-bar flex items-center gap-3 overflow-x-auto overscroll-contain px-3 pb-2" style={{ height: SERVERS_H }}>
          {servers ? (
            <>
              {servers.map((s) =>
                s.current ? (
                  <Here key={s.url} face={s.face ? <PeerFace src={s.face} id={s.url} name={label(s)} size={32} /> : <ServerFace size={32} badge={false} />} name={label(s)} />
                ) : (
                  <button key={s.url} type="button" aria-label={label(s)} onClick={() => ask("switch", s.url)} className="g-press relative grid h-10 shrink-0 place-items-center rounded-full outline-none">
                    <span className={cn("grid rounded-full", s.loggedIn === false && "opacity-50 grayscale")}>
                      <PeerFace src={s.face} id={s.url} name={label(s)} size={36} />
                    </span>
                    {s.asks ? <Asks n={s.asks} className="absolute -right-1 bottom-0 ring-2 ring-(--wave-deep)" /> : s.running && <span className="absolute right-0 bottom-0.5 size-2 rounded-full bg-run ring-2 ring-(--wave-deep)" />}
                  </button>
                ),
              )}
              <button type="button" aria-label={t("nav.new")} onClick={() => ask("add")} className={cn("g-press grid size-9 shrink-0 place-items-center rounded-full outline-none", SOFT)}>
                <Plus size={18} />
              </button>
            </>
          ) : (
            <>
              <Here face={<ServerFace here size={32} badge={false} />} name={own} />
              {!inApp() && <Get onDownload={onDownload} />}
            </>
          )}
        </nav>
      </div>
    </div>
  );
}
