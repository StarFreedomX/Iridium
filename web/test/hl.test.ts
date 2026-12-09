import { describe, expect, it } from "vitest";
import { highlight } from "../src/chat/hl-lib";
import { partialInput } from "../src/chat/partial";

describe("hl", () => {

  it("colours a command, escaped", () => {
    const r = highlight("echo '<b>' && ls -la $HOME", "bash")!;
    expect(r.lang).toBe("bash");
    expect(r.html).toContain("hljs-");
    expect(r.html).not.toContain("<b>");
  });

});

it("reads an input cut short field by field", () => {
  const raw = '{\n  "command": "cat > a.py <<\'EOF\'\\nimport sys\\nEOF\\ngit st", "description": "x';
  expect(partialInput(raw)).toEqual({ command: "cat > a.py <<'EOF'\nimport sys\nEOF\ngit st", description: "x" });
});
