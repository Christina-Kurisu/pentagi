import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { randomUUID } from "node:crypto";
import { expect, it } from "vitest";
import { runOwnedCommand, OwnedCommandFailure } from "#dist/process/OwnedCommand.js";
import { DebuggerObservationRuntime } from "#dist/main/DebuggerObservationRuntime.js";
import { X64dbgObservationAdapter } from "#dist/providers/x64dbg/X64dbgObservationAdapter.js";
import { IntegratedAdmission } from "#dist/server/http/integratedAdmission.js";
import { debuggerOwner } from "../../fixtures/debuggerLifecycle.js";
import { startX64dbgMock, x64dbgFixture, X64DBG_TEST_TOKEN } from "../../fixtures/x64dbgMcp.js";

it.each([
  "normal",
  "status",
  "partial",
  "changed",
  "blocked",
  "tool_error",
  "disconnected",
  "cancelled",
])("qualifies PentAGI controller through compiled REA with %s downstream", async (scenario) => {
  const owner = await debuggerOwner(IntegratedAdmission.load);
  let statusReads = 0;
  const peer = await startX64dbgMock({
    status: async () => {
      statusReads++;
      return x64dbgFixture(
        scenario === "blocked"
          ? "status-running"
          : scenario === "changed" && statusReads > 1
            ? "status-running"
            : "status-paused",
      );
    },
    modules: async () =>
      scenario == "partial"
        ? {
            content: [
              {
                type: "text",
                text: "0x140000000 | 0x2000 | C:\\fixture\\synthetic.exe\nmalformed module row\n",
              },
            ],
          }
        : scenario === "tool_error"
          ? { isError: true, content: [{ type: "text", text: "synthetic capability unavailable" }] }
          : x64dbgFixture(scenario === "partial" ? "modules-partial" : "modules-events-state"),
    ...(scenario === "disconnected" ? { fault: "disconnect" as const } : {}),
  });
  const runtime = new DebuggerObservationRuntime(
    new X64dbgObservationAdapter({
      endpoint: peer.endpoint,
      token: X64DBG_TEST_TOKEN,
      timeoutMs: 5000,
      expectedPid: "4242",
    }),
    { id: "x64dbg", name: "x64dbg MCP observation", version: "1.9" },
    owner.admission,
  );
  try {
    const endpoint = await runtime.start({});
    const report = join(owner.root, "go-report.json");
    const binary = process.env.PENTAGI_REA_WORKFLOW_GO_BINARY;
    if (binary === undefined) throw new Error("PENTAGI_REA_WORKFLOW_GO_BINARY is required");
    const result = await runOwnedCommand(
      {
        command: binary,
        arguments: [
          "-test.run=^TestMCP_Investigate_QualifiesCompiledREAWithOwnedMockDownstream$",
          "-test.v",
          "-test.timeout=40s",
        ],
        runId: randomUUID(),
        sweepTokenOwnedProcesses: true,
        env: {
          PENTAGI_REA_WORKFLOW_ENDPOINT: endpoint,
          PENTAGI_REA_WORKFLOW_TOKEN_FILE: owner.credential,
          PENTAGI_REA_WORKFLOW_SCENARIO: scenario,
          PENTAGI_REA_WORKFLOW_GO_REPORT: report,
        },
      },
      { timeoutMs: 45000, diagnosticBytes: 2097152 },
    ).catch((error) => {
      if (error instanceof OwnedCommandFailure && error.snapshot !== null)
        throw new Error(error.snapshot.stdout.text + error.snapshot.stderr.text);
      throw error;
    });
    expect(result.stderr.text + result.stdout.text).toContain(
      "--- PASS: TestMCP_Investigate_QualifiesCompiledREAWithOwnedMockDownstream",
    );
    expect(result.exitCode, result.stderr.text + result.stdout.text).toBe(0);
    const calls = peer.requests.filter((r) => r.rpc === "tools/call").map((r) => r.tool);
    expect(calls).toEqual(
      scenario === "status" || scenario === "blocked" || scenario === "disconnected"
        ? ["GetDebugState"]
        : scenario === "tool_error"
          ? ["GetDebugState", "ListModules"]
          : ["GetDebugState", "ListModules", "GetDebugState"],
    );
    const go = JSON.parse(await readFile(report, "utf8"));
    const records = go.artifact.workflow_report?.original_records ?? [];
    for (const record of records) expect(runtime.evidence(record.evidence_id)).toEqual(record);
    expect(JSON.stringify(go)).not.toContain(X64DBG_TEST_TOKEN);
    expect(JSON.stringify(go)).not.toContain(owner.headers.Authorization);
    await runtime.close({});
    expect(runtime.state()).toMatchObject({ phase: "closed", pending: [] });
    const output = process.env.PENTAGI_REA_WORKFLOW_REPORT_ROOT;
    if (output !== undefined)
      await writeFile(
        join(output, `mcp-rea-workflow-${scenario}.json`),
        JSON.stringify(
          {
            scope: "controller-performer-executor-through-compiled-REA-and-authored-mock",
            go,
            requests: peer.requests,
            state: runtime.state(),
          },
          null,
          2,
        ) + "\n",
        { mode: 0o600 },
      );
  } finally {
    await runtime.close({});
  }
});
