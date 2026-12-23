// A server in the app's list, and its face.
import type { Applied } from "./connect";

export type Server = {
  url: string;
  host: string;
  loggedIn: boolean;
  title?: string; // its name in the app, given on its page
  face?: string; // the Iridium's own (GET /v1/internal/face), a data: URL; none: not set
  local?: boolean;
  name?: string; // who the window is there
  ask?: Applied; // applied to, with no login there
  status?: string; // this computer's own: 运行中, 启动中…
};

export function Face({ s, size = 36 }: { s: Server; size?: number }) {
  if (!s.face)
    return (
      <span
        className="grid shrink-0 place-items-center rounded-full g-disc font-semibold text-ink-2"
        style={{ width: size, height: size, fontSize: size * 0.4 }}
      >
        {[...(s.title || s.host)][0]?.toUpperCase()}
      </span>
    );
  return (
    <img src={s.face} alt="" draggable={false} className="shrink-0 rounded-full object-cover" style={{ width: size, height: size }} />
  );
}
