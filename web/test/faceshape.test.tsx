// The faces' shape (faceshape.ts; kumo, 2026-12-08): 外观's 频道头像 and 用户头像, each 圆形 or
// 方形, kept on this device, put on the root for the styles to follow.
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, test } from "vitest";
import { restoreFaceShapes, setFaceShape } from "../src/faceshape";
import { FaceShapeRows } from "../src/looks";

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
