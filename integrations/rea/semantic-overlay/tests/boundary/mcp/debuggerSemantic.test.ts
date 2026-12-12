import { createMcpSchemaValidation } from "../../fixtures/mcpSchemaValidation.js";
import { randomUUID } from "node:crypto";
import { join } from "node:path";
import { writeFile } from "node:fs/promises";
import { expect, it, onTestFinished } from "vitest";
import {
  Client,
  StreamableHTTPClientTransport,
} from "@modelcontextprotocol/client";
import { createDebuggerObservationServer } from "#dist/server/createDebuggerObservationServer.js";
import { X64dbgObservationAdapter } from "#dist/providers/x64dbg/X64dbgObservationAdapter.js";
import { IntegratedAdmission } from "#dist/server/http/integratedAdmission.js";
import { serveStreamableHttp } from "#dist/server/http/serveStreamableHttp.js";
import { runOwnedCommand } from "#dist/process/OwnedCommand.js";
import { evidenceSchema } from "#dist/domain/evidence.js";
import {
  startX64dbgMock,
  X64DBG_TEST_TOKEN,
} from "../../fixtures/x64dbgMcp.js";
import { createTestTempDirectory } from "../../fixtures/temporaryDirectory.js";

it.skipIf(process.platform !== "linux")(
  "routes individually approved Go workspace tools through compiled REA to the plugin-shaped peer",
  async () => {
    const binary = process.env.PENTAGI_REA_SEMANTIC_GO_TEST;
    if (binary === undefined)
      throw new Error(
        "PENTAGI_REA_SEMANTIC_GO_TEST must select the compiled tagged Go qualification binary",
      );
    const root = await createTestTempDirectory("rea-debugger-semantic-");
    const token =
      "synthetic-upstream-credential-0000000000000000000000000000000000";
    const tokenFile = join(root, "token");
    const configFile = join(root, "owner.json");
    await writeFile(tokenFile, token + "\n", { mode: 0o600 });
    await writeFile(
      configFile,
      JSON.stringify({
        version: 1,
        credential_file: tokenFile,
        owner: { tenant_id: "lab", user_id: "7", flow_id: "41" },
        workspace: {
          workspace_id: "workspace-a",
          instance_id: "instance-a",
          generation: "1",
        },
      }),
      { mode: 0o600 },
    );
    const loaded = await IntegratedAdmission.load(
      { REA_MCP_INTEGRATED_FILE: configFile },
      process.platform,
    );
    if (!loaded.ok) throw loaded.error;
    if (loaded.value === undefined) throw new Error("admission missing");
    const peer = await startX64dbgMock();
    const port = new X64dbgObservationAdapter({
      endpoint: peer.endpoint,
      token: X64DBG_TEST_TOKEN,
      timeoutMs: 5000,
      expectedPid: "4242",
    });
    onTestFinished(() => port.close());
    const connected = await port.connect();
    if (!connected.ok) throw connected.error;
    const core = createDebuggerObservationServer(port, {
      id: "x64dbg",
      name: "x64dbg MCP observation",
      version: "1.9",
    });
    const listener = await serveStreamableHttp({
      host: "127.0.0.1",
      port: 0,
      integratedAdmission: loaded.value,
      createMcpServer: () => core,
    });
    onTestFinished(() => listener.close());
    const result = await runOwnedCommand(
      {
        command: binary,
        arguments: [
          "-test.run",
          "^TestSemantic_",
          "-test.v",
          "-test.timeout=40s",
        ],
        runId: randomUUID(),
        sweepTokenOwnedProcesses: true,
        env: {
          ...process.env,
          PENTAGI_REA_SEMANTIC_ENDPOINT: listener.url,
          PENTAGI_REA_SEMANTIC_TOKEN_FILE: tokenFile,
        },
      },
      { timeoutMs: 45000, diagnosticBytes: 1048576 },
    );
    expect(result.stdout.text).toContain(
      "--- PASS: TestSemantic_QualifySemantic_RoutesOnlyIndividuallyApprovedNativeContracts",
    );
    expect(
      peer.requests.filter((r) => r.rpc === "tools/call").map((r) => r.tool),
    ).toEqual([
      "GetDebugState",
      "GetDebugState",
      "ListModules",
      "GetDebugState",
    ]);
    const headers = {
      Authorization: `Bearer ${token}`,
      "X-Pentagi-Tenant": "lab",
      "X-Pentagi-User": "7",
      "X-Pentagi-Flow": "41",
      "X-Pentagi-Workspace": "workspace-a",
      "X-Pentagi-Instance": "instance-a",
      "X-Pentagi-Generation": "1",
    };
    const client = new Client(
      {
        name: "semantic-retained-reader",
        version: "1",
      },
      { jsonSchemaValidator: createMcpSchemaValidation() },
    );
    await client.connect(
      new StreamableHTTPClientTransport(new URL(listener.url), {
        requestInit: { headers },
        reconnectionOptions: {
          maxRetries: 0,
          maxReconnectionDelay: 1000,
          initialReconnectionDelay: 100,
          reconnectionDelayGrowFactor: 1.5,
        },
      }),
    );
    onTestFinished(() => client.close());
    const response = await client.callTool({
      name: "observe_debugger_modules",
      arguments: {},
    });
    const parent = evidenceSchema.parse(response.structuredContent);
    expect(response._meta).toMatchObject({
      provenance: { untrusted_content: true },
    });
    const records = [];
    const count = peer.requests.length;
    for (const id of [parent.evidence_id, ...parent.evidence_links]) {
      let offset: number | null = 0;
      let text = "";
      let pages = 0;
      while (offset !== null && pages++ < 1000) {
        const page = await client.callTool({
          name: "read_debugger_evidence",
          arguments: { evidence_id: id, offset, limit: 1024 },
        });
        expect(page.isError).not.toBe(true);
        expect(page._meta).toMatchObject({
          provenance: { untrusted_content: true },
        });
        const value = page.structuredContent as {
          text: string;
          next_offset: number | null;
        };
        text += value.text;
        offset = value.next_offset;
      }
      expect(offset).toBeNull();
      const exact = evidenceSchema.parse(JSON.parse(text));
      expect(exact.evidence_id).toBe(id);
      records.push(exact);
    }
    expect(records[0]).toEqual(parent);
    expect(records.slice(1).map((e) => e.parameters.phase)).toEqual([
      "before",
      "inventory",
      "after",
    ]);
    expect(peer.requests).toHaveLength(count);
    const report = {
      scope:
        "compiled-factory-fixed-owner-http-approved-workspace-client-to-authored-plugin-shaped-mock",
      parent,
      records,
      requests: peer.requests,
      application_activation: "disabled",
      native_readiness: "unverified",
      restart_retention: "not_qualified",
    };
    expect(JSON.stringify(report)).not.toContain(token);
    expect(JSON.stringify(report)).not.toContain(X64DBG_TEST_TOKEN);
    if (process.env.PENTAGI_REA_SEMANTIC_REPORT !== undefined)
      await writeFile(
        process.env.PENTAGI_REA_SEMANTIC_REPORT,
        JSON.stringify(report, null, 2) + "\n",
        { mode: 0o600 },
      );
  },
);
