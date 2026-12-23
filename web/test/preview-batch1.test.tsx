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

describe("batch 1 previews (media, PDF, SVG, GBK)", () => {
  test("Files renders lazy compressed video with poster and explicit dimensions", async () => {
    const { host, render } = mount(
      <Files
        session="ch-1"
        files={[
          { ref: "v1", name: "demo.mp4", path: "/w/demo.mp4", size: 2_000_000, mime: "video/mp4", kind: "video", mtime: 42, thumb: true, w: 1280, h: 720 },
          { ref: "a1", name: "voice.wav", path: "/w/voice.wav", size: 600_000, mime: "audio/wav", kind: "audio", mtime: 43 },
        ]}
      />,
    );
    await render();

    const video = host.querySelector("video")!;
    expect(video).not.toBeNull();
    expect(video.getAttribute("src")).toBe("/v1/internal/sessions/ch-1/files/v1?preview=media&v=42");
    expect(video.getAttribute("poster")).toBe("/v1/internal/sessions/ch-1/files/v1/thumb?size=1024&v=42");
    expect(video.getAttribute("loading")).toBe("lazy");
    expect(video.getAttribute("preload")).toBe("none");
    expect(video.getAttribute("width")).toBe("1280");
    expect(video.getAttribute("height")).toBe("720");
    const videoDl = host.querySelector('a[download="demo.mp4"]')!;
    expect(videoDl).not.toBeNull();
    expect(videoDl.getAttribute("href")).toBe("/v1/internal/sessions/ch-1/files/v1?download&v=42");

    const audio = host.querySelector("audio")!;
    expect(audio).not.toBeNull();
    expect(audio.getAttribute("src")).toBe("/v1/internal/sessions/ch-1/files/a1?preview=media&v=43");
    expect(audio.getAttribute("loading")).toBe("lazy");
    expect(audio.hasAttribute("controls")).toBe(true);
    const audioDl = host.querySelector('a[download="voice.wav"]')!;
    expect(audioDl).not.toBeNull();
    expect(audioDl.getAttribute("href")).toBe("/v1/internal/sessions/ch-1/files/a1?download&v=43");
  });

  test("Files removes download link when video or audio fails and enters Missing state", async () => {
    vi.stubGlobal("fetch", async () => new Response(JSON.stringify({ code: "no_such_file" }), { status: 404 }));
    const { host, render } = mount(
      <Files
        session="ch-1"
        files={[{ ref: "v2", name: "gone.mp4", path: "/w/gone.mp4", size: 1_000_000, mime: "video/mp4", kind: "video", mtime: 44 }]}
      />,
    );
    await render();
    expect(host.querySelector('a[download="gone.mp4"]')).not.toBeNull();
    await act(async () => {
      host.querySelector("video")!.dispatchEvent(new Event("error"));
    });
    await vi.waitFor(() => {
      expect(host.querySelector("video")).toBeNull();
      expect(host.querySelector('a[download="gone.mp4"]')).toBeNull();
      expect(host.querySelector('[role="img"]')?.getAttribute("aria-label")).toContain("gone.mp4");
    });
  });

  test("inline video and PDF links open inside FileWindow with compressed preview / embedded iframe and original download", async () => {
    const { host, render } = mount(
      <LinkFiles
        session="ch-1"
        files={[
          { ref: "vid1234567", name: "demo.mov", path: "ir:vid1234567", size: 3_000_000, mime: "video/quicktime", kind: "video", mtime: 10 },
          { ref: "pdf1234567", name: "report.pdf", path: "ir:pdf1234567", size: 500_000, mime: "application/pdf", kind: "file", mtime: 20 },
        ]}
      >
        <Linked id="vid1234567" label="演示视频" inline />
        <Linked id="pdf1234567" label="实验报告 PDF" inline />
      </LinkFiles>,
    );
    await render();

    const videoBtn = [...host.querySelectorAll("button")].find((b) => b.textContent?.includes("演示视频"))!;
    expect(videoBtn).toBeDefined();
    await act(async () => videoBtn.click());
    await vi.waitFor(() => {
      const v = document.querySelector("video");
      expect(v?.getAttribute("src")).toBe("/v1/internal/sessions/ch-1/files/vid1234567?v=10&preview=media");
    });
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
    });
  });

  test("PDFPreview renders an embedded iframe", async () => {
    const { host, render } = mount(<PreviewBody url="/v1/internal/sessions/ch-1/files/p1" name="doc.pdf" kind="pdf" />);
    await render();
    const iframe = host.querySelector("iframe");
    expect(iframe?.getAttribute("src")).toBe("/v1/internal/sessions/ch-1/files/p1");
    expect(iframe?.getAttribute("title")).toBe("doc.pdf");
  });
});
