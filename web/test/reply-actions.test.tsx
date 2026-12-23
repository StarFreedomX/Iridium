import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, test, vi } from "vitest";
import { api } from "../src/api/client";
import type { ChannelMembers } from "../src/api/types.gen";
import { ReplyActions } from "../src/chat/channel/actions";
import { msgOf } from "../src/chat/channel/lib";
import { upsert } from "../src/chat/channel/rows";
import { ChoiceLine, Pending } from "../src/chat/said";
import type { Sent } from "../src/chats";
import { setCarried } from "../src/store";
import { setLang, t } from "../src/i18n";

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
  test("send button posts text and stored secret buttons use the native card", async () => {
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
    const waitFooter = host.querySelector("[data-wait-footer]")!;
    expect(waitFooter).not.toBeNull();
    // Waiting on the one looking: its face and name, as everyone sees them, not 你 (kumo #473).
    expect(waitFooter.textContent).toContain("kumo");
    expect(waitFooter.textContent).not.toContain("你");
    expect(waitFooter.innerHTML).not.toContain("text-need");
    expect(waitFooter.innerHTML).not.toContain("bg-need");
    expect(waitFooter.innerHTML).not.toContain("border-need");
    expect(host.querySelector("[data-need-done]")).not.toBeNull();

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
    const lines = [...host.querySelectorAll<HTMLElement>("[data-to-agent]")];
    expect(lines.map((x) => x.textContent)).toEqual(["BBeta", `MMai${t("reply.notWoken")}`]); // each face a letter
    expect(lines[0]!.dataset.asleep).toBeUndefined();
    expect(lines[1]!.dataset.asleep).toBeDefined();
    expect(lines[1]!.querySelector(".line-through")?.textContent).toBe("Mai");
    expect(host.textContent).not.toContain("接手前端");
    expect(host.querySelector("[data-wait-footer]")).toBeNull();
    expect(host.querySelector("[data-need-done]")).toBeNull();
    expect(host.querySelector("button")).toBeNull();
    unmount();
  });

  test("working: 后台进行中 while it is the latest word, nothing once it is not", () => {
    setCarried("list", [{ id: "ch3", channel: true, status: "idle" }]);
    const now = mount(<ReplyActions author="home/agent:s1" channel="ch3" active may agents={[]} wait={{ text: "", working: true }} />);
    expect(now.host.querySelector("[data-working-footer]")?.textContent).toBe(t("reply.working"));
    expect(now.host.querySelector("[data-wait-footer]")).toBeNull();
    expect(now.host.querySelector("[data-need-done]")).toBeNull();
    now.unmount();
    const old = mount(<ReplyActions author="home/agent:s1" channel="ch3" active={false} may agents={[]} wait={{ text: "", working: true }} />);
    expect(old.host.innerHTML).toBe("");
    old.unmount();
  });

  test("choice attribution: 0ms optimistic send, quiet ChoiceMark, edit-as-quote, and Amend demotion", async () => {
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

    // Pencil edit quotes #88 rather than sending <choice>.
    act(() => {
      host.querySelector<HTMLButtonElement>("[data-reply-edit]")!.click();
    });
    expect(onQuote).toHaveBeenCalledTimes(1);
    expect(onFill).toHaveBeenCalledWith("只做这次额度与记账索引修复");
    expect(sendSpy).not.toHaveBeenCalled();

    // Clicking the option pushes the optimistic choice bubble at 0ms before api.send resolves.
    const btn = Array.from(host.querySelectorAll("button")).find((b) => b.textContent?.includes("只做这次额度与记账索引修复"))!;
    act(() => {
      btn.click();
    });
    expect(onSent).toHaveBeenCalledTimes(1);
    const optimistic = onSent.mock.calls[0]![0]!;
    expect(optimistic.choice).toBe(88);
    expect(optimistic.text).toBe("只做这次额度与记账索引修复");
    expect(onSentDone).not.toHaveBeenCalled();
    const pickedMark = host.querySelector("[data-choice-mark]");
    expect(pickedMark).not.toBeNull();
    expect(pickedMark?.getAttribute("class") ?? "").not.toContain("bg-ink");

    await act(async () => {
      resolveSend({ input: optimistic.input!, seq: 92 });
      await sendPromise;
    });
    expect(sendSpy).toHaveBeenCalledWith("ch-choice", "只做这次额度与记账索引修复", undefined, optimistic.input, undefined, undefined, undefined, 88);
    expect(onSentDone).toHaveBeenCalledTimes(1);
    expect(optimistic.seq).toBe(92);

    // Bubble renders quiet top attribution line (with leading ↳ icon, without "AI拟文") and plain body text (no ChoiceMark box).
    setLang("en");
    expect(t("reply.choice", { who: "Haruhiko", n: 88 })).toBe("Picked Haruhiko #88's option");
    setLang("zh");
    const label = t("reply.choice", { who: "Haruhiko", n: 88 });
    expect(label).toBe("点选 Haruhiko #88 的选项");
    expect(label).not.toContain("AI");
    const bubble = mount(
      <Pending
        s={optimistic}
        who={{ kind: "you", name: "kumo", device: "computer" }}
        quote={<ChoiceLine>{label}</ChoiceLine>}
        retry={async () => {}}
        drop={() => {}}
      />,
    );
    expect(bubble.host.textContent).toContain("点选 Haruhiko #88 的选项");
    expect(bubble.host.textContent).not.toContain("拟文");
    expect(bubble.host.querySelector("[data-nopick] svg")).not.toBeNull();
    expect(bubble.host.querySelector("[data-choice-body]")).not.toBeNull();
    expect(bubble.host.querySelector("[data-choice-body] [data-choice-mark]")).toBeNull();
    bubble.unmount();
    unmount();
  });
});
