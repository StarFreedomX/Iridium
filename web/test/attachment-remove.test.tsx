// A picture in the composer's row: its own press opens it, its top-right × removes it directly,
// and a right click / long press on the image itself opens a single menu with 复制图片 and 移除.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test, vi } from "vitest";
import { queryClient } from "../src/api/client";
import type { SessionState } from "../src/api/types.gen";
import { Composer } from "../src/chat/composer";
import * as clipboard from "../src/chat/copyimage";
import { t } from "../src/i18n";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const session = (id: string): SessionState => ({ id, title: "Test", agent: "claude", cwd: "/w", status: "idle", hosted: false, live: false, updatedAt: 1, channel: true, asks: [], tasks: [], queue: [], end: 0, proc: -1 });

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
});

async function mountWithImage(id: string) {
  vi.stubGlobal("fetch", async () => new Response("{}", { status: 404, headers: { "content-type": "application/json" } }));
  URL.createObjectURL = () => "blob:p";
  URL.revokeObjectURL = () => {};
  const host = document.body.appendChild(document.createElement("div"));
  const root = createRoot(host);
  await act(async () =>
    root.render(
      <QueryClientProvider client={queryClient}>
        <Tooltip.Provider>
          <Composer s={session(id)} turn={false} onSent={() => {}} onSentDone={() => {}} cycleMode={() => {}} openModel={() => {}} openMode={() => {}} openUsage={() => {}} openContext={() => false} />
        </Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  const input = host.querySelector<HTMLInputElement>('input[type="file"]')!;
  Object.defineProperty(input, "files", { configurable: true, value: [new File(["x"], "p.png", { type: "image/png" })] });
  await act(async () => void input.dispatchEvent(new Event("change", { bubbles: true })));
  return { host, root };
}

/** Whether a picture is attached: the row there to be read, not on its way out. */
const attached = (host: HTMLElement) => !!host.querySelector("[data-attachments] img") && !host.querySelector("[data-attachments]")!.closest("[aria-hidden]");

test.each(["right click", "long press"])("a picture opens one menu with copy and remove: %s", async (how) => {
  const copy = vi.spyOn(clipboard, "copyImage").mockResolvedValue("toast");
  const { host, root } = await mountWithImage(how);
  const img = host.querySelector<HTMLImageElement>("[data-attachments] li img")!;
  expect(img).not.toBeNull();
  const menus = () => document.querySelectorAll('[role="menu"]').length;
  const openMenu = async () => {
    if (how === "right click") await act(async () => void img.dispatchEvent(new MouseEvent("contextmenu", { button: 2, bubbles: true, cancelable: true })));
    else {
      await act(async () => void img.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, pointerType: "touch" })));
      await vi.waitFor(() => expect(menus()).toBeGreaterThan(0), 10_000); // held till it opens
      await act(async () => void img.dispatchEvent(new TouchEvent("touchend", { bubbles: true, cancelable: true }))); // the finger let go
    }
  };
  await openMenu();
  // Only one popup opens — never a second stacked Copyable menu from Zoom.
  expect(menus()).toBe(1);
  const items = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')];
  const copyItem = items.find((x) => x.textContent?.trim() === t("msg.copyImage"));
  const removeItem = items.find((x) => x.textContent?.trim() === t("composer.remove"));
  expect(copyItem).toBeTruthy();
  expect(removeItem).toBeTruthy();
  await act(async () => copyItem!.click());
  expect(copy).toHaveBeenCalledWith("blob:p");
  expect(attached(host)).toBe(true);
  await openMenu();
  expect(menus()).toBe(1);
  const removeAgain = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((x) => x.textContent?.trim() === t("composer.remove"))!;
  await act(async () => removeAgain.click());
  expect(attached(host)).toBe(false);
  await act(async () => root.unmount());
});

test("a picture has a top-right remove button that removes it directly", async () => {
  const { host, root } = await mountWithImage("remove-btn");
  const btn = host.querySelector<HTMLButtonElement>(`[data-attachments] button[aria-label="p.png · ${t("composer.remove")}"]`)!;
  expect(btn).not.toBeNull();
  await act(async () => btn.click());
  expect(attached(host)).toBe(false);
  await act(async () => root.unmount());
});
