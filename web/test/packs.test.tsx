// Appearance packs: PackShelf and look helpers tolerate empty lists, bound accounts, and null worn
// entries (a linked peer's deleted/rejected pack), and equip/unequip/delete without crashing.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, test } from "vitest";
import type { Binds, Me, Pack, Packs } from "../src/api/types.gen";
import { lookOf, PackBubble, PackFrame } from "../src/packs";
import { PackShelf } from "../src/packshelf";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const pack: Pack = {
  id: "moon-rabbit",
  name: "月兔",
  slots: ["frame", "bubble"],
  files: { frame: "frame.svg?v=1", mini: "mini.svg?v=2" },
  colors: { bubble: "#6b7fd7" },
  by: "/me",
};

const cleanup: (() => void)[] = [];
afterEach(() => {
  while (cleanup.length) cleanup.pop()!();
  setCarried("packs", undefined);
  setCarried("binds", undefined);
});

function mount(node: React.ReactNode, me?: Partial<Me>) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  qc.setQueryData(["packs"], { packs: [] });
  qc.setQueryData(["apps"], { apps: [], logins: [], invites: [], links: [] });
  qc.setQueryData(["me"], { id: "/me", app: "", login: "me", name: "Me", admin: true, ...me });
  const host = document.createElement("div");
  document.body.appendChild(host);
  const root = createRoot(host);
  act(() => {
    root.render(
      <QueryClientProvider client={qc}>
        <Tooltip.Provider>{node}</Tooltip.Provider>
      </QueryClientProvider>,
    );
  });
  cleanup.push(() => {
    act(() => root.unmount());
    host.remove();
  });
  return host;
}

describe("PackShelf and packs safety", () => {
  test("renders cleanly with no packs and no state", () => {
    const host = mount(<PackShelf />);
    expect(host.textContent).toBeTruthy();
    act(() => setCarried("packs", { packs: [], worn: {} } satisfies Packs));
    expect(host.querySelectorAll('[role="switch"]').length).toBe(9);
  });

  test("does not crash when a bound remote account has a null worn entry", () => {
    setCarried("binds", {
      binds: [{ here: "/me", there: "peer/kumo", peer: "peer", state: "bound" }],
    } as unknown as Binds);
    setCarried("packs", {
      packs: [pack],
      worn: { "/me": ["moon-rabbit"], "peer/kumo": null as unknown as string[] },
    });
    const host = mount(<PackShelf />);
    expect(host.textContent).toContain("月兔");
    // Only the local wearer is counted, not the bound remote entry.
    expect(host.querySelectorAll('[role="switch"]').length).toBe(10);
  });

  test("handles malformed packs state and missing files without throwing", () => {
    setCarried("packs", { packs: null, worn: null } as unknown as Packs);
    expect(() => mount(<><PackFrame who="/me" size={32} /><PackBubble who="/me" /></>)).not.toThrow();
    expect(lookOf([{ ...pack, files: undefined as unknown as Record<string, string> }], "frame")).toBeUndefined();
    expect(lookOf([pack], "frame")?.img?.day).toContain("/v1/internal/packs/moon-rabbit/frame.svg?v=1");
  });
});
