// @mio typed with an input method (kumo, 2026-12-08: pinyin, its bar "1 Mio 2 米…", Enter to
// commit the letters): the letters it composes make a name the box marks (@mio), and its edits of
// them (a candidate over them, a commit that takes them out and puts them back, a Backspace) were
// a name touched, taken whole: the box was given other words mid-composing, the composing lost
// with them (the @ gone, or all of it), and in Chrome the box thought it was still composing, its
// next Enter a new line. Chrome's order and WebKit's (its composing ended before the commit's
// input and keydown, neither said to be composing) are played here; the Enter that commits never
// sends nor picks a row, the next one picks Mio, the one after sends.
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, queryClient, speakAs } from "../src/api/client";
import type { SessionState } from "../src/api/types.gen";
import type { Sent } from "../src/chats";
import { edited } from "../src/chat/boxed";
import type { AgentRow } from "../src/chat/channel/lib";
import { Composer } from "../src/chat/composer";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const S = { id: "c1", agent: "claude", cwd: "/w", status: "idle", hosted: true, live: true, updatedAt: 1, title: "c", workspace: 1, channel: true, messages: [] } as unknown as SessionState;
const row = (nick: string, session: string): AgentRow => ({ session, member: `agent:${session}`, agent: "claude", nick, call: nick, name: "Claude", status: "idle", on: [] });
const NICKS = [row("Ann", "s1"), row("Mio", "s2")];

beforeEach(() => {
  speakAs("ir_web", "k1");
  vi.spyOn(api, "workspaces").mockResolvedValue([]);
  vi.spyOn(api, "favorites").mockResolvedValue({ channels: [] });
  vi.spyOn(api, "settings").mockResolvedValue({} as never);
  vi.spyOn(globalThis, "fetch").mockImplementation(async () => new Response("{}", { status: 404 }));
  queryClient.setQueryData(["me"], { id: "me", app: "ir_web", login: "me", local: true });
  setCarried("list", []);
  localStorage.clear();
});
afterEach(() => {
  vi.restoreAllMocks();
  queryClient.clear();
  document.body.innerHTML = "";
});

async function composer() {
  const sent: string[] = [];
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  await act(async () =>
    root.render(
      <QueryClientProvider client={queryClient}>
        <Tooltip.Provider>
          <Composer s={S} nicks={NICKS} turn={false} onSent={(x: Sent) => void sent.push(x.text)} onSentDone={() => {}} cycleMode={() => {}} openModel={() => {}} openMode={() => {}} openUsage={() => {}} openContext={() => false} />
        </Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  const box = host.querySelector("textarea")!;
  box.focus();
  const setValue = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!;
  const fire = (e: Event) => act(async () => void box.dispatchEvent(e));
  /** The box's value as the browser makes it, and the input that says so. */
  const input = async (v: string, init: InputEventInit = {}) => {
    setValue.call(box, v);
    box.setSelectionRange(v.length, v.length);
    await fire(new InputEvent("input", { bubbles: true, ...init }));
  };
  const press = (type: "keydown" | "keyup", key: string, keyCode: number, isComposing = false) => new KeyboardEvent(type, { bubbles: true, cancelable: true, key, keyCode, isComposing });
  const key = (type: "keydown" | "keyup", key: string, keyCode: number, isComposing = false) => fire(press(type, key, keyCode, isComposing));
  const comp = (type: "compositionstart" | "compositionend") => fire(new Event(type, { bubbles: true }));
  /** A plain Enter: down (the box's default, a new line, unless it was taken), up. */
  const enter = async () => {
    const down = new KeyboardEvent("keydown", { bubbles: true, cancelable: true, key: "Enter", keyCode: 13 });
    await fire(down);
    if (!down.defaultPrevented) await input(box.value + "\n", { inputType: "insertLineBreak" });
    await key("keyup", "Enter", 13);
  };
  /** @ typed, then mio composed (each letter a key the input method takes). */
  const composeMio = async (webkit: boolean) => {
    await key("keydown", "@", 50);
    await input("@", { inputType: "insertText", data: "@" });
    await key("keyup", "@", 50);
    for (const [i, t] of ["m", "mi", "mio"].entries()) {
      await key("keydown", webkit ? t.at(-1)! : "Process", 229, i > 0);
      if (i === 0) await comp("compositionstart");
      await input("@" + t, { isComposing: true, inputType: "insertCompositionText", data: t });
      await key("keyup", t.at(-1)!, t.at(-1)!.toUpperCase().charCodeAt(0), true);
    }
  };
  const options = () => [...host.querySelectorAll('[role="option"]:not([inert] *)')].map((o) => o.textContent);
  return { box, sent, input, key, press, fire, comp, enter, composeMio, options, unmount: () => act(async () => root.unmount()) };
}

describe("an input method's letters making @mio", () => {
  test("edited: letters it composes are changed as it changes them, never a name taken whole", () => {
    const names = ["Mio"];
    // A candidate over the letters: the @ stays (it went with the name before).
    expect(edited("@mio", "@Mio", 4, names, true)).toEqual({ words: "@Mio", caret: 4 });
    expect(edited("@mio", "@Mio", 4, names)).toEqual({ words: "Mio", caret: 3 });
    // Its letters taken out to be put back, a Backspace in them.
    expect(edited("@mio", "@", 1, names, true)).toEqual({ words: "@", caret: 1 });
    expect(edited("@mio", "@mi", 3, names, true)).toEqual({ words: "@mi", caret: 3 });
    expect(edited("hi @mio x", "hi @mo x", 6, names, true)).toEqual({ words: "hi @mo x", caret: 6 });
    // A link is still one piece; an agent called by its id too.
    const ids = [{ id: "agent:s2", shown: "Mio" }];
    expect(edited('<at id="agent:s2"/> x', "@Mi x", 3, ids, true)).toEqual({ words: " x", caret: 0 });
  });

  for (const [engine, webkit] of [
    ["Chrome", false],
    ["WebKit", true],
  ] as const) {
    for (const [what, commit] of [
      ["Enter commits its letters", "mio"],
      ["a candidate over them (Mio)", "Mio"],
    ] as const) {
      test(`${engine}: ${what}: the letters kept, that Enter neither sends nor picks; the next picks, the one after sends`, async () => {
        const c = await composer();
        await c.composeMio(webkit);
        expect(c.box.value).toBe("@mio");
        if (webkit) {
          // Its composing ended first; then the commit's input and the Enter's keydown (stamped
          // as the key was pressed, before them), neither said to be composing (229, or Enter
          // itself in some).
          const down = c.press("keydown", "Enter", commit === "mio" ? 13 : 229);
          await c.comp("compositionend");
          await c.input("@" + commit, { inputType: "insertFromComposition", data: commit });
          await c.fire(down);
        } else {
          await c.key("keydown", "Process", 229, true);
          await c.input("@" + commit, { isComposing: true, inputType: "insertCompositionText", data: commit });
          await c.comp("compositionend");
        }
        await c.key("keyup", "Enter", 13);
        expect(c.box.value).toBe("@" + commit);
        expect(c.sent).toEqual([]);
        expect(c.options()).toEqual([expect.stringContaining("Mio")]);
        await c.enter();
        expect(c.box.value).toBe("@Mio ");
        expect(c.sent).toEqual([]);
        await c.enter();
        expect(c.sent).toEqual(["@Mio"]);
        await c.unmount();
      });
    }

    test(`${engine}: a Backspace in the letters, then Enter: @mi kept, the box not left composing`, async () => {
      const c = await composer();
      await c.composeMio(webkit);
      await c.key("keydown", "Backspace", 229, true);
      await c.input("@mi", { isComposing: true, inputType: "insertCompositionText", data: "mi" });
      await c.key("keyup", "Backspace", 8, true);
      expect(c.box.value).toBe("@mi");
      if (webkit) {
        const down = c.press("keydown", "Enter", 229);
        await c.comp("compositionend");
        await c.fire(down);
      } else {
        await c.key("keydown", "Process", 229, true);
        await c.comp("compositionend");
      }
      await c.key("keyup", "Enter", 13);
      expect(c.box.value).toBe("@mi");
      await c.enter();
      expect(c.box.value).toBe("@Mio ");
      await c.unmount();
    });
  }

  test("a commit that takes its letters out and puts them back (deleteCompositionText, insertFromComposition) keeps @mio", async () => {
    const c = await composer();
    await c.composeMio(true);
    const down = c.press("keydown", "Enter", 13);
    await c.input("@", { isComposing: true, inputType: "deleteCompositionText" });
    await c.comp("compositionend");
    await c.input("@mio", { inputType: "insertText", data: "mio" });
    await c.fire(down);
    await c.key("keyup", "Enter", 13);
    expect(c.box.value).toBe("@mio");
    expect(c.sent).toEqual([]);
    await c.enter();
    expect(c.box.value).toBe("@Mio ");
    await c.unmount();
  });

  test("a composing gone with no compositionend (its letters' box set under it): the next Enter is an Enter", async () => {
    const c = await composer();
    await c.composeMio(false);
    await c.enter();
    expect(c.box.value).toBe("@Mio ");
    await c.unmount();
  });

  test("an Enter long after the composing ended (a candidate pressed with the pointer) is an Enter", async () => {
    const c = await composer();
    await c.composeMio(false);
    await c.comp("compositionend");
    await new Promise((r) => setTimeout(r, 150));
    await c.enter();
    expect(c.box.value).toBe("@Mio ");
    await c.unmount();
  });
});
