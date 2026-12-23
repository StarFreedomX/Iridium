// The chat's Markdown has its heavy parts on top of the base (mdbase.tsx): a Mermaid diagram,
// math, an @ name.
import { act, type ReactNode } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, describe, expect, test, vi } from "vitest";
import { Markdown } from "../src/chat/markdown";
import { loadMath } from "../src/chat/mathload";
import { Nicks, type Named } from "../src/chat/channel/nick";

// The diagram renderer stands in by its source: happy-dom draws no Mermaid inside a message
// (diagram.test.tsx draws it apart); what is checked here is that the chat hands it the fence.
vi.mock("../src/chat/diagram", () => ({ Diagram: ({ source }: { source: string }) => <div data-diagram={source} />, wantDiagrams: () => {} }));

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const roots: Root[] = [];
afterEach(() => {
  for (const r of roots.splice(0)) act(() => r.unmount());
  document.body.innerHTML = "";
});

async function draw(node: ReactNode): Promise<HTMLElement> {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  roots.push(root);
  await act(async () => root.render(node));
  return host;
}

describe("the chat's Markdown", () => {
  test("still draws a Mermaid diagram, math and an @ name", async () => {
    await loadMath();
    const named: Named = { agents: [], people: [], names: [], card: () => null };
    const text = ["Ask [@全体成员](ir:member/%E5%85%A8%E4%BD%93%E6%88%90%E5%91%98), so $G_{64}$.", "", "```mermaid", "sequenceDiagram", "  Alice->>Bob: ping", "```"].join("\n");
    const host = await draw(
      <Nicks.Provider value={named}>
        <Markdown text={text} />
      </Nicks.Provider>,
    );
    expect(host.querySelector("[data-diagram]")?.getAttribute("data-diagram"), "the diagram").toBe("sequenceDiagram\n  Alice->>Bob: ping");
    expect(host.querySelector(".ir-math math"), "the math").not.toBeNull();
    expect(host.querySelector('a[href^="ir:member"]'), "no bare ir: link").toBeNull();
    expect(host.textContent).toContain("@全体成员");
    expect(host.querySelector(".lucide-users"), "the @ name drawn as a name").not.toBeNull();
  });
});
