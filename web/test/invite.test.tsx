// Inviting an agent edits a draft until the user confirms it.
import { t } from "../src/i18n";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, queryClient } from "../src/api/client";
import type { Agent, AgentChoices, Role } from "../src/api/types.gen";
import { Dialog } from "@base-ui/react/dialog";
import { Menu } from "@base-ui/react/menu";
import { FileBrowserHandle } from "../src/filebrowser-trigger";
import type { BrowseAt } from "../src/places";
import { clearInviteDirs } from "../src/chat/channel/adding";
import { genericHeld } from "../src/chat/channel/generics";
import { AddAgents, AgentLocationRow, Kind, RoleConfirm, useAdd } from "../src/chat/channel/invite";
import { TopRight } from "../src/chat/channel/top";
import { useGuestFollow } from "../src/data";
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
  async function renderKind(agent: "claude" | "opencode" = "claude", choices: AgentChoices = { ...models, models: [...models.models, { value: "sonnet", name: "Sonnet", efforts: ["low", "high"] }] }) {
    queryClient.setQueryData(choicesQ(agent, { channel: "c1" }).queryKey, choices);
    vi.spyOn(api, "agentChoices").mockResolvedValue(choices);
    vi.spyOn(api, "members").mockResolvedValue({ channel: "c1", members: [] } as never);
    const sent = vi.spyOn(api, "addMember").mockResolvedValue({ channel: "c1", members: [] } as never);
    function Row() {
      const { add } = useAdd("c1");
      return <Kind id="c1" k={agent} i={0} off={false} busy={false} add={add} wake="self" setWake={() => {}} />;
    }
    await act(async () => root.render(
      <QueryClientProvider client={queryClient}>
        <Menu.Root open>
          <Menu.Portal>
            <Menu.Positioner>
              <Menu.Popup><Row /></Menu.Popup>
            </Menu.Positioner>
          </Menu.Portal>
        </Menu.Root>
      </QueryClientProvider>,
    ));
    const row = document.body.querySelector<HTMLElement>('[role="menuitem"]')!;
    await act(async () => row.click());
    return { sent, row };
  }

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
    const invite = [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((el) => el.textContent === t("channel.invite"))!;
    await act(async () => invite.click());
    expect(sent).toHaveBeenCalledWith("c1", expect.objectContaining({ agent: "opencode", model: "local/family/provider:high" }));
  });

  test("selecting a model and effort only submits the final draft on Invite", async () => {
    const { sent } = await renderKind();
    const item = [...document.body.querySelectorAll<HTMLElement>('[role="menuitemradio"]')].find((el) => el.textContent?.includes("Sonnet"))!;
    await act(async () => item.click());
    const slider = document.body.querySelector<HTMLElement>('input[type=range]')!;
    await act(async () => { slider.dispatchEvent(new KeyboardEvent("keydown", { key: "End", bubbles: true })); });
    expect(sent).not.toHaveBeenCalled();
    const invite = [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((el) => el.textContent === t("channel.invite"))!;
    await act(async () => invite.click());
    expect(sent).toHaveBeenCalledTimes(1);
    expect(sent).toHaveBeenCalledWith("c1", expect.objectContaining({ agent: "claude", model: "sonnet", effort: "high" }));
  });
});

// A generic role card put on a kind's row (Kind's GenericRow): sent as its role, with the kind,
// model and effort, as the empty channel's hand sends it; at another Iridium the same.
describe("a generic card put on a kind", () => {
  test("its body: agent, model, effort and role", async () => {
    vi.spyOn(api, "members").mockResolvedValue({ channel: "c1", members: [] } as never);
    const sent = vi.spyOn(api, "addMember").mockResolvedValue({ channel: "c1", members: [] } as never);
    let adds!: ReturnType<typeof useAdd>;
    function Probe() {
      adds = useAdd("c1", "all");
      return null;
    }
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Probe />
        </QueryClientProvider>,
      ),
    );
    await act(async () => void (await adds.add("claude", "default", "high", "", undefined, undefined, "", "Writer", undefined, "g1")));
    expect(sent.mock.calls[0]![1]).toMatchObject({ agent: "claude", model: "default", effort: "high", role: "g1" });
    expect(sent.mock.calls[0]![1]).not.toHaveProperty("nick");
    await act(async () => void (await adds.addFar("a1", "claude", "Writer", "default", "high", "", "", undefined, undefined, "g2")));
    expect(sent.mock.calls[1]![1]).toMatchObject({ node: "a1", agent: "claude", model: "default", effort: "high", role: "g2" });
  });
});

describe("AgentLocationRow and cwd override", () => {
  test("displays host:path, opens FileBrowser in pick mode, and forwards cwd on add", async () => {
    clearInviteDirs();
    queryClient.setQueryData(["me"], { id: "home/o1", name: "kumo", app: "home", node: "home", login: "o1", local: true, admin: true, bash: true, usedToday: 0 });
    queryClient.setQueryData(["apps"], { ownName: "Kumo-2", apps: [{ id: "h1", name: "Kumo-2", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
    setCarried("list", [{ id: "c1", title: "", cwd: "/home/iridium/kumo/Iridium", updatedAt: 1, agent: "claude", status: "idle", hosted: false, live: false, channel: true } as never]);
    vi.spyOn(api, "place").mockImplementation(async (_c, path) => `host@Kumo-2:${path}`);
    vi.spyOn(api, "members").mockResolvedValue({ channel: "c1", members: [] } as never);
    const sent = vi.spyOn(api, "addMember").mockResolvedValue({ channel: "c1", members: [] } as never);

    const handle = Dialog.createHandle<BrowseAt>();
    const opened: BrowseAt[] = [];
    vi.spyOn(handle, "openWithPayload").mockImplementation((payload) => {
      opened.push(payload);
    });

    let add!: ReturnType<typeof useAdd>["add"];
    function Harness() {
      add = useAdd("c1", "all").add;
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

    await act(async () => void (await add("claude", "default", "high", "", undefined, undefined, "", undefined, "host@Kumo-2:/srv/work")));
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
                  <DraftModels agent="agy" at={{}} model="" preferred={preferred} effort="" attach="" set={(d) => d.model !== undefined && picked.push(d.model)} />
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

describe("RoleConfirm model, effort and in-box card picker (#157, #170)", () => {
  test("lets existing roles override model & effort and pick a decor card via Recommended + Refresh + Folders", async () => {
    const claudeChoices: AgentChoices = {
      models: [
        { value: "opus", name: "Opus 5.5", default: true, efforts: ["low", "medium", "high"] },
        { value: "sonnet", name: "Sonnet 5", efforts: ["low", "medium", "high"] },
      ],
      efforts: ["low", "medium", "high"],
    };
    queryClient.setQueryData(choicesQ("claude", { channel: "c1" }).queryKey, claudeChoices);
    const role: Role = { id: "r1", name: "Supervisor", agent: "claude", model: "opus", effort: "high", persona: "Review carefully." };
    const decors: Role[] = [
      { id: "d1", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Haruka", color: "#e22b30", folder: "765PRO" },
      { id: "d2", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Chihaya", color: "#2743d2", folder: "765PRO" },
      { id: "d3", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Miki", color: "#b4e04b" },
    ];
    const added: { as: unknown; who?: string }[] = [];

    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Menu.Root open>
            <Menu.Portal>
              <Menu.Positioner>
                <Menu.Popup>
                  <RoleConfirm
                    role={role}
                    at={{ channel: "c1" }}
                    decors={decors}
                    held={(r) => r.id === "d1"}
                    off={false}
                    busy={false}
                    wake="at"
                    setWake={() => {}}
                    add={(as, who) => added.push({ as, who })}
                  />
                </Menu.Popup>
              </Menu.Positioner>
            </Menu.Portal>
          </Menu.Root>
        </QueryClientProvider>,
      ),
    );

    // 1. Model list is present and switching model updates draft without prematurely adding.
    const modelItems = [...document.body.querySelectorAll<HTMLElement>('[role="menuitemradio"]')];
    expect(modelItems.map((el) => el.textContent)).toEqual(expect.arrayContaining([expect.stringContaining("Opus 5.5"), expect.stringContaining("Sonnet 5")]));
    const sonnetItem = modelItems.find((el) => el.textContent?.includes("Sonnet 5"))!;
    await act(async () => sonnetItem.click());
    expect(added).toHaveLength(0);

    // 2. The card at the top opens the decor cards: some drawn at random, drawn again, or by folder.
    const trigger = document.body.querySelector<HTMLButtonElement>("[data-card-pick-trigger]")!;
    await act(async () => trigger.click());
    await act(async () => document.body.querySelector<HTMLButtonElement>("[data-card-pick-refresh]")!.click());

    // Drill into folder 765PRO and pick d2 (Chihaya) -> returns to confirm view with Chihaya applied.
    await act(async () => document.body.querySelector<HTMLButtonElement>('[data-card-pick-folder="765PRO"]')!.click());
    expect(document.body.querySelector<HTMLButtonElement>('[data-card-pick-item="d1"]')!.disabled).toBe(true); // held
    const d2Btn = document.body.querySelector<HTMLButtonElement>('[data-card-pick-item="d2"]')!;
    await act(async () => d2Btn.click());
    expect(document.body.querySelector("[data-card-pick-view]")).toBeNull();
    expect(document.body.querySelector("[data-card-pick-trigger]")!.textContent).toContain("Chihaya");

    // 3. Click Add -> submits role r1 with overridden model sonnet and decor d2.
    const addBtn = [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].at(-1)!;
    await act(async () => addBtn.click());
    expect(added).toHaveLength(1);
    expect(added[0]!.as).toMatchObject({ role: "r1", model: "sonnet", decor: "d2" });
    expect(added[0]!.who).toBe("Chihaya");
  });

  test("genericHeld never blocks cosmetic decor cards even when their name is active (#191, #197)", () => {
    const pool = { entries: [{ name: "Miki", builtin: false, active: true }], total: 1, active: 1, free: 0 };
    const decor: Role = { id: "d1", kind: "decor", name: "", agent: "" as Role["agent"], agentName: "Miki" };
    const generic: Role = { id: "g1", name: "Writer", agent: "" as Role["agent"], agentName: "Miki" };
    expect(genericHeld(decor, pool, new Set(["miki"]))).toBe(false);
    expect(genericHeld(generic, pool)).toBe(true);
  });

  test("DraftModels, RoleConfirm and AddAgents ask an agent for its models as they open with none known, and one that gives none not again at once", async () => {
    const probedAgy: AgentChoices = {
      models: [
        { value: "gemini-4-neon", name: "Gemini Neon", efforts: ["low", "high"] },
        { value: "gemini-4-hydrogen", name: "Gemini Hydrogen", default: true, efforts: ["low", "high"] },
      ],
      efforts: ["low", "high"],
    };
    const calls: string[] = [];
    vi.spyOn(api, "agentChoices").mockImplementation(async (agent, _at, probe) => {
      calls.push(`${agent}:${!!probe}`);
      if (agent !== "pi" && probe) return probedAgy;
      return { models: [], efforts: [] };
    });

    // 1. RoleConfirm opened when agy catalog is cold (models: []) auto-probes and mounts DraftModels.
    const agyRole: Role = { id: "r-agy", name: "Reviewer", agent: "agy", persona: "Check." };
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Menu.Root open>
            <Menu.Portal>
              <Menu.Positioner>
                <Menu.Popup>
                  <RoleConfirm role={agyRole} at={{ channel: "c1" }} off={false} busy={false} wake="at" setWake={() => {}} add={() => {}} />
                </Menu.Popup>
              </Menu.Positioner>
            </Menu.Portal>
          </Menu.Root>
        </QueryClientProvider>,
      ),
    );
    const items = () => [...document.body.querySelectorAll<HTMLElement>('[role="menuitemradio"]')].map((el) => el.textContent);
    await until(() => expect(items()).toEqual(expect.arrayContaining([expect.stringContaining("Gemini Hydrogen"), expect.stringContaining("Gemini Neon")])));

    // 2. One with no models to give (not installed) is asked as its picker is first opened, not
    // again as it is opened once more; the other kind there, asked for the first time, is.
    calls.length = 0;
    const pickers = (n: number, ...kinds: Agent[]) =>
      act(async () =>
        root.render(
          <QueryClientProvider client={queryClient}>
            <Menu.Root key={n} open>
              <Menu.Portal>
                <Menu.Positioner>
                  <Menu.Popup>
                    {kinds.map((k) => <DraftModels key={k} agent={k} at={{ channel: "c1" }} model="" effort="" attach="" set={() => {}} />)}
                  </Menu.Popup>
                </Menu.Positioner>
              </Menu.Portal>
            </Menu.Root>
          </QueryClientProvider>,
        ),
      );
    await pickers(1, "pi");
    await until(() => expect(calls).toContain("pi:true"));
    await pickers(2, "pi", "dsh");
    await until(() => expect(items()).toEqual(expect.arrayContaining([expect.stringContaining("Gemini Neon")])));
    expect(calls.filter((c) => c === "pi:true")).toHaveLength(1);

    // 3. AddAgents mounted directly (e.g. mobile Members -> + or reopened panel) auto-probes active tab.
    calls.length = 0;
    queryClient.clear();
    queryClient.setQueryData(["agents"], [{ agent: "agy", name: "Antigravity" }]);
    queryClient.setQueryData(["roles", 0], []);
    queryClient.setQueryData(["apps"], { apps: [{ id: "", name: "Local", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Menu.Root open>
            <Menu.Portal>
              <Menu.Positioner>
                <Menu.Popup>
                  <AddAgents id="c2" wake="self" setWake={() => {}} />
                </Menu.Popup>
              </Menu.Positioner>
            </Menu.Portal>
          </Menu.Root>
        </QueryClientProvider>,
      ),
    );
    await until(() => expect(calls).toContain("agy:true"));
  });

  test("AddAgents hides denied local harnesses and roles and opens directly on a usable linked node tab", async () => {
    const peerIntend = vi.fn();
    queryClient.setQueryData(
      ["agents"],
      [
        { agent: "claude", name: "Claude", denied: true },
        { agent: "agy", name: "Antigravity", denied: true },
      ],
    );
    queryClient.setQueryData(["roles", 0], [{ id: "r-local", name: "LocalClaude", agent: "claude", persona: "p" }]);
    queryClient.setQueryData(["apps"], { apps: [{ id: "", name: "Kumo-2", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Menu.Root open>
            <Menu.Portal>
              <Menu.Positioner>
                <Menu.Popup>
                  <AddAgents
                    id="c-guest"
                    wake="self"
                    setWake={() => {}}
                    tabs={[{ id: "starfx", face: <span>*</span>, name: "starfx", intend: peerIntend, body: <div data-peer-body="">StarFX Agents</div> }]}
                  />
                </Menu.Popup>
              </Menu.Positioner>
            </Menu.Portal>
          </Menu.Root>
        </QueryClientProvider>,
      ),
    );
    const chips = [...document.body.querySelectorAll<HTMLElement>('button[aria-pressed]')].map((b) => b.textContent);
    expect(chips).toEqual(["*starfx"]);
    expect(document.body.querySelector("[data-peer-body]")?.textContent).toBe("StarFX Agents");
    expect(document.body.textContent).not.toContain("LocalClaude");
    expect(peerIntend).toHaveBeenCalled();
  });

  test("TopRight hides + only after apps load when no agents are usable while keeping existing agent menus, and useGuestFollow refreshes agents on Harness change", async () => {
    vi.spyOn(api, "scripts").mockResolvedValue([]);
    vi.spyOn(api, "cuHosts").mockResolvedValue([]);
    queryClient.setQueryData(["webpages", "c-no-add"], []);
    queryClient.setQueryData(["me"], { id: "n1/u1", login: "u1", name: "Guest", app: "n1", node: "n1", public: true, usedToday: 0, admin: false, bash: false, guilds: [1], harness: [] });
    queryClient.setQueryData(["agents"], [{ agent: "claude", name: "Claude", denied: true, modes: ["manual", "auto"], defaultMode: "manual", modeSwitch: "now", contextBreakdown: false, quota: false, ultracode: false }]);
    queryClient.setQueryData(["members", "c-no-add"], {
      channel: "c-no-add",
      me: "n1/u1",
      joined: true,
      members: [{ member: "n1/agent:s1", session: "s1", agent: "claude", nick: "Helper", shown: "Helper", status: "idle" }],
      archived: [{ member: "n1/agent:s2", session: "s2", agent: "claude", nick: "OldHelper", status: "idle" }],
    });

    function Mount() {
      useGuestFollow();
      return <TopRight id="c-no-add" />;
    }

    // 1. Before apps finishes loading (apps === undefined), + is not hidden prematurely.
    vi.spyOn(api, "apps").mockImplementation(() => new Promise(() => {}));
    await act(async () =>
      root.render(
        <QueryClientProvider client={queryClient}>
          <Mount />
        </QueryClientProvider>,
      ),
    );
    expect(document.body.querySelector(`button[aria-label="${t("channel.invite")}"]`)).not.toBeNull();

    // 2. Once apps resolves with no shared peers, + disappears, while MemberList still keeps existing agent submenu and archive restore.
    await queryClient.cancelQueries({ queryKey: ["apps"] });
    await act(async () => {
      queryClient.setQueryData(["apps"], { apps: [{ id: "", name: "Kumo-2", host: true, online: true, usedToday: 0 }], logins: [], invites: [] });
    });
    await until(() => expect(document.body.querySelector(`button[aria-label="${t("channel.invite")}"]`)).toBeNull());
    const membersBtn = document.body.querySelector<HTMLButtonElement>(`button[aria-label="${t("channel.ready")}"]`)!;
    await act(async () => membersBtn.click());
    await until(() => expect(document.body.textContent).toContain("Helper"));
    expect(document.body.textContent).toContain(t("channel.archived"));
    const helperItem = [...document.body.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((el) => el.textContent?.includes("Helper"));
    expect(helperItem?.getAttribute("aria-haspopup")).toBe("menu");

    // 3. Widening me.harness alone (["claude"] -> ["claude", "agy"], bash unchanged) invalidates ["agents"].
    const agentsSpy = vi.spyOn(api, "agents").mockResolvedValue([
      { agent: "claude", name: "Claude", denied: false, modes: ["auto"], defaultMode: "auto", modeSwitch: "now", contextBreakdown: false, quota: false, ultracode: false },
      { agent: "agy", name: "Antigravity", denied: false, modes: ["auto"], defaultMode: "auto", modeSwitch: "now", contextBreakdown: false, quota: false, ultracode: false },
    ]);
    await act(async () => {
      queryClient.setQueryData(["me"], { id: "n1/u1", login: "u1", name: "Guest", app: "n1", node: "n1", public: true, usedToday: 0, admin: false, bash: true, guilds: [1], harness: ["claude"] });
    });
    await until(() => expect(agentsSpy).toHaveBeenCalledTimes(1));
    agentsSpy.mockClear();
    await act(async () => {
      queryClient.setQueryData(["me"], { id: "n1/u1", login: "u1", name: "Guest", app: "n1", node: "n1", public: true, usedToday: 0, admin: false, bash: true, guilds: [1], harness: ["claude", "agy"] });
    });
    await until(() => expect(agentsSpy).toHaveBeenCalledTimes(1));

    // 4. Changing a linked peer's linkGrant.harness in ["apps"] also invalidates ["agents"] and ["roles"].
    agentsSpy.mockClear();
    queryClient.setQueryData(["roles", "", ""], []);
    await act(async () => {
      queryClient.setQueryData(["apps"], {
        apps: [
          { id: "", name: "Kumo-2", host: true, online: true, usedToday: 0 },
          { id: "n2", name: "starfx", type: "iridium", far: true, online: true, usedToday: 0, linkGrant: { bash: false, harness: ["codex"] } },
        ],
        logins: [],
        invites: [],
      });
    });
    await until(() => {
      expect(agentsSpy).toHaveBeenCalledTimes(1);
      expect(queryClient.getQueryState(["roles", "", ""])?.isInvalidated).toBe(true);
    });
  });
});
