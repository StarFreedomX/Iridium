import { FileX2 } from "lucide-react";
import { useEffect, useState } from "react";
import { t } from "../i18n";

/** Match the server's CSP sandbox. Give the document its own origin and no parent privileges.
 *  A message's file (…/files/<ref>) is asked for its info as the frame loads: one not there
 *  (gone, its reference no longer known) says so in a small box, not the frame's error. */
export function HTMLPreview({ url, name }: { url: string; name: string }) {
  const source = new URL(url, window.location.origin);
  source.searchParams.set("preview", "html");
  const info = /\/files\/[^/]+$/.test(source.pathname) ? `${source.pathname}/info` : "";
  const [lost, setLost] = useState<"offline" | "gone">();
  useEffect(() => {
    if (!info) return;
    const stop = new AbortController();
    void fetch(info, { cache: "no-store", signal: stop.signal }).then(
      (r) => {
        void r.body?.cancel();
        if (!r.ok) setLost(r.status === 409 ? "offline" : "gone");
      },
      () => stop.signal.aborted || setLost("offline"),
    );
    return () => stop.abort();
  }, [info]);
  if (lost)
    return (
      <span role="status" className="flex min-h-24 w-full flex-col items-center justify-center gap-1.5 text-xs text-ink-4">
        <FileX2 size={16} aria-hidden />
        {t(lost === "offline" ? "status.offline" : "msg.fileGone")}
      </span>
    );
  return (
    <iframe
      title={name}
      src={source.pathname + source.search}
      loading="lazy"
      sandbox="allow-scripts"
      referrerPolicy="no-referrer"
      className="block h-[min(68dvh,42rem)] min-h-64 w-full border-0"
    />
  );
}
