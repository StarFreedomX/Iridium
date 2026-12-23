// First login: offer a passkey, then local installation or Link if no agent is available.
// WindowsSov8 #625 and #673: remove GitHub from onboarding and add a short subtitle to each page.
import { Check, ChevronRight, Download, KeyRound, Link2, LoaderCircle } from "lucide-react";
import { useState } from "react";
import { Choice, StepLine, type ChoiceKey } from "./choice";
import { t, useLang } from "./i18n";
import { usePasskeyFlow } from "./passkeyflow";
import { openSettings } from "./route";
import { PlanetHead, PlanetPage, PlanetWords } from "./planet";
import { cn } from "./ui";

export type WelcomeStep = "passkey" | "harness";

export default function Welcome({ steps, login, finish }: { steps: WelcomeStep[]; login: string; finish: () => void }) {
  const lang = useLang();
  const [at, setAt] = useState(0);
  const [leaving, setLeaving] = useState(false);
  const step = steps[at];
  const next = () => {
    if (at + 1 < steps.length) {
      setAt(at + 1);
    } else {
      setLeaving(true);
      finish();
    }
  };

  return (
    <div
      role="dialog"
      aria-modal
      aria-label={t("welcome.title")}
      className={cn("fixed inset-0 z-[60] bg-paper transition-opacity duration-(--dur-3)", leaving && "pointer-events-none opacity-0")}
    >
      <PlanetPage zh={lang === "zh"}>
        <div key={step} className="g-page">
          {step === "passkey" ? <PasskeyPage login={login} next={next} /> : <HarnessPage next={next} />}
        </div>
        {steps.length > 1 && <StepLine n={steps.length} at={at} className="mt-7" />}
      </PlanetPage>
    </div>
  );
}

function Keys({ go, next, done }: { go: ChoiceKey; next: () => void; done?: boolean }) {
  return done ? (
    <Choice go={{ children: t("welcome.next"), onClick: next }} />
  ) : (
    <>
      <Choice go={go} />
      <PlanetWords onClick={next}>{t("welcome.skip")}</PlanetWords>
    </>
  );
}

/** What a page says under its keys: done, or what went wrong; its height kept either way. */
function Said({ ok, err, wait }: { ok?: string; err?: string; wait?: string }) {
  return (
    <p className={cn("m-0 mt-2.5 flex min-h-5 items-center gap-1.5 text-sm", err ? "text-err" : ok ? "text-ink-2" : "text-ink-3")}>
      {ok ? <Check size={15} className="text-run" /> : !err && wait && <LoaderCircle size={13} className="animate-spin" />}
      {ok || err || wait}
    </p>
  );
}

function PasskeyPage({ login, next }: { login: string; next: () => void }) {
  const [done, setDone] = useState(false);
  const flow = usePasskeyFlow(login, () => setDone(true));
  return (
    <>
      <PlanetHead title={t("welcome.passkey")} line={t("welcome.passkeyHint")} />
      <Keys
        next={next}
        done={done}
        go={{
          children: (
            <>
              {!flow.busy && <KeyRound size={16} strokeWidth={1.8} aria-hidden />}
              {t(flow.waiting ? "passkey.reopen" : "welcome.passkeyKey")}
            </>
          ),
          onClick: () => void flow.bind(),
          busy: flow.busy,
        }}
      />
      <Said ok={done ? t("passkey.bound") : undefined} err={done ? "" : flow.error} wait={flow.waiting ? t("passkey.wait") : undefined} />
    </>
  );
}

function HarnessPage({ next }: { next: () => void }) {
  const open = (tab: "agents" | "links") => {
    next();
    openSettings(tab);
  };
  const choices = [
    { tab: "agents", icon: Download, title: t("welcome.install") },
    { tab: "links", icon: Link2, title: t("welcome.link") },
  ] as const;
  return (
    <>
      <PlanetHead title={t("welcome.harness")} line={t("welcome.harnessHint")} />
      <div className="flex w-full flex-col gap-2.5">
        {choices.map(({ tab, icon: Icon, title }) => (
          <button key={tab} type="button" onClick={() => open(tab)} className="g-press g-picked flex h-13 w-full items-center gap-3 rounded-[14px] px-4 text-left">
            <Icon size={21} strokeWidth={1.7} className="shrink-0 text-ink-2" aria-hidden />
            <span className="min-w-0 flex-1 text-md font-semibold">{title}</span>
            <ChevronRight size={16} className="shrink-0 text-ink-3" aria-hidden />
          </button>
        ))}
      </div>
      <PlanetWords onClick={next}>{t("welcome.enter")}</PlanetWords>
    </>
  );
}
