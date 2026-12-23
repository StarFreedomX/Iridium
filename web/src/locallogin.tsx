// This machine's own page, logged in as no one (docs/node.md "本机"; kumo, 2026-12-07: no owner):
// it speaks nowhere till it is someone. Who: one of the logins here, pressed, or a new one by its
// name and optional cropped avatar; the page then is that login's (本机登录, a device's login of
// theirs, its cookie set) and newly created logins proceed to server-driven onboarding (welcome.tsx).
import { SquareDashed, UserRound } from "lucide-react";
import { useRef, useState } from "react";
import { api } from "./api/client";
import { ofWeb } from "./apps";
import { Choice } from "./choice";
import { Crop } from "./crop";
import { useApps } from "./data";
import { t, useLang } from "./i18n";
import { errText, toast } from "./toast";
import { PLANET_FIELD, PlanetHead, PlanetPage } from "./planet";
import { Avatar, FaceChangeOver } from "./ui";
import { personPattern } from "./who";

export function LocalLogin() {
  const lang = useLang();
  const apps = useApps().data;
  const [name, setName] = useState("");
  const [avatar, setAvatar] = useState("");
  const [picture, setPicture] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const file = useRef<HTMLInputElement>(null);

  const drop = () =>
    setPicture((old) => {
      if (old) URL.revokeObjectURL(old);
      return null;
    });

  const go = async (as: { login?: string; name?: string; avatar?: string }) => {
    if (busy) return;
    setBusy(true);
    try {
      await api.localLogin(as);
      location.reload();
    } catch (e) {
      toast(t("local.failed"), { error: true, description: errText(e) });
      setBusy(false);
    }
  };

  // Whole as it is drawn: nothing till the logins are here (kept from before, or asked at once).
  if (!apps) return null;
  const logins = apps.logins.filter((l) => ofWeb(l) && l.approvedAt);
  const typed = name.trim();
  const first = logins.length === 0;

  const readFace = (blob: Blob) => {
    const r = new FileReader();
    r.onload = () => {
      setAvatar(String(r.result));
      drop();
    };
    r.readAsDataURL(blob);
  };
  // The new one's face, in a form of its own at the title's right, among the logins by its name.
  const face = (size: number) => (
    <button
      type="button"
      aria-label={t("me.avatar")}
      disabled={busy}
      onClick={() => file.current?.click()}
      className="group g-press relative grid shrink-0 place-items-center overflow-hidden rounded-full g-disc text-ink-3"
      style={{ width: size, height: size }}
    >
      {avatar ? <img src={avatar} alt="" draggable={false} className="size-full object-cover" /> : <UserRound size={size * 0.48} strokeWidth={1.5} />}
      <FaceChangeOver size={size} />
    </button>
  );
  const submit = () => void (typed && go({ name: typed, ...(avatar ? { avatar } : {}) }));

  return (
    <PlanetPage zh={lang === "zh"}>
      <PlanetHead title={t("local.title")} face={first && face(60)} />
      {!first && (
        <div className="-mx-2 mb-5 flex max-h-[40dvh] flex-col gap-1 overflow-y-auto px-2 no-bar">
          {logins.map((l) => (
            <button
              key={l.id}
              type="button"
              disabled={busy}
              onClick={() => void go({ login: l.id })}
              className="g-press flex h-11.5 shrink-0 items-center gap-3 rounded-[14px] px-2.5 text-left text-md text-ink hover:g-picked"
            >
              <Avatar src={l.avatar} name={l.name} size={28} pattern={personPattern(`${l.app}/${l.id}`)} />
              <span className="min-w-0 flex-1 truncate">{l.name}</span>
              {!l.bash && !l.admin && (
                <span className="g-tag inline-flex shrink-0 items-center gap-1 rounded-sm px-1.5 py-0.5 text-[11px] leading-4 text-ink-3">
                  <SquareDashed size={11} aria-hidden />
                  {t("guest.tag")}
                </span>
              )}
            </button>
          ))}
        </div>
      )}
      <form
        className="flex flex-col gap-2.5"
        onSubmit={(e) => {
          e.preventDefault();
          submit();
        }}
      >
        <div className="flex items-center gap-2.5">
          {!first && face(46)}
          <input
            value={name}
            placeholder={t("local.name")}
            aria-label={t("local.name")}
            autoFocus={first}
            onChange={(e) => setName(e.target.value)}
            className={PLANET_FIELD}
          />
        </div>
        <input
          ref={file}
          type="file"
          accept="image/*"
          hidden
          onChange={(e) => {
            const f = e.target.files?.[0];
            if (f) {
              setPicture((old) => {
                if (old) URL.revokeObjectURL(old);
                return URL.createObjectURL(f);
              });
            }
            e.target.value = "";
          }}
        />
        {picture && <Crop src={picture} onCancel={drop} labels={{ zoom: t("me.zoom"), cancel: t("me.cancel"), done: t("me.done") }} onDone={readFace} />}
        <Choice go={{ children: t("local.enter"), disabled: !typed, busy, onClick: submit }} />
      </form>
    </PlanetPage>
  );
}
