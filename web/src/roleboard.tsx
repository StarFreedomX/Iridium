// The roles' page (kumo, 2026-12-08: "单独做一个精妙合适的大页面处理角色卡"; docs/前端设计规范.md
// "角色页"): the role cards out of the settings, in a large window of their own (file-window.tsx,
// the 额度 board's), opened from the ⋯ menus' 角色 (under 额度), the empty channel's + card's foot
// (chat/channel/hand.tsx: at the card last pointed at) and openSettings("roles"). The cards as the
// hand draws them (face, a band of its colour, name, agent, model, effort, persona's first line), a
// block a kind of agent in a calm grid, a + card last in each making a new one of it. A card
// pressed: the page slides to it whole, the card large at the left (over the rest on a phone), what
// it is at the right: its name typed in place, its model, its thinking effort, dsh's mode and the
// key it starts with (UltraCode), each the start picker's own part (chat/channel/pick.tsx useDraft;
// kumo, 2026-12-08: a role is a quick preset for starting an agent), its card's colour (a
// few soft ones, or its face's), its face (a picture or none), what it remembers, when this person
// last used it, its 设定 written whole with the hosts' to take; 删除角色 at the foot, pressed twice.
// Each saved as it is changed (PATCH /v1/internal/roles/{id}). A new one: the same, its name
// filled in ("Claude", "Claude-2"), the agent's default model ticked. Back: the key at the top
// left, Esc, the phone's band over the window. All it draws is asked for ahead (roles.tsx
// rolesBoardAhead).
import { Menu } from "@base-ui/react/menu";
import { useQueryClient } from "@tanstack/react-query";
import { ChevronDown, ChevronLeft, Plus } from "lucide-react";
import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { api, ApiError } from "./api/client";
import { useQuery } from "./api/query";
import { PersonaMax, type Agent, type HostPersona, type Role, type RolePatch } from "./api/types.gen";
import { MainKey } from "./card";
import { PresetList, useDraft, type Draft } from "./chat/channel/pick";
import { validNick } from "./chat/channel/lib";
import { choicesQ, draftDefault, draftEffort, HERE, knownModel, pickedEffort } from "./chat/choices";
import { CardRunsLine, EffortFoot, ModelList, pickedKey, presetName } from "./chat/meters";
import { Choose } from "./choose";
import { agentsQ } from "./data";
import { asDataURL, FacePick } from "./facepick";
import { useWindowBack } from "./file-window";
import { BRAND, CARD_COLOURS, CARD_GAP, cardTint, useHueNumbers } from "./hues";
import { t, useLang } from "./i18n";
import { HostPersonas, PersonaEditor } from "./persona";
import { Crop } from "./profile";
import { effortName, useRoles } from "./roles";
import { showRole, useRoleShown } from "./rolesopen";
import { SureFoot, Unfold } from "./rows";
import { errText, toast } from "./toast";
import { agentName, AGENTS, ago, cn, fine, Logo, MenuPortal, PHONE, useMedia, useMinute } from "./ui";

const POPUP = "g-unfold glass thick float rounded-lg p-1.5 text-ink outline-none";
/** Where the cards' list was scrolled to as a card was opened: back there as it is come back to. */
let gridTop = 0;

/** What a refused change says: a name taken or not one, else the server's words. */
const refused = (e: unknown) => (e instanceof ApiError && e.status === 409 ? t("channel.nickTaken") : e instanceof ApiError && e.status === 400 && /^name:/.test(e.message) ? t("channel.nickBad") : errText(e));

/** The page: the cards, or one of them whole (rolesopen.ts showRole), sliding from one to the other. */
export function RoleBoard() {
  useLang();
  useState(() => (gridTop = 0));
  const at = useRoleShown();
  const roles = useRoles();
  const infos = useQuery(agentsQ).data ?? [];
  const role = roles.find((r) => r.id === at);
  const fresh = at.startsWith("new:") ? (at.slice(4) as Agent) : null;
  // A role gone meanwhile (deleted here or elsewhere): the cards.
  const view = role ? role.id : fresh ? at : "";
  // Back to the cards: from the right as it came; to a card: in from the right.
  // None as it opens: the window unfolding is its coming.
  const [was, setWas] = useState(view);
  const [dir, setDir] = useState<"" | "fwd" | "back">("");
  if (view !== was) {
    setDir(view === "" ? "back" : "fwd");
    setWas(view);
  }
  useWindowBack(view ? () => showRole("") : undefined);
  // The kinds: those this Iridium has, and any a role is of; in the agents' order.
  const kinds = AGENTS.filter((k) => infos.some((a) => a.agent === k && !a.missing) || roles.some((r) => r.agent === k));
  // Each its face's colour, a mark's its agent's, only nudged apart from one alike (the hand's).
  const hues = useHueNumbers(
    roles.map((r): [string, string | undefined, number | undefined] => [`role:${r.id}`, r.avatar, BRAND[r.agent]]),
    CARD_GAP,
  );
  const hueOf = (key: string) => hues.get(key) ?? 250;
  const kindName = (k: Agent) => infos.find((a) => a.agent === k)?.name || agentName(k);
  return (
    <div key={view} data-dir={dir === "back" ? "back" : undefined} className={cn("flex min-h-0 flex-1 flex-col", dir && "g-slide")}>
      {role ? (
        <Editor role={role} hue={hueOf(`role:${role.id}`)} />
      ) : fresh ? (
        <Maker first={fresh} roles={roles} kinds={kinds.filter((k) => infos.some((a) => a.agent === k && !a.missing))} kindName={kindName} />
      ) : (
        <Cards roles={roles} kinds={kinds} hueOf={hueOf} kindName={kindName} />
      )}
    </div>
  );
}

/** The cards: a block a kind of agent, its name over its roles' cards and a + card last. */
function Cards({ roles, kinds, hueOf, kindName }: { roles: Role[]; kinds: Agent[]; hueOf: (key: string) => number; kindName: (k: Agent) => string }) {
  const phone = useMedia(PHONE);
  const box = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (box.current) box.current.scrollTop = gridTop;
  }, []);
  return (
    <div ref={box} onScroll={(e) => void (gridTop = e.currentTarget.scrollTop)} className="min-h-0 flex-1 overflow-y-auto">
      <div className={cn("mx-auto flex max-w-[1040px] flex-col", phone ? "gap-8 px-5 pt-5 pb-8" : "gap-11 px-10 pt-9 pb-12")}>
        <h2 className="m-0 flex items-baseline gap-3 text-[24px] leading-8 font-semibold tracking-[0.01em]">
          {t("role.title")}
          <span className="text-[15px] font-normal text-ink-3 tabular-nums">{roles.length || ""}</span>
        </h2>
        {kinds.length === 0 && <p className="m-0 text-[15px] text-ink-3">{t("manage.none")}</p>}
        {kinds.map((k) => {
          const mine = roles.filter((r) => r.agent === k);
          return (
            <section key={k} aria-label={kindName(k)} className="flex flex-col gap-4">
              <h3 className="m-0 flex items-center gap-2 text-[15px] leading-6 font-medium">
                <Logo agent={k} size={16} className="shrink-0" />
                <span className="truncate">{kindName(k)}</span>
                <span className="font-normal text-ink-3 tabular-nums">{mine.length || ""}</span>
              </h3>
              <div className={cn("grid", phone ? "grid-cols-2 gap-3.5" : "grid-cols-[repeat(auto-fill,minmax(156px,1fr))] gap-5")}>
                {mine.map((r) => (
                  <RoleCardKey key={r.id} role={r} hue={hueOf(`role:${r.id}`)} />
                ))}
                <NewCard agent={k} />
              </div>
            </section>
          );
        })}
      </div>
    </div>
  );
}

/** What a card says of what runs it: its model by its kind's name (none set: the agent's
 *  default; none where not known), dsh's mode beside it where one is set; the effort a start of
 *  it is at (its own, else the level last picked for that model; none, the agent's own, not
 *  said), the key it starts with beside it (UltraCode), as the hand's cards say it. */
function useRuns({ agent, model = "", effort = "", preset = "", attach = "" }: { agent: Agent; model?: string; effort?: string; preset?: string; attach?: string }) {
  const lang = useLang();
  const asked = useQuery(choicesQ(agent, HERE)).data;
  const entry = model ? asked?.models.find((m) => m.value === model || m.resolved === model) : draftDefault(asked).def;
  const name = entry ? (knownModel(entry.value) ? entry.name : "") : knownModel(model) ? model : "";
  const level = draftEffort(asked, model, effort || pickedEffort(asked, model));
  const mode = preset ? presetName(preset, asked?.presets?.presets.find((p) => p.id === preset)) : "";
  const key = pickedKey(asked?.attached, lang, attach, preset || asked?.presets?.default || "");
  return { model: name, mode, effort: level ? `${t("composer.effort")} ${effortName(level, entry)}` : "", key };
}

/** A persona's first line, as a card shows it (a heading's # gone). */
const introOf = (persona?: string) => persona?.split("\n").find((l) => l.trim())?.replace(/^#+\s*/, "") ?? "";

/** A role's card as the empty channel's hand draws it (chat/channel/hand.tsx CardKey): a band of
 *  its colour over the paper, the face crossing its edge, the name, the agent, its model (dsh's
 *  mode after it), its effort (the mark of the key it starts with after it), its persona's first line, a line each, kept as tall when empty. big: the editor's, larger;
 *  face: its face a key (pressed, a picture chosen for it). */
function RoleCard({ name, faint, agent, avatar, tint, runs, intro, big, face }: { name: string; faint?: boolean; agent: Agent; avatar?: string; tint: string; runs: ReturnType<typeof useRuns>; intro: string; big?: boolean; face?: { label: string; run: () => void } }) {
  const disc = cn("relative mb-auto grid shrink-0 place-items-center overflow-hidden rounded-full bg-paper text-ink shadow-[0_0_0_0.5px_var(--edge)]", big ? "size-20" : "size-14");
  const pic = avatar ? <img src={avatar} alt="" draggable={false} className="size-full object-cover" /> : <Logo agent={agent} size={big ? 42 : 30} />;
  const small = big ? "text-[13px] leading-5" : "text-[11.5px] leading-4";
  return (
    <>
      <span aria-hidden className="absolute inset-x-0 top-0 h-[42%] transition-[background-color] duration-(--dur-3) ease-(--ease-out)" style={{ backgroundColor: `color-mix(in srgb, ${tint} 22%, var(--paper))` }} />
      {face ? (
        <button type="button" aria-label={face.label} title={face.label} onClick={face.run} className={cn(disc, "g-press cursor-pointer outline-none hover:shadow-[0_0_0_0.5px_var(--edge),0_4px_14px_rgba(0,0,0,0.14)] focus-visible:ring-2 focus-visible:ring-ink/30")}>
          {pic}
        </button>
      ) : (
        <span className={disc}>{pic}</span>
      )}
      <span className={cn("relative block truncate font-semibold", big ? "text-[20px] leading-7" : "text-[15px] leading-5", faint && "text-ink-4")}>{name}</span>
      <small className={cn("relative mt-0.5 flex min-w-0 items-center gap-1 text-ink-3", small)}>
        <Logo agent={agent} size={big ? 13 : 11} className="shrink-0" />
        <span className="truncate">{agentName(agent)}</span>
      </small>
      <CardRunsLine text={runs.model} more={runs.mode} className={cn("text-ink-3", small, big ? "min-h-5" : "min-h-4")} />
      <CardRunsLine text={runs.effort} mark={runs.key} className={cn("text-ink-3", small, big ? "min-h-5" : "min-h-4")} />
      <small className={cn("relative mt-1 block truncate text-ink-4", big ? "min-h-5 text-[12.5px] leading-5" : "min-h-4 text-[11px] leading-4")}>{intro}</small>
    </>
  );
}

/** A card's paper: the hand's, its shadow; raised a little as it is pointed at. */
const PAPER = "relative flex aspect-[152/208] min-w-0 flex-col overflow-hidden rounded-[16px] bg-paper text-left text-ink shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)]";
const LIFT = "g-press outline-none select-none transition-[transform,box-shadow] duration-(--dur-2) ease-(--ease-out) hover:-translate-y-1 hover:shadow-[0_10px_24px_rgba(0,0,0,0.16),0_0_0_0.5px_var(--edge)] focus-visible:ring-2 focus-visible:ring-ink/30";

/** A role's card in the grid: pressed, the role whole. */
function RoleCardKey({ role, hue }: { role: Role; hue: number }) {
  const runs = useRuns(role);
  return (
    <button type="button" onClick={() => showRole(role.id)} className={cn(PAPER, LIFT, "p-3.5")}>
      <RoleCard name={role.name} agent={role.agent} avatar={role.avatar} tint={cardTint(hue, role.color)} runs={runs} intro={introOf(role.persona)} />
    </button>
  );
}

/** The + card of a kind: most of it a large +, washed in the green of an agent at work, as the
 *  hand's last card; its foot 新建角色. */
function NewCard({ agent }: { agent: Agent }) {
  return (
    <button type="button" onClick={() => showRole(`new:${agent}`)} className={cn(PAPER, LIFT, "text-ink-3")}>
      <span className="grid flex-1 place-items-center bg-[color-mix(in_srgb,var(--run)_12%,var(--paper))] text-[color-mix(in_srgb,var(--run)_80%,var(--ink))]">
        <Plus size={48} strokeWidth={1.2} />
      </span>
      <span className="grid h-11 shrink-0 place-items-center border-t border-edge text-[13px]">{t("role.new")}</span>
    </button>
  );
}

/** The page of one role, or of one being made: back at the top left (a computer's; the phone's
 *  band over the window is it there), the large card, what it is at its right (under it on a
 *  phone). */
function Page({ card, children }: { card: ReactNode; children: ReactNode }) {
  const phone = useMedia(PHONE);
  return (
    <div className="min-h-0 flex-1 overflow-y-auto">
      {!phone && (
        <div className="sticky top-0 z-2 flex h-12 items-center px-4">
          <button type="button" onClick={() => showRole("")} className="g-press flex h-8 items-center gap-0.5 rounded-md pr-2.5 pl-1 text-[14px] text-ink-3 hover:g-picked hover:text-ink">
            <ChevronLeft size={17} />
            {t("role.title")}
          </button>
        </div>
      )}
      <div className={cn("mx-auto flex max-w-[960px]", phone ? "flex-col gap-7 px-5 pt-5 pb-8" : "items-start gap-12 px-12 pt-2 pb-10")}>
        <div className={cn("shrink-0", phone ? "mx-auto w-44" : "sticky top-14 w-60")}>{card}</div>
        <div className="flex min-w-0 flex-1 flex-col">{children}</div>
      </div>
    </div>
  );
}

/** A line of the page: its name at the left, its value or control at the right. */
function Line({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex min-h-12 min-w-0 items-center gap-4">
      <span className="shrink-0 text-[15px]">{label}</span>
      <span className="flex min-w-0 flex-1 items-center justify-end gap-2 text-[15px] text-ink-2">{children}</span>
    </div>
  );
}

/** The name, large, typed in place: saved as it is left or Enter is pressed, if changed; Esc puts
 *  back what it was. One refused goes back too. */
function NameIn({ value, save, enter, autoFocus, placeholder, onChange }: { value: string; save?: (v: string) => Promise<boolean>; enter?: () => void; autoFocus?: boolean; placeholder?: string; onChange?: (v: string) => void }) {
  const [v, setV] = useState(value);
  const [was, setWas] = useState(value);
  if (value !== was) {
    setWas(value);
    setV(value);
  }
  const bad = v.trim() !== "" && !validNick(v.trim());
  const commit = () => {
    const next = v.trim();
    if (!save) return;
    if (!next || next === value || bad) return setV(value);
    void save(next).then((ok) => ok || setV(value));
  };
  return (
    <input
      aria-label={t("profile.name")}
      value={v}
      maxLength={32}
      autoFocus={autoFocus}
      placeholder={placeholder}
      onChange={(e) => (setV(e.target.value), onChange?.(e.target.value))}
      onBlur={commit}
      onKeyDown={(e) => {
        if (e.nativeEvent.isComposing || e.keyCode === 229) return;
        if (e.key === "Enter") (enter ? enter() : e.currentTarget.blur());
        if (e.key === "Escape" && save && v !== value) (e.preventDefault(), e.stopPropagation(), setV(value), e.currentTarget.blur());
      }}
      className={cn("no-ring -mx-2 h-12 w-[calc(100%+16px)] min-w-0 rounded-lg bg-transparent px-2 text-[26px] font-semibold tracking-[0.005em] outline-none placeholder:text-ink-4 hover:g-picked focus:g-picked", bad && "text-err")}
    />
  );
}

/** What a role starts with, the start picker's parts (chat/channel/pick.tsx useDraft, as the +
 *  panel's and 邀请's menu has them) a line each: its model in a menu of its kind's models (none
 *  set: the agent's default ticked); under it the effort slider, the key it starts with at its
 *  right (UltraCode), where the model has levels or the agent a key; dsh's modes, where it has
 *  more than one. Each folds away (slides) where the agent or the model has none; their words as
 *  the page's rows'. set: as useDraft's. loose: effort is the level a start would run at, none set
 *  (EffortSlider's). */
function Picks({ agent, model, effort, loose, preset, attach, set }: { agent: Agent; model: string; effort: string; loose: boolean; preset: string; attach: string; set: (p: Draft) => void | Promise<boolean> }) {
  const d = useDraft({ agent, at: HERE, model, effort, preset, attach, set });
  return (
    <>
      <ModelPick d={d} />
      <Unfold open={d.v.levels.length > 1 || !!d.feat}>
        <div className="-mx-2.5">
          <EffortFoot page loose={loose} levels={d.v.levels} level={d.v.level} setEffort={d.setEffort} featKey={d.featKey} featTag={d.featTag} name={d.name} />
        </div>
      </Unfold>
      <Unfold open={d.presets.length > 1}>
        <PresetList page presets={d.presets} now={d.now} set={d.setPreset} className="-mx-2.5" />
      </Unfold>
    </>
  );
}

/** The model a role runs, in a menu of its kind's models (ModelList, the models alone). */
function ModelPick({ d }: { d: ReturnType<typeof useDraft> }) {
  // The menu opens to the side with more room.
  const key = useRef<HTMLButtonElement>(null);
  const [up, setUp] = useState(false);
  if (!d.v.models.length) return null;
  return (
    <Line label={t("composer.model")}>
      <Menu.Root
        onOpenChange={(o) => {
          const r = key.current?.getBoundingClientRect();
          if (o && r) setUp(r.top + r.height / 2 > window.innerHeight / 2);
        }}
      >
        <Menu.Trigger ref={key} aria-label={t("composer.model")} className="g-press -mr-1.5 flex h-9 min-w-0 cursor-default items-center gap-1 rounded-md px-2.5 text-[15px] text-ink-2 outline-none hover:g-picked data-popup-open:g-picked">
          <span className="min-w-0 truncate">{d.v.name || d.v.def?.name}</span>
          <ChevronDown size={15} className="shrink-0 text-ink-4" />
        </Menu.Trigger>
        <MenuPortal>
          <Menu.Positioner side={up ? "top" : "bottom"} align="end" sideOffset={6} collisionPadding={8} className="z-50">
            <Menu.Popup finalFocus={false} className={cn(POPUP, "flex max-h-[min(calc(560px*var(--s)),var(--available-height))] w-[min(calc(280px*var(--s)),calc(100vw-16px))] flex-col")}>
              <ModelList models={d.models} value={d.v.value} pickModel={d.pickModel} levels={[]} level="" setEffort={async () => false} />
            </Menu.Popup>
          </Menu.Positioner>
        </MenuPortal>
      </Menu.Root>
    </Line>
  );
}

/** A card's colour (kumo, 2026-12-08): 跟随头像 (none: its face's, auto, shown as a dot of it), or
 *  one of a few soft ones (CARD_COLOURS), the one set raised. */
function ColourPick({ value, auto, set }: { value: string; auto: string; set: (color: string) => void }) {
  const own = value.toLowerCase();
  return (
    <Line label={t("role.colour")}>
      <span className="flex flex-wrap items-center justify-end gap-0.5">
        <button type="button" aria-pressed={!own} onClick={() => set("")} className={cn("g-press mr-1 flex h-8 items-center gap-1.5 rounded-full pr-2.5 pl-1.5 text-[13px] pointer-coarse:h-10", !own ? "g-picked text-ink" : "text-ink-3 hover:g-picked hover:text-ink")}>
          <span className="size-4 rounded-full shadow-[inset_0_0_0_0.5px_var(--edge)] transition-[background-color] duration-(--dur-3)" style={{ background: auto }} />
          {t("role.colourAuto")}
        </button>
        {CARD_COLOURS.map((c) => (
          <button key={c} type="button" aria-label={c} aria-pressed={own === c} onClick={() => set(c)} className={cn("g-press grid size-8 place-items-center rounded-full pointer-coarse:size-10", own === c ? "g-picked" : "hover:g-picked")}>
            <span className="size-5 rounded-full" style={{ background: c }} />
          </button>
        ))}
      </span>
    </Line>
  );
}

/** One role whole: each change saved as it is made. */
function Editor({ role, hue }: { role: Role; hue: number }) {
  const qc = useQueryClient();
  const now = useMinute();
  const runs = useRuns(role);
  // A picture chosen for the face, cropped round under its line as 编辑资料's is.
  const [picture, setPicture] = useState<string | null>(null);
  const file = useRef<HTMLInputElement>(null);
  const patch = async (p: RolePatch) => {
    try {
      const got = await api.patchRole(role.id, p);
      // Shown at once; the list is asked again as the change is carried (roles.tsx useRoles).
      qc.setQueriesData<Role[]>({ queryKey: ["roles"] }, (old) => old?.map((r) => (r.id === got.id ? got : r)));
      return true;
    } catch (e) {
      toast(t("err.action"), { error: true, description: refused(e) });
      return false;
    }
  };
  const remove = async () => {
    try {
      await api.deleteRole(role.id);
      showRole("");
      qc.setQueriesData<Role[]>({ queryKey: ["roles"] }, (old) => old?.filter((r) => r.id !== role.id));
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    }
  };
  const asked = useQuery(choicesQ(role.agent, HERE)).data;
  // Another model: its effort let go of where that model has no such level.
  const pick = ({ model, ...p }: Draft) => patch(model === undefined ? p : { ...p, model, ...(role.effort && !draftEffort(asked, model, role.effort) ? { effort: "" } : {}) });
  const drop = () => setPicture((old) => (old && URL.revokeObjectURL(old), null));
  const upload = (f: File) => setPicture((old) => (old && URL.revokeObjectURL(old), URL.createObjectURL(f)));
  return (
    <Page
      card={
        <div className={cn(PAPER, "p-4")}>
          <RoleCard big name={role.name} agent={role.agent} avatar={role.avatar} tint={cardTint(hue, role.color)} runs={runs} intro={introOf(role.persona)} face={{ label: t("profile.upload"), run: () => file.current?.click() }} />
          <input
            ref={file}
            type="file"
            accept="image/png,image/jpeg,image/webp"
            hidden
            onChange={(e) => {
              const f = e.target.files?.[0];
              e.target.value = "";
              if (f) upload(f);
            }}
          />
        </div>
      }
    >
      <NameIn key={role.id} value={role.name} save={(name) => patch({ name })} />
      <span className="mb-4 flex items-center gap-1.5 text-[14px] text-ink-3">
        <Logo agent={role.agent} size={14} className="shrink-0" />
        {agentName(role.agent)}
      </span>
      {/* Its effort as a start of it runs at (useRuns): its own, else the level last picked for its model. */}
      <Picks agent={role.agent} model={role.model ?? ""} effort={role.effort || pickedEffort(asked, role.model ?? "")} loose={!role.effort} preset={role.preset ?? ""} attach={role.attach ?? ""} set={pick} />
      <ColourPick value={role.color ?? ""} auto={cardTint(hue)} set={(color) => void patch({ color })} />
      <FacePick big label={t("profile.avatar")} preview={<span className="grid size-7 place-items-center overflow-hidden rounded-full bg-paper shadow-[0_0_0_0.5px_var(--edge)]">{role.avatar ? <img src={role.avatar} alt="" className="size-full object-cover" /> : <Logo agent={role.agent} size={16} />}</span>} set={(avatar) => patch({ avatar })} upload={upload} />
      <Unfold open={!!picture}>
        {picture && (
          <div className="flex justify-center py-2">
            <Crop
              src={picture}
              onCancel={drop}
              onDone={(b) =>
                void asDataURL(b)
                  .then((avatar) => patch({ avatar }))
                  .then((ok) => ok && drop())
              }
            />
          </div>
        )}
      </Unfold>
      <Line label={t("profile.memory")}>
        <span className="tabular-nums">{role.memories ?? 0}</span>
      </Line>
      <Line label={t("role.used")}>
        <span>{ago(role.used, now)}</span>
      </Line>
      <h3 className="m-0 mt-7 mb-2 text-[15px] font-medium">{t("profile.persona")}</h3>
      <PersonaEditor value={role.persona} save={(p) => patch({ persona: p }).then((ok) => ok || Promise.reject(new Error(t("err.action"))))} />
      <SureFoot label={t("role.delete")} sure={t("role.deleteSure")} run={() => void remove()} />
    </Page>
  );
}

/** A name for a new role of agent no role has (any case): its agent's name ("Claude"; spaces as
 *  -, else its id), then -2, -3… as the server names one kept from a session (freeRoleName).
 *  Exported for its test. */
export function freeName(agent: Agent, roles: Pick<Role, "name">[]): string {
  const named = agentName(agent).trim().replace(/\s+/g, "-");
  const base = validNick(named) ? named : agent;
  const taken = (n: string) => roles.some((r) => r.name.toLowerCase() === n.toLowerCase());
  let out = base;
  for (let k = 2; taken(out); k++) out = `${base}-${k}`;
  return out;
}

/** A new role of a kind: its name (filled in, freeName), its kind (one this Iridium has), its
 *  model (the agent's default ticked) and effort, its colour, its 设定 written or a host's taken
 *  (its name where none is changed); 创建 makes it and opens it whole. */
function Maker({ first, roles, kinds, kindName }: { first: Agent; roles: Role[]; kinds: Agent[]; kindName: (k: Agent) => string }) {
  const qc = useQueryClient();
  const [agent, setAgent] = useState<Agent>(kinds.includes(first) ? first : (kinds[0] ?? first));
  // The name filled in till one is typed: another kind's as the kind changes.
  const [typed, setTyped] = useState<string | null>(null);
  const name = typed ?? freeName(agent, roles);
  // What it starts with (useDraft's Draft): the agent's own till one is picked.
  const [draft, setDraft] = useState<Draft>({});
  const { model = "", effort = "", preset = "", attach = "" } = draft;
  const [color, setColor] = useState("");
  const [persona, setPersona] = useState("");
  const [busy, setBusy] = useState(false);
  const asked = useQuery(choicesQ(agent, HERE)).data;
  const runs = useRuns({ agent, model, effort, preset, attach });
  const bad = name.trim() !== "" && !validNick(name.trim());
  const ok = kinds.includes(agent) && name.trim() !== "" && !bad && !busy;
  const take = (p: HostPersona) => {
    setPersona(p.text.slice(0, PersonaMax));
    if (typed === null && validNick(p.name)) setTyped(p.name);
  };
  const create = async () => {
    if (!ok) return;
    setBusy(true);
    try {
      const level = draftEffort(asked, model, effort);
      const r = await api.newRole({ name: name.trim(), agent, ...(model && { model }), ...(level && { effort: level }), ...(preset && { preset }), ...(attach && { attach }), ...(color && { color }), ...(persona.trim() ? { persona: persona.trim() } : {}) });
      qc.setQueriesData<Role[]>({ queryKey: ["roles"] }, (old) => (old ? [...old.filter((x) => x.id !== r.id), r] : old));
      showRole(r.id);
    } catch (e) {
      toast(t("err.action"), { error: true, description: refused(e) });
      setBusy(false);
    }
  };
  // Its face is its agent's mark till one is given: its colour the mark's.
  const auto = cardTint(BRAND[agent] ?? 250);
  return (
    <Page card={<div className={cn(PAPER, "p-4")}><RoleCard big name={name.trim() || t("role.new")} faint={!name.trim()} agent={agent} tint={color || auto} runs={runs} intro={introOf(persona)} /></div>}>
      {/* Typed into at once with a keyboard; a touch screen's keyboard not brought up (docs/前端设计规范.md "打开表单不弹输入法"). */}
      <NameIn value={name} onChange={setTyped} enter={() => void create()} autoFocus={fine()} placeholder={t("profile.name")} />
      <div className="mb-4 h-5" />
      <Line label={t("role.agent")}>
        <Choose label={t("role.agent")} value={agent} onChange={(a) => (setAgent(a as Agent), setDraft({}))} options={kinds.map((k) => ({ value: k, label: kindName(k) }))} className="h-9 max-w-64 text-[15px]" />
      </Line>
      {/* The effort shown as a start of it would run at: the one picked, else the level last picked for its model. */}
      <Picks agent={agent} model={model} effort={effort || pickedEffort(asked, model)} loose={!effort} preset={preset} attach={attach} set={(p) => setDraft((d) => ({ ...d, ...p, ...(p.model !== undefined ? { effort: draftEffort(asked, p.model, d.effort ?? "") } : {}) }))} />
      <ColourPick value={color} auto={auto} set={setColor} />
      <h3 className="m-0 mt-7 mb-2 flex items-baseline gap-2 text-[15px] font-medium">
        {t("profile.persona")}
        <span className="min-w-0 flex-1 truncate text-xs font-normal text-ink-3">{t("profile.personaHint")}</span>
        <span className={cn("text-xs font-normal tabular-nums", [...persona].length > PersonaMax ? "text-err" : "text-ink-3")}>{`${[...persona].length}/${PersonaMax}`}</span>
      </h3>
      <textarea
        aria-label={t("profile.persona")}
        value={persona}
        maxLength={PersonaMax}
        onChange={(e) => setPersona(e.target.value)}
        className="no-ring no-bar h-56 w-full min-w-0 resize-none overflow-y-auto rounded-md bg-fill px-3 py-2.5 text-sm leading-6 placeholder:text-ink-3 focus:bg-fill-2"
      />
      <HostPersonas take={take} />
      <div className="mt-auto flex justify-end pt-6">
        <MainKey busy={busy} disabled={!ok} onClick={() => void create()} className="h-9 px-4 text-[15px]">
          {t("role.create")}
        </MainKey>
      </div>
    </Page>
  );
}

/** The cards read only (the settings' 角色, manage.tsx; kumo, 2026-12-08): a block a kind of agent,
 *  its name over its roles' cards as the grid draws them, no + card, nothing pressed. */
export function RolesPreview() {
  const roles = useRoles();
  const infos = useQuery(agentsQ).data ?? [];
  const kinds = AGENTS.filter((k) => roles.some((r) => r.agent === k));
  const hues = useHueNumbers(
    roles.map((r): [string, string | undefined, number | undefined] => [`role:${r.id}`, r.avatar, BRAND[r.agent]]),
    CARD_GAP,
  );
  return (
    <div className="flex flex-col gap-8">
      {kinds.length === 0 && <p className="m-0 px-2 text-sm text-ink-3">{t("manage.none")}</p>}
      {kinds.map((k) => (
        <section key={k} aria-label={agentName(k)} className="flex flex-col gap-3">
          <h3 className="m-0 flex items-center gap-2 text-sm leading-6 font-medium">
            <Logo agent={k} size={16} className="shrink-0" />
            <span className="truncate">{infos.find((a) => a.agent === k)?.name || agentName(k)}</span>
          </h3>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(140px,1fr))] gap-4">
            {roles
              .filter((r) => r.agent === k)
              .map((r) => (
                <StillCard key={r.id} role={r} hue={hues.get(`role:${r.id}`) ?? 250} />
              ))}
          </div>
        </section>
      ))}
    </div>
  );
}

function StillCard({ role, hue }: { role: Role; hue: number }) {
  const runs = useRuns(role);
  return (
    <div className={cn(PAPER, "p-3.5")}>
      <RoleCard name={role.name} agent={role.agent} avatar={role.avatar} tint={cardTint(hue, role.color)} runs={runs} intro={introOf(role.persona)} />
    </div>
  );
}
