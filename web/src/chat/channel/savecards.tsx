import { Menu } from "@base-ui/react/menu";
import { Contact, Image, Plus } from "lucide-react";
import { useQueryClient, type QueryClient } from "@tanstack/react-query";
import { useQuery } from "../../api/query";
import type { Appearance, Profile, Template } from "../../api/types.gen";
import { manages, useMe } from "../../data";
import { t } from "../../i18n";
import { prefetchRoles, saveAsAppearance, saveAsTemplate, useAppearances, useTemplates } from "../../libraries";
import { cn, MENU_ITEM } from "../../ui";
import { agentOfRecord } from "../../who";
import { cardQ, profileQ } from "./gate";
import { Deeper, POPUP, SUB } from "./pages";

export const hasInstructions = (p?: Profile) => !!p?.persona?.trim();
export const hasPortrait = (p?: Profile) => p?.face?.from === "own" || p?.face?.from === "appearance" || p?.face?.from === "template";

export function prefetchSaveCards(qc: QueryClient, session: string, channel = "") {
  if (!manages(qc.getQueryData(["me"]))) return;
  void qc.prefetchQuery({ ...profileQ(channel, session), staleTime: 5000 });
  prefetchRoles(undefined, undefined, qc);
}

// Use the profile the server copies, including the label distinct from a channel nickname.
export function SaveCards({ session, channel = "", i = 0 }: { session: string; channel?: string; i?: number }) {
  const admin = manages(useMe().data);
  const qc = useQueryClient();
  const key = cardQ(agentOfRecord(session)).queryKey;
  const { data: profile } = useQuery({
    ...profileQ(channel, session),
    enabled: admin && !!session,
    staleTime: 5000,
    initialData: () => qc.getQueryData<Profile>(key),
    initialDataUpdatedAt: () => qc.getQueryState(key)?.dataUpdatedAt,
  });
  if (!admin || !profile) return null;
  return (
    <>
      {hasInstructions(profile) && <SaveOption session={session} name={profile.role || profile.name || profile.agentName} i={i} />}
      {hasPortrait(profile) && <SaveOption session={session} name={profile.name || profile.agentName} i={i + 1} appearance />}
    </>
  );
}

function SaveOption({ session, name, i, appearance = false }: { session: string; name?: string; i: number; appearance?: boolean }) {
  const templates = useTemplates();
  const appearances = useAppearances();
  const same: (Template | Appearance)[] = (appearance ? appearances : templates).filter((c) => c.name === name);
  const label = t(appearance ? "profile.decorSave" : "profile.roleSave");
  const Icon = appearance ? Image : Contact;
  const save = appearance ? saveAsAppearance : saveAsTemplate;
  const row = (
    <>
      <span className="text-ink-2">
        <Icon size={15} />
      </span>
      <span className="flex-1">{label}</span>
    </>
  );
  if (!same.length)
    return (
      <Menu.Item className={MENU_ITEM} onClick={() => void save(session)}>
        {row}
      </Menu.Item>
    );
  return (
    <Deeper row={row} title={label} i={i} popup={cn(POPUP, SUB)}>
      {same.map((c) => (
        <Menu.Item key={c.id} className={MENU_ITEM} onClick={() => void save(session, c.id)}>
          {c.avatar ? <img src={c.avatar} alt="" className="size-5 rounded-face" /> : <Icon size={15} />}
          <span className="flex min-w-0 flex-col">
            <span>{t("profile.roleOver", { name: c.name })}</span>
            {same.length > 1 && <span className="max-w-48 truncate text-xs text-ink-3">{c.folder || ("persona" in c ? c.persona : c.id)}</span>}
          </span>
        </Menu.Item>
      ))}
      <Menu.Item className={MENU_ITEM} onClick={() => void save(session)}>
        <Plus size={15} />
        {t(appearance ? "role.decorNew" : "profile.roleAsNew")}
      </Menu.Item>
    </Deeper>
  );
}
