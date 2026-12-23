import { expect, test } from "vitest";
import type { AgentQuota } from "../src/api/types.gen";
import { quotaFor } from "../src/quota";

test("quotaFor scopes OpenCode quotas by provider prefix", () => {
  const go: AgentQuota = {
    agent: "opencode",
    provider: "opencode-go",
    live: true,
    at: 1,
    windows: [{ group: "monthly", percent: 25 }],
  };
  const fallback: AgentQuota = {
    agent: "opencode",
    live: true,
    at: 1,
    windows: [{ group: "session", percent: 10 }],
  };
  expect(quotaFor([go], "opencode", ["opencode-go/deepseek-v4.1-flash"])).toBe(go);
  expect(quotaFor([go], "opencode", ["opencode/deepseek-v4.1-flash"])).toBeUndefined();
  expect(quotaFor([fallback], "opencode", ["opencode/deepseek-v4.1-flash"])).toBeUndefined();
});
