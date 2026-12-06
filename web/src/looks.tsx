// The 外观 row's keys (kumo, 2026-12-07), in 设置 and the manage page's Iridium row alike: light,
// dark or the system's (ThemeSwitch); 大小's − and + (chat/size.ts), one pair; 娱乐性功能 (fun.ts),
// one key. Three pills drawn as Segmented is, a small gap between them. Each key's tip says what it
// does; the pair's the level too (标准, +2, −1).
import { Minus, PartyPopper, Plus } from "lucide-react";
import type { ReactNode } from "react";
import { MAX_LEVEL, MIN_LEVEL, setChatLevel, useChatSizes } from "./chat/size";
import { setFun, useFun } from "./fun";
import { t } from "./i18n";
import { SEG_BOX, SEG_KEY, SEG_ON, ThemeSwitch, type ThemePref } from "./me";
import { cn, Tip } from "./ui";

/** A level as said: 标准 at 0, else signed (+2, −1). */
export const levelText = (n: number) => (n === 0 ? t("me.sizeStandard") : n > 0 ? `+${n}` : `−${-n}`);

export function LooksKeys({ theme, setTheme }: { theme: ThemePref; setTheme: (v: ThemePref) => void }) {
  const { level } = useChatSizes();
  const fun = useFun();
  const at = levelText(level);
  const funTip = `${t("me.fun")} · ${t(fun ? "me.on" : "me.off")}`;
  return (
    <span className="flex items-center gap-1.5">
      <ThemeSwitch theme={theme} setTheme={setTheme} />
      <span className={SEG_BOX}>
        <Key label={`${t("me.sizeDown")} · ${at}`} disabled={level <= MIN_LEVEL} onClick={() => setChatLevel(level - 1)}>
          <Minus size={15} />
        </Key>
        <Key label={`${t("me.sizeUp")} · ${at}`} disabled={level >= MAX_LEVEL} onClick={() => setChatLevel(level + 1)}>
          <Plus size={15} />
        </Key>
      </span>
      <span className={SEG_BOX}>
        <Key label={funTip} name={t("me.fun")} pressed={fun} onClick={() => setFun(!fun)}>
          <PartyPopper size={15} />
        </Key>
      </span>
    </span>
  );
}

/** A key of a pill: as Segmented's, chosen while pressed is on. label: its tip; name: what it
 *  is read as (the tip, unless given). */
function Key({ label, name = label, disabled, pressed, onClick, children }: { label: string; name?: string; disabled?: boolean; pressed?: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <Tip label={label}>
      <button type="button" aria-label={name} aria-pressed={pressed} disabled={disabled} onClick={onClick} className={cn(SEG_KEY, pressed ? SEG_ON : "text-ink-3 hover:text-ink", "disabled:opacity-40 disabled:hover:text-ink-3")}>
        {children}
      </button>
    </Tip>
  );
}
