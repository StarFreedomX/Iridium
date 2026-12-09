// The kinds of agent in the + panel (invite.tsx): one whose models are known names the one a
// press uses and opens them; at another computer whose agent is still being asked for them
// (kumo, 2026-12-01: a Claude there had no model to pick), a press waits for them and opens them,
// never adding it as it is; one that cannot say them, its name alone, a press adds it.
import { Menu } from "@base-ui/react/menu";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { AgentChoices } from "../src/api/types.gen";
import { Kind, kindShape, useAdd } from "../src/chat/channel/invite";
import type { Machine } from "../src/machines";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const box = {
  id: "m1",
  name: "box",
  online: true,
  agents: [{ agent: "claude", version: "2" }],
  home: "/home/box",
  sep: "/",
} as unknown as Machine;
const models: AgentChoices = {
  models: [
    {
      value: "default",
      name: "Opus 5.5",
      resolved: "claude-opus-5-5",
      default: true,
      efforts: ["low", "high"],
    },
  ],
  efforts: ["low", "high"],
};
const tick = (ms = 0) => act(() => new Promise((r) => setTimeout(r, ms)));

let host: HTMLDivElement;
let root: Root;
beforeEach(() => {
  localStorage.clear();
  queryClient.clear();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
  vi.restoreAllMocks();
});

async function draw(add: () => void) {
  await act(async () =>
    root.render(
      <QueryClientProvider client={queryClient}>
        <Menu.Root open>
          <Menu.Portal>
            <Menu.Positioner>
              <Menu.Popup>
                <Kind id="c1" k="claude" m={box} i={0} off={false} busy={false} add={add as never} wake="at" setWake={() => {}} />
              </Menu.Popup>
            </Menu.Positioner>
          </Menu.Portal>
        </Menu.Root>
      </QueryClientProvider>,
    ),
  );
}
const row = () => [...document.querySelectorAll<HTMLElement>("[role=menuitem]")].find((e) => e.textContent?.startsWith("Claude"))!;

describe("a kind's row", () => {
  test("its shape: known models a menu, asked for a wait, none its name alone", () => {
    expect(kindShape(models, false)).toBe("models");
    expect(kindShape(models, true)).toBe("models");
    expect(kindShape(undefined, true)).toBe("asking");
    expect(kindShape({ models: [], efforts: [] }, true)).toBe("asking");
    expect(kindShape({ models: [], efforts: [] }, false)).toBe("plain");
    expect(kindShape(undefined, false)).toBe("plain");
  });

  test("models known: the one a press uses named, a menu of them", async () => {
    queryClient.setQueryData(["agent-choices", "claude", ""], models);
    vi.spyOn(api, "agentChoices").mockResolvedValue(models);
    await draw(vi.fn());
    expect(row().textContent).toBe("Claude · Opus 5.5");
    expect(row().getAttribute("aria-haspopup")).toBe("menu");
  });

  test("none: its name alone; a press adds it as it is", async () => {
    const asked = vi.spyOn(api, "agentChoices").mockResolvedValue({ models: [], efforts: [] });
    const add = vi.fn();
    await draw(add);
    await tick(10);
    expect(asked).toHaveBeenCalledWith("claude", {}, false);
    expect(row().textContent).toBe("Claude");
    expect(row().hasAttribute("aria-haspopup")).toBe(false);
    await act(async () => row().click());
    expect(add).toHaveBeenCalledTimes(1);
    expect(add.mock.calls[0]![5]).toBe(box);
  });

  test("still being asked for: a press adds nothing, and opens its models as they come", async () => {
    let answer!: (c: AgentChoices) => void;
    vi.spyOn(api, "agentChoices").mockReturnValue(new Promise((r) => (answer = r)));
    const add = vi.fn();
    await draw(add);
    expect(row().textContent).toBe("Claude");
    await act(async () => row().click());
    expect(add).not.toHaveBeenCalled();
    await act(async () => answer(models));
    await tick(10);
    expect(add).not.toHaveBeenCalled();
    expect(row().textContent).toBe("Claude · Opus 5.5");
    expect(row().getAttribute("aria-expanded")).toBe("true");
  });
});

// A channel whose folder is at another computer (a group there): one added from the + panel runs
// at Iridium's own computer, its scratch folder, the server's default for it. The body says
// nothing of where: the old "machine": "host" went with 0.3 (drop-old), and the server refuses a
// body with a field it does not know, so every agent added there failed (kumo, 2026-12-09).
describe("adding one to a channel at another computer", () => {
  test("its body only what the server knows: no machine", async () => {
    vi.spyOn(api, "members").mockResolvedValue({ channel: "c1", members: [] } as never);
    const sent = vi.spyOn(api, "addMember").mockResolvedValue({ channel: "c1", members: [] } as never);
    let add!: ReturnType<typeof useAdd>["add"];
    function Probe() {
      add = useAdd("c1", "all").add;
      return null;
    }
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Probe />
        </QueryClientProvider>,
      ),
    );
    await act(async () => void (await add("claude", "default", "high", "", undefined, box)));
    expect(sent).toHaveBeenCalledTimes(1);
    const [ch, body] = sent.mock.calls[0]!;
    expect(ch).toBe("c1");
    expect(body).not.toHaveProperty("machine");
    expect(body).toMatchObject({ agent: "claude", model: "default", effort: "high", greet: true });
  });
});
