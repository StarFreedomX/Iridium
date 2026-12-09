import { describe, expect, it } from "vitest";
import type { Attached } from "../src/api/types.gen";
import { startKeys } from "../src/chat/meters";

const omd: Attached[] = [
  {
    place: "effort",
    from: "",
    content: { zh: '<button id="omd.ultra">Ultra</button><button id="omd.ultra.workflow">工作流</button><button id="omd.ultra.team">团队</button><button id="omd.ultra.free">自由</button>' },
    presets: ["standard"],
  },
];
const claude: Attached[] = [{ place: "effort", from: "", content: { "": '<button id="claude.ultracode">UltraCode</button>' } }];
const id = (x: string) => x;

describe("startKeys", () => {
  it("a key for some presets alone: off and its head disabled under another", () => {
    const { keys, fits } = startKeys(omd, "effort", "zh", "omd.ultra.team", "minimal", id);
    expect(fits).toBe(false);
    expect(keys.some((k) => k.pressed)).toBe(false);
    expect(keys[0].disabled).toBe(true);
    expect(startKeys(claude, "effort", "zh", "", "anything", id).fits).toBe(true);
    expect(startKeys(omd, "effort", "zh", "omd.ultra", "", id).fits).toBe(true);
    expect(startKeys(undefined, "effort", "zh", "x", "", id)).toEqual({ keys: [], fits: true });
  });
});
