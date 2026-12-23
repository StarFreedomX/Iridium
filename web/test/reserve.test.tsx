// 为系统预留 (reserve.tsx): the sliders rest at the machine's own numbers, set one by the keys and
// go back; what cannot be limited is not drawn.
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { ReserveSettings, Settings } from "../src/api/types.gen";
import { setLang } from "../src/i18n";
import { ReserveBlock } from "../src/reserve";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const AUTO: ReserveSettings = {
  memory: { now: 6144, auto: 6144, max: 16384, total: 32768, set: false },
  cpu: { now: 2, auto: 2, max: 8, total: 16, set: false },
};
let root: Root, host: HTMLElement;
const draw = (r: ReserveSettings) =>
  act(async () =>
    root.render(
      <QueryClientProvider client={queryClient}>
        <ReserveBlock r={r} />
      </QueryClientProvider>,
    ),
  );
const key = (k: string, i = 0) => act(async () => void host.querySelectorAll("input")[i]!.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true })));

beforeEach(() => {
  setLang("zh");
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.restoreAllMocks();
});

test("automatic, set by the keys, and automatic again", async () => {
  const put = vi.spyOn(api, "putSettings").mockResolvedValue({} as Settings);
  await draw(AUTO);
  expect(host.textContent).toContain("Agent 与服务可用 26 GB、14 核");
  expect(host.querySelector("button")!.inert).toBe(true);

  await key("ArrowRight");
  expect(put).toHaveBeenLastCalledWith({ reserve: { memoryMB: 6656 } });
  await key("ArrowLeft", 1);
  expect(put).toHaveBeenLastCalledWith({ reserve: { cpuCores: 1 } });

  await draw({ ...AUTO, memory: { ...AUTO.memory, now: 0, set: true } });
  expect(host.textContent).toContain("不预留");
  expect(host.textContent).toContain("可用 32 GB、14 核");
  const back = host.querySelector("button")!;
  expect(back.inert).toBe(false);
  await act(async () => back.click());
  expect(put).toHaveBeenLastCalledWith({ reserve: { memoryMB: -1 } });
});

test("a slider held stays where it is till its answer, and goes back when refused", async () => {
  let refuse = (_: Error) => {};
  vi.spyOn(api, "putSettings").mockReturnValue(new Promise((_, no) => (refuse = no)));
  await draw(AUTO);
  await key("ArrowRight", 1);
  expect(host.textContent).toContain("3 核");
  await act(async () => refuse(new Error("no")));
  expect(host.textContent).not.toContain("3 核");
});

test("only what the machine can limit", async () => {
  const none = { now: 0, auto: 0, max: 0, total: 0, set: false };
  await draw({ ...AUTO, cpu: none });
  expect(host.querySelectorAll("input")).toHaveLength(1);
  expect(host.textContent).not.toContain("核");
  await draw({ memory: none, cpu: none });
  expect(host.textContent).toBe("");
});
