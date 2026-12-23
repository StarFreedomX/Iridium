import { useDeferredValue, useLayoutEffect, type ReactNode } from "react";
import { turned } from "./motion";
import type { Route } from "./route";

/** The page under the windows. On a computer another one opened is drawn a few milliseconds at a
 *  time, the one before it there meanwhile, and put in its place whole: the row pressed is lit in
 *  the next frame, and nothing on the page stops for the chat being made (kumo, 2026-12-23: 80 ms
 *  a press on a MacBook Neo). A phone's comes in the draw that puts its sheet away. */
export function Pane({ under, phone, children }: { under: Route; phone: boolean; children: (at: Route) => ReactNode }) {
  const late = useDeferredValue(under);
  const at = phone ? under : late;
  useLayoutEffect(() => {
    if (at === under) turned();
  }, [at, under]);
  return children(at);
}
