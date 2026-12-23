// Whose faces a channel of several agents shows (face.tsx stackDistinct): each picture once (the
// same version, the same address or the same kind's logo), four at most.
import { expect, test } from "vitest";
import { stackDistinct, type StackMember } from "../src/chat/channel/face";

test("stackDistinct deduplicates identical versions, remote hashes, and fallback logos, capping at 4", () => {
  const faces = {
    s1: "4033c90a495b",
    s2: "4033c90a495b", // same image hash as s1
    s3: "", // no image -> logo:claude
    s4: "", // no image -> logo:claude (dup of s3)
    s5: "", // no image -> logo:codex
    s6: "aabbccddeeff",
    s7: "112233445566",
  };
  const members: StackMember[] = [
    { id: "s1", agent: "claude" },
    { id: "s2", agent: "claude" },
    { id: "r1", agent: "claude", src: "/v1/internal/nodes/otae/avatar?src=%2Ffoo&v=4033c90a495b" }, // same hash as s1
    { id: "s3", agent: "claude" },
    { id: "s4", agent: "claude" },
    { id: "s5", agent: "codex" },
    { id: "s6", agent: "agy" },
    { id: "s7", agent: "pi" },
  ];
  expect(stackDistinct(members, faces).map((m) => m.id)).toEqual(["s1", "s3", "s5", "s6"]);
});

test("stackDistinct keeps unmanaged sessions (absent from faces) separate", () => {
  const members: StackMember[] = [
    { id: "u1", agent: "claude" },
    { id: "u2", agent: "claude" },
  ];
  expect(stackDistinct(members, {}).map((m) => m.id)).toEqual(["u1", "u2"]);
});
