// Dialog opened when pressing an agent's avatar inside ProfileCard: shows the 512px large avatar
// (long-press saves it locally; native menu in mobile browsers, ir:download: bridge in the Android
// app) and up to three buttons for the agent, card and model avatar layers.
import { Dialog } from "@base-ui/react/dialog";
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { api } from "../../api/client";
import type { FaceFrom, Profile, ProfilePatch } from "../../api/types.gen";
import { Tall } from "../../create";
import { useApps, useMe } from "../../data";
import { asDataURL } from "../../facepick";
import { t } from "../../i18n";
import { ask, inApp, useApp } from "../../irapp";
import type { NodeInfo } from "../../node";
import { Crop } from "../../profile";
import { errText, toast } from "../../toast";
import { useCarried } from "../../store";
import { cn, DialogPortal, Logo, useLongPress, useSure } from "../../ui";
import { localSession, loginID } from "../../who";
import { useFaceSrc } from "./face";
import type { AgentRow } from "./lib";

type CropTarget = Exclude<FaceFrom, "">;

function extFromType(ct: string | null): string {
  const kind = (ct ?? "").split(";")[0].trim().toLowerCase();
  if (kind === "image/png") return "png";
  if (kind === "image/webp") return "webp";
  if (kind === "image/svg+xml") return "svg";
  return "jpg";
}

function appendLarge(src: string): string {
  if (!src || src.startsWith("data:")) return src;
  return `${src}${src.includes("?") ? "&" : "?"}size=large`;
}

function safeFileBase(name: string): string {
  const cleaned = name.replace(/[\\/:*?"<>|\s]+/g, "-").replace(/^-+|-+$/g, "");
  return cleaned || "agent";
}

export function AgentAvatarDialog({
  open,
  onOpenChange,
  channel,
  a,
  name,
  node,
  editable,
  profile,
  profileLoading,
  profileQueryKey,
  save,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  channel: string;
  a: AgentRow;
  name: string;
  node?: NodeInfo;
  editable: boolean;
  profile?: Profile;
  profileLoading: boolean;
  profileQueryKey: readonly unknown[];
  save: (p: ProfilePatch) => Promise<void>;
}) {
  const qc = useQueryClient();
  const me = useMe().data;
  const appsData = useApps().data;
  const apps = appsData?.apps;
  const app = useApp();
  const local = localSession(a);
  const faces = useCarried<Record<string, string>>("faces");
  const liveFace = useFaceSrc(local ?? "");
  const hasLiveFaceKey = local !== undefined && faces !== undefined && Object.prototype.hasOwnProperty.call(faces, local);
  const loginFallback = appsData?.logins.find((l) => loginID(l) === a.member)?.avatar ?? "";
  const isAndroidApp = inApp() && (app?.os === "android" || /Android/i.test(navigator.userAgent));

  const face = profile?.face;
  const isAdmin = node ? !!apps?.find((x) => x.id === node.id)?.linkGrant?.admin : !!me?.admin;

  const baseSrc =
    face?.from === ""
      ? ""
      : hasLiveFaceKey
        ? liveFace
        : local !== undefined
          ? liveFace || profile?.avatar || a.avatar || ""
          : profile?.avatar || a.avatar || loginFallback || "";
  const largeSrc = appendLarge(baseSrc);

  const [loadedSrc, setLoadedSrc] = useState("");
  const [failedSrc, setFailedSrc] = useState("");
  const [picture, setPicture] = useState<string>();
  const [target, setTarget] = useState<CropTarget>("own");
  const [busy, setBusy] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);

  useEffect(
    () => () => {
      if (picture) URL.revokeObjectURL(picture);
    },
    [picture],
  );

  // Reset transient crop state when the dialog closes.
  useEffect(() => {
    if (!open) {
      setPicture(undefined);
    }
  }, [open]);

  const invalidateAll = () => {
    void qc.invalidateQueries({ queryKey: profileQueryKey });
    void qc.invalidateQueries({ queryKey: ["card"] });
    void qc.invalidateQueries({ queryKey: ["members", channel] });
    void qc.invalidateQueries({ queryKey: ["appearances"] });
    void qc.invalidateQueries({ queryKey: ["templates"] });
    void qc.invalidateQueries({ queryKey: ["choices"] });
  };

  const pickFile = (nextTarget: CropTarget) => {
    if (busy) return;
    setTarget(nextTarget);
    fileRef.current?.click();
  };

  const applyCropped = async (blob: Blob) => {
    if (busy) return;
    setBusy(true);
    try {
      const dataURL = await asDataURL(blob);
      if (target === "own") {
        await save({ avatar: dataURL });
      } else {
        if (target === "appearance" && face?.appearance) await api.patchAppearance(face.appearance, { avatar: dataURL }, node?.id);
        if (target === "template" && face?.template) await api.patchTemplate(face.template, { avatar: dataURL }, node?.id);
        if (target === "model" && face?.model) await api.putModelAvatar(a.agent, face.model, dataURL, node?.id);
        if (face?.from === "own") toast(t("profile.avatarDefaultKeptOwn"));
      }
      invalidateAll();
      setPicture(undefined);
    } catch (e) {
      toast(t("me.avatar"), { error: true, description: errText(e) });
    } finally {
      setBusy(false);
    }
  };

  const runLeft = async () => {
    if (busy || !face) return;
    setBusy(true);
    try {
      if (face.from === "own") {
        await save({ avatar: "" });
      } else if (face.from === "appearance" && face.appearance) {
        await api.patchAppearance(face.appearance, { avatar: "" }, node?.id);
      } else if (face.from === "template" && face.template) {
        await api.patchTemplate(face.template, { avatar: "" }, node?.id);
      } else if (face.from === "model" && face.model) {
        await api.deleteModelAvatar(a.agent, face.model, node?.id);
      }
      invalidateAll();
    } catch (e) {
      toast(t("me.avatar"), { error: true, description: errText(e) });
    } finally {
      setBusy(false);
    }
  };

  const from = face?.from;
  const leftKind = from === "own" || (from && isAdmin && face[from]) ? from : null;
  const leftLabels = {
    own: t("profile.avatarReset"),
    appearance: t("profile.avatarDeleteRole"),
    template: t("profile.avatarDeleteTemplate"),
    model: t("profile.avatarDeleteModel"),
  };
  const leftLabel = leftKind ? leftLabels[leftKind] : "";
  const leftSureLabel = leftKind === "own" ? t("profile.avatarResetSure") : t("profile.avatarDeleteSure");
  const sure = useSure(() => void runLeft(), false, `${open}:${leftKind ?? ""}:${face?.appearance ?? ""}:${face?.template ?? ""}:${face?.model ?? ""}`);
  const defaultTarget = face?.appearance ? "appearance" : face?.template ? "template" : "model";
  const rightDisabled = !face?.[defaultTarget];
  const rightLabel = defaultTarget === "appearance" ? t("profile.avatarSetRole") : defaultTarget === "template" ? t("profile.avatarSetTemplate") : t("profile.avatarSetModel");

  const lp = useLongPress(() => {
    if (!largeSrc) return;
    void (async () => {
      let ext = "jpg";
      try {
        const res = await fetch(largeSrc, { cache: "force-cache" });
        ext = extFromType(res.headers.get("Content-Type"));
      } catch {
        // Fall back to .jpg when Content-Type cannot be read.
      }
      const abs = new URL(largeSrc, location.origin).href;
      ask("download", `${abs}#${encodeURIComponent(`${safeFileBase(name)}-avatar.${ext}`)}`);
    })();
  });

  const showLarge = !!largeSrc && loadedSrc === largeSrc && failedSrc !== largeSrc;
  const showButtons = editable && !picture;
  const oldPeer = editable && !!profile && !face;
  const loadingFace = editable && !profile && profileLoading;
  const showLeft = !!leftKind;
  const showRight = !!face && isAdmin;

  const btnBase =
    "g-press inline-flex h-9 min-w-0 cursor-pointer items-center justify-center rounded-lg px-2 text-xs font-medium whitespace-nowrap text-ink-2 transition-[background-color,box-shadow,color] duration-(--dur-1) hover:g-picked hover:text-ink focus-visible:g-picked focus-visible:text-ink disabled:cursor-not-allowed disabled:opacity-45 sm:px-2.5 pointer-coarse:h-10";

  return (
    <Dialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          sure.disarm();
          setPicture(undefined);
        }
        onOpenChange(next);
      }}
    >
      <DialogPortal>
        <Dialog.Backdrop className="fixed inset-0 z-50 overflow-hidden overscroll-contain bg-paper/70 backdrop-blur-sm transition-opacity duration-(--dur-2) data-ending-style:opacity-0 data-starting-style:opacity-0" />
        <Dialog.Popup
          className="fixed top-1/2 left-1/2 z-50 w-[min(calc(400px*var(--s)),calc(100vw-24px))] max-h-[calc(100dvh-24px)] -translate-x-1/2 -translate-y-1/2 overflow-auto overscroll-contain rounded-xl p-3.5 text-ink outline-none glass thick float transition-[opacity,scale] duration-(--dur-2) ease-(--ease-out) data-ending-style:scale-[0.97] data-ending-style:opacity-0 data-starting-style:scale-[0.97] data-starting-style:opacity-0 sm:p-4"
        >
          <Dialog.Title className="sr-only">{name}</Dialog.Title>
          {editable && (
            <input
              hidden
              ref={fileRef}
              type="file"
              accept="image/png,image/jpeg,image/webp"
              onChange={(e) => {
                const f = e.target.files?.[0];
                e.target.value = "";
                if (f) setPicture(URL.createObjectURL(f));
              }}
            />
          )}
          {/* As tall as the picture, then the crop: glided between; the room round it is the keys' edges. */}
          <Tall className="-m-1.5">
            <div className="p-1.5">
              {picture ? (
                <div className="g-slide py-1">
                  <Crop
                    src={picture}
                    onCancel={() => setPicture(undefined)}
                    onDone={(blob) => void applyCropped(blob)}
                  />
                </div>
              ) : (
                <div className="flex flex-col gap-3">
                  <div className="g-disc relative mx-auto grid aspect-square w-full max-w-[336px] place-items-center overflow-hidden rounded-face">
                    {baseSrc ? (
                      <>
                        {!showLarge && (
                          <img
                            src={baseSrc}
                            alt=""
                            aria-hidden
                            className="absolute inset-0 size-full rounded-face object-cover"
                          />
                        )}
                        <img
                          src={largeSrc}
                          alt={name}
                          onLoad={() => {
                            setLoadedSrc(largeSrc);
                            setFailedSrc((prev) => (prev === largeSrc ? "" : prev));
                          }}
                          onError={() => setFailedSrc(largeSrc)}
                          className={cn(
                            "relative z-10 size-full rounded-face object-cover transition-opacity duration-(--dur-1)",
                            !showLarge && failedSrc !== largeSrc && "opacity-0",
                          )}
                          {...(isAndroidApp ? lp : {})}
                        />
                      </>
                    ) : (
                      <Logo agent={a.agent} size={144} />
                    )}
                  </div>
                  {showButtons && (
                    <div
                      data-avatar-actions=""
                      className={cn(
                        "flex items-center gap-1 sm:gap-1.5",
                        showLeft && showRight ? "justify-between" : "justify-center",
                      )}
                    >
                      {loadingFace ? (
                        <span className="inline-flex h-9 items-center px-3 text-xs text-ink-3 opacity-50">
                          {t("profile.avatarSet")}
                        </span>
                      ) : oldPeer ? (
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => pickFile("own")}
                          className={btnBase}
                        >
                          {t("profile.avatarSet")}
                        </button>
                      ) : (
                        <>
                          {showLeft && (
                            <button
                              type="button"
                              disabled={busy}
                              onClick={sure.press}
                              onBlur={sure.disarm}
                              className={cn(
                                btnBase,
                                sure.armed && "g-picked text-err! hover:text-err!",
                              )}
                            >
                              {sure.armed ? leftSureLabel : leftLabel}
                            </button>
                          )}
                          <button
                            type="button"
                            disabled={busy}
                            onClick={() => pickFile("own")}
                            className={btnBase}
                          >
                            {t("profile.avatarSet")}
                          </button>
                          {showRight && (
                            <button
                              type="button"
                              disabled={busy || rightDisabled}
                              onClick={() => pickFile(defaultTarget)}
                              className={btnBase}
                            >
                              {rightLabel}
                            </button>
                          )}
                        </>
                      )}
                    </div>
                  )}
                </div>
              )}
            </div>
          </Tall>
        </Dialog.Popup>
      </DialogPortal>
    </Dialog.Root>
  );
}
