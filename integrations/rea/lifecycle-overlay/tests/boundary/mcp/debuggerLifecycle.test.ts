import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { randomUUID } from "node:crypto";
import { readFile, stat, writeFile } from "node:fs/promises";
import { expect, it } from "vitest";
import { runOwnedCommand } from "#dist/process/OwnedCommand.js";
import { IntegratedAdmission } from "#dist/server/http/integratedAdmission.js";
import { debuggerOwner } from "../../fixtures/debuggerLifecycle.js";
import {
  startX64dbgMock,
  X64DBG_TEST_TOKEN,
} from "../../fixtures/x64dbgMcp.js";

it.skipIf(process.platform !== "linux")(
  "restores original references in a fresh compiled process without repeating debugger reads",
  async () => {
    const owner = await debuggerOwner(IntegratedAdmission.load);
    const peer = await startX64dbgMock();
    const path = join(owner.root, "checkpoint.json");
    const fixture = fileURLToPath(
      new URL("../../fixtures/debuggerCheckpointProcess.mjs", import.meta.url),
    );
    const run = async (mode: string, evidenceId?: string) => {
      const snapshot = await runOwnedCommand(
        {
          command: process.execPath,
          arguments: [
            fixture,
            JSON.stringify({
              mode,
              evidenceId,
              owner: owner.path,
              endpoint: peer.endpoint,
              downstreamToken: X64DBG_TEST_TOKEN,
              checkpoint: path,
            }),
          ],
          runId: randomUUID(),
          sweepTokenOwnedProcesses: true,
        },
        { timeoutMs: 30000, diagnosticBytes: 1048576 },
      );
      expect(snapshot.exitCode).toBe(0);
      return JSON.parse(snapshot.stdout.text);
    };
    const capture = await run("capture");
    expect(capture.parent).toMatchObject({
      operation: "observe_debugger_modules",
      normalized_result: {
        identity: "unverified",
        processGeneration: null,
        debuggerGeneration: null,
        observation: {
          data: {
            disposition: "observed_unverified",
            inventory: { data: { coverage: "unknown" } },
          },
        },
      },
    });
    expect(capture.records).toHaveLength(4);
    expect(capture.state).toMatchObject({
      phase: "closed",
      checkpoint: { path },
      pending: [],
    });
    const bytes = await readFile(path, "utf8");
    expect((await stat(path)).mode & 0o777).toBe(0o600);
    expect(JSON.stringify(JSON.parse(bytes))).not.toContain(X64DBG_TEST_TOKEN);
    expect(bytes).not.toContain("Authorization");
    const before = peer.requests.filter((r) => r.rpc === "tools/call").length;
    const restored = await run("restore", capture.parent.evidence_id);
    expect(restored.records).toEqual(capture.records);
    expect(restored.parent).toEqual(capture.parent);
    expect(restored.state).toMatchObject({
      phase: "closed",
      checkpoint: null,
      pending: [],
    });
    expect(await readFile(path, "utf8")).toBe(bytes);
    expect(before).toBe(3);
    expect(
      peer.requests.filter((r) => r.rpc === "tools/call").map((r) => r.tool),
    ).toEqual(["GetDebugState", "ListModules", "GetDebugState"]);
    const report = {
      scope: "fresh-process-compiled-runtime-and-authored-plugin-shaped-mock",
      capture,
      restored,
      checkpoint: JSON.parse(bytes),
      requests: peer.requests,
      application_activation: "disabled",
      native_readiness: "unverified",
    };
    if (process.env.PENTAGI_REA_LIFECYCLE_REPORT !== undefined)
      await writeFile(
        process.env.PENTAGI_REA_LIFECYCLE_REPORT,
        JSON.stringify(report, null, 2) + "\n",
        { mode: 0o600 },
      );
  },
);
