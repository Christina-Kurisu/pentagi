import { expect, it, onTestFinished } from "vitest";
import { writeFile } from "node:fs/promises";
import { X64dbgObservationAdapter } from "#dist/providers/x64dbg/X64dbgObservationAdapter.js";
import {
  startX64dbgMock,
  X64DBG_TEST_TOKEN,
} from "../../fixtures/x64dbgMcp.js";

it("runs the compiled observation port through the actual SDK and plugin-shaped HTTP mock", async () => {
  const peer = await startX64dbgMock();
  const adapter = new X64dbgObservationAdapter({
    endpoint: peer.endpoint,
    token: X64DBG_TEST_TOKEN,
    timeoutMs: 5000,
    expectedPid: "4242",
  });
  onTestFinished(() => adapter.close());
  expect((await adapter.connect()).ok).toBe(true);
  const result = await adapter.modules();
  expect(result.ok).toBe(true);
  if (!result.ok) throw result.error;
  expect(result.value.observation.data.disposition).toBe("observed_unverified");
  expect(result.value.observation.data.inventory?.data).toMatchObject({
    coverage: "unknown",
    modules: [
      {
        base: "0x140000000",
        size: "0x2000",
        path: "C:\\fixture\\synthetic.exe",
      },
      {
        base: "0x180000000",
        size: "0x3000",
        path: "C:\\fixture\\synthetic.dll",
      },
    ],
  });
  expect(result.value).toMatchObject({
    identity: "unverified",
    processGeneration: null,
    debuggerGeneration: null,
  });
  expect(
    peer.requests
      .filter((request) => request.rpc === "tools/call")
      .map((request) => request.tool),
  ).toEqual(["GetDebugState", "ListModules", "GetDebugState"]);
  const report = {
    profile: "source-format-mock-only",
    outcome: result.value,
    rpc: peer.requests,
    application_activation: "disabled",
    native_readiness: "unverified",
    semantic_tools_and_evidence_mapping: "not_implemented_s4.4",
  };
  expect(JSON.stringify(report)).not.toContain(X64DBG_TEST_TOKEN);
  const output = process.env.PENTAGI_REA_X64DBG_REPORT;
  if (output !== undefined)
    await writeFile(output, JSON.stringify(report, null, 2) + "\n", {
      mode: 0o600,
    });
});
