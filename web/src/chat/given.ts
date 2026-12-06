// What an agent was given, verbatim (kumo, 2026-11-26: "原封不动"): its session's injections
// (GET internal/sessions/{id}/injections, the internal interface; Satori's forward in its record
// carries only the messages, satori.ts relays) matched to the blocks of its record by input id:
// drawn as given, a block of text each, in the 上下文 window (said.tsx GivenText), with its size
// (docs/inputs.md "记账").
import type { Injection } from "../api/types.gen";

/** A section of a part, as kept: its name ("members", "messages", "rules"…), its characters. */
export type GivenSection = { name: string; chars: number };
/** A part of what was given (iridium, channel, system, message, tool-result): its characters,
 *  tags too, and its sections. */
export type GivenPart = { kind: string; chars: number; sections: GivenSection[] };

/** A record of what was given (internal/ctx/assemble Record): its kind (its first part's), the
 *  text as the agent got it, its characters, and its parts. One kept before 0.2.112 has no sizes
 *  (its parts named fragments): its characters counted here, no parts. */
export type GivenRec = { kind: string; text: string; chars: number; parts: GivenPart[] };

/** Characters as the server counts them (Go's runes): code points, not UTF-16 units. */
export const charsOf = (s: string) => [...s].length;

const num = (v: unknown) => (typeof v === "number" && Number.isFinite(v) ? v : undefined);

function partsOf(parts: unknown): GivenPart[] {
  if (!Array.isArray(parts)) return [];
  const out: GivenPart[] = [];
  for (const p of parts as { kind?: unknown; chars?: unknown; sections?: unknown }[]) {
    const chars = num(p?.chars);
    if (chars === undefined) return []; // an old record's: a fragment's name and values, no size
    const sections = Array.isArray(p.sections)
      ? (p.sections as { name?: unknown; chars?: unknown }[]).flatMap((s) => {
          const n = num(s?.chars);
          return typeof s?.name === "string" && n !== undefined ? [{ name: s.name, chars: n }] : [];
        })
      : [];
    out.push({ kind: typeof p.kind === "string" ? p.kind : "", chars, sections });
  }
  return out;
}

/** A kept record read, undefined where it has no text. */
export function recOf(record: unknown): GivenRec | undefined {
  const r = record as { kind?: unknown; text?: unknown; chars?: unknown; parts?: unknown } | null;
  if (typeof r?.text !== "string" || !r.text) return undefined;
  return { kind: typeof r.kind === "string" ? r.kind : "", text: r.text, chars: num(r.chars) ?? charsOf(r.text), parts: partsOf(r.parts) };
}

/** The rows of a record's size, opened: each part (iridium, channel…) and its sections
 *  under it; one part alone, its sections. None where there is nothing more than the whole. */
export function sizeRows(rec: GivenRec): { name: string; chars: number; under: boolean }[] {
  const one = rec.parts.length === 1;
  const rows = rec.parts.flatMap((p) => [...(one ? [] : [{ name: p.kind, chars: p.chars, under: false }]), ...p.sections.map((s) => ({ name: s.name, chars: s.chars, under: !one }))]);
  return rows.length > 1 ? rows : [];
}

/** What a session was given, by the input each was given as; system: its system prompt (the
 *  latest kept: the one its agent runs with now). */
export function givenOf(list: readonly Injection[] | undefined): { byInput: Map<string, GivenRec>; system?: GivenRec } {
  const byInput = new Map<string, GivenRec>();
  let system: GivenRec | undefined;
  // Newest first: the first one for an input is its latest.
  for (const g of list ?? []) {
    const r = recOf(g.record);
    if (!r) continue;
    if (r.kind === "system") system ??= r;
    else if (g.input && !byInput.has(g.input)) byInput.set(g.input, r);
  }
  return { byInput, system };
}
