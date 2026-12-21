// LinkDot renders only the daemon link/latency indicator (and ↻ 刷新 when the served web build is
// newer). Desktop app updates live in the native rail above Inbox and must never be injected here.
import { Tooltip } from "@base-ui/react/tooltip";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test } from "vitest";
import { setLang, t } from "../src/i18n";
import { LinkDot } from "../src/link";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const tell = (detail: unknown) => window.dispatchEvent(new CustomEvent("ir-app", { detail }));

beforeEach(() => {
  setLang("zh");
  setCarried("link", { live: true, rtt: 42 });
});

afterEach(() => {
  document.body.innerHTML = "";
  tell({ app: "ir-app", version: "0.3.2", name: "m", servers: [], update: "" });
});

describe("LinkDot", () => {
  test("ignores desktop app update states and keeps showing latency", async () => {
    const host = document.createElement("div");
    document.body.append(host);
    const root = createRoot(host);
    await act(async () =>
      root.render(
        <Tooltip.Provider>
          <LinkDot />
        </Tooltip.Provider>,
      ),
    );

    await act(async () => {
      tell({ app: "ir-app", version: "0.3.2", name: "m", servers: [], update: "v0.3.3" });
    });
    expect(host.textContent).toContain("42ms");
    expect(host.textContent).not.toContain(t("app.update"));

    await act(async () => {
      tell({ app: "ir-app", version: "0.3.2", name: "m", servers: [], update: "", updating: true, updatePct: 55 });
    });
    expect(host.textContent).toContain("42ms");
    expect(host.textContent).not.toContain(t("top.updating"));

    await act(async () => {
      tell({ app: "ir-app", version: "0.3.2", name: "m", servers: [], update: "", updateError: "boom" });
    });
    expect(host.textContent).toContain("42ms");
    expect(host.textContent).not.toContain(t("app.updateFailed"));

    await act(async () => root.unmount());
  });
});
