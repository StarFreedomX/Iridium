// AgentCard: its thinking effort and Workflow set in place, and its record key saying the context used (kumo, 2026-12-21).
import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { api, queryClient, speakAs } from "../src/api/client";
import { InPopup } from "../src/api/query";
import type { Attached, Session, SessionState } from "../src/api/types.gen";
import { AgentCard } from "../src/chat/channel/members";
import { t } from "../src/i18n";
import { setOwnNode } from "../src/places";
import { setCarried } from "../src/store";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const owner = { id: "home/me", node: "home", name: "Me", login: "me", app: "home", bash: true, avatar: "/me.png" };
const guest = { id: "home/guest", node: "home", name: "Guest", login: "guest", app: "home", bash: false };

const BASE_SESSION: Session = { id: "s1", agent: "claude", cwd: "/w", status: "idle", hosted: true, live: true, updatedAt: 1 };
const WF_HTML = '<button id="wf" title="Workflow">Workflow</button><button id="wf-plan">Plan</button>';
const WF_ATTACHED: Attached[] = [
  {
    from: "ir",
    place: "effort",
    content: { zh: WF_HTML, en: WF_HTML },
  },
];
const LIVE: SessionState = {
  ...BASE_SESSION,
  model: "claude-opus-4",
  models: [{ value: "claude-opus-4", name: "Claude Opus", efforts: ["low", "medium", "high", "max"] }],
  efforts: ["low", "medium", "high", "max"],
  effort: "medium",
  attached: WF_ATTACHED,
  asks: [],
  tasks: [],
  queue: [],
  end: 0,
  proc: 1,
};
const AGENT = { session: "s1", member: "home/agent:s1", agent: "claude" as const, nick: "Nonoka", name: "Claude Opus", status: "idle" as const, on: [] };

const roots: ReturnType<typeof createRoot>[] = [];

async function draw(node: ReactNode, inPopup = true): Promise<HTMLDivElement> {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  const tree = inPopup ? <InPopup value={true}>{node}</InPopup> : node;
  await act(async () =>
    root.render(
      <QueryClientProvider client={queryClient}>
        <Tooltip.Provider>{tree}</Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  return host;
}

const effortSlider = (host: HTMLElement) => host.querySelector<HTMLInputElement>('input[type="range"]');
const workflowKey = (host: HTMLElement) => host.querySelector<HTMLButtonElement>('button[aria-label^="Workflow"]');

beforeEach(() => {
  queryClient.clear();
  speakAs("home", "me");
  setOwnNode("Home");
  queryClient.setQueryData(["me"], owner);
  queryClient.setQueryData(["members", "c1"], { channel: "c1", joined: true, me: "home/me", members: [] });
  vi.spyOn(api, "memberCard").mockResolvedValue({ id: "home/agent:s1", kind: "agent", name: "Claude Opus", agentName: "Nonoka", agent: "claude" } as never);
  vi.spyOn(api, "agentChoices").mockResolvedValue({ models: [], efforts: [] } as never);
  setCarried("list", [BASE_SESSION]);
  setCarried("session:s1", LIVE);
  setCarried("context:s1", undefined);
});

afterEach(() => {
  for (const r of roots.splice(0)) act(() => r.unmount());
  vi.restoreAllMocks();
  setCarried("list", undefined);
  setCarried("session:s1", undefined);
  setCarried("context:s1", undefined);
  queryClient.clear();
  speakAs("", "");
  document.body.innerHTML = "";
});

describe("AgentCard's effort, Workflow and record", () => {
  test("the effort and Workflow are set from the card, which stays open", async () => {
    const setEffort = vi.spyOn(api, "effort").mockResolvedValue({ ok: true } as never);
    const pressBtn = vi.spyOn(api, "button").mockResolvedValue({ ok: true } as never);
    const done = vi.fn();

    const host = await draw(<AgentCard channel="c1" a={AGENT} may call={vi.fn()} record={vi.fn()} done={done} />);

    // Slider starts at medium (index 1) and responds to keyboard ArrowRight -> high.
    const thumb = effortSlider(host);
    expect(thumb).toBeTruthy();
    expect(thumb!.value).toBe("1");

    await act(async () => {
      thumb!.focus();
      thumb!.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }));
    });
    expect(setEffort).toHaveBeenCalledWith("s1", "high");
    expect(done).not.toHaveBeenCalled();

    // Workflow toggle cycles in place without closing the card and displays the active tag.
    const wfBtn = workflowKey(host);
    expect(wfBtn).toBeTruthy();
    expect(wfBtn!.getAttribute("aria-pressed")).toBe("false");
    await act(async () => wfBtn!.click());
    expect(pressBtn).toHaveBeenCalledWith("att:s1:ir:wf-plan", undefined);
    expect(wfBtn!.getAttribute("aria-pressed")).toBe("true");
    expect(host.textContent).toContain("Workflow · Plan");
    expect(done).not.toHaveBeenCalled();
  });

  test("a model with no effort levels: Workflow alone", async () => {
    setCarried("session:s1", {
      ...LIVE,
      models: [{ value: "claude-opus-4", name: "Claude Opus", noEffort: true }],
      efforts: [],
    });
    const host = await draw(<AgentCard channel="c1" a={AGENT} may done={vi.fn()} />);
    expect(effortSlider(host)).toBeNull();
    expect(workflowKey(host)).toBeTruthy();
  });

  test("neither is there where the model has none, for one not in the channel, and for guests", async () => {
    // No effort levels and no Workflow key.
    setCarried("session:s1", {
      ...LIVE,
      models: [{ value: "claude-opus-4", name: "Claude Opus", noEffort: true }],
      efforts: [],
      attached: [],
    });
    const empty = await draw(<AgentCard channel="c1" a={AGENT} may done={vi.fn()} />);
    expect([effortSlider(empty), workflowKey(empty)]).toEqual([null, null]);

    // Restore effort + Workflow, but check may=false and guest.
    setCarried("session:s1", LIVE);
    const nonMember = await draw(<AgentCard channel="c1" a={AGENT} may={false} done={vi.fn()} />);
    expect([effortSlider(nonMember), workflowKey(nonMember)]).toEqual([null, null]);

    queryClient.setQueryData(["me"], guest);
    const guestHost = await draw(<AgentCard channel="c1" a={AGENT} may done={vi.fn()} />);
    expect([effortSlider(guestHost), workflowKey(guestHost)]).toEqual([null, null]);
  });

  test("the record key says the context used once it is known, opens the record and shuts the card", async () => {
    const record = vi.fn();
    const done = vi.fn();
    const key = (host: HTMLElement, label: string) => host.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`);

    // Before usage arrives.
    const empty = await draw(<AgentCard channel="c1" a={AGENT} may call={vi.fn()} record={record} done={done} />);
    expect(key(empty, t("channel.session"))).toBeTruthy();

    setCarried("context:s1", { used: 68_400, max: 200_000, categories: [] });
    const known = await draw(<AgentCard channel="c1" a={AGENT} may call={vi.fn()} record={record} done={done} />);
    await act(async () => key(known, `${t("channel.session")} · 68.4k/200k`)!.click());
    expect(record).toHaveBeenCalledWith("s1", "Nonoka");
    expect(done).toHaveBeenCalled();
  });
});
