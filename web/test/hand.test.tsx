import { QueryClientProvider } from "@tanstack/react-query";
import { Tooltip } from "@base-ui/react/tooltip";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, test, vi } from "vitest";
import { api, queryClient as qc } from "../src/api/client";
import { choicesQ } from "../src/chat/choices";
import { Hand, inviteOnly, membersOf, type Card } from "../src/chat/channel/hand";
import { dropPicks, takePicks, undeal } from "../src/chat/channel/picks";
import { namePoolQ } from "../src/namepoolopen";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

test("copies of a model keep independent names, effort and libraries as the lead agent changes", async () => {
  qc.clear();
  localStorage.clear();
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  const choices = { models: [{ value: "opus", name: "Opus", default: true, efforts: ["low", "high"] }], efforts: ["low", "high"] };
  qc.setQueryData(["me"], { id: "home/o1", node: "home", admin: true, bash: true, all: true });
  qc.setQueryData(["apps"], { apps: [], logins: [] });
  qc.setQueryData(["agents"], [{ agent: "claude", name: "Claude" }]);
  qc.setQueryData(choicesQ("claude", { channel: "c1" }).queryKey, choices);
  qc.setQueryData(["members", "c1"], { channel: "c1", me: "home/o1", members: [] });
  qc.setQueryData(["templates", 0, "", ""], [{ id: "t", name: "Review", persona: "Check" }]);
  qc.setQueryData(["appearances", 0, "", ""], [{ id: "a", name: "Cake" }]);
  qc.setQueryData(["modeluses", 0, ""], []);
  qc.setQueryData(namePoolQ().queryKey, { entries: [{ name: "Mina" }, { name: "Taro" }] });
  vi.spyOn(api, "agentChoices").mockResolvedValue(choices);
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      disconnect() {}
    },
  );
  const el = (selector: string, index = 0) => host.querySelectorAll<HTMLElement>(selector)[index]!;
  const slide = (selector: string, key: string) =>
    act(() => {
      el(selector + ' [role="slider"]').dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
    });
  const swipe = (target: HTMLElement, x: number, y: number) =>
    act(() => {
      for (const type of ["pointerdown", "pointermove", "pointerup"]) {
        const start = type === "pointerdown";
        target.dispatchEvent(new MouseEvent(type, { bubbles: true, button: 0, clientX: start ? 0 : x, clientY: start ? 0 : y }));
      }
    });
  try {
    await act(async () =>
      root.render(
        <QueryClientProvider client={qc}>
          <Tooltip.Provider>
            <Hand channel="c1" show />
          </Tooltip.Provider>
        </QueryClientProvider>,
      ),
    );
    slide("[data-model-source]", "End");
    act(() => el("[data-card-pick]").click());
    slide("[data-placed-card]", "Home");
    act(() => el("[data-agent-pick]").click());
    act(() => el('[data-card-option="t"]').click());
    act(() => el('[data-card-option="a"]').click());
    swipe(el("[data-card-pick]"), 0, -80);
    swipe(el("[data-agent-pick]"), 200, 0);
    act(() => el("[data-card-pick]").click());
    swipe(el("[data-agent-pick]", 2), 0, 80);
    const [first, second, ...rest] = membersOf("c1", actTake());
    function actTake() {
      let cards: ReturnType<typeof takePicks> = [];
      act(() => {
        cards = takePicks("c1");
      });
      return cards;
    }
    expect(rest).toEqual([]);
    expect(first).toMatchObject({ model: "opus", effort: "high", on: [{ message: { from: ["home/o1"] } }] });
    expect(first?.template).toBeUndefined();
    expect(first?.appearance).toBeUndefined();
    expect(second).toMatchObject({ model: "opus", effort: "low", template: "t", appearance: "a", on: [] });
    expect([first?.nick, second?.nick].sort()).toEqual(["Mina", "Taro"]);
  } finally {
    await act(async () => root.unmount());
    dropPicks("c1");
    undeal("c1");
    host.remove();
    qc.clear();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  }
});

test("the first successful invitation wakes on the creator's words after a refusal", async () => {
  const ch = "first-join";
  const empty = { channel: ch, me: "home/o1", joined: true, members: [], apps: [], logins: [] };
  qc.setQueryData(["members", ch], empty);
  const cards: Card[] = ["A", "B", "C"].map((nick) => ({ key: nick, name: "Opus", agent: "claude", levels: [], body: { agent: "claude", nick } }));
  const invite = vi
    .spyOn(api, "addMember")
    .mockRejectedValueOnce(new Error("A refused"))
    .mockResolvedValue({ ...empty, members: [{ member: "home/agent:b", session: "b" }] });
  try {
    await inviteOnly(ch, cards);
    expect(invite.mock.calls.map(([, m]) => [m.nick, m.on])).toEqual([
      ["A", [{ message: { from: ["home/o1"] } }]],
      ["B", [{ message: { from: ["home/o1"] } }]],
      ["C", []],
    ]);
  } finally {
    invite.mockRestore();
    qc.clear();
  }
});
