// 唤醒's list (wakelist.tsx; kumo, 2026-12-08): no line between its rows, no Satori page: each Bot
// and Link a row by its own name after the people and agents. A press on a row moves its tick
// alone: the same rows, the same elements, in the same order, none added or taken away; a Bot of
// several logins unfolds them in place under its row (no menu of its own), drawn from the first.
import { Menu } from "@base-ui/react/menu";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeAll, describe, expect, test } from "vitest";
import type { RecvApp, RecvOption } from "../src/chat/channel/recv";
import { WakeList } from "../src/chat/channel/wakelist";
import { setLang } from "../src/i18n";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const face = <span />;
const opt = (entry: string, label: string): RecvOption => ({ entry, label, face });
const main = [opt("*", "全体成员"), opt("ir_web/kumo", "kumo"), opt("ir_web/otae", "otae"), opt("agent:s2", "@Suzu")];
const apps: RecvApp[] = [
  { id: "koishi", name: "Koishi", face, direct: "koishi/*", logins: [] },
  { id: "qq", name: "QQ", face, all: "qq/*", logins: [opt("qq/a", "BotA"), opt("qq/b", "BotB")] },
  { id: "otae", name: "otae", face, direct: "otae/*", logins: [] },
];

let root: ReturnType<typeof createRoot> | null = null;
let pressed: string[] = [];
function draw(from: string[]) {
  if (!root) {
    const host = document.createElement("div");
    document.body.append(host);
    root = createRoot(host);
  }
  const flip = (e: string) => () => void pressed.push(e);
  act(() =>
    root!.render(
      <Menu.Root open>
        <Menu.Portal>
          <Menu.Positioner>
            <Menu.Popup>
              <WakeList main={main} apps={apps} from={from} flip={flip} />
            </Menu.Popup>
          </Menu.Positioner>
        </Menu.Portal>
      </Menu.Root>,
    ),
  );
}
const rows = () => [...document.querySelectorAll<HTMLElement>("[role=menu] [role=menuitem]")];
const shown = () => rows().filter((r) => !r.closest("[inert]"));
const named = (name: string) => rows().find((r) => r.textContent === name)!;
const ticked = () => shown().filter((r) => r.hasAttribute("data-on")).map((r) => r.textContent);
async function press(el: HTMLElement) {
  await act(async () => el.click());
}

beforeAll(() => setLang("zh"));
afterEach(() => {
  act(() => root?.unmount());
  root = null;
  pressed = [];
  document.body.innerHTML = "";
});

describe("唤醒's list", () => {
  test("its rows: 被 @ 时, the people and agents, then each Bot and Link by its name; no line, no Satori", () => {
    draw(["ir_web/kumo"]);
    expect(shown().map((r) => r.textContent)).toEqual(["被 @ 时", "全体成员", "kumo", "otae", "@Suzu", "Koishi", "QQ", "otae"]);
    expect(document.querySelector("[role=separator]")).toBeNull();
    expect(document.body.textContent).not.toContain("Satori");
    expect(document.body.textContent).not.toContain("Ir-Web");
    expect(ticked()).toEqual(["被 @ 时", "kumo"]);
  });

  test("a press moves its tick alone: the same elements, in the same order", async () => {
    draw(["ir_web/kumo"]);
    const before = rows();
    await press(named("Koishi"));
    expect(pressed).toEqual(["koishi/*"]);
    draw(["ir_web/kumo", "koishi/*"]);
    const after = rows();
    expect(after.length).toBe(before.length);
    after.forEach((r, i) => expect(r).toBe(before[i]));
    expect(ticked()).toEqual(["被 @ 时", "kumo", "Koishi"]);
    // A Link's row: all who speak from it.
    await press(rows().filter((r) => r.textContent === "otae").at(-1)!);
    expect(pressed).toEqual(["koishi/*", "otae/*"]);
  });

  test("a Bot of several logins unfolds them in place, drawn (shut) from the first", async () => {
    draw([]);
    const menus = document.querySelectorAll("[role=menu]").length;
    const qq = named("QQ");
    const drawer = qq.nextElementSibling as HTMLElement;
    expect(drawer.hasAttribute("inert")).toBe(true);
    expect(drawer.textContent).toContain("BotABotB");
    const before = rows();
    await press(qq);
    expect(pressed).toEqual([]);
    expect(qq.getAttribute("aria-expanded")).toBe("true");
    expect(drawer.hasAttribute("data-open")).toBe(true);
    expect(drawer.hasAttribute("inert")).toBe(false);
    expect(document.querySelectorAll("[role=menu]").length).toBe(menus);
    rows().forEach((r, i) => expect(r).toBe(before[i]));
    await press(named("BotB"));
    expect(pressed).toEqual(["qq/b"]);
    draw(["qq/b"]);
    // Its row ticked as one of its logins is.
    expect(ticked()).toEqual(["被 @ 时", "QQ", "BotB"]);
  });
});
