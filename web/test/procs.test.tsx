import { describe, expect, it } from "vitest";
import { parseArgv } from "../src/procs";

describe("parseArgv", () => {
  it("splits whitespace and respects quotes and escapes", () => {
    expect(parseArgv("node server.js --port 8080")).toEqual(["node", "server.js", "--port", "8080"]);
    expect(parseArgv(`python3 -c 'print("hi there")'`)).toEqual(["python3", "-c", 'print("hi there")']);
    expect(parseArgv(`/bin/sh -c "echo \\"a b\\""`)).toEqual(["/bin/sh", "-c", 'echo "a b"']);
    expect(parseArgv("   ")).toEqual([]);
  });
});
