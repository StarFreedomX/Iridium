// Card surfaces and the appearance editor.
import { useEffect, useRef, useState, type ReactNode } from "react";
import { t } from "./i18n";
import { asDataURL, FacePick, shrink } from "./facepick";
import { Crop } from "./profile";
import { errText, toast } from "./toast";
/** A card's paper: the hand's, its shadow. */
const SHEET = "relative flex aspect-[152/208] min-w-0 flex-col overflow-hidden rounded-[16px] bg-paper text-left text-ink";
export const LIFT = `${SHEET} outline-none select-none transition-[transform,box-shadow] duration-(--dur-2) ease-(--ease-out) shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)] hover:-translate-y-1 hover:shadow-[0_10px_24px_rgba(0,0,0,0.16),0_0_0_0.5px_var(--edge)]`;
/** A card that is a key itself, focused: raised, ringed. */
export const LIFT_KEY = "focus-visible:-translate-y-1 focus-visible:ring-2 focus-visible:ring-ink/30";
/** A card's face: uploaded, cropped, saved. */
export function usePortrait(avatar: string | undefined, fallback: ReactNode, save: (value: string) => Promise<boolean> | void) {
  const file = useRef<HTMLInputElement>(null);
  const [picture, setPicture] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(
    () => () => {
      if (picture) URL.revokeObjectURL(picture);
    },
    [picture],
  );
  const upload = async (f: File) => {
    setBusy(true);
    try {
      setPicture(URL.createObjectURL(await shrink(f)));
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    } finally {
      setBusy(false);
    }
  };
  const commit = async (blob: Blob) => {
    setBusy(true);
    try {
      if ((await save(await asDataURL(blob))) !== false) setPicture("");
    } catch (e) {
      toast(t("err.action"), { error: true, description: errText(e) });
    } finally {
      setBusy(false);
    }
  };
  const face = { label: t("profile.upload"), run: () => file.current?.click() };
  const editor = (
    <>
      <FacePick
        big
        fileRef={file}
        disabled={busy}
        upload={upload}
        label={t("profile.avatar")}
        set={async (v) => save(v)}
        preview={
          <button
            type="button"
            aria-label={face.label}
            disabled={busy}
            onClick={face.run}
            className="g-press grid size-8 place-items-center overflow-hidden rounded-face bg-paper shadow-[0_0_0_0.5px_var(--edge)]"
          >
            {avatar ? <img src={avatar} alt="" className="size-full object-cover" /> : fallback}
          </button>
        }
      />
      {picture && (
        <div className="flex justify-center py-2">
          <Crop key={picture} src={picture} onCancel={() => setPicture("")} onDone={commit} />
        </div>
      )}
    </>
  );
  return { editor, face, pending: busy || !!picture };
}
