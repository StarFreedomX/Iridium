import { useQueryClient } from "@tanstack/react-query";
import { usePhoneVideoFailed } from "./chat/channel/custream";
import { Check, ChevronRight, RefreshCw, Smartphone } from "lucide-react";
import { type FormEvent, type ReactNode, useEffect, useId, useRef, useState } from "react";
import { useQueries, useQuery } from "./api/query";
import { useApi } from "./api/useapi";
import type { App, AttachedPhone, Phone, PhonePatch, Phones } from "./api/types.gen";
import { MainKey } from "./card";
import { useMasterOf } from "./credentials";
import { phonesQ } from "./data";
import { faultOf } from "./faults";
import { t } from "./i18n";
import { AddItemRow, Disc, ItemRow } from "./itemrow";
import { ComputerFace } from "./machines";
import { accessQ, MachineMembers, rosterAhead } from "./machineroster";
import { ahead } from "./prefetch";
import { Block, Field, KEY, SureFoot, Unfold } from "./rows";
import { errText, nameError, toast } from "./toast";
import { cn } from "./ui";

export type PhoneHeadFn = (props: { name: ReactNode; title?: string; figures?: ReactNode; avatar?: (size: number) => ReactNode; bleed?: boolean }) => ReactNode;
export type PhoneNameFn = (props: { id: string; name: string; fixed?: boolean; save?: (name: string) => Promise<unknown> }) => ReactNode;

export function phoneStateText(state?: string, reason?: string): string {
  if (state === "ready") return t("phones.state.ready");
  if (state === "computer_offline") return t("phones.state.computer_offline");
  if (state === "no_shell") return t("phones.state.no_shell");
  if (state === "unauthorized") return t("phones.state.unauthorized");
  if (state === "no_adb") return t("phones.state.no_adb");
  if (state === "too_old") {
    const base = t("phones.state.too_old");
    return reason ? `${base} · ${reason}` : base;
  }
  if (reason === "no_usb_permission") return t("phones.state.no_usb_permission");
  if (reason === "offline") return t("phones.state.offline");
  if (reason === "command_failed") return t("phones.state.command_failed");
  return t("phones.state.disconnected");
}

function StateText({ state, reason }: { state?: string; reason?: string }) {
  if (!state) return null;
  const ready = state === "ready";
  return (
    <span className="inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap">
      <span className={cn("size-1.5 shrink-0 rounded-full", ready ? "bg-run" : "bg-ink-4")} aria-hidden="true" />
      <span>{phoneStateText(state, reason)}</span>
    </span>
  );
}

function suggestedName(d: AttachedPhone): string {
  const base = (d.model || d.serial).replace(/[\s]+/g, " ").trim();
  return Array.from(base).slice(0, 12).join("");
}

function mergePhoneCache(prev: Phones | undefined, next: Phone): Phones | undefined {
  if (!prev) return prev;
  return {
    phones: prev.phones.map((item) => {
      if (item.id !== next.id) return item;
      if (next.state) return next;
      return { ...next, state: item.state, reason: item.reason };
    }),
  };
}

function PhoneRow({ p, open }: { p: Phone; open: () => void }) {
  const qc = useQueryClient();
  const ready = p.state === "ready";
  return (
    <ItemRow
      id={`phone:${p.id}`}
      faded={!ready}
      face={
        <Disc faint={!ready}>
          <Smartphone size={17} aria-hidden="true" />
        </Disc>
      }
      name={<span className="truncate">{p.name}</span>}
      line={
        <>
          <StateText state={p.state} reason={p.reason} />
          <span className="shrink-0 truncate">{p.machineName}</span>
          {p.model && <span className="min-w-0 truncate">{p.model}</span>}
        </>
      }
      end={<ChevronRight size={15} className="shrink-0 text-ink-4" aria-hidden="true" />}
      onClick={open}
      extra={ahead(() => rosterAhead(qc, `phone:${p.id}`))}
    />
  );
}

export function PhonesBlock({
  phones,
  loading,
  error,
  canAdd,
  open,
  add,
}: {
  phones: Phone[];
  loading?: boolean;
  error?: string;
  canAdd: boolean;
  open: (id: string) => void;
  add: () => void;
}) {
  return (
    <Block title={t("phones.title")}>
      {error ? (
        <p role="alert" className="m-0 px-2.5 py-2 text-xs leading-5 text-err">
          {error}
        </p>
      ) : phones.length > 0 ? (
        <div className="flex flex-col">
          {phones.map((p) => (
            <PhoneRow key={p.id} p={p} open={() => open(p.id)} />
          ))}
        </div>
      ) : (
        !loading && <p className="m-0 px-2.5 py-2 text-xs leading-5 text-ink-3">{t("phones.empty")}</p>
      )}
      {canAdd && <AddItemRow id="phone-add" label={t("phones.add")} onClick={add} />}
    </Block>
  );
}

export type PhoneComputerChoice = { id: string; name: string; online: boolean; host?: boolean; app: App };

export function useManageablePhoneComputers(
  computers: App[],
  me: { admin?: boolean; login?: string } | undefined,
  ownHostName: string,
  enabled: boolean,
): PhoneComputerChoice[] {
  const shared = computers.filter((a) => !a.host && a.owner?.id !== me?.login && !!a.computer);
  const rosters = useQueries({
    queries: shared.map((a) => ({ ...accessQ(a.id), enabled: enabled && !!me?.login })),
  });
  const sharedManage = new Set<string>();
  shared.forEach((a, idx) => {
    if (rosters[idx]?.data?.master) sharedManage.add(a.id);
  });
  const out: PhoneComputerChoice[] = [];
  for (const a of computers) {
    if (a.host) {
      if (me?.admin) out.push({ id: "host", name: ownHostName || "Iridium", online: true, host: true, app: a });
      continue;
    }
    if ((me?.login && a.owner?.id === me.login) || sharedManage.has(a.id)) {
      out.push({ id: a.id, name: a.name, online: !!a.online, app: a });
    }
  }
  return out;
}

function AttachedPhoneList({
  machine,
  adb,
  probeKey,
  selectedSerial,
  excludePhoneId,
  onSelect,
  onProbingChange,
  onProbeResult,
}: {
  machine: string;
  adb: string;
  probeKey: number;
  selectedSerial: string;
  excludePhoneId?: string;
  onSelect: (d: AttachedPhone) => void;
  onProbingChange?: (probing: boolean) => void;
  onProbeResult?: (devices: AttachedPhone[]) => void;
}) {
  const api = useApi();
  const reqSeq = useRef(0);
  const [probing, setProbing] = useState(false);
  const [probeState, setProbeState] = useState("");
  const [probeError, setProbeError] = useState("");
  const [devices, setDevices] = useState<AttachedPhone[]>([]);

  useEffect(() => {
    const seq = ++reqSeq.current;
    if (!machine) {
      setProbing(false);
      setProbeState("");
      setProbeError("");
      setDevices([]);
      onProbingChange?.(false);
      return;
    }
    setProbing(true);
    setProbeError("");
    setProbeState("");
    setDevices([]);
    onProbingChange?.(true);
    void api
      .phonesAttached(machine, adb)
      .then((res) => {
        if (seq !== reqSeq.current) return;
        const list = res.devices ?? [];
        setProbeState(res.state);
        setDevices(list);
        onProbeResult?.(list);
      })
      .catch((e) => {
        if (seq !== reqSeq.current) return;
        setProbeState("");
        setDevices([]);
        setProbeError(errText(e));
      })
      .finally(() => {
        if (seq !== reqSeq.current) return;
        setProbing(false);
        onProbingChange?.(false);
      });
    return () => {
      reqSeq.current++;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [machine, probeKey]);

  const statusText = probing
    ? t("phones.detecting")
    : probeError
      ? ""
      : probeState === "no_adb"
        ? t("phones.state.no_adb_hint")
        : probeState && probeState !== "ready"
          ? phoneStateText(probeState)
          : devices.length === 0
            ? t("phones.attachedEmpty")
            : "";

  return (
    <div className="flex flex-col gap-1">
      {probeError ? (
        <p role="alert" className="m-0 px-2.5 py-1 text-xs text-err">
          {probeError}
        </p>
      ) : (
        statusText && (
          <p role="status" aria-live="polite" className="m-0 px-2.5 py-1 text-xs text-ink-3">
            {statusText}
          </p>
        )
      )}
      {devices.length > 0 && (
        <div role="listbox" aria-label={t("phones.attached")} className="flex flex-col">
          {devices.map((d) => {
            const taken = !!d.phoneId && d.phoneId !== excludePhoneId;
            const current = d.serial === selectedSerial && !taken;
            return (
              <ItemRow
                key={d.serial}
                id={`attached:${machine}:${d.serial}`}
                option={`attached-opt:${machine}:${d.serial}`}
                faded={taken}
                selected={current}
                face={
                  <Disc faint={taken}>
                    <Smartphone size={17} aria-hidden="true" />
                  </Disc>
                }
                name={
                  d.model && d.model !== d.serial ? (
                    <>
                      <span className="truncate">{d.model}</span>
                      <span className="truncate font-mono text-[11.5px] font-normal text-ink-4">{d.serial}</span>
                    </>
                  ) : (
                    <span className="truncate font-mono text-ink">{d.serial}</span>
                  )
                }
                line={
                  <>
                    <StateText state={d.state} reason={d.reason} />
                    {taken && <span>{t("phones.alreadyAdded")}</span>}
                  </>
                }
                end={current ? <Check size={16} className="mr-1 shrink-0 text-ink-2" aria-hidden="true" /> : undefined}
                onClick={taken ? undefined : () => onSelect(d)}
                extra={{ tabIndex: taken ? -1 : 0, ...(taken ? { "aria-disabled": true } : {}) }}
              />
            );
          })}
        </div>
      )}
    </div>
  );
}

export function AddPhonePage({
  Head,
  choices,
  onCreated,
}: {
  Head: PhoneHeadFn;
  choices: PhoneComputerChoice[];
  onCreated: (id: string) => void;
}) {
  const api = useApi();
  const qc = useQueryClient();
  const formHeadingId = useId();
  const adbId = useId();
  const nameId = useId();
  const nameHintId = useId();
  const nameErrId = useId();
  const nameInputRef = useRef<HTMLInputElement>(null);

  const [machine, setMachine] = useState(choices[0]?.id ?? "");
  const [adb, setAdb] = useState("");
  const [probeKey, setProbeKey] = useState(0);
  const [probing, setProbing] = useState(false);
  const [serial, setSerial] = useState("");
  const [name, setName] = useState("");
  const [nameEdited, setNameEdited] = useState(false);
  const [formError, setFormError] = useState("");
  const [nameErrMsg, setNameErrMsg] = useState("");
  const [serialError, setSerialError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const activeMachine = choices.some((c) => c.id === machine) ? machine : (choices[0]?.id ?? "");

  const switchComputer = (id: string) => {
    if (id === activeMachine) return;
    setMachine(id);
    setAdb("");
    setSerial("");
    setSerialError("");
    setFormError("");
    setProbeKey((k) => k + 1);
  };

  const pickDevice = (d: AttachedPhone) => {
    setSerial(d.serial);
    setSerialError("");
    setFormError("");
    if (!nameEdited) {
      setName(suggestedName(d));
      setNameErrMsg("");
    }
  };

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (submitting) return;
    setFormError("");
    setSerialError("");
    setNameErrMsg("");
    if (!activeMachine) {
      setFormError(t("phones.noComputer"));
      return;
    }
    if (!serial) {
      setSerialError(t("phones.pickPhone"));
      return;
    }
    const trimmedName = name.trim();
    if (!trimmedName) {
      setNameErrMsg(t("phones.nameRequired"));
      nameInputRef.current?.focus();
      return;
    }
    setSubmitting(true);
    try {
      const created = await api.createPhone({
        machine: activeMachine,
        serial,
        name: trimmedName,
        ...(adb.trim() ? { adb: adb.trim() } : {}),
      });
      await qc.invalidateQueries({ queryKey: phonesQ.queryKey });
      onCreated(created.id);
    } catch (err) {
      const code = faultOf(err);
      if (code === "name_taken" || code === "bad_name") {
        setNameErrMsg(nameError(err));
        nameInputRef.current?.focus();
      } else {
        setFormError(errText(err));
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="flex flex-col">
      <Head name={<span id={formHeadingId}>{t("phones.add")}</span>} title={t("phones.add")} />
      {choices.length === 0 ? (
        <p className="m-0 px-2.5 py-3 text-sm text-ink-3">{t("phones.noComputer")}</p>
      ) : (
        <form aria-labelledby={formHeadingId} noValidate onSubmit={(e) => void onSubmit(e)} className="flex flex-col gap-3 pb-6">
          <Block title={t("phones.computer")}>
            <div role="listbox" aria-label={t("phones.computer")} className="flex flex-col">
              {choices.map((c) => {
                const picked = activeMachine === c.id;
                return (
                  <ItemRow
                    key={c.id}
                    id={`phone-pc:${c.id}`}
                    option={`phone-pc-opt:${c.id}`}
                    selected={picked}
                    face={<ComputerFace a={c.app} size={36} />}
                    name={<span className="truncate">{c.name}</span>}
                    line={!c.online ? <span>{t("phones.state.computer_offline")}</span> : undefined}
                    end={picked ? <Check size={16} className="mr-1 shrink-0 text-ink-2" aria-hidden="true" /> : undefined}
                    onClick={() => switchComputer(c.id)}
                    extra={{ tabIndex: 0 }}
                  />
                );
              })}
            </div>
          </Block>

          <div className="flex flex-col gap-1 px-1">
            <label htmlFor={adbId} className="text-xs font-medium text-ink-2">
              {t("phones.adb")}
            </label>
            <div className="flex items-center gap-2">
              <input
                id={adbId}
                name="adb"
                type="text"
                value={adb}
                placeholder={t("phones.adbPlaceholder")}
                autoCorrect="off"
                autoCapitalize="none"
                spellCheck={false}
                onChange={(e) => {
                  setAdb(e.target.value);
                  setFormError("");
                }}
                className="g-field no-ring min-h-10 min-w-0 flex-1 rounded-md px-2.5 font-mono text-[16px] sm:text-sm pointer-coarse:min-h-11"
              />
              <button
                type="button"
                disabled={probing}
                onClick={() => setProbeKey((k) => k + 1)}
                className={cn(KEY, "min-h-10 pointer-coarse:min-h-11")}
              >
                <RefreshCw size={14} className={cn(probing && "animate-spin")} aria-hidden="true" />
                <span>{probing ? t("phones.detecting") : t("phones.detect")}</span>
              </button>
            </div>
          </div>

          <Block title={t("phones.attached")}>
            <AttachedPhoneList
              machine={activeMachine}
              adb={adb}
              probeKey={probeKey}
              selectedSerial={serial}
              onSelect={pickDevice}
              onProbingChange={setProbing}
              onProbeResult={(list) => {
                if (serial && !list.some((d) => d.serial === serial && !d.phoneId)) {
                  setSerial("");
                }
              }}
            />
            {serialError && (
              <p role="alert" className="m-0 px-2.5 py-1 text-xs text-err">
                {serialError}
              </p>
            )}
          </Block>

          <div className="flex flex-col gap-1 px-1">
            <label htmlFor={nameId} className="text-xs font-medium text-ink-2">
              {t("phones.name")} <span aria-hidden="true">*</span>
            </label>
            <span id={nameHintId} className="text-xs text-ink-3">
              {t("phones.nameHint")}
            </span>
            <input
              ref={nameInputRef}
              id={nameId}
              name="name"
              type="text"
              required
              maxLength={12}
              value={name}
              aria-describedby={nameErrMsg ? `${nameHintId} ${nameErrId}` : nameHintId}
              aria-invalid={nameErrMsg ? true : undefined}
              onChange={(e) => {
                setNameEdited(true);
                setName(e.target.value);
                setNameErrMsg("");
                setFormError("");
              }}
              className="g-field no-ring min-h-10 w-full rounded-md px-2.5 text-[16px] sm:text-sm pointer-coarse:min-h-11"
            />
            {nameErrMsg && (
              <p id={nameErrId} role="alert" className="m-0 text-xs text-err">
                {nameErrMsg}
              </p>
            )}
          </div>

          {formError && (
            <p role="alert" className="m-0 px-1 text-xs text-err">
              {formError}
            </p>
          )}

          <p className="m-0 px-1 text-xs leading-5 text-ink-3">{t("phones.helperHint")}</p>

          <div className="flex justify-end px-1">
            <MainKey type="submit" busy={submitting} disabled={submitting}>
              {t("phones.submit")}
            </MainKey>
          </div>
        </form>
      )}
    </div>
  );
}

export function PhoneDetail({
  p,
  nodeName,
  Head,
  Name,
  onDeleted,
}: {
  p: Phone;
  nodeName?: string;
  Head: PhoneHeadFn;
  Name: PhoneNameFn;
  onDeleted: () => void;
}) {
  const api = useApi();
  const qc = useQueryClient();
  const master = useMasterOf(p.master);
  const adbInputId = useId();
  const roster = useQuery(accessQ(`phone:${p.id}`)).data;

  const [refreshing, setRefreshing] = useState(false);
  const [adbDraft, setAdbDraft] = useState(p.adb ?? "");
  const [savingAdb, setSavingAdb] = useState(false);
  const videoDecodeFailed = usePhoneVideoFailed(nodeName ? `${p.name}@${nodeName}` : "");
  const [adbMsg, setAdbMsg] = useState("");
  const [picking, setPicking] = useState(false);
  const [pickKey, setPickKey] = useState(0);

  useEffect(() => {
    setAdbDraft(p.adb ?? "");
  }, [p.id, p.adb]);

  const applyPatch = async (patch: PhonePatch) => {
    const updated = await api.patchPhone(p.id, patch);
    await qc.cancelQueries({ queryKey: phonesQ.queryKey });
    qc.setQueryData<Phones>(phonesQ.queryKey, (prev) => mergePhoneCache(prev, updated));
    return updated;
  };

  const refresh = async () => {
    setRefreshing(true);
    try {
      await qc.refetchQueries({ queryKey: phonesQ.queryKey }, { throwOnError: true });
    } catch (err) {
      toast(t("phones.refresh"), { error: true, description: errText(err) });
    } finally {
      setRefreshing(false);
    }
  };

  const rename = async (next: string) => {
    await applyPatch({ name: next });
  };

  const saveAdb = async (e: FormEvent) => {
    e.preventDefault();
    if (savingAdb) return;
    setSavingAdb(true);
    setAdbMsg("");
    try {
      await applyPatch({ adb: adbDraft.trim() });
      toast(t("phones.adbSaved"));
    } catch (err) {
      setAdbMsg(errText(err));
    } finally {
      setSavingAdb(false);
    }
  };

  const togglePick = () => {
    const next = !picking;
    setPicking(next);
    if (next) setPickKey((k) => k + 1);
  };

  const chooseSerial = async (d: AttachedPhone) => {
    if (d.serial === p.serial) {
      setPicking(false);
      return;
    }
    try {
      await applyPatch({ serial: d.serial });
      setPicking(false);
      toast(t("phones.reselectDone"));
    } catch (err) {
      toast(errText(err), { error: true });
    }
  };

  const remove = async () => {
    try {
      await api.deletePhone(p.id);
      await qc.invalidateQueries({ queryKey: phonesQ.queryKey });
      toast(t("phones.deleted", { name: p.name }));
      onDeleted();
    } catch (err) {
      toast(errText(err), { error: true });
    }
  };

  const ready = p.state === "ready";
  const hasCandidates = (roster?.eligible ?? []).some((id) => id !== roster?.master);

  return (
    <div className="flex flex-1 flex-col">
      <Head
        avatar={(size) => (
          <span
            className={cn(
              "g-disc grid shrink-0 place-items-center rounded-full text-ink-2 transition-[opacity,filter] duration-(--dur-2)",
              !ready && "opacity-60 grayscale",
            )}
            style={{ width: size, height: size }}
          >
            <Smartphone size={Math.round(size * 0.48)} aria-hidden="true" />
          </span>
        )}
        title={p.name}
        name={<Name id={p.id} name={p.name} fixed={!p.manage} save={rename} />}
        figures={
          <>
            <StateText state={p.state} reason={p.reason} />
            <span>{p.machineName}</span>
            {p.model && <span>{p.model}</span>}
            {master && (
              <span>
                {t("access.owner")} {master.name}
              </span>
            )}
            <button
              type="button"
              disabled={refreshing}
              onClick={() => void refresh()}
              className="g-press inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-xs text-ink-3 hover:g-picked hover:text-ink disabled:opacity-40"
            >
              <RefreshCw size={12} className={cn(refreshing && "animate-spin")} aria-hidden="true" />
              <span>{t("phones.refresh")}</span>
            </button>
          </>
        }
      />

      {p.helperFallback && (
        <p role="status" className="m-0 px-1 text-xs leading-5 text-ink-3">
          {t("phones.helperFallback", { reason: fallbackText(p.helperFallback) })}
        </p>
      )}
      {p.videoUnavailable && (
        <p role="status" className="m-0 px-1 text-xs leading-5 text-ink-3">
          {t("phones.videoUnavailable")}
        </p>
      )}
      {!p.helperFallback && !p.videoUnavailable && (typeof VideoDecoder !== "function" || videoDecodeFailed) && (
        <p role="status" className="m-0 px-1 text-xs leading-5 text-ink-3">
          {t("phones.videoUnsupported")}
        </p>
      )}

      <Block>
        <Field
          label={t("phones.serial")}
          onClick={p.manage ? togglePick : undefined}
          open={p.manage ? picking : undefined}
        >
          <span className="min-w-0 flex-1 truncate font-mono text-xs">{p.serial}</span>
          {p.manage && <span className="shrink-0 text-xs text-ink-3">{t("phones.reselect")}</span>}
        </Field>
        {p.manage && (
          <Unfold open={picking}>
            {picking && (
              <div className="px-1 pb-2">
                <AttachedPhoneList
                  machine={p.machine}
                  adb={adbDraft}
                  probeKey={pickKey}
                  selectedSerial={p.serial}
                  excludePhoneId={p.id}
                  onSelect={(d) => void chooseSerial(d)}
                />
              </div>
            )}
          </Unfold>
        )}
        {p.manage && (
          <form onSubmit={(e) => void saveAdb(e)} className="flex flex-col gap-1.5 px-2.5 py-2">
            <label htmlFor={adbInputId} className="text-xs text-ink-3">
              {t("phones.adb")}
            </label>
            <div className="flex items-center gap-2">
              <input
                id={adbInputId}
                name="adb"
                type="text"
                value={adbDraft}
                placeholder={t("phones.adbPlaceholder")}
                autoCorrect="off"
                autoCapitalize="none"
                spellCheck={false}
                onChange={(e) => {
                  setAdbDraft(e.target.value);
                  setAdbMsg("");
                }}
                className="g-field no-ring min-h-9 min-w-0 flex-1 rounded-md px-2.5 font-mono text-[16px] sm:text-xs pointer-coarse:min-h-11"
              />
              <button type="submit" disabled={savingAdb} className={cn(KEY, "min-h-9 pointer-coarse:min-h-11")}>
                {t("phones.adbSave")}
              </button>
            </div>
            {adbMsg && (
              <p role="alert" className="m-0 text-xs text-err">
                {adbMsg}
              </p>
            )}
          </form>
        )}
      </Block>

      <Block title={t("link.whoUses")}>
        <MachineMembers machine={`phone:${p.id}`} manage={!!p.manage} />
        {p.manage && roster && !hasCandidates && (
          <p className="m-0 px-2.5 py-1.5 text-xs text-ink-3">{t("phones.rosterEmptyHint")}</p>
        )}
      </Block>

      {p.manage && <SureFoot label={t("phones.delete")} sure={t("phones.deleteSure")} run={() => void remove()} />}
    </div>
  );
}

const FALLBACK_KEYS: Record<string, "phones.fallback.not_built" | "phones.fallback.unsupported_abi" | "phones.fallback.no_write_root" | "phones.fallback.exec_denied" | "phones.fallback.deploy_failed"> = {
  not_built: "phones.fallback.not_built",
  unsupported_abi: "phones.fallback.unsupported_abi",
  no_write_root: "phones.fallback.no_write_root",
  exec_denied: "phones.fallback.exec_denied",
  deploy_failed: "phones.fallback.deploy_failed",
};

function fallbackText(code: string): string {
  return t(FALLBACK_KEYS[code] ?? "phones.fallback.deploy_failed");
}
