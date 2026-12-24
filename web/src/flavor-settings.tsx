import { ArrowUp, CalendarDays, Paperclip, Waves } from "lucide-react";
import { useState, type ComponentType, type ReactNode } from "react";
import { emblemAction, FestivalBackdrop, SendEmblem, usePreviewFestival } from "./festival";
import { chooseFun, setFun, useChoices, useFun } from "./fun";
import { t } from "./i18n";
import { tellFun } from "./irapp";
import { Snow, useFrost, type FlowTiming } from "./frost";
import { PackShelf } from "./packshelf";
import { Block, Field } from "./rows";
import { SEASONS, type Frost } from "./season";
import { cn, SHELL, SHELL_LINE, Switch } from "./ui";

// Keep the drifting cycle slow, but let the preview follow consecutive picks promptly.
const PREVIEW_FLOW: FlowTiming = { hold: 6, fade: 9, manualFade: 0.3 };

export function FlavorSettings({ Head }: { Head: ComponentType<{ name: ReactNode }> }) {
  const on = useFun();
  const choices = useChoices();
  const { season } = choices;
  const festival = usePreviewFestival();
  const scene = useFrost();
  const [liveScene, setLiveScene] = useState<Frost | null>(scene);
  const [draft, setDraft] = useState("");
  const [burst, setBurst] = useState(false);

  const shown = festival ?? (season === "flow" ? (liveScene ?? scene) : scene);

  const sendPreview = () => {
    setBurst(true);
    setDraft("");
    requestAnimationFrame(() => setBurst(false));
  };

  return (
    <div className="flex flex-col">
      <Head name={t("packs.title")} />
      <Block>
        <Field label={t("me.fun")}>
          <Switch on={on} onChange={(v) => (setFun(v), tellFun(v))} label={t("me.fun")} />
        </Field>
      </Block>
      <Block
        title={t("flavor.preview")}
        note={
          <span className="flex gap-2">
            {!on && <span>{t("flavor.previewOnly")}</span>}
            {season === "flow" && !festival && <span>{t("flavor.flow")}</span>}
            <span>{t(`flavor.${shown ?? "plain"}`)}</span>
          </span>
        }
      >
        <div className={festival ? "pt-28 pb-2" : "pt-16 pb-2"}>
          <div className={cn(SHELL, SHELL_LINE, "rest relative isolate flex items-center gap-0.5 p-2 @container")}>
            {festival ? (
              <FestivalBackdrop id={festival} quiet={!!draft} burst={burst} />
            ) : (
              scene && (
                <Snow
                  scene={scene}
                  flow={season === "flow"}
                  flowTiming={PREVIEW_FLOW}
                  quiet={!!draft}
                  burst={burst}
                  onScene={setLiveScene}
                />
              )
            )}
            <span className="grid size-8 place-items-center text-ink-2 pointer-coarse:size-10"><Paperclip size={17} /></span>
            <input
              aria-label={t("flavor.preview")}
              placeholder={t("composer.placeholder")}
              className="chat-input no-ring min-w-0 flex-1 bg-transparent px-0.5 text-md placeholder:text-ink-3"
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && draft.trim()) {
                  e.preventDefault();
                  sendPreview();
                }
              }}
            />
            {(() => {
              const showEmblem = Boolean(festival && !draft.trim());
              const send = emblemAction(festival, showEmblem, sendPreview);
              return (
                <button
                  type="button"
                  aria-label={t("composer.send")}
                  onClick={send.onClick}
                  className="grid size-8 place-items-center pointer-coarse:size-10"
                >
                  <SendEmblem
                    festival={festival}
                    showEmblem={showEmblem}
                    icon={<ArrowUp size={16} />}
                    arrowClassName={draft.trim() ? "opacity-100" : "opacity-25"}
                  />
                </button>
              );
            })()}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-1 px-1 pt-2">
          <button
            type="button"
            aria-pressed={season === "flow"}
            onClick={() => chooseFun("season", "flow")}
            className={cn("g-press flex min-h-8 items-center gap-1.5 rounded-md px-2.5 text-xs pointer-coarse:min-h-10", season === "flow" ? "g-picked text-ink" : "text-ink-3 hover:g-picked")}
          >
            <Waves size={14} />
            {t("flavor.flow")}
          </button>
          <button
            type="button"
            aria-pressed={season === "auto"}
            onClick={() => chooseFun("season", "auto")}
            className={cn("g-press flex min-h-8 items-center gap-1.5 rounded-md px-2.5 text-xs pointer-coarse:min-h-10", season === "auto" ? "g-picked text-ink" : "text-ink-3 hover:g-picked")}
          >
            <CalendarDays size={14} />
            {t("flavor.auto")}
          </button>
          {SEASONS.map((v) => (
            <button
              key={v}
              type="button"
              aria-pressed={season === v}
              onClick={() => chooseFun("season", v)}
              className={cn("g-press min-h-8 rounded-md px-2.5 text-xs pointer-coarse:min-h-10", season === v ? "g-picked text-ink" : "text-ink-3 hover:g-picked")}
            >
              {t(`flavor.${v}`)}
            </button>
          ))}
          <button
            type="button"
            aria-pressed={season === "off"}
            onClick={() => chooseFun("season", "off")}
            className={cn("g-press ml-auto min-h-8 rounded-md px-2.5 text-xs pointer-coarse:min-h-10", season === "off" ? "g-picked text-ink" : "text-ink-3 hover:g-picked")}
          >
            {t("flavor.off")}
          </button>
        </div>
      </Block>
      <Block title={t("flavor.other")}>
        {(["wine", "walkers", "rainbow"] as const).map((k) => (
          <Field key={k} label={t(`flavor.${k}`)}>
            <Switch label={t(`flavor.${k}`)} on={choices[k]} onChange={(v) => chooseFun(k, v)} />
          </Field>
        ))}
        <Field label={t("flavor.dongzhiFood")}>
          <div className="flex items-center gap-1">
            {(["dumpling", "tangyuan"] as const).map((v) => (
              <button
                key={v}
                type="button"
                aria-pressed={choices.dongzhiFood === v}
                onClick={() => chooseFun("dongzhiFood", v)}
                className={cn("g-press min-h-7 rounded-md px-2.5 text-xs pointer-coarse:min-h-9", choices.dongzhiFood === v ? "g-picked text-ink" : "text-ink-3 hover:g-picked")}
              >
                {t(`flavor.${v}`)}
              </button>
            ))}
          </div>
        </Field>
      </Block>
      <PackShelf />
    </div>
  );
}
