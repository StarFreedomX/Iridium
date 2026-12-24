import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, test, vi } from "vitest";
import { Files, LinkFiles, Linked } from "../src/chat/files";
import PreviewBody from "../src/chat/preview";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const roots: ReturnType<typeof createRoot>[] = [];
const hosts: HTMLElement[] = [];

afterEach(async () => {
  vi.unstubAllGlobals();
  for (const r of roots.splice(0)) await act(async () => r.unmount());
  for (const h of hosts.splice(0)) h.remove();
});

function mount(node: React.ReactNode) {
  const host = document.createElement("div");
  document.body.append(host);
  hosts.push(host);
  const root = createRoot(host);
  roots.push(root);
  return {
    host,
    render: async () => {
      await act(async () => root.render(node));
    },
  };
}

describe("a file's preview (media, SVG)", () => {
  const VIDEO = { ref: "v1", name: "demo.mp4", path: "/w/demo.mp4", size: 2_000_000, mime: "video/mp4", kind: "video", mtime: 42, thumb: true, w: 1280, h: 720 } as const;
  const file = "/v1/internal/sessions/ch-1/files/v1";

  // Its copy made to be played takes the server a while: never waited for where the file itself plays.
  test("a video plays from the file itself till its copy is there; what is downloaded is the file", async () => {
    for (const [status, src] of [[202, `${file}?v=42`], [200, `${file}?preview=media&v=42`]] as const) {
      const asked = vi.fn(async (_url: string, _init?: RequestInit) => new Response(null, { status }));
      vi.stubGlobal("fetch", asked);
      const { host, render } = mount(<Files session="ch-1" files={[VIDEO]} />);
      await render();
      await vi.waitFor(() => expect(host.querySelector("video")!.getAttribute("src")).toBe(src));
      expect(asked.mock.calls[0]).toMatchObject([`${file}?preview=media&v=42`, { method: "HEAD" }]);
      expect(host.querySelector('a[download="demo.mp4"]')!.getAttribute("href")).toBe(`${file}?download&v=42`);
      await act(async () => roots.pop()!.unmount());
    }
  });

  test("a video that is gone fails on the file, then on its copy, and enters the Missing state", async () => {
    vi.stubGlobal("fetch", async () => new Response(JSON.stringify({ code: "no_such_file" }), { status: 404 }));
    const { host, render } = mount(<Files session="ch-1" files={[{ ...VIDEO, ref: "v2", name: "gone.mp4", mtime: 44 }]} />);
    await render();
    await vi.waitFor(() => expect(host.querySelector("video")!.getAttribute("src")).toContain("/files/v2?v=44"));
    await act(async () => void host.querySelector("video")!.dispatchEvent(new Event("error")));
    expect(host.querySelector("video")!.getAttribute("src")).toContain("preview=media");
    await act(async () => void host.querySelector("video")!.dispatchEvent(new Event("error")));
    await vi.waitFor(() => {
      expect(host.querySelector("video")).toBeNull();
      expect(host.querySelector('a[download="gone.mp4"]')).toBeNull();
      expect(host.querySelector('[role="img"]')?.getAttribute("aria-label")).toContain("gone.mp4");
    }, { timeout: 10_000 });
  });

  test("a video linked in the words opens in a window, played from its copy, the file itself to download", async () => {
    vi.stubGlobal("fetch", async () => new Response(null, { status: 200 }));
    const { host, render } = mount(
      <LinkFiles
        session="ch-1"
        files={[
          { ref: "vid1234567", name: "demo.mov", path: "ir:vid1234567", size: 3_000_000, mime: "video/quicktime", kind: "video", mtime: 10 },
        ]}
      >
        <Linked id="vid1234567" label="演示视频" inline />
      </LinkFiles>,
    );
    await render();

    const videoBtn = [...host.querySelectorAll("button")].find((b) => b.textContent?.includes("演示视频"))!;
    expect(videoBtn).toBeDefined();
    await act(async () => videoBtn.click());
    await vi.waitFor(() => {
      const v = document.querySelector("video");
      expect(v?.getAttribute("src")).toBe("/v1/internal/sessions/ch-1/files/vid1234567?v=10&preview=media");
    }, { timeout: 10_000 });
    const videoDl = [...document.querySelectorAll("a")].find((a) => a.getAttribute("download") === "demo.mov");
    expect(videoDl?.getAttribute("href")).toBe("/v1/internal/sessions/ch-1/files/vid1234567?download&v=10");
  });

  test("SvgPreview defaults to sandboxed <img> and switches to XML source tab", async () => {
    const svgText = '<svg xmlns="http://www.w3.org/2000/svg"><circle r="5"/></svg>';
    vi.stubGlobal("fetch", async () => new Response(svgText, { status: 200 }));

    const { host, render } = mount(<PreviewBody url="/v1/internal/sessions/ch-1/files/s1" name="icon.svg" kind="svg" />);
    await render();

    const img = host.querySelector("img");
    expect(img?.getAttribute("src")).toBe("/v1/internal/sessions/ch-1/files/s1");

    const sourceTab = [...host.querySelectorAll<HTMLButtonElement>('button[role="tab"]')][1]!;
    await act(async () => sourceTab.click());
    await vi.waitFor(() => {
      expect(host.textContent).toContain("<circle");
    }, { timeout: 10_000 });
  });
});
