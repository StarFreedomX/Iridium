import { Tooltip } from "@base-ui/react/tooltip";
import { QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, expect, test } from "vitest";
import { queryClient } from "../src/api/client";
import type { Me, Session, Workspace } from "../src/api/types.gen";
import { NO_ME } from "../src/data";
import { MeKey } from "../src/me";
import { MobileDockBar } from "../src/mobiledock";
import { onlyMine, useMineTree } from "../src/onlymine";
import { buildTree } from "../src/tree";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const ch = (id: string, voices: string[]) => ({ id, title: id, agent: "", cwd: "", status: "idle", hosted: false, live: false, updatedAt: 1, channel: true, workspace: 1, voices }) as unknown as Session;
const tree = buildTree([ch("mine", ["n/kumo"]), ch("theirs", ["n/otae"])], [{ id: 1, name: "g", path: "" } as Workspace], "未归类");

let root: Root | undefined;
afterEach(async () => {
  await act(async () => root?.unmount());
  document.body.replaceChildren();
  queryClient.clear();
  onlyMine.set("");
});

const Rows = () => <i data-count={useMineTree(tree, null).workspaces[0]?.count} />;
async function draw(me: Partial<Me>) {
  queryClient.setQueryData(["me"], { ...NO_ME, node: "n", ...me });
  const host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  await act(async () =>
    root!.render(
      <QueryClientProvider client={queryClient}>
        <Tooltip.Provider>
          <MeKey open={false} onOpen={() => {}} settings={() => {}} />
          <MobileDockBar onSidebarMode={() => {}} onQuota={() => {}} version="" />
          <Rows />
        </Tooltip.Provider>
      </QueryClientProvider>,
    ),
  );
  return { key: host.querySelector("[data-only-mine-key]"), dock: host.querySelector('[data-dock-key="only-mine"]'), rows: host.querySelector("[data-count]")!.getAttribute("data-count") };
}

test("只看自己: one logged in has the key and the list cut, at this machine's own window too", async () => {
  onlyMine.set("1");
  const { key, dock, rows } = await draw({ id: "n/kumo", login: "kumo", local: true });
  expect(key?.getAttribute("aria-pressed")).toBe("true");
  expect(dock).not.toBeNull();
  expect(rows).toBe("1");
});

test("只看自己: with no one logged in no key, and the whole list though it was left on", async () => {
  onlyMine.set("1");
  const { key, dock, rows } = await draw({ id: "local", local: true });
  expect(key).toBeNull();
  expect(dock).toBeNull();
  expect(rows).toBe("2");
});
