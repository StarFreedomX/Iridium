import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, test, vi } from "vitest";
import { api } from "../src/api/client";
import type { ChannelMembers } from "../src/api/types.gen";
import { ReplyActions, replyStatesOf } from "../src/chat/channel/actions";
import { msgOf } from "../src/chat/channel/lib";
import { upsert } from "../src/chat/channel/rows";
import type { Sent } from "../src/chats";
import { setCarried } from "../src/store";
import { t } from "../src/i18n";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

function mount(ui: React.ReactElement) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const host = document.createElement("div");
  document.body.appendChild(host);
  const root = createRoot(host);
  act(() => root.render(<QueryClientProvider client={qc}>{ui}</QueryClientProvider>));
  return {
    qc,
    host,
    unmount: () => {
      act(() => root.unmount());
      host.remove();
    },
  };
}

afterEach(() => {
  vi.restoreAllMocks();
  document.body.innerHTML = "";
});

describe("msgOf wait & buttons parsing", () => {
  test("parses _data.wait and _data.buttons and detects updates in upsert", () => {
    const base = msgOf({
      id: "7",
      content: "选一个方案",
      user: { id: "home/agent:s1", name: "Alpha", is_bot: true },
      _data: {
        kind: "reply",
        wait: { text: "确认方案", targets: [{ id: "home/kumo", name: "kumo", kind: "person" }] },
        buttons: [
          { type: "send", label: "方案 A", text: "按方案 A 执行" },
          { type: "secret", label: "填入 Token", name: "CF_TOKEN", note: "部署用" },
        ],
      },
    })!;
    expect(base.wait).toEqual({ text: "确认方案", targets: [{ id: "home/kumo", name: "kumo", kind: "person" }] });
    expect(base.buttons).toHaveLength(2);
    const same = upsert([base], [base]);
    expect(same).toEqual([base]);
    const changed = upsert([base], [{ ...base, wait: { text: "新状态", targets: [] } }]);
    expect(changed[0]!.wait?.text).toBe("新状态");
  });
});

describe("ReplyActions", () => {
  test("an answer offered is sent as pressed, once; who it waits on is named, and may be marked done", async () => {
    const sendSpy = vi.spyOn(api, "send").mockResolvedValue({ input: "in1", seq: 10 });
    vi.spyOn(api, "members").mockResolvedValue({ channel: "ch1", joined: true, apps: [], logins: [], me: "home/kumo", members: [{ member: "home/agent:s1", on: [{ message: { from: ["home/*"] } }] }] });
    vi.spyOn(api, "me").mockResolvedValue({ id: "home/kumo", name: "kumo", host: true } as never);
    setCarried("list", [
      { id: "ch1", channel: true, status: "idle", needs: "确认方案", needsFor: ["home/kumo"] },
    ]);

    const { host, unmount } = mount(
      <ReplyActions
        author="home/agent:s1"
        channel="ch1"
        active
        may
        agents={[]}
        wait={{ text: "确认方案", targets: [{ id: "home/kumo", name: "kumo", kind: "person" }] }}
        buttons={[
          { type: "send", label: "方案 A", text: "按方案 A 执行" },
          { type: "secret", label: "填入 Token", name: "CF_TOKEN", note: "Cloudflare" },
        ]}
      />,
    );

    expect(host.textContent).toContain("方案 A");
    expect(host.textContent).not.toContain("填入 Token");
    expect(host.querySelector('input[type="password"]')).toBeNull();
    expect(host.textContent).toContain("确认方案");
    // Waiting on the one looking: its name, as everyone sees it, not 你 (kumo #473).
    expect(host.textContent).toContain("kumo");
    expect(host.textContent).not.toContain("你");
    expect(host.querySelector(`button[aria-label="${t("menu.markDone")}"]`)).not.toBeNull();

    const sendBtn = Array.from(host.querySelectorAll<HTMLButtonElement>("button")).find((b) =>
      b.textContent?.includes("方案 A"),
    )!;
    await act(async () => {
      sendBtn.click();
    });
    expect(sendSpy).toHaveBeenCalledWith("ch1", "按方案 A 执行");
    expect(sendSpy).toHaveBeenCalledTimes(1);

    unmount();
  });

  test.each([
    { nick: "Alpha", from: "home/*", text: "Yes & go", mention: false },
    { nick: "Alpha", from: "home/other", text: "Yes & go", mention: true },
    { nick: "Alpha", from: "home/other", text: "@Alpha go", mention: false },
    { nick: undefined, from: "home/other", text: "Yes & go", mention: true },
  ])("send and edit address the linked author only when needed ($nick, $from, $text)", async ({ nick, from, text, mention }) => {
    const send = vi.spyOn(api, "send").mockResolvedValue({ input: "in1" });
    const onFill = vi.fn();
    const author = "peer/agent:s1";
    const { qc, host, unmount } = mount(
      <ReplyActions
        channel="ch3" author={author} active may agents={[]} onFill={onFill}
        buttons={[{ type: "send", label: "Go", text }]}
      />,
    );
    qc.setQueryData<ChannelMembers>(["members", "ch3"], {
      channel: "ch3", joined: true, apps: [], logins: [], me: "home/kumo",
      members: [
        { member: "home/agent:s1", name: "Codex", on: [{ message: { from: ["*"] } }] },
        { member: author, name: "Codex", nick, on: [{ message: { from: [from] } }] },
      ],
    });

    // Editing must reach the composer during the tap, with unescaped text.
    host.querySelector<HTMLButtonElement>("[data-reply-edit]")!.click();
    expect(onFill).toHaveBeenCalledExactlyOnceWith(mention ? '<at id="peer/agent:s1"/> Yes & go' : text);
    expect(send).not.toHaveBeenCalled();

    const button = Array.from(host.querySelectorAll("button")).find((b) => b.textContent === "Go")!;
    await act(async () => button.click());
    if (mention) expect(send.mock.calls[0]?.[5]).toBe('<at id="peer/agent:s1"/> Yes &amp; go');
    else expect(send).toHaveBeenCalledWith("ch3", text);
    unmount();
  });

  test("handed to agents: a line each, → face name, 未唤醒 where not woken; nothing for a person", () => {
    setCarried("list", [{ id: "ch2", channel: true, status: "idle" }]);
    const { host, unmount } = mount(
      <ReplyActions
        author="home/agent:s1"
        channel="ch2"
        active
        may
        agents={[]}
        wait={{
          text: "接手前端",
          targets: [
            { id: "home/agent:s2", name: "Beta", kind: "agent", color: "blue", woken: true },
            { id: "home/agent:s3", name: "Mai", kind: "agent", woken: false },
          ],
        }}
        buttons={[{ type: "send", label: "好", text: "好" }]}
      />,
    );
    const lines = [...host.querySelectorAll<HTMLElement>("[data-to-agent]")].map((x) => x.textContent!);
    expect(lines).toHaveLength(2);
    expect(lines[0]).toContain("Beta");
    expect(lines[0]).not.toContain(t("reply.notWoken"));
    expect(lines[1]).toContain("Mai");
    expect(lines[1]).toContain(t("reply.notWoken"));
    expect(host.textContent).not.toContain("接手前端");
    expect(host.querySelector("button")).toBeNull();
    unmount();
  });

  test("working: 后台进行中 while it is the latest word, nothing once it is not", () => {
    setCarried("list", [{ id: "ch3", channel: true, status: "idle" }]);
    const now = mount(<ReplyActions author="home/agent:s1" channel="ch3" active may agents={[]} wait={{ text: "", working: true }} />);
    expect(now.host.textContent).toBe(t("reply.working"));
    expect(now.host.querySelector("button")).toBeNull();
    now.unmount();
    const old = mount(<ReplyActions author="home/agent:s1" channel="ch3" active={false} may agents={[]} wait={{ text: "", working: true }} />);
    expect(old.host.textContent).toBe("");
    old.unmount();
  });

  test("an answer picked is said to be of that message, shown at once; edited first, it is a quote of it", async () => {
    const chosen = msgOf({
      id: "92",
      content: '<choice of="88"/>只做这次额度与记账索引修复',
      user: { id: "home/kumo", name: "kumo" },
      _data: { kind: "user", choice: 88 },
    })!;
    expect(chosen.choice).toBe(88);
    expect(chosen.quote).toBeUndefined();
    expect(chosen.text).toBe("只做这次额度与记账索引修复");

    const demoted = msgOf({
      id: "92",
      content: '<quote id="88"/>只做额度修复',
      user: { id: "home/kumo", name: "kumo" },
      _data: { kind: "user", quote: 88, edited: 1700000000000 },
    })!;
    const updated = upsert([chosen], [demoted]);
    expect(updated[0]!.choice).toBeUndefined();
    expect(updated[0]!.quote).toBe(88);
    expect(updated[0]!.edited).toBe(1700000000000);

    let resolveSend!: (v: { input: string; seq: number }) => void;
    const sendPromise = new Promise<{ input: string; seq: number }>((r) => {
      resolveSend = r;
    });
    const sendSpy = vi.spyOn(api, "send").mockReturnValue(sendPromise);
    const onSent = vi.fn<(s: Sent) => void>();
    const onSentDone = vi.fn<(s: Sent) => void>();
    const onQuote = vi.fn();
    const onFill = vi.fn();

    const { qc, host, unmount } = mount(
      <ReplyActions
        channel="ch-choice"
        author="home/agent:s1"
        seq={88}
        active
        may
        agents={[]}
        onFill={onFill}
        onQuote={onQuote}
        onSent={onSent}
        onSentDone={onSentDone}
        buttons={[{ type: "send", label: "只做这次额度与记账索引修复", text: "只做这次额度与记账索引修复" }]}
      />,
    );
    qc.setQueryData<ChannelMembers>(["members", "ch-choice"], {
      channel: "ch-choice",
      joined: true,
      apps: [],
      logins: [],
      me: "home/kumo",
      members: [{ member: "home/agent:s1", name: "Haruhiko", nick: "Haruhiko", on: [{ message: { from: ["*"] } }] }],
    });

    act(() => {
      host.querySelector<HTMLButtonElement>("[data-reply-edit]")!.click();
    });
    expect(onQuote).toHaveBeenCalledTimes(1);
    expect(onFill).toHaveBeenCalledWith("只做这次额度与记账索引修复");
    expect(sendSpy).not.toHaveBeenCalled();

    // Pressed: in the conversation before the server has answered.
    const btn = Array.from(host.querySelectorAll("button")).find((b) => b.textContent?.includes("只做这次额度与记账索引修复"))!;
    act(() => {
      btn.click();
    });
    expect(onSent).toHaveBeenCalledTimes(1);
    const optimistic = onSent.mock.calls[0]![0]!;
    expect(optimistic.choice).toBe(88);
    expect(optimistic.text).toBe("只做这次额度与记账索引修复");
    expect(onSentDone).not.toHaveBeenCalled();

    await act(async () => {
      resolveSend({ input: optimistic.input!, seq: 92 });
      await sendPromise;
    });
    expect(sendSpy).toHaveBeenCalledWith("ch-choice", "只做这次额度与记账索引修复", undefined, optimistic.input, undefined, undefined, undefined, 88);
    expect(onSentDone).toHaveBeenCalledTimes(1);
    expect(optimistic.seq).toBe(92);
    unmount();
  });

  test("per-target dimming: bystander messages keep pending buttons, working, and → Agent active until each target replies", () => {
    const askKumo = msgOf({
      id: "10",
      content: "请确认架构",
      user: { id: "home/agent:s1", name: "Mamimi", is_bot: true },
      _data: {
        kind: "reply",
        wait: {
          text: "拍板架构；确认环境",
          targets: [
            { id: "home/kumo", name: "kumo", kind: "person", text: "拍板架构" },
            { id: "home/seita", name: "seita", kind: "person", text: "确认环境" },
            { id: "home/otae", name: "otae", kind: "person", text: "核对文档" },
            { id: "home/fx", name: "fx", kind: "person", text: "核对节点" },
          ],
        },
        buttons: [{ type: "send", label: "同意执行", text: "同意执行" }],
      },
    })!;
    const bgAgent = msgOf({
      id: "11",
      content: "后台跑测试",
      user: { id: "home/agent:s9", name: "Runner", is_bot: true },
      _data: { kind: "reply", wait: { text: "", working: true } },
    })!;
    const handoffTwo = msgOf({
      id: "12",
      content: "两边核对",
      user: { id: "home/agent:s0", name: "Mr_Miyuki", is_bot: true },
      _data: {
        kind: "reply",
        wait: {
          text: "核对权限",
          targets: [
            { id: "home/agent:s2", name: "Mizuho", kind: "agent", color: "blue", woken: true, text: "核对权限" },
            { id: "home/agent:s3", name: "Ippei", kind: "agent", color: "red", woken: true, text: "核对卡片" },
          ],
        },
      },
    })!;
    const bystander = msgOf({
      id: "13",
      content: "我不急，慢慢修",
      user: { id: "home/ichiryu", name: "ICHIRYU" },
      _data: { kind: "user" },
    })!;
    const ippeiWork = msgOf({
      id: "14",
      content: '<iridium:work steps="4" running="true" tool="read"/>',
      user: { id: "home/agent:s3", name: "Ippei", is_bot: true },
      _data: { kind: "work", session: "s3" },
    })!;
    const mizuhoProgress = msgOf({
      id: "15",
      content: "我先跑测试",
      user: { id: "home/agent:s2", name: "Mizuho", is_bot: true },
      _data: { kind: "progress", session: "s2" },
    })!;
    // Author Mamimi (s1) woken by bystander and replies to them meanwhile: #10 for kumo must stay active!
    const mamimiSideReply = msgOf({
      id: "155",
      content: "好的 ICHIRYU，收到",
      user: { id: "home/agent:s1", name: "Mamimi", is_bot: true },
      _data: { kind: "reply", session: "s1" },
    })!;

    // 1) Bystander speaks + author s1 replies to bystander + target agents only have work/progress while busy: nothing dims yet.
    const st1 = replyStatesOf(
      [askKumo, bgAgent, handoffTwo, bystander, ippeiWork, mizuhoProgress, mamimiSideReply],
      [],
      undefined,
      undefined,
      new Set(["home/agent:s2", "home/agent:s3"]),
    );
    expect(st1.active.has(10)).toBe(true);
    expect(st1.active.has(11)).toBe(true);
    expect(st1.active.has(12)).toBe(true);
    expect(st1.answered.get(10)).toBeUndefined();
    expect(st1.answered.get(12)).toBeUndefined();

    // All 4 human targets render with distinct per-person summary rows (no 3-person slice); 完成 clears channel need without local button-disable divergence.
    const patchSpy = vi.spyOn(api, "patchChannel").mockResolvedValue({} as never);
    setCarried("list", [{ id: "ch-multi", channel: true, status: "idle", needs: "拍板架构；确认环境", needsFor: ["home/kumo", "home/seita"] }]);
    const rPeople = mount(
      <ReplyActions
        channel="ch-multi"
        author="home/agent:s1"
        seq={10}
        active={st1.active.has(10)}
        answered={st1.answered.get(10)}
        may
        agents={[]}
        wait={askKumo.wait}
        buttons={askKumo.buttons}
      />,
    );
    const waitRows1 = [...rPeople.host.querySelectorAll<HTMLElement>("[data-wait-footer]")];
    expect(waitRows1).toHaveLength(4);
    expect(waitRows1.map((r) => r.textContent)).toEqual([
      expect.stringContaining("拍板架构"),
      expect.stringContaining("确认环境"),
      expect.stringContaining("核对文档"),
      expect.stringContaining("核对节点"),
    ]);
    const actionBtn = Array.from(rPeople.host.querySelectorAll("button")).find((b) => b.textContent?.includes("同意执行"))!;
    expect(actionBtn.disabled).toBe(false);
    expect(rPeople.host.querySelectorAll("[data-need-done]")).toHaveLength(1);
    act(() => {
      rPeople.host.querySelector<HTMLButtonElement>("[data-need-done]")!.click();
    });
    expect(patchSpy).toHaveBeenCalledWith("ch-multi", { need: "" });
    expect(actionBtn.disabled).toBe(false);
    rPeople.unmount();

    // 2) Mizuho Stopped mid-turn after progress (busyAgents drops s2) & Ippei hits silent/error: each dims as its turn ends.
    const stMidStop = replyStatesOf(
      [handoffTwo, mizuhoProgress],
      [],
      undefined,
      undefined,
      new Set(["home/agent:s3"]),
    );
    expect(stMidStop.answered.get(12)?.has("a:home/agent:s2")).toBe(true);
    expect(stMidStop.answered.get(12)?.has("a:home/agent:s3")).toBe(false);

    const ippeiStoppedEvent = msgOf({
      id: "156",
      content: "@Ippei 已被 kumo 停止（#12）",
      _data: { kind: "event", event: { type: "silent", member: "home/agent:s3", nick: "Ippei", seq: 12, reason: "stopped" } },
    })!;
    const stSilentStop = replyStatesOf([handoffTwo, ippeiStoppedEvent]);
    expect(stSilentStop.answered.get(12)?.has("a:home/agent:s3")).toBe(true);

    const ippeiCrash = msgOf({
      id: "157",
      content: "process exited 1",
      user: { id: "home/agent:s3", name: "Ippei", is_bot: true },
      _data: { kind: "error", session: "s3" },
    })!;
    const stCrash = replyStatesOf([handoffTwo, ippeiCrash]);
    expect(stCrash.answered.get(12)?.has("a:home/agent:s3")).toBe(true);

    // 2) Mizuho posts final reply & kumo speaks: Mizuho and kumo dim individually; Ippei and remaining people stay active.
    const mizuhoReply = msgOf({
      id: "16",
      content: "权限改动已列完",
      user: { id: "home/agent:s2", name: "Mizuho", is_bot: true },
      _data: { kind: "reply", session: "s2" },
    })!;
    const miyukiFollowup = msgOf({
      id: "17",
      content: "我去核对 Mizuho 的分支",
      user: { id: "home/agent:s0", name: "Mr_Miyuki", is_bot: true },
      _data: { kind: "reply", session: "s0" },
    })!;
    const kumoReply = msgOf({
      id: "18",
      content: "架构没问题",
      user: { id: "home/kumo", name: "kumo" },
      _data: { kind: "user" },
    })!;

    const st2 = replyStatesOf([askKumo, bgAgent, handoffTwo, bystander, ippeiWork, mizuhoProgress, mizuhoReply, miyukiFollowup, kumoReply]);
    expect(st2.active.has(10)).toBe(true);
    expect(st2.active.has(12)).toBe(true);

    const rAgents = mount(
      <ReplyActions
        channel="ch-multi"
        author="home/agent:s0"
        seq={12}
        active={st2.active.has(12)}
        answered={st2.answered.get(12)}
        may
        agents={[]}
        wait={handoffTwo.wait}
      />,
    );
    const agentRows = [...rAgents.host.querySelectorAll<HTMLElement>("[data-to-agent]")];
    expect(agentRows).toHaveLength(2);
    expect(agentRows[0]!.hasAttribute("data-done")).toBe(true);
    expect(agentRows[1]!.hasAttribute("data-done")).toBe(false);
    rAgents.unmount();

    // 3) Someone clicks the quick-reply <choice> button on #10, and Ippei finishes its reply: both #10 and #12 settle.
    const choiceClick = msgOf({
      id: "19",
      content: '<choice of="10"/>同意执行',
      user: { id: "home/seita", name: "seita" },
      _data: { kind: "user", choice: 10 },
    })!;
    const ippeiReply = msgOf({
      id: "20",
      content: "卡片方案已列完",
      user: { id: "home/agent:s3", name: "Ippei", is_bot: true },
      _data: { kind: "reply", session: "s3" },
    })!;
    const st3 = replyStatesOf([askKumo, bgAgent, handoffTwo, bystander, mizuhoReply, kumoReply, choiceClick, ippeiReply]);
    expect(st3.active.has(10)).toBe(false);
    expect(st3.active.has(12)).toBe(false);
  });
});
