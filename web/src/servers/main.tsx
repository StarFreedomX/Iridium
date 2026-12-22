// A linked Iridium's settings (at.ts), the page in serverswitch.tsx's frame: the settings window
// alone, its answers that Iridium's. No stream: what it shows is asked again while it is open, and
// after each change made in it.
import { Dialog } from "@base-ui/react/dialog";
import { Toast } from "@base-ui/react/toast";
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { StrictMode, useEffect } from "react";
import { createRoot } from "react-dom/client";
import { FAR, tellPage } from "../at";
import { api, onChanged, queryClient } from "../api/client";
import { agentsQ, appsQ, meQ, settingsQ, useMe } from "../data";
import { restoreFaceShapes } from "../faceshape";
import { langNow, t } from "../i18n";
import { SettingsView } from "../manage";
import { applyTheme, initialTheme } from "../me";
import { route } from "../route";
import { watchScrollbars } from "../scrollbars";
import { serversQ, ServerPick, useServers } from "../serverswitch";
import { setCarried } from "../store";
import "../styles.css";
import { restoreTint } from "../tint";
import { ToastList, toasts } from "../toast";

const EVERY = 15_000;

langNow();
restoreTint();
restoreFaceShapes();
watchScrollbars();
const dark = matchMedia("(prefers-color-scheme: dark)");
const theme = () => applyTheme(initialTheme(), dark.matches);
dark.addEventListener("change", theme);
addEventListener("storage", (e) => e.key === "theme" && theme());
addEventListener("keydown", (e) => {
  if (e.key !== "Escape" || e.defaultPrevented || document.querySelector('[role="menu"], [role="listbox"], [role="dialog"]')) return;
  tellPage({ close: true });
});

queryClient.setDefaultOptions({ queries: { ...queryClient.getDefaultOptions().queries, refetchInterval: EVERY } });

/** Its folder groups and what waits on a person, as its stream would carry them. */
const carried = () =>
  Promise.allSettled([api.guilds().then((g) => setCarried("guilds", g)), api.confirms().then((n) => setCarried("needs", n))]);

let again: ReturnType<typeof setTimeout> | undefined;
onChanged(() => {
  clearTimeout(again);
  again = setTimeout(() => (void queryClient.invalidateQueries(), void carried()), 150);
});

const pick = (node: string, tab?: string) => tellPage({ pick: { node, ...(tab ? { tab } : {}) } });

function Page() {
  const me = useMe();
  const servers = useServers();
  useEffect(() => {
    const id = setInterval(() => void carried(), EVERY);
    return () => clearInterval(id);
  }, []);
  const r = route();
  if (me.data?.admin && me.data.bash)
    return <SettingsView fullPage={innerWidth >= 640} tab={r.name === "settings" ? r.tab : undefined} theme={initialTheme()} setTheme={() => {}} onClose={() => tellPage({ close: true })} onServer={pick} />;
  const at = servers.find((s) => s.current);
  // Not let see it, or not reached. One the Link makes a Member that says it is none is of a version before this.
  const why = at && !at.online ? t("server.offline") : me.isPending ? "" : me.isError ? t("server.unread") : at?.member ? t("server.old") : t("server.noMember");
  return (
    <div className="settings-scope flex h-full min-w-0 flex-1 flex-col gap-3 bg-paper p-3">
      <div className="w-64 max-w-[calc(100%-3rem)]"><ServerPick onServer={pick} /></div>
      <p role="status" className="m-0 px-2.5 text-sm text-ink-3">{why}</p>
    </div>
  );
}

// Whole as it is shown: what every page of it is drawn from has come (or will not) first.
if (FAR)
  void Promise.allSettled([meQ, appsQ, settingsQ, agentsQ, serversQ].map((q) => queryClient.fetchQuery(q as typeof serversQ)).concat(carried() as never)).then(() => {
    createRoot(document.getElementById("root")!).render(
      <StrictMode>
        <QueryClientProvider client={queryClient}>
          <Toast.Provider toastManager={toasts}>
            <Tooltip.Provider delay={450} closeDelay={60}>
              <div className="flex h-full overflow-hidden">
                {/* On the phone the settings are a sheet's, their title and key its. */}
                <Dialog.Root open modal={false} disablePointerDismissal onOpenChange={(open) => !open && tellPage({ close: true })}>
                  <Page />
                </Dialog.Root>
              </div>
              <Toast.Portal>
                <Toast.Viewport className="fixed top-15 left-1/2 z-60 flex w-[min(400px,calc(100vw-24px))] -translate-x-1/2 flex-col items-center gap-2 outline-none">
                  <ToastList onJump={() => {}} />
                </Toast.Viewport>
              </Toast.Portal>
            </Tooltip.Provider>
          </Toast.Provider>
        </QueryClientProvider>
      </StrictMode>,
    );
    requestAnimationFrame(() => requestAnimationFrame(() => tellPage({ ready: true })));
  });
