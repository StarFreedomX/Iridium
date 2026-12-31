// Two independent libraries. Navigating into a card keeps the list and folder selection mounted.
import { useQueryClient } from "@tanstack/react-query";
import { Check, ChevronLeft, FileText, Folder, Palette, Plus, Trash2 } from "lucide-react";
import { useLayoutEffect, useRef, useState } from "react";
import type { Appearance, Template } from "./api/types.gen";
import { PersonaMax } from "./api/types.gen";
import { useFacePick } from "./apps";
import { asDataURL } from "./facepick";
import { useApi } from "./api/useapi";
import { validLabel } from "./chat/channel/lib";
import { t, useLang } from "./i18n";
import { useTemplates, useAppearances } from "./libraries";
import { HostPersonas } from "./persona";
import { cardsIn, allFolders, folderName, normFolder, parentOf, subfolders } from "./rolefolders";
import { LIFT, LIFT_KEY } from "./roledeck";
import { showRole, useRoleShown } from "./rolesopen";
import { toast, errText } from "./toast";
import { cn, FaceChangeOver } from "./ui";

type Section = "templates" | "appearances";
type Entry = Template | Appearance;
const field = "g-field w-full min-w-0 rounded-lg px-3 py-2 text-sm outline-none focus:ring-1 focus:ring-ink/30";

function LibrarySection({
  kind,
  items,
  readOnly,
  folder,
  go,
  open,
}: {
  kind: Section;
  items: Entry[];
  readOnly?: boolean;
  folder: string;
  go: (path: string) => void;
  open: (id: string) => void;
}) {
  const templates = kind === "templates";
  const dirs = subfolders(items, folder);
  const cards = cardsIn(items, folder);
  const add = t(templates ? "role.new" : "role.decorNew");
  const Icon = templates ? FileText : Palette;
  return (
    <section className={cn("py-4", !templates && "border-t border-edge")} data-card-section={kind}>
      <header className="mb-3 flex h-8 items-center gap-2">
        <Icon size={16} className="text-ink-3" />
        <h3 className="text-sm font-semibold">{t(templates ? "role.roles" : "role.decors")}</h3>
        <span className="text-xs text-ink-3">{items.length}</span>
        {folder && (
          <button type="button" className="g-press flex min-w-0 items-center gap-1 rounded-md px-2 py-1 text-xs text-ink-2 ring-1 ring-edge hover:g-picked hover:text-ink" onClick={() => go(parentOf(folder))}>
            <ChevronLeft size={13} />
            <span className="truncate">{folder}</span>
          </button>
        )}
        {!readOnly && (
          <button
            type="button"
            aria-label={add}
            onClick={() => open("new")}
            className="g-press ml-auto grid size-7 shrink-0 place-items-center rounded-lg text-ink-2 hover:g-picked hover:text-ink"
          >
            <Plus size={16} />
          </button>
        )}
      </header>
      <div className="grid grid-cols-[repeat(auto-fill,minmax(min(124px,100%),1fr))] gap-3">
        {dirs.map((dir) => (
          <button
            type="button"
            key={dir}
            className={cn(LIFT, LIFT_KEY, "!aspect-auto min-h-26 items-center justify-center gap-2 p-3 text-sm")}
            onClick={() => go(dir)}
          >
            <Folder size={23} className="text-ink-3" />
            <span className="max-w-full truncate">{folderName(dir)}</span>
          </button>
        ))}
        {cards.map((item) => (
          <button
            type="button"
            key={item.id}
            data-library-card={item.id}
            className={cn(LIFT, LIFT_KEY, "!aspect-auto min-h-31 gap-2 p-3", !templates && "items-center justify-center")}
            onClick={() => open(item.id)}
          >
            {"persona" in item ? (
              <>
                <span className="flex w-full items-center gap-2">
                  {item.avatar && <img src={item.avatar} alt="" className="size-7 shrink-0 rounded-full object-cover" />}
                  <b className="truncate text-sm">{item.name}</b>
                </span>
                <span className="line-clamp-4 whitespace-pre-wrap text-xs leading-5 text-ink-3">{item.persona}</span>
              </>
            ) : (
              <>
                {item.avatar ? <img src={item.avatar} alt="" className="size-15 rounded-full object-cover" /> : <Palette size={30} className="text-ink-3" />}
                <b className="max-w-full truncate text-sm">{item.name}</b>
              </>
            )}
          </button>
        ))}
        {!dirs.length && !cards.length && !readOnly && (
          <button
            type="button"
            className="g-press flex min-h-27 flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-edge text-xs text-ink-3 hover:g-picked hover:text-ink"
            onClick={() => open("new")}
          >
            <Plus size={18} />
            {add}
          </button>
        )}
      </div>
    </section>
  );
}

function Editor({
  entry,
  kind,
  node,
  folder,
  folders,
  readOnly,
  back,
}: {
  entry?: Entry;
  kind: Section;
  node?: string;
  folder: string;
  folders: string[];
  readOnly?: boolean;
  back: () => void;
}) {
  const api = useApi(),
    qc = useQueryClient();
  const tpl = kind === "templates";
  const [name, setName] = useState(entry?.name ?? "");
  const [path, setPath] = useState(entry?.folder ?? folder);
  const [persona, setPersona] = useState(entry && "persona" in entry ? entry.persona : "");
  const [avatar, setAvatar] = useState<string>();
  const pic = avatar ?? entry?.avatar;
  const portrait = useFacePick(async (blob) => setAvatar(await asDataURL(blob)), t("profile.avatar"));
  const [armed, arm] = useState(false);
  const [busy, working] = useState(false);
  const normalized = normFolder(path);
  const valid = name.trim() && validLabel(name.trim()) && normalized !== null && (tpl ? persona.trim() && [...persona].length <= PersonaMax : !!entry || !!pic);
  const save = async (remove = false) => {
    if (readOnly || busy || (!remove && !valid)) return;
    if (remove && !armed) {
      arm(true);
      return;
    }
    working(true);
    try {
      const common = { name: name.trim(), folder: normalized ?? "", ...(avatar !== undefined ? { avatar } : {}) };
      if (remove && entry) await (tpl ? api.deleteTemplate(entry.id, node) : api.deleteAppearance(entry.id, node));
      else if (tpl) {
        const body = { ...common, persona: persona.trim() };
        await (entry ? api.patchTemplate(entry.id, body, node) : api.newTemplate(body, node));
      } else {
        await (entry ? api.patchAppearance(entry.id, common, node) : api.newAppearance(common, node));
      }
      await qc.invalidateQueries({ queryKey: [kind] });
      back();
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    } finally {
      working(false);
    }
  };
  return (
    <div className="g-fade flex flex-col gap-4 py-4">
      <header className="flex items-center gap-2">
        <button type="button" aria-label={t("cards.back")} className="g-press grid size-8 place-items-center rounded-lg text-ink-2 hover:g-picked hover:text-ink" onClick={back}>
          <ChevronLeft size={18} />
        </button>
        <b className="min-w-0 flex-1 truncate text-sm">{entry?.name || t(tpl ? "role.new" : "role.decorNew")}</b>
        {readOnly ? (
          <span className="text-xs text-ink-3">{t("role.readOnly")}</span>
        ) : (
          <button
            type="button"
            disabled={!valid || busy || !!portrait.crop}
            onClick={() => void save()}
            className="g-press flex h-8 items-center gap-1 rounded-lg bg-ink px-3 text-sm text-paper disabled:opacity-40"
          >
            <Check size={14} />
            {t(entry ? "manage.save" : "role.create")}
          </button>
        )}
      </header>
      {portrait.crop || (
        <div className="flex flex-col items-center gap-2">
          <button
            type="button"
            disabled={readOnly || busy}
            aria-label={t("profile.avatar")}
            onClick={portrait.open}
            className="group g-press g-disc relative grid size-24 place-items-center overflow-hidden rounded-full text-ink-3"
          >
            {pic ? <img src={pic} alt="" className="size-full object-cover" /> : tpl ? <FileText size={30} /> : <Palette size={30} />}
            {!readOnly && <FaceChangeOver size={96} />}
          </button>
          {!readOnly && (
            <>
              {portrait.input}
              <div className="flex gap-1 text-sm">
                <button type="button" className="g-press rounded-lg px-3 py-1.5 hover:g-picked" disabled={busy} onClick={portrait.open}>
                  {t("profile.upload")}
                </button>
                <button type="button" className="g-press rounded-lg px-3 py-1.5 text-err hover:g-picked disabled:opacity-40" disabled={busy || !pic} onClick={() => setAvatar("")}>
                  {t("profile.remove")}
                </button>
              </div>
            </>
          )}
        </div>
      )}
      <label className="flex flex-col gap-1 text-xs text-ink-3">
        {t("profile.name")}
        <input readOnly={readOnly} className={field} value={name} maxLength={32} onChange={(e) => setName(e.target.value)} />
      </label>
      <label className="flex flex-col gap-1 text-xs text-ink-3">
        {t("role.folder")}
        <input
          readOnly={readOnly}
          list="card-folders"
          className={field}
          value={path}
          aria-invalid={normalized === null}
          onChange={(e) => setPath(e.target.value)}
        />
        <datalist id="card-folders">
          {folders.map((f) => (
            <option key={f} value={f} />
          ))}
        </datalist>
      </label>
      {tpl && (
        <>
          <label className="flex flex-col gap-1 text-xs text-ink-3">
            {t("profile.persona")}
            <textarea
              readOnly={readOnly}
              className={cn(field, "h-52 resize-y leading-6")}
              value={persona}
              maxLength={PersonaMax}
              onChange={(e) => setPersona(e.target.value)}
            />
          </label>
          {!node && !readOnly && (
            <HostPersonas
              take={(p) => {
                setPersona(p.text);
                if (!name.trim()) setName(p.name);
              }}
            />
          )}
        </>
      )}
      {entry && !readOnly && (
        <button
          type="button"
          onBlur={() => arm(false)}
          onClick={() => void save(true)}
          className="g-press flex items-center gap-1 self-start rounded-lg px-2 py-1.5 text-sm text-err hover:g-picked"
        >
          <Trash2 size={15} />
          {t(armed ? "role.deleteSure" : tpl ? "role.delete" : "role.decorDelete")}
        </button>
      )}
    </div>
  );
}

export function RoleBoard({ node, readOnly, active = true }: { node?: string; readOnly?: boolean; active?: boolean }) {
  useLang();
  const templates = useTemplates(node),
    appearances = useAppearances(node);
  const shown = useRoleShown();
  const [kind, id] = shown.split(":") as [Section, string | undefined];
  const [folders, setFolders] = useState({ templates: "", appearances: "" });
  const root = useRef<HTMLDivElement>(null);
  const offset = useRef(0);
  const scroller = () => root.current?.closest<HTMLElement>(".overflow-y-auto");
  useLayoutEffect(() => {
    if (active) {
      const page = scroller();
      if (page) page.scrollTop = shown ? 0 : offset.current;
    }
  }, [shown, active]);
  const entries = { templates, appearances };
  const entry = entries[kind]?.find((x) => x.id === id);
  return (
    <div ref={root} className="px-3 text-ink">
      {active && id && (entry || id === "new") ? (
        <Editor
          key={shown}
          kind={kind}
          entry={entry}
          node={node}
          readOnly={readOnly}
          folders={allFolders(entries[kind])}
          folder={folders[kind]}
          back={() => showRole("")}
        />
      ) : (
        <div>
          {(["templates", "appearances"] as const).map((k) => (
            <LibrarySection
              key={k}
              kind={k}
              items={entries[k]}
              readOnly={readOnly}
              folder={folders[k]}
              go={(path) => setFolders({ ...folders, [k]: path })}
              open={(key) => {
                offset.current = scroller()?.scrollTop ?? 0;
                showRole(k + ":" + key);
              }}
            />
          ))}
        </div>
      )}
    </div>
  );
}
