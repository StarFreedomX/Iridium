// 装扮's packs (docs/packs.md): this Iridium's, one's own first in the order they are drawn, each with
// the places it changes and who has it on; under them an import, and the folder they are in. Then the
// places, each on or off on this device.
import { useQueryClient, type QueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { apiOf } from "./api/client";
import type { Pack, Packs } from "./api/types.gen";
import { useQuery } from "./api/query";
import { useApi } from "./api/useapi";
import { Face } from "./chat/channel/face";
import { useMe, useWhoList } from "./data";
import { langNow, t } from "./i18n";
import { AddItemRow, ItemRow } from "./itemrow";
import { useMoves } from "./motion";
import { lookOf, PackThumb, PLACES, setPlace, usePlacesOff, type Place } from "./packs";
import { listDrop, type Edge } from "./reorder";
import { DropLine, useRowDrag } from "./rowdrag";
import { Block, Field, KEY } from "./rows";
import { useCarried, useList } from "./store";
import { errText, toast } from "./toast";
import { Avatar, cn, CopyKey, SureKey, Switch, Tip } from "./ui";
import { personPattern, selfNode, who } from "./who";

const packsQ = (qc: QueryClient) => ({ queryKey: ["packs"], queryFn: () => apiOf(qc).packs() });
/** The folder, read as the page's row is pointed at. */
export const packsAhead = (qc: QueryClient) => void qc.prefetchQuery({ ...packsQ(qc), staleTime: 5_000 });

const placeName = (p: Place) => t(`pack.${p}`);
/** Whether id belongs to this Iridium (raw node check, before bound-account rewriting). */
const isLocalID = (id: string) => {
  const i = id.indexOf("/");
  return i < 0 || id.slice(0, i) === selfNode();
};
/** The id a zip is imported under: its file's name, as far as an id may have it. */
export const packID = (file: string) =>
  file
    .replace(/\.zip$/i, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+/, "")
    .slice(0, 32)
    .replace(/-+$/, "") || "pack";

/** shown with from put at to's edge. */
const placed = (shown: string[], from: string, to: string, edge: Edge) => {
  const rest = shown.filter((id) => id !== from);
  rest.splice(rest.indexOf(to) + (edge === "bottom" ? 1 : 0), 0, from);
  return rest;
};

export function PackShelf() {
  const api = useApi();
  const qc = useQueryClient();
  const me = useMe().data;
  const state = useCarried<Packs>("packs", true);
  const folder = useQuery(packsQ(qc)).data;
  const off = usePlacesOff();
  const file = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const [busy, setBusy] = useState(false);
  // What was asked for, till the state says the same.
  const [asked, setAsked] = useState<string[]>();
  const packs = Array.isArray(state?.packs) ? state.packs : [];
  const wornMap = state?.worn && typeof state.worn === "object" ? state.worn : {};
  const rawWorn = me ? wornMap[me.id] : undefined;
  const worn = (Array.isArray(rawWorn) ? rawWorn : []).filter((id) => packs.some((p) => p.id === id));
  const same = worn.join() === asked?.join();
  useEffect(() => void (same && setAsked(undefined)), [same]);

  const on = [...new Set((asked ?? worn).filter((id) => packs.some((p) => p.id === id)))];
  const rows = [...on.map((id) => packs.find((p) => p.id === id)!), ...packs.filter((p) => !on.includes(p.id))];
  const moves = useMoves(list, true);
  moves(rows.map((p) => p.id).join());

  const wear = async (ids: string[]) => {
    setAsked(ids);
    try {
      await api.wearPacks(ids);
    } catch (e) {
      setAsked(undefined);
      toast(t("packs.list"), { error: true, description: errText(e) });
    }
  };
  const take = async (f: File) => {
    setBusy(true);
    try {
      const got = await api.importPack(packID(f.name), f);
      if (got.ignored?.length) toast(got.name, { description: t("packs.ignored", { files: got.ignored.map((x) => x.file).join(", ") }) });
      await wear([got.id, ...on.filter((id) => id !== got.id)]);
    } catch (e) {
      toast(t("packs.import"), { error: true, description: errText(e) });
    } finally {
      setBusy(false);
    }
  };
  const fail = (what: string) => (e: unknown) => void toast(what, { error: true, description: errText(e) });

  return (
    <>
      <Block title={t("packs.list")}>
        <input
          hidden
          ref={file}
          type="file"
          accept=".zip,application/zip"
          onChange={(e) => {
            const f = e.target.files?.[0];
            e.target.value = "";
            if (f) void take(f);
          }}
        />
        <div ref={list} className="relative flex flex-col" {...listDrop()}>
          <DropLine list={list} />
          {rows.map((p) => (
            <PackRow
              key={p.id}
              p={p}
              on={on.includes(p.id)}
              movable={on.length > 1 && on.includes(p.id)}
              users={Object.keys(wornMap).filter((w) => isLocalID(w) && Array.isArray(wornMap[w]) && wornMap[w]!.includes(p.id))}
              put={(v) => void wear(v ? [p.id, ...on.filter((id) => id !== p.id)] : on.filter((id) => id !== p.id))}
              land={(from, to, edge) => void wear(placed(on, from, to, edge))}
              drop={me && (me.admin || p.by === me.id) ? () => void api.deletePack(p.id).catch(fail(p.name)) : undefined}
            />
          ))}
        </div>
        <AddItemRow id="pack-add" label={t(busy ? "packs.importing" : "packs.import")} onClick={() => !busy && file.current?.click()} />
        {folder?.dir && (
          <Field label={t("packs.folder")}>
            <span className="min-w-0 truncate font-mono text-xs select-text">{folder.dir}</span>
            {folder.here ? (
              <button type="button" className={cn(KEY, "-mr-2")} onClick={() => void api.showPacks().catch(fail(t("packs.folder")))}>
                {t("packs.open")}
              </button>
            ) : (
              <CopyKey text={folder.dir} />
            )}
          </Field>
        )}
      </Block>
      <Block title={t("packs.places")}>
        {PLACES.map((p) => (
          <Field key={p} label={placeName(p)}>
            <Switch label={placeName(p)} on={!off(p)} onChange={(v) => setPlace(p, v)} />
          </Field>
        ))}
      </Block>
    </>
  );
}

const PACK_LANE = "settings-packs";

function PackRow({ p, on, movable, users, put, land, drop }: { p: Pack; on: boolean; movable: boolean; users: string[]; put: (on: boolean) => void; land: (from: string, to: string, edge: Edge) => void; drop?: () => void }) {
  const { dragging, extra } = useRowDrag("pack", p.id, PACK_LANE, movable, land);
  const name = p.name;
  return (
    <ItemRow
      id={`pack:${p.id}`}
      face={<PackThumb pack={p} />}
      name={<span className="truncate">{name}</span>}
      line={<span className="truncate">{PLACES.filter((x) => lookOf([p], x)).map(placeName).join(langNow() === "zh" ? "、" : ", ")}</span>}
      faded={dragging}
      extra={extra}
      end={
        <span className="flex items-center gap-2">
          <Users ids={users} />
          {drop && (
            <SureKey label={t("packs.delete")} sure={t("packs.deleteSure")} run={drop} className="size-8">
              <Trash2 size={15} />
            </SureKey>
          )}
          <Switch label={name} on={on} onChange={put} />
        </span>
      }
    />
  );
}

const FACES = 4;
/** Who has a pack on: their faces, the rest a number. */
function Users({ ids }: { ids: string[] }) {
  const people = useWhoList();
  const sessions = useList();
  if (!ids.length) return null;
  return (
    <span role="img" aria-label={t("packs.users", { n: ids.length })} className="flex items-center gap-0.5 text-xs text-ink-3 tabular-nums">
      {ids.slice(0, FACES).map((id) => {
        const w = who(id);
        if (w.kind === "agent") return <Face key={id} id={w.session!} agent={sessions?.find((s) => s.id === w.session)?.agent ?? "claude"} size={18} />;
        const person = people.find((x) => x.id === id);
        return (
          <Tip key={id} label={person?.name ?? id}>
            <span className="grid"><Avatar src={person?.avatar} name={person?.name ?? id} size={18} pattern={personPattern(id)} /></span>
          </Tip>
        );
      })}
      {ids.length > FACES && <span className="pl-0.5">+{ids.length - FACES}</span>}
    </span>
  );
}
