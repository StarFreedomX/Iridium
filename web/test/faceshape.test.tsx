// The faces' shape (faceshape.ts; kumo, 2026-12-08): 外观's 频道头像 and 用户头像, each 圆形 or
// 方形, kept on this device, put on the root; a channel's face takes the channels' shape (.face-c),
// a person's or an agent's the users' (rounded-face alone).
import { readFileSync } from "node:fs";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import type { Session } from "../src/api/types.gen";
import { SessionFace } from "../src/chat/mention";
import { faceShape, restoreFaceShapes, setFaceShape } from "../src/faceshape";
import { FaceShapeRows } from "../src/looks";
import { setCarried } from "../src/store";
import { Avatar } from "../src/ui";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

let host: HTMLDivElement;
let root: Root;
const html = document.documentElement;
beforeEach(() => {
  localStorage.clear();
  restoreFaceShapes();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
});

test("round unless chosen: nothing on the root, nothing kept", () => {
  expect(faceShape("user")).toBe("round");
  expect(faceShape("channel")).toBe("round");
  expect(html.dataset.faceUser).toBeUndefined();
  expect(html.dataset.faceChannel).toBeUndefined();
});

test("a class set square marks the root and is kept; round again takes it off", () => {
  setFaceShape("channel", "square");
  expect(html.dataset.faceChannel).toBe("square");
  expect(html.dataset.faceUser).toBeUndefined();
  expect(localStorage.getItem("face-shape:channel")).toBe("square");
  setFaceShape("user", "square");
  expect(html.dataset.faceUser).toBe("square");
  setFaceShape("channel", "round");
  expect(html.dataset.faceChannel).toBeUndefined();
  expect(localStorage.getItem("face-shape:channel")).toBeNull();
  // A page loaded anew puts back what was kept.
  delete html.dataset.faceUser;
  restoreFaceShapes();
  expect(html.dataset.faceUser).toBe("square");
});

test("外观's rows: a press on 方形 turns the root over", async () => {
  const Row = ({ label, children }: { label: React.ReactNode; children: React.ReactNode }) => (
    <div>
      <span>{label}</span>
      {children}
    </div>
  );
  await act(async () => root.render(<FaceShapeRows Row={Row} />));
  const groups = host.querySelectorAll('[role="radiogroup"]');
  expect(groups).toHaveLength(2);
  const [channel, user] = [...groups];
  const square = (g: Element) => g.querySelectorAll<HTMLButtonElement>('[role="radio"]')[1]!;
  expect(square(user!).getAttribute("aria-checked")).toBe("false");
  await act(async () => square(user!).click());
  expect(html.dataset.faceUser).toBe("square");
  expect(square(user!).getAttribute("aria-checked")).toBe("true");
  expect(html.dataset.faceChannel).toBeUndefined();
  await act(async () => square(channel!).click());
  expect(html.dataset.faceChannel).toBe("square");
});

test("a channel's face takes the channels' shape, a person's the users'", async () => {
  setCarried("faces", { "c:ch1": "v1" });
  const ch = { id: "ch1", agent: "claude", channel: true, status: "idle" } as unknown as Session;
  await act(async () =>
    root.render(
      <>
        <span data-k="channel">
          <SessionFace s={ch} list={[ch]} size={20} />
        </span>
        <span data-k="user">
          <Avatar src="/me.png" name="kumo" size={20} />
        </span>
      </>,
    ),
  );
  const chImg = host.querySelector('[data-k="channel"] img')!;
  expect(chImg.classList).toContain("rounded-face");
  expect(chImg.closest(".face-c")).not.toBeNull();
  const userImg = host.querySelector('[data-k="user"] img')!;
  expect(userImg.classList).toContain("rounded-face");
  expect(userImg.closest(".face-c")).toBeNull();
});

test("the shapes: round, or a rounded square a share of the face's size", () => {
  const css = readFileSync(`${import.meta.dirname}/../src/styles.css`, "utf8").replace(/\s+/g, " ");
  expect(css).toContain("--face-u: 50%; --face-c: 50%; --face: var(--face-u);");
  expect(css).toContain(':root[data-face-user="square"] { --face-u: 22%; }');
  expect(css).toContain(':root[data-face-channel="square"] { --face-c: 22%; }');
  expect(css).toMatch(/@utility rounded-face \{ border-radius: var\(--face\); \}/);
  expect(css).toMatch(/@utility face-c \{ --face: var\(--face-c\); \}/);
});
