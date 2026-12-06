// 管理 › Iridium's Agent block (agentfolds.ts): all unfolded at first; a kind folded by hand stays
// folded on this browser, read back as the page starts again; none folded keeps nothing.
import { beforeEach, expect, test, vi } from "vitest";

const load = () => import("../src/agentfolds");

beforeEach(() => {
  vi.resetModules();
  localStorage.clear();
});

test("folded by hand: kept; unfolded again: gone; none folded: nothing kept", async () => {
  const { setAgentFolded } = await load();
  setAgentFolded("codex", true);
  setAgentFolded("pi", true);
  setAgentFolded("pi", true);
  expect(JSON.parse(localStorage.getItem("manage-agents-folded")!)).toEqual(["codex", "pi"]);
  setAgentFolded("codex", false);
  expect(JSON.parse(localStorage.getItem("manage-agents-folded")!)).toEqual(["pi"]);
  setAgentFolded("pi", false);
  expect(localStorage.getItem("manage-agents-folded")).toBeNull();
});

test("the page started again: the kinds folded before, still folded; a kept value that is no list, none", async () => {
  localStorage.setItem("manage-agents-folded", JSON.stringify(["claude", 3]));
  const { agentFolds } = await load();
  expect(agentFolds()).toEqual(["claude"]);
  vi.resetModules();
  localStorage.setItem("manage-agents-folded", "{bad");
  const again = await load();
  expect(again.agentFolds()).toEqual([]);
});
