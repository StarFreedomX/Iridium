// A picture in the composer's row: its own press opens it, so its menu (a right click, a long
// press) is what takes it off.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test, vi } from "vitest";
import { queryClient } from "../src/api/client";
import type { SessionState } from "../src/api/types.gen";
import { Composer } from "../src/chat/composer";
import { t } from "../src/i18n";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const session = (id: string): SessionState => ({ id, title: "Test", agent: "claude", cwd: "/w", status: "idle", hosted: false, live: false, updatedAt: 1, channel: true, asks: [], tasks: [], queue: [], end: 0, proc: -1 });

afterEach(() => {
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
});

test.each(["right click", "long press"])("a picture is taken off from its menu: %s", async (how) => {
  vi.stubGlobal("fetch", async () => new Response("{}", { status: 404, headers: { "content-type": "application/json" } }));
  URL.createObjectURL = () => "blob:p";
  URL.revokeObjectURL = () => {};
  const host = document.body.appendChild(document.createElement("div"));
  const root = createRoot(host);
  await act(async () =>
    root.render(
      <QueryClientProvider client={queryClient}>
        <Tooltip.Provider>
          <Composer s={session(how)} turn={false} onSent={() => {}} onSentDone={() => {}} cycleMode={() => {}} openModel={() => {}} openMode={() => {}} openUsage={() => {}} openContext={() => false} />
        </Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  const input = host.querySelector<HTMLInputElement>('input[type="file"]')!;
  Object.defineProperty(input, "files", { configurable: true, value: [new File(["x"], "p.png", { type: "image/png" })] });
  await act(async () => void input.dispatchEvent(new Event("change", { bubbles: true })));
  const item = host.querySelector<HTMLElement>("[data-attachments] li")!;
  expect(item).not.toBeNull();
  if (how === "right click") await act(async () => void item.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true })));
  else
    await act(async () => {
      item.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, pointerType: "touch" }));
      await new Promise((r) => setTimeout(r, 500));
      item.dispatchEvent(new TouchEvent("touchend", { bubbles: true, cancelable: true })); // the finger let go
    });
  const remove = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((x) => x.textContent === t("composer.remove"))!;
  expect(remove).toBeTruthy();
  expect(host.querySelector("[data-attachments]")!.closest(".g-reveal")!.hasAttribute("data-open")).toBe(true); // not by the press alone
  await act(async () => remove.click());
  // The row shuts (its last picture drawn as it does).
  expect(host.querySelector("[data-attachments]")!.closest(".g-reveal")!.hasAttribute("data-open")).toBe(false);
  await act(async () => root.unmount());
});
