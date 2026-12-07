// The small panel rising from the me key at the sidebar's foot (kumo, 2026-12-07: the settings and
// 管理 one window, manage.tsx; this panel what is changed often): the face and the name at its top,
// 主题, 风味装饰, 语言, 正文 and 对话 sizes (the window's order), 缓存 (unfolding in place), for one who manages the update (it
// looks once each time the panel opens; a newer one found, the row is the update), 设置 › opening
// the window, 退出登录. A computer's alone: a phone's me key opens the window itself. Each a title
// and its control, no line explaining it; changed is saved at once.
import { ChevronRight } from "lucide-react";
import { useState } from "react";
import { CacheTotal } from "./device/total";
import { CacheRows } from "./device/page";
import { SizeRows } from "./looks";
import { NO_ME, manages as managesApps, useMe } from "./data";
import { t, useLang } from "./i18n";
import { LangSwitch, ThemeSwitch, type ThemePref } from "./me";
import { openSettings } from "./route";
import { useConfirms } from "./store";
import { Avatar, cn, Switch } from "./ui";
import { setFun, useFun } from "./fun";
import { SignOut, UpdateItem } from "./system";
import { Item, Unfold } from "./rows";

/** done: the panel put away (设置 › pressed, the window taking its place). */
export function SettingsPanel({ theme, setTheme, done }: { theme: ThemePref; setTheme: (v: ThemePref) => void; done: () => void }) {
  const lang = useLang();
  const got = useMe().data;
  const me = got ?? NO_ME;
  const manages = managesApps(got);
  const confirms = useConfirms();
  const [cache, setCache] = useState(false);
  const fun = useFun();
  return (
    <div className="flex h-full flex-col">
      <div className="no-bar min-h-0 flex-1 overflow-y-auto pt-3 pb-3">
        <div className="flex flex-col px-3">
          <div className="flex min-h-12 items-center gap-3 pb-1">
            <Avatar src={me.avatar} name={me.name} size={36} pattern={me.id} />
            <span className="min-w-0 flex-1 truncate text-base font-semibold">{me.name}</span>
          </div>
          <Item label={t("settings.theme")}>
            <ThemeSwitch theme={theme} setTheme={setTheme} />
          </Item>
          <Item label={t("me.fun")}>
            <Switch on={fun} onChange={setFun} label={t("me.fun")} />
          </Item>
          <Item label={t("me.lang")}>
            <LangSwitch lang={lang} />
          </Item>
          <SizeRows Row={Item} />
          <button type="button" onClick={() => setCache(!cache)} aria-expanded={cache} className="g-press -mx-1.5 flex min-h-10 items-center gap-3 rounded-md px-1.5 py-1 text-left hover:g-picked">
            <span className="min-w-0 flex-1 truncate text-sm">{t("cache.title")}</span>
            <CacheTotal />
            <ChevronRight size={15} className={cn("shrink-0 text-ink-4 transition-transform duration-(--dur-2) ease-(--ease-out)", cache && "rotate-90")} />
          </button>
          <Unfold open={cache}>
            <CacheRows />
          </Unfold>
          <UpdateItem manages={manages} shown />
          <button type="button" onClick={() => (done(), openSettings())} className="g-press -mx-1.5 flex min-h-10 items-center gap-3 rounded-md px-1.5 py-1 text-left hover:g-picked">
            <span className="min-w-0 flex-1 truncate text-sm">{t("nav.me")}</span>
            {confirms.length > 0 && <span className="size-2 shrink-0 rounded-full bg-need" aria-label={t("nav.needsYou")} />}
            <ChevronRight size={15} className="shrink-0 text-ink-4" />
          </button>
          {got && (!got.local || !!got.login) && <SignOut local={got.local} />}
        </div>
      </div>
    </div>
  );
}
