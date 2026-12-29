// Inviting an agent edits a draft until the user confirms it.
import { t } from "../src/i18n";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { AgentChoices } from "../src/api/types.gen";
import { Dialog } from "@base-ui/react/dialog";
import { Tooltip } from "@base-ui/react/tooltip";
import { appsAt } from "../src/data";
import { Menu } from "@base-ui/react/menu";
import { FileBrowserHandle } from "../src/filebrowser-trigger";
import type { BrowseAt } from "../src/places";
import { clearInviteDirs } from "../src/chat/channel/adding";
import { AgentLocationRow, Kind, useAdd } from "../src/chat/channel/invite";
import { DraftModels } from "../src/chat/channel/pick";
import { choicesQ, notePickedModel, rememberedModel } from "../src/chat/choices";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

/** Waits for what f says, the page's own timers and promises let through meanwhile. */
const until = (f: () => void) =>
  vi.waitFor(async () => {
    await act(async () => new Promise((r) => setTimeout(r)));
    f();
  }, 10_000);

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

let host: HTMLDivElement;
let root: Root;
beforeEach(() => {
  localStorage.clear();
  queryClient.clear();
  queryClient.setQueryData(["me"], { admin: true, bash: true, local: true });
  queryClient.setQueryData(["templates", 0, "", ""], [{ id: "review", name: "Review", persona: "test" }]);
  queryClient.setQueryData(["appearances", 0, "", ""], [{ id: "face", name: "Cake" }]);
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
});
afterEach(async () => {
  await act(async () => root.unmount());
  host.remove();
  vi.restoreAllMocks();
});

describe("a kind's row", () => {
  async function renderKind(
    agent: "claude" | "opencode" = "claude",
    choices: AgentChoices = { ...models, models: [...models.models, { value: "sonnet", name: "Sonnet", efforts: ["low", "high"] }] },
    channel = "c1",
  ) {
    queryClient.setQueryData(choicesQ(agent, { channel }).queryKey, choices);
    vi.spyOn(api, "agentChoices").mockResolvedValue(choices);
    vi.spyOn(api, "members").mockResolvedValue({ channel, members: [] } as never);
    const sent = vi.spyOn(api, "addMember").mockResolvedValue({ channel, members: [] } as never);
    function Row() {
      const { put } = useAdd(channel);
      return <Kind id={channel} k={agent} i={0} off={false} busy={false} put={put} wake="self" setWake={() => {}} />;
    }
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Tooltip.Provider>
            <Menu.Root open>
              <Menu.Portal>
                <Menu.Positioner>
                  <Menu.Popup>
                    <Row />
                  </Menu.Popup>
                </Menu.Positioner>
              </Menu.Portal>
            </Menu.Root>
          </Tooltip.Provider>
        </QueryClientProvider>,
      ),
    );
    const row = document.body.querySelector<HTMLElement>('[role="menuitem"]')!;
    await act(async () => row.click());
    return { sent, row };
  }

  test("a shared channel can combine a local template with a picture reached through its host", async () => {
    const channel = "remote/c1";
    queryClient.setQueryData(["me"], { node: "home", guilds: [1], bash: false });
    queryClient.setQueryData(["apps"], { ownName: "Home", apps: [{ id: "remote", name: "Room", type: "iridium", online: true }], logins: [] });
    queryClient.setQueryData(appsAt(channel).queryKey, { apps: [{ id: "peer", name: "Library", online: true, type: "iridium", far: true }], logins: [] });
    queryClient.setQueryData(["templates", 0, "", channel], [{ id: "review", name: "Remote review", persona: "Remote" }]);
    queryClient.setQueryData(["appearances", 0, "", channel], []);
    queryClient.setQueryData(["templates", 0, "peer", channel], []);
    queryClient.setQueryData(["appearances", 0, "peer", channel], [{ id: "face", name: "Remote cake" }]);
    const { sent } = await renderKind("claude", models, channel);
    const press = (label: string) =>
      act(async () => [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((x) => x.textContent === label)!.click());
    await press(t("cards.next"));
    const pick = (id: string, node: string) =>
      act(async () => document.querySelector<HTMLButtonElement>(`[data-card-option="${id}"][data-source="${node}"]`)!.click());
    await pick("review", "remote");
    await pick("review", "");
    await pick("face", "remote/peer");
    await press(t("channel.invite"));
    expect(sent).toHaveBeenCalledWith(channel, expect.objectContaining({ template: "review", appearance: "face", appearanceNode: "remote/peer" }));
    expect(sent.mock.calls[0]![1].templateNode).toBeUndefined();
  });

  test("opening the harness by name never invites the default model, even on a second click", async () => {
    const { sent, row } = await renderKind();
    expect(row.textContent).toBe("Claude");
    await act(async () => row.click());
    expect(document.body.querySelector('[role="menuitemradio"][aria-checked="true"]')?.textContent).toContain("Opus");
    expect(sent).not.toHaveBeenCalled();
  });

  test("inviting OpenCode keeps the provider prefix of the chosen model", async () => {
    const { sent, row } = await renderKind("opencode", {
      models: [
        { value: "opencode/big-pickle", name: "Big Pickle", default: true, noEffort: true },
        { value: "local/family/provider:high", name: "DeepSeek Flash", noEffort: true },
      ],
      efforts: [],
    });
    expect(row.textContent).toBe("OpenCode");
    const item = [...document.body.querySelectorAll<HTMLElement>('[role="menuitemradio"]')].find((el) => el.textContent?.includes("DeepSeek Flash"))!;
    await act(async () => item.click());
    const next = [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((el) => el.textContent === t("cards.next"))!;
    await act(async () => next.click());
    expect(sent).not.toHaveBeenCalled();
    const invite = [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((el) => el.textContent === t("channel.invite"))!;
    await act(async () => invite.click());
    expect(sent).toHaveBeenCalledWith("c1", expect.objectContaining({ agent: "opencode", model: "local/family/provider:high" }));
  });

  test("selecting a model and effort only submits the final draft on Invite", async () => {
    const { sent } = await renderKind();
    const item = [...document.body.querySelectorAll<HTMLElement>('[role="menuitemradio"]')].find((el) => el.textContent?.includes("Sonnet"))!;
    await act(async () => item.click());
    const slider = document.body.querySelector<HTMLElement>("input[type=range]")!;
    await act(async () => {
      slider.dispatchEvent(new KeyboardEvent("keydown", { key: "End", bubbles: true }));
    });
    expect(sent).not.toHaveBeenCalled();
    const next = [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((el) => el.textContent === t("cards.next"))!;
    await act(async () => next.click());
    expect(sent).not.toHaveBeenCalled();
    await until(() => expect(document.querySelector('[data-card-option="review"]')).not.toBeNull());
    await act(async () => document.querySelector<HTMLButtonElement>('[data-card-option="review"]')!.click());
    await act(async () => document.querySelector<HTMLButtonElement>('[data-card-option="face"]')!.click());
    const invite = [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((el) => el.textContent === t("channel.invite"))!;
    await act(async () => invite.click());
    expect(sent).toHaveBeenCalledTimes(1);
    expect(sent).toHaveBeenCalledWith(
      "c1",
      expect.objectContaining({ agent: "claude", model: "sonnet", effort: "high", template: "review", appearance: "face" }),
    );
  });
});

describe("AgentLocationRow and cwd override", () => {
  test("displays host:path, opens FileBrowser in pick mode, and forwards cwd on add", async () => {
    clearInviteDirs();
    queryClient.setQueryData(["me"], {
      id: "home/o1",
      name: "kumo",
      app: "home",
      node: "home",
      login: "o1",
      local: true,
      admin: true,
      bash: true,
      usedToday: 0,
    });
    queryClient.setQueryData(["apps"], {
      ownName: "Kumo-2",
      apps: [{ id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 }],
      logins: [],
      invites: [],
    });
    setCarried("list", [
      {
        id: "c1",
        title: "",
        cwd: "/home/iridium/kumo/Iridium",
        updatedAt: 1,
        agent: "claude",
        status: "idle",
        hosted: false,
        live: false,
        channel: true,
      } as never,
    ]);
    vi.spyOn(api, "place").mockImplementation(async (_c, path) => `host@Kumo-2:${path}`);
    vi.spyOn(api, "members").mockResolvedValue({ channel: "c1", members: [] } as never);
    const sent = vi.spyOn(api, "addMember").mockResolvedValue({ channel: "c1", members: [] } as never);

    const handle = Dialog.createHandle<BrowseAt>();
    const opened: BrowseAt[] = [];
    vi.spyOn(handle, "openWithPayload").mockImplementation((payload) => {
      opened.push(payload);
    });

    let add!: ReturnType<typeof useAdd>["put"];
    function Harness() {
      add = useAdd("c1", "all").put;
      return (
        <FileBrowserHandle.Provider value={handle}>
          <AgentLocationRow channel="c1" />
        </FileBrowserHandle.Provider>
      );
    }
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Harness />
        </QueryClientProvider>,
      ),
    );
    const btn = host.querySelector<HTMLButtonElement>("[data-invite-dir]")!;
    expect(btn).not.toBeNull();
    expect(btn.textContent).toContain("Kumo-2:~/kumo/Iridium");

    act(() => btn.click());
    expect(opened).toHaveLength(1);
    expect(opened[0]!.machine).toBe("");
    expect(opened[0]!.path).toBe("/home/iridium/kumo/Iridium");
    expect(opened[0]!.pick?.lockMachine).toBe(true);

    await act(async () => {
      await opened[0]!.pick!.onPick({ machine: "", path: "/srv/work" });
    });
    expect(host.querySelector("[data-invite-dir]")!.textContent).toContain("Kumo-2:/srv/work");

    await act(async () => void (await add("Claude", "claude", { agent: "claude", effort: "high", cwd: "host@Kumo-2:/srv/work" })));
    expect(sent).toHaveBeenCalledTimes(1);
    expect(sent.mock.calls[0]![1]).toMatchObject({ agent: "claude", cwd: "host@Kumo-2:/srv/work" });
    clearInviteDirs();
  });
});

describe("DraftModels preferred remembered model", () => {
  test("places remembered model first and ticks it over catalog default", async () => {
    const agy: AgentChoices = {
      models: [
        { value: "gemini-4-neon", name: "Gemini 4 Neon", efforts: ["low", "medium", "high"] },
        { value: "gemini-4-hydrogen", name: "Gemini 4 Hydrogen", default: true, efforts: ["low", "medium", "high"] },
      ],
      efforts: ["low", "medium", "high"],
    };
    queryClient.setQueryData(["agent-choices", "agy", ""], agy);
    notePickedModel("agy", {}, "gemini-4-neon", agy);
    const preferred = rememberedModel("agy", {});
    const picked: string[] = [];
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Menu.Root open>
            <Menu.Portal>
              <Menu.Positioner>
                <Menu.Popup>
                  <DraftModels
                    agent="agy"
                    at={{}}
                    model=""
                    preferred={preferred}
                    effort=""
                    attach=""
                    set={(d) => d.model !== undefined && picked.push(d.model)}
                  />
                </Menu.Popup>
              </Menu.Positioner>
            </Menu.Portal>
          </Menu.Root>
        </QueryClientProvider>,
      ),
    );
    const items = [...document.body.querySelectorAll<HTMLElement>('[role="menuitemradio"]')];
    expect(items[0]?.textContent).toContain("Gemini 4 Neon");
    expect(items[0]?.getAttribute("aria-checked")).toBe("true");
    expect(items[1]?.textContent).toContain("Gemini 4 Hydrogen");
    expect(items[1]?.getAttribute("aria-checked")).toBe("false");
    await act(async () => items[1]!.click());
    expect(picked).toEqual(["gemini-4-hydrogen"]);
  });
});
