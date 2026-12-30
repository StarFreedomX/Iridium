// @vitest-environment happy-dom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, test, vi } from "vitest";
import { LazyRows } from "../src/chat/channel/lazyrows";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  document.body.innerHTML = "";
});

test("row scrolled near before its deferred boxing commits stays drawn", async () => {
  const ios: { cb: (es: { target: Element; isIntersecting: boolean }[]) => void; margin: string }[] = [];
  const idles: (() => void)[] = [];
  vi.stubGlobal("IntersectionObserver", class {
    constructor(cb: (es: { target: Element; isIntersecting: boolean }[]) => void, o: { rootMargin: string }) {
      ios.push({ cb, margin: o.rootMargin });
    }
    observe() {}
    unobserve() {}
    disconnect() {}
  });
  vi.stubGlobal("ResizeObserver", class {
    observe() {}
    unobserve() {}
    disconnect() {}
  });
  vi.stubGlobal("requestIdleCallback", (f: () => void) => idles.push(f));
  vi.stubGlobal("cancelIdleCallback", () => {});
  vi.spyOn(Element.prototype, "getBoundingClientRect").mockReturnValue({
    width: 600,
    height: 50,
    top: 0,
    bottom: 50,
    left: 0,
    right: 600,
    x: 0,
    y: 0,
    toJSON() {},
  } as DOMRect);

  const host = document.body.appendChild(document.createElement("div"));
  host.setAttribute("role", "log");
  const rows = Array.from({ length: 10 }, (_, i) => ({ key: `k${i}` }));
  const root = createRoot(host);
  await act(async () => {
    root.render(<LazyRows owner={{}} rows={rows} same={(a, b) => a === b}>{(g) => <p>{g.key}</p>}</LazyRows>);
  });

  const el = host.querySelector<HTMLElement>('[data-group="k0"]')!;
  el.style.height = "50px";
  const reach = ios.find((x) => x.margin.startsWith("200"))!;
  const near = ios.find((x) => x.margin.startsWith("100"))!;
  const tell = (inside: boolean) => {
    reach.cb([{ target: el, isIntersecting: inside }]);
    near.cb([{ target: el, isIntersecting: inside }]);
  };

  await act(async () => tell(false));
  // Run the idle boxing transition and scroll the row back near before it commits.
  await act(async () => {
    idles.splice(0).forEach((f) => f());
    tell(true);
  });

  expect(el.textContent).toBe("k0");
  await act(async () => root.unmount());
});
