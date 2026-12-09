// Folded words and forwards as drawn (chat/longwords.tsx, chat/forwardcard.tsx): one line under
// what is folded, saying how much; a forward's card its head line till pressed, then its messages.
import { act, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { describe, expect, test } from "vitest";
import { ForwardCard } from "../src/chat/forwardcard";
import { splitForwards } from "../src/chat/forward";
import { t } from "../src/i18n";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

function draw(node: ReactNode): HTMLDivElement {
  const host = document.createElement("div");
  document.body.append(host);
  act(() => createRoot(host).render(node));
  return host;
}

describe("a forward's card", () => {
  test("its head line and its first messages, a line each, before it is opened", () => {
    const { forwards } = splitForwards(`<message forward><message><author name="Ann"/>hello</message><message><author name="Bob"/><message forward><message><author name="Cy"/>deep</message></message></message></message>`);
    const el = draw(<ForwardCard f={forwards[0]!} />);
    const head = el.querySelector("button")!;
    expect(head.textContent).toContain(t("channel.forward", { n: 2 }));
    expect(el.textContent).toContain("Ann");
    expect(el.textContent).toContain("hello");
    // A forward inside, its head in its line, not what it holds.
    expect(el.textContent).toContain(t("channel.forward", { n: 1 }));
    expect(el.textContent).not.toContain("deep");
  });
});
