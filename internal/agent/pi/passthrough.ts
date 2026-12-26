// Iridium's remote single-file passthrough extension for pi.
// Intercepts /@ir/<place-without-colon> paths on read/edit/write via `ir _file`,
// mutating event.input.path to the local shadow file and committing back in tool_result.
// Loaded after approval.ts (when mode is "ask") so approval sees the readable /@ir/... path first.

const PREFIX = "/@ir/";
const UNSUPPORTED = "Only single-file reads, edits and writes support /@ir/. Use ir sh <place> <<'EOF' … EOF for commands, searches and listings.";
const FILE_MODES: Record<string, "read" | "edit" | "write"> = { read: "read", edit: "edit", write: "write" };
const NON_FILE_PATH_TOOLS = new Set(["grep", "find", "ls"]);

export default function (pi: any) {
  for (const tool of irTools) {
    pi.registerTool({
      name: tool.name,
      label: tool.name === "icu" ? "ICU" : tool.name === "ipo" ? "IPO" : tool.name,
      description: tool.description,
      parameters: tool.inputSchema,
      async execute(_id: string, args: unknown, signal: AbortSignal, _update: unknown, ctx: any) {
        return { content: await callIrTool(tool.name, args, signal, ctx.cwd), details: {} };
      },
    });
  }

  const pending = new Map<string, { origPath: string; shadow: string; writeBack: boolean }>();

  pi.on("tool_call", async (event: any, ctx: any) => {
    const mode = FILE_MODES[event.toolName];
    if (mode) {
      const p = event.input?.path;
      if (typeof p !== "string" || !p.startsWith(PREFIX)) return;
      try {
        const res = await callIrFile({ op: "prepare", mode, path: p }, ctx?.signal);
        if (!res?.shadow) return { block: true, reason: "ir _file prepare returned no shadow path" };
        pending.set(event.toolCallId, { origPath: p, shadow: res.shadow, writeBack: mode !== "read" });
        event.input.path = res.shadow;
        return;
      } catch (e: any) {
        return { block: true, reason: e?.message || String(e) };
      }
    }
    if (NON_FILE_PATH_TOOLS.has(event.toolName)) {
      const p = event.input?.path;
      if (typeof p === "string" && p.startsWith(PREFIX)) {
        return { block: true, reason: UNSUPPORTED };
      }
    }
  });

  pi.on("tool_result", async (event: any, ctx: any) => {
    const rec = pending.get(event.toolCallId);
    if (!rec) return;
    pending.delete(event.toolCallId);
    if (rec.writeBack) {
      if (event.isError) {
        await callIrFile({ op: "discard", shadow: rec.shadow }).catch(() => {});
      } else {
        try {
          await callIrFile({ op: "commit", shadow: rec.shadow }, ctx?.signal);
        } catch (e: any) {
          return {
            isError: true,
            content: [{ type: "text", text: "Remote write-back failed (remote file was NOT updated): " + (e?.message || String(e)) }],
          };
        }
      }
    }
    if (Array.isArray(event.content)) {
      let changed = false;
      const content = event.content.map((item: any) => {
        if (item?.type === "text" && typeof item.text === "string" && item.text.includes(rec.shadow)) {
          changed = true;
          return { ...item, text: item.text.split(rec.shadow).join(rec.origPath) };
        }
        return item;
      });
      if (changed) {
        const res: Record<string, unknown> = { content };
        if (event.structuredContent !== undefined) res.structuredContent = event.structuredContent;
        return res;
      }
    }
  });
}
