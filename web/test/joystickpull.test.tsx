// The joystick (chat/joystick.tsx) in the composer's place keeps a finger's moves (kumo,
// 2026-12-08: pushed up, it brought the sessions' sheet): a swipe up from the composer's stack
// brings the sheet (sheet.tsx PULL), one from the joystick or the bar it is in does not.
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, test, vi } from "vitest";
import { LAYER } from "../src/chat/joystick";
import { PULL, Sheet } from "../src/sheet";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

test("a swipe up from the joystick is its own, not the sheet's", () => {
  const box = document.createElement("div");
  document.body.append(box);
  const root = createRoot(box);
  const onPull = vi.fn();
  act(() =>
    root.render(
      <>
        {/* The home page takes a finger's moves on all of it: not its foot's (kumo, 2026-12-23). */}
        <div className="touch-none">
          <p className="page">home</p>
          <div {...{ [PULL]: "" }} className="foot" />
        </div>
        <div {...{ [PULL]: "" }}>
          <div className="composer">box</div>
          <div {...{ [LAYER]: "" }}>
            <button type="button" className="stick touch-none">stick</button>
            <button type="button" className="copy">copy</button>
          </div>
        </div>
        <Sheet open={false} setOpen={() => {}} onPull={onPull} size="half" name="t" from={() => true} label="s" onHeight={() => {}}>
          <div />
        </Sheet>
      </>,
    ),
  );
  const swipe = (el: Element) =>
    act(() => {
      const touch = (type: string, y: number) => {
        const e = new Event(type, { bubbles: true, cancelable: true });
        Object.defineProperty(e, "touches", { value: type === "touchend" ? [] : [{ clientX: 300, clientY: y }] });
        el.dispatchEvent(e);
      };
      touch("touchstart", 600);
      touch("touchmove", 590);
      touch("touchmove", 520);
      touch("touchend", 520);
    });
  swipe(box.querySelector(".stick")!);
  swipe(box.querySelector(".copy")!);
  expect(onPull).not.toHaveBeenCalled();
  swipe(box.querySelector(".composer")!);
  expect(onPull).toHaveBeenCalledTimes(1);
  swipe(box.querySelector(".page")!);
  expect(onPull).toHaveBeenCalledTimes(1);
  swipe(box.querySelector(".foot")!);
  expect(onPull).toHaveBeenCalledTimes(2);
  act(() => root.unmount());
  box.remove();
});
