// The welcome (kumo, 2026-12-07: as a new phone is set up): a login just made on this device
// (gate.js join, which keeps WELCOME) is taken through three pages over the whole window, each
// one thing, each skipped as wanted: a passkey for this device, its GitHub account, the app (the
// desktop app on a computer, the home screen on a phone). A page with nothing to do here (no
// passkeys in this browser, GitHub bound, in the app already, nothing to install) is not shown.
// Pages slide in (g-page); the dots at the foot say where one is. Done or skipped, it is gone for
// this device.
import { ArrowRight, Check, Download, ExternalLink, KeyRound, LoaderCircle, Smartphone } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";
import type { GitHubList } from "./api/types.gen";
import { useQuery } from "./api/query";
import { useMe } from "./data";
import { githubQ, GitHubMark, useGitHubBind } from "./github";
import { t, useLang } from "./i18n";
import { install, useInstall } from "./install";
import { inApp } from "./irapp";
import { errText } from "./toast";
import { motion } from "./motion";
import { cn, CopyKey, keep, PHONE } from "./ui";
import { WELCOME } from "./welcomedue";


type Step = "passkey" | "github" | "app";

/** The desktop app's download for this computer, from the latest release; null: none fits. */
function appDownload(): { url: string; os: string } | null {
  const ua = navigator.userAgent;
  const base = "https://github.com/kumoSleeping/Iridium/releases/latest/download/";
  const arm = /arm64|aarch64/i.test(ua);
  if (/Windows/.test(ua)) return { url: base + `iridium-app-windows-${arm ? "arm64" : "amd64"}.exe`, os: "Windows" };
  // A Mac's browser does not say its chip; Apple silicon is the one sold since 2020.
  if (/Macintosh/.test(ua) && navigator.maxTouchPoints <= 1) return { url: base + "iridium-app-darwin-arm64.zip", os: "macOS" };
  if (/Linux/.test(ua) && !/Android/.test(ua)) return { url: base + `iridium-app-linux-${arm ? "arm64" : "amd64"}`, os: "Linux" };
  return null;
}

const phone = () => matchMedia(PHONE).matches || /Android|iPhone|iPad|iPod/.test(navigator.userAgent);

/** gone: it has faded out (the mount takes it away). */
export default function Welcome({ gone }: { gone: () => void }) {
  useLang();
  const me = useMe().data;
  const gh = useQuery<GitHubList>(githubQ);
  const installs = useInstall();
  // The pages there are, decided once the login and its GitHub are known, and kept: a page does
  // not go from under one as it is done.
  const [steps, setSteps] = useState<Step[] | null>(null);
  useEffect(() => {
    if (steps || !me || gh.isPending) return;
    const s: Step[] = [];
    if (window.PublicKeyCredential) s.push("passkey");
    if (!gh.data?.bindings.some((b) => b.member === me.id)) s.push("github");
    if (!inApp() && (phone() ? installs !== null : appDownload() !== null)) s.push("app");
    setSteps(s);
  }, [steps, me, gh.isPending, gh.data, installs]);
  const [at, setAt] = useState(0);
  const [leaving, setLeaving] = useState(false);
  const finish = () => {
    keep(WELCOME, null);
    setLeaving(true);
    setTimeout(gone, motion.fade() + 50);
  };
  useEffect(() => {
    if (steps && steps.length === 0) finish();
  }, [steps]);
  if (!me) return <div className="fixed inset-0 z-[60] bg-paper" />;
  const next = () => (steps && at + 1 < steps.length ? setAt(at + 1) : finish());
  const step = steps?.[at];
  return (
    <div
      role="dialog"
      aria-modal
      aria-label={t("welcome.title")}
      className={cn("fixed inset-0 z-[60] flex flex-col bg-paper text-ink transition-opacity duration-(--dur-3)", leaving && "pointer-events-none opacity-0")}
    >
      <div className="flex min-h-0 flex-1 items-center justify-center overflow-y-auto px-6 py-10">
        {step && (
          <div key={step} className="g-page flex w-full max-w-90 flex-col items-center text-center">
            {step === "passkey" && <PasskeyPage login={me.id} next={next} />}
            {step === "github" && <GitHubPage next={next} />}
            {step === "app" && <AppPage next={next} />}
          </div>
        )}
      </div>
      {steps && steps.length > 1 && (
        <div className="flex shrink-0 justify-center gap-2 pb-[max(2rem,env(safe-area-inset-bottom))]" aria-hidden>
          {steps.map((s, i) => (
            <span key={s} className={cn("size-1.5 rounded-full transition-colors duration-(--dur-3)", i === at ? "bg-ink" : "bg-ink-4/50")} />
          ))}
        </div>
      )}
    </div>
  );
}

/** A page's head: its mark large, its title, one line. */
function Head({ mark, title, line }: { mark: ReactNode; title: string; line: string }) {
  return (
    <>
      <div className="mb-6 grid size-18 place-items-center rounded-[22px] bg-fill text-ink">{mark}</div>
      <h1 className="m-0 text-2xl font-semibold tracking-tight">{title}</h1>
      <p className="m-0 mt-2 text-md text-ink-3">{line}</p>
    </>
  );
}

const MAIN = "g-press flex h-11 w-full items-center justify-center gap-2 rounded-xl bg-ink px-4 text-md font-medium text-on-ink disabled:opacity-60";
const SECOND = "g-press flex h-11 w-full items-center justify-center gap-2 rounded-xl px-4 text-md text-ink-2 hover:g-picked";

/** The keys at a page's foot: its own, then 跳过 (or 继续 once it is done). */
function Keys({ children, next, done }: { children?: ReactNode; next: () => void; done?: boolean }) {
  return (
    <div className="mt-10 flex w-full flex-col gap-2">
      {done ? (
        <button type="button" onClick={next} className={MAIN}>
          {t("welcome.next")}
          <ArrowRight size={17} />
        </button>
      ) : (
        <>
          {children}
          <button type="button" onClick={next} className={SECOND}>
            {t("welcome.skip")}
          </button>
        </>
      )}
    </div>
  );
}

/** What a page says under its keys: done, or what went wrong; its height kept either way. */
function Said({ ok, err, wait }: { ok?: string; err?: string; wait?: string }) {
  return (
    <p className={cn("m-0 mt-4 flex min-h-5 items-center justify-center gap-1.5 text-sm", err ? "text-err" : ok ? "text-ink-2" : "text-ink-3")}>
      {ok ? <Check size={15} className="text-run" /> : !err && wait && <LoaderCircle size={13} className="animate-spin" />}
      {ok || err || wait}
    </p>
  );
}

function PasskeyPage({ login, next }: { login: string; next: () => void }) {
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [err, setErr] = useState("");
  const bind = async () => {
    setBusy(true);
    setErr("");
    try {
      await (await import("./passkeybind")).bindPasskeyHere(login);
      setDone(true);
    } catch (e) {
      setErr(errText(e));
    }
    setBusy(false);
  };
  return (
    <>
      <Head mark={<KeyRound size={34} strokeWidth={1.6} />} title={t("welcome.passkey")} line={t("welcome.passkeyLine")} />
      <Said ok={done ? t("passkey.bound") : undefined} err={err} />
      <Keys next={next} done={done}>
        <button type="button" onClick={() => void bind()} disabled={busy} className={MAIN}>
          {busy && <LoaderCircle size={16} className="animate-spin" />}
          {t("welcome.passkeyKey")}
        </button>
      </Keys>
    </>
  );
}

function GitHubPage({ next }: { next: () => void }) {
  const [done, setDone] = useState(false);
  const [paste, setPaste] = useState(false);
  const [token, setToken] = useState("");
  const g = useGitHubBind(() => setDone(true));
  return (
    <>
      <Head mark={<GitHubMark size={34} />} title="GitHub" line={t("welcome.githubLine")} />
      {g.flow && !done ? (
        <div className="mt-6 flex items-center gap-2">
          <code className="font-mono text-2xl font-semibold tracking-widest select-all">{g.flow.code}</code>
          <CopyKey text={g.flow.code} />
        </div>
      ) : paste && !done ? (
        <form
          className="mt-6 w-full"
          onSubmit={(e) => {
            e.preventDefault();
            g.put(token);
          }}
        >
          <input
            type="password"
            autoComplete="off"
            value={token}
            placeholder={t("github.token")}
            aria-label={t("github.token")}
            onChange={(e) => setToken(e.target.value)}
            className="no-ring h-11 w-full rounded-xl bg-fill px-3.5 font-mono text-sm select-text"
          />
        </form>
      ) : null}
      <Said ok={done ? t("welcome.githubDone") : undefined} err={done ? "" : g.said} wait={g.flow ? t("github.waiting") : undefined} />
      <Keys next={next} done={done}>
        {g.flow ? (
          <a href={g.flow.uri} target="_blank" rel="noreferrer" onClick={() => void navigator.clipboard?.writeText(g.flow!.code).catch(() => {})} className={MAIN}>
            {t("github.open")}
            <ExternalLink size={15} />
          </a>
        ) : paste ? (
          <button type="button" onClick={() => g.put(token)} disabled={g.busy || !token.trim()} className={MAIN}>
            {g.busy && <LoaderCircle size={16} className="animate-spin" />}
            {t("github.bindKey")}
          </button>
        ) : (
          <>
            <button type="button" onClick={g.begin} disabled={g.busy} className={MAIN}>
              {g.busy && <LoaderCircle size={16} className="animate-spin" />}
              {t("github.authorize")}
            </button>
            <button type="button" onClick={() => (setPaste(true), g.clear())} className={SECOND}>
              {t("github.usePaste")}
            </button>
          </>
        )}
      </Keys>
    </>
  );
}

function AppPage({ next }: { next: () => void }) {
  const [done, setDone] = useState(false);
  const installs = useInstall();
  if (phone())
    return (
      <>
        <Head mark={<Smartphone size={34} strokeWidth={1.6} />} title={t("welcome.home")} line={t(installs === "ios" ? "welcome.homeIos" : installs === "mac" ? "welcome.homeMac" : "welcome.homeLine")} />
        <Said ok={done ? t("welcome.homeDone") : undefined} />
        <Keys next={next} done={done || installs === "ios" || installs === "mac"}>
          <button type="button" onClick={() => void install().then(() => setDone(true))} className={MAIN}>
            {t("settings.install")}
          </button>
        </Keys>
      </>
    );
  const d = appDownload();
  return (
    <>
      <Head mark={<Download size={34} strokeWidth={1.6} />} title={t("welcome.app")} line={t("welcome.appLine")} />
      <Said ok={done ? t("app.downloaded") : undefined} />
      <Keys next={next} done={done}>
        {d && (
          <a href={d.url} onClick={() => setTimeout(() => setDone(true), 300)} className={MAIN}>
            {t("welcome.appKey", { os: d.os })}
          </a>
        )}
      </Keys>
    </>
  );
}
