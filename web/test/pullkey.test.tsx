// @vitest-environment happy-dom
// 上滑键 (pullkey.tsx): what one part of the page lends another, and the switch that keeps it.
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, test, vi } from "vitest";
import { setPullKey, useOffer, useOffered, usePullKey } from "../src/pullkey";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

test("what is lent is had while its lender is on the page, the newest as it is drawn; the switch is kept", () => {
  const box = document.createElement("div");
  const root = createRoot(box);
  const [a, b] = [vi.fn(), vi.fn()];
  const Lend = ({ f }: { f?: () => void }) => (useOffer("attach", f), null);
  let had: (() => void) | undefined;
  let on = false;
  const Take = () => ((had = useOffered("attach")), (on = usePullKey()), null);
  const draw = (f?: () => void, there = true) => act(() => root.render(<>{there && <Lend f={f} />}<Take /></>));
  draw(a);
  had!();
  draw(b);
  had!();
  expect([a.mock.calls.length, b.mock.calls.length]).toEqual([1, 1]);
  draw(undefined);
  expect(had).toBeUndefined();
  draw(a);
  draw(a, false);
  expect(had).toBeUndefined();
  expect(on).toBe(true);
  act(() => setPullKey(false));
  expect(on).toBe(false);
  act(() => setPullKey(true));
  expect(on).toBe(true);
  act(() => root.unmount());
});
