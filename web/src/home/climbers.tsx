// 风味装饰 on the home page's line (kumo, 2026-12-07): a few faces, yours and some agents', walk
// the line: slower uphill, quicker down; at a peak a pause and a hop, then on or back; in a valley a
// little bounce; now and then two keep together, one behind the other. Off (or reduced motion),
// none. Only transform moves.
import { useEffect, useRef, useState } from "react";
import type { Agent } from "../api/types.gen";
import { Face } from "../chat/channel/face";

/** One who walks: a face (an agent's session, or a person's picture), and where it is. */
export type Walker = { key: string; session?: string; agent?: Agent; avatar?: string };
type State = { x: number; dir: 1 | -1; speed: number; rest: number; hop: number; hopV: number; with?: number; lastTurn: number };

const SIZE = 22;

/** walkers on the line y(x) between from and to; turns: the x of its peaks (up) and valleys. */
export function Climbers({ walkers, y, from, to, peaks, valleys }: { walkers: Walker[]; y: (x: number) => number; from: number; to: number; peaks: number[]; valleys: number[] }) {
  const yRef = useRef(y);
  yRef.current = y;
  const marks = useRef({ from, to, peaks, valleys });
  marks.current = { from, to, peaks, valleys };
  const st = useRef<State[]>([]);
  const [, draw] = useState(0);
  useEffect(() => {
    const { from: a, to: b } = marks.current;
    st.current = walkers.map((_, i) => ({ x: a + ((b - a) * (i + 0.5)) / walkers.length, dir: Math.random() < 0.5 ? 1 : -1, speed: 0.6 + Math.random() * 0.5, rest: 0, hop: 0, hopV: 0, lastTurn: 0 }));
    let raf = 0, last = performance.now();
    const step = (t: number) => {
      const dt = Math.min(0.05, (t - last) / 1000);
      last = t;
      const { from: a, to: b, peaks: ps, valleys: vs } = marks.current;
      const f = yRef.current;
      st.current.forEach((s, i) => {
        // A hop: up and down again, on its own.
        if (s.hop > 0 || s.hopV > 0) {
          s.hopV -= 900 * dt;
          s.hop = Math.max(0, s.hop + s.hopV * dt);
          if (s.hop === 0) s.hopV = 0;
        }
        if (s.rest > 0) return void (s.rest -= dt);
        // Keeping with another: a step behind it, its way.
        const mate = s.with !== undefined ? st.current[s.with] : undefined;
        if (mate) {
          s.dir = mate.dir;
          const want = mate.x - mate.dir * 26;
          s.x += Math.max(-1, Math.min(1, (want - s.x) / 8)) * 60 * dt;
          if (Math.random() < 0.002) s.with = undefined;
          return;
        }
        // Uphill slower, downhill quicker: by the slope under it.
        const slope = (f(s.x + s.dir * 4) - f(s.x)) / 4; // + is down on the page
        const v = 38 * s.speed * Math.max(0.35, Math.min(1.8, 1 + slope * 1.6));
        const nx = s.x + s.dir * v * dt;
        const near = (xs: number[]) => xs.find((p) => (s.x - p) * (nx - p) <= 0);
        const peak = near(ps), valley = near(vs);
        s.x = nx;
        if (peak !== undefined && t - s.lastTurn > 1500) {
          s.lastTurn = t;
          s.rest = 0.6 + Math.random() * 0.9;
          s.hopV = 260;
          if (Math.random() < 0.4) s.dir = (s.dir * -1) as 1 | -1;
        } else if (valley !== undefined && t - s.lastTurn > 1200) {
          s.lastTurn = t;
          s.hopV = 120;
        }
        if (s.x < a) ((s.x = a), (s.dir = 1));
        if (s.x > b) ((s.x = b), (s.dir = -1));
        // Now and then it falls in with one near it.
        if (Math.random() < 0.0015) {
          const j = st.current.findIndex((o, k) => k !== i && o.with !== i && Math.abs(o.x - s.x) < 120);
          if (j >= 0) s.with = j;
        }
      });
      draw((n) => n + 1);
      raf = requestAnimationFrame(step);
    };
    raf = requestAnimationFrame(step);
    return () => cancelAnimationFrame(raf);
  }, [walkers]);
  return (
    <div aria-hidden className="pointer-events-none absolute inset-0">
      {walkers.map((w, i) => {
        const s = st.current[i];
        if (!s) return null;
        const yy = y(s.x) - SIZE / 2 - 3 - s.hop;
        return (
          <span key={w.key} className="absolute top-0 left-0 rounded-full shadow-[0_0_0_2px_var(--paper),0_2px_6px_rgba(0,0,0,0.18)] will-change-transform" style={{ transform: `translate(${s.x - SIZE / 2}px, ${yy}px) scaleX(${s.dir})` }}>
            {w.session && w.agent ? <Face id={w.session} agent={w.agent} size={SIZE} /> : <img src={w.avatar} alt="" draggable={false} className="block rounded-full object-cover" style={{ width: SIZE, height: SIZE }} />}
          </span>
        );
      })}
    </div>
  );
}
