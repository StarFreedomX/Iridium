// The window's keys in the desktop app (internal/desktop/chrome.go winChrome, kumo #185): where the
// app has them, as its rail and the window's layout are: at the right, close alone, or none (a
// Mac's own).
import { Tooltip } from "@base-ui/react/tooltip";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test } from "vitest";
import { AppLead, WinKeys } from "../src/appkey";
import type { AppChrome } from "../src/irapp";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

afterEach(() => void (document.body.innerHTML = ""));

const tell = (detail: object) => window.dispatchEvent(new CustomEvent("ir-app", { detail }));

async function draw(os: string, chrome: AppChrome | null) {
  tell({ app: "ir-app", version: "0", name: "m", servers: [], update: "", os });
  if (chrome) tell({ chrome });
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  await act(async () =>
    root.render(
      <Tooltip.Provider>
        <div data-at="lead">
          <AppLead />
        </div>
        <div data-at="right">
          <WinKeys />
        </div>
      </Tooltip.Provider>,
    ),
  );
  const at = (s: string) => host.querySelector(`[data-at=${s}]`)!;
  const got = {
    left: at("lead").querySelectorAll("button").length,
    right: at("right").querySelectorAll("button").length,
    // What the app's own script looks for (chrome.go chromeJS): with none it draws a strip of its own.
    marked: !!at("right").querySelector("[data-win-keys]"),
  };
  act(() => root.unmount());
  return got;
}

test("an app of before: the three at the right", async () => {
  // Nothing told of the chrome yet in this module: the app's keys at the right.
  expect(await draw("windows", null)).toEqual({ left: 0, right: 3, marked: true });
});

test("a Mac's own: none of the page's, the place still marked", async () => {
  expect(await draw("darwin", { keys: "", inset: 0 })).toEqual({ left: 0, right: 0, marked: true });
});

test("the rail at the top hidden in the portrait layout: close alone", async () => {
  expect(await draw("linux", { keys: "close", inset: 48 })).toEqual({ left: 0, right: 1, marked: true });
});
