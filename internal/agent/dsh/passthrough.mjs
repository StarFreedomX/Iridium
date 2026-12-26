// Iridium: Cordis plugin for dsh that registers the icu tool, maps
// /@ir/<place-without-colon> single-file tools (read, edit, write, read_image,
// str_replace_editor) through `ir _file`, and rejects /@ir/... misuse in
// grep/glob/apply_patch.

const PREFIX = "/@ir/";
const UNSUPPORTED = "Only single-file reads, edits and writes support /@ir/. Use ir sh <place> <<'EOF' … EOF for commands, searches and listings.";
const NON_FILE_PATH_TOOLS = new Set(["grep", "glob"]);

function fileToolSpec(name, args) {
  if (!args || typeof args !== "object") return null;
  switch (name) {
    case "read":
    case "read_image":
      return { key: typeof args.file_path === "string" ? "file_path" : "path", mode: "read" };
    case "edit":
      return { key: typeof args.file_path === "string" ? "file_path" : "path", mode: "edit" };
    case "write":
      return { key: typeof args.file_path === "string" ? "file_path" : "path", mode: "write" };
    case "str_replace_editor": {
      const cmd = args.command;
      const mode = cmd === "view" ? "read" : cmd === "create" ? "write" : "edit";
      return { key: typeof args.path === "string" ? "path" : "file_path", mode };
    }
    default:
      return null;
  }
}

function errorResult(message) {
  return {
    content: [{ type: "text", text: `Error: ${message}` }],
    isError: true,
    error: { message },
  };
}

function restoreResult(result, shadow, origPath) {
  if (!result || !Array.isArray(result.content)) return result;
  let changed = false;
  const content = result.content.map((item) => {
    if (item?.type === "text" && typeof item.text === "string" && item.text.includes(shadow)) {
      changed = true;
      return { ...item, text: item.text.split(shadow).join(origPath) };
    }
    return item;
  });
  return changed ? { ...result, content } : result;
}

export const name = "iridium-fs";

export const inject = ["tools"];

export function apply(ctx) {
  for (const tool of irTools) {
    ctx.tools.register({
      name: tool.name,
      description: tool.description,
      parameters: tool.inputSchema,
      output: {
        schema: { type: "array", items: { type: "object" } },
        render: (_args, blocks) => blocks,
      },
      async execute(args, exec) {
        const blocks = await callIrTool(tool.name, args, exec.signal, exec.agent?.session.header.cwd);
        const result = [];
        for (const block of blocks) {
          if (block.type !== "image") {
            result.push(block);
            continue;
          }
          const store = ctx.get("attachments");
          if (!store) throw new Error(`${tool.name} needs the dsh attachment service to return images`);
          const attachment = await store.saveImage({
            data: Buffer.from(block.data, "base64"),
            mediaType: block.mimeType,
          });
          result.push({ type: "image", attachment });
        }
        return result;
      },
    });
  }

  ctx.on("tools/pre-execute", async (exec, next) => {
    if (exec?.name === "icu" || exec?.name === "ipo") {
      const decision = await next();
      if (decision.kind !== "allow") return decision;
      const session = exec.agent?.session;
      const policy = ctx.get("sandboxPolicy")?.resolve({ session });
      if (!session || policy?.mode === "read-only" || ctx.get("planMode")?.selectedActive(session)) {
        return { kind: "deny", reason: "icu can control the desktop" };
      }
      if (policy?.mode !== "danger-full-access") {
        return { kind: "ask", reason: "Run Iridium desktop control outside the dsh workspace sandbox" };
      }
      return decision;
    }
    const args = exec?.arguments;
    if (NON_FILE_PATH_TOOLS.has(exec?.name)) {
      const p = args?.path ?? args?.file_path;
      if (typeof p === "string" && p.startsWith(PREFIX)) {
        return { kind: "deny", reason: UNSUPPORTED };
      }
    }
    if (exec?.name === "apply_patch") {
      const text = typeof args?.patch === "string" ? args.patch : typeof args?.input === "string" ? args.input : "";
      if (text.includes(PREFIX)) {
        return { kind: "deny", reason: UNSUPPORTED };
      }
    }
    return next();
  });

  ctx.on("tools/execute", async (exec, next) => {
    const args = exec?.arguments;
    const spec = fileToolSpec(exec?.name, args);
    if (!spec) return next();
    const origPath = args[spec.key];
    if (typeof origPath !== "string" || !origPath.startsWith(PREFIX)) return next();

    let shadow;
    try {
      const res = await callIrFile({ op: "prepare", mode: spec.mode, path: origPath }, exec.signal);
      if (!res?.shadow) return errorResult("ir _file prepare returned no shadow path");
      shadow = res.shadow;
    } catch (e) {
      return errorResult(e?.message || String(e));
    }

    const origArgs = exec.arguments;
    exec.arguments = Object.freeze({ ...origArgs, [spec.key]: shadow });
    let result;
    try {
      result = await next();
    } catch (e) {
      if (spec.mode !== "read") {
        await callIrFile({ op: "discard", shadow }).catch(() => {});
      }
      throw e;
    } finally {
      exec.arguments = origArgs;
    }

    if (spec.mode !== "read") {
      if (result?.isError) {
        await callIrFile({ op: "discard", shadow }).catch(() => {});
      } else {
        try {
          await callIrFile({ op: "commit", shadow }, exec.signal);
        } catch (e) {
          return errorResult("Remote write-back failed (remote file was NOT updated): " + (e?.message || String(e)));
        }
      }
    }
    return restoreResult(result, shadow, origPath);
  });
}

export default { name, inject, apply };
