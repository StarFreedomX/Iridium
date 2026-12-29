import { INSTALL_PS1, INSTALL_SH } from "./appdownload";

/** A computer's system, as its join line is written: macOS and Linux one (sh), Windows another. */
export type JoinOS = "unix" | "win";

export type ConnectOptions = {
  service?: boolean;
  shell?: boolean;
  name?: string;
  roots?: string[];
};

/** ir's words for joining at with a join code (docs/exec.md "接入码"): the one entry the line
 *  ends in; proxy: the downloads through this Iridium, not GitHub. */
export function joinArgs(at: string, code: string, proxy = false): string[] {
  return ["computer", at, code, ...(proxy ? ["--proxy"] : [])];
}

/** A word of sh or PowerShell: as it is when it is plain, else in single quotes. */
function word(os: JoinOS, w: string): string {
  if (/^[A-Za-z0-9_@%+=:,./~-]+$/.test(w)) return w;
  return os === "win"
    ? `'${w.replace(/'/g, "''")}'`
    : `'${w.replace(/'/g, `'\\''`)}'`;
}

export { INSTALL_PS1, INSTALL_SH };

/** The line for a computer without ir: the install script, then ir with args. Windows: from cmd or
 *  PowerShell alike. */
export function installLine(
  os: JoinOS,
  at: string,
  args: string[],
  proxy = false,
): string {
  const url =
    os === "win"
      ? proxy
        ? `'${at}/install.ps1?proxy'`
        : INSTALL_PS1
      : proxy
        ? `'${at}/install?proxy'`
        : INSTALL_SH;
  const rest = args.map((a) => word(os, a)).join(" ");
  return os === "win"
    ? `powershell -c "& ([scriptblock]::Create((irm ${url}))) ${rest}"`
    : `curl -fsSL ${url} | sh -s -- ${rest}`;
}

/** The line for a computer that has ir. */
export function irLine(os: JoinOS, at: string, code: string, proxy = false): string {
  return ["ir", ...joinArgs(at, code, proxy)].map((w) => word(os, w)).join(" ");
}

/** Single-user native script line (connect.sh on macOS/Linux, connect.ps1 on Windows). */
export function connectLine(
  os: JoinOS,
  at: string,
  code: string,
  opts: boolean | ConnectOptions = true,
): string {
  const o: ConnectOptions = typeof opts === "boolean" ? { service: opts } : opts;
  const base = at.replace(/\/+$/, "");
  const url = os === "win" ? `${base}/connect.ps1` : `${base}/connect.sh`;
  const extras: string[] = [];
  if (o.service === false) extras.push("--no-service");
  if (o.shell === false) extras.push("--no-shell");
  for (const r of o.roots ?? []) {
    const clean = r.trim();
    if (clean) extras.push("--root", word(os, clean));
  }
  const name = o.name?.trim();
  if (name) extras.push("--name", word(os, name));
  const tail = extras.length ? " " + extras.join(" ") : "";
  return os === "win"
    ? `powershell -c "& ([scriptblock]::Create((irm ${word(os, url)}))) ${word(os, base)} ${word(os, code)}${tail}"`
    : `curl -fsSL ${word(os, url)} | sh -s -- ${word(os, base)} ${word(os, code)}${tail}`;
}
