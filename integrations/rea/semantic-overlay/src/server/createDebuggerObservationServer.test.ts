import { createMcpSchemaValidation } from "../../tests/fixtures/mcpSchemaValidation.js";
import { expect, it, onTestFinished } from "vitest";
import {
  Client,
  StreamableHTTPClientTransport,
} from "@modelcontextprotocol/client";
import { createDebuggerObservationServer } from "./createDebuggerObservationServer.js";
import { serveStreamableHttp } from "./http/serveStreamableHttp.js";
import {
  connectedDebuggerMock,
  debuggerEvidenceProvider,
} from "../../tests/fixtures/debuggerSemantic.js";
import {
  x64dbgFixture,
  type X64dbgMockOptions,
} from "../../tests/fixtures/x64dbgMcp.js";
import { evidenceSchema } from "../domain/evidence.js";

const open = async (options: X64dbgMockOptions = {}) => {
  const { port, peer } = await connectedDebuggerMock(options);
  const server = createDebuggerObservationServer(
    port,
    debuggerEvidenceProvider,
  );
  const listener = await serveStreamableHttp({
    host: "127.0.0.1",
    port: 0,
    createMcpServer: () => server,
  });
  onTestFinished(() => listener.close());
  const client = new Client(
    {
      name: "semantic-source-qualification",
      version: "1",
    },
    { jsonSchemaValidator: createMcpSchemaValidation() },
  );
  const transport = new StreamableHTTPClientTransport(new URL(listener.url), {
    reconnectionOptions: {
      maxRetries: 0,
      maxReconnectionDelay: 1000,
      initialReconnectionDelay: 100,
      reconnectionDelayGrowFactor: 1.5,
    },
  });
  await client.connect(transport);
  onTestFinished(() => client.close());
  return { client, peer };
};

it("advertises named portable inputs and returns complete native Evidence through real HTTP", async () => {
  const { client, peer } = await open();
  const catalog = await client.listTools();
  expect(catalog.tools.map((t) => t.name).sort()).toEqual([
    "observe_debugger_modules",
    "observe_debugger_status",
    "read_debugger_evidence",
  ]);
  for (const name of ["observe_debugger_status", "observe_debugger_modules"]) {
    const tool = catalog.tools.find((t) => t.name === name);
    expect(tool?.inputSchema).toMatchObject({
      type: "object",
      properties: {},
      additionalProperties: false,
    });
    expect(tool?.outputSchema).toBeUndefined();
    expect(tool?.annotations).toMatchObject({
      idempotentHint: false,
      destructiveHint: true,
      openWorldHint: true,
    });
    const result = await client.callTool({ name, arguments: {} });
    expect(result.isError).not.toBe(true);
    expect(result._meta).toMatchObject({
      provenance: { untrusted_content: true, source: "analysis_target" },
    });
    const e = evidenceSchema.parse(result.structuredContent);
    expect(e.operation).toBe(name);
    expect(result.content[0]).toMatchObject({
      type: "text",
      text: JSON.stringify(result.structuredContent),
    });
    expect(result.structuredContent).not.toHaveProperty("summary");
    for (const id of [e.evidence_id, ...e.evidence_links]) {
      const resource = await client.readResource({
        uri: `rea://evidence/${encodeURIComponent(id)}`,
      });
      const content = resource.contents[0];
      const text =
        content !== undefined && "text" in content ? content.text : undefined;
      expect(typeof text).toBe("string");
      expect(evidenceSchema.parse(JSON.parse(String(text))).evidence_id).toBe(
        id,
      );
      if (id === e.evidence_id) expect(JSON.parse(String(text))).toEqual(e);
    }
  }
  expect(
    peer.requests.filter((r) => r.rpc === "tools/call").map((r) => r.tool),
  ).toEqual(["GetDebugState", "GetDebugState", "ListModules", "GetDebugState"]);
  const count = peer.requests.length;
  for (const [name, args] of [
    ["observe_debugger_status", { command: "LoadBinary" }],
    ["observe_debugger_modules", { pid: "7" }],
    ["read_debugger_evidence", { evidence_id: "missing", offset: 0, limit: 0 }],
  ] as const) {
    expect(await client.callTool({ name, arguments: args })).toMatchObject({
      isError: true,
    });
  }
  await expect(
    client.callTool({ name: "ExecuteCommand", arguments: {} }),
  ).rejects.toThrow("not advertised");
  const missing = await client.callTool({
    name: "read_debugger_evidence",
    arguments: { evidence_id: "missing", offset: 0, limit: 10 },
  });
  expect(missing.isError).toBe(true);
  expect(peer.requests).toHaveLength(count);
});

it.each([
  { evidence_id: "", offset: 0, limit: 10 },
  { evidence_id: "x".repeat(129), offset: 0, limit: 10 },
  { evidence_id: "missing", offset: -1, limit: 10 },
  { evidence_id: "missing", offset: 0.5, limit: 10 },
  { evidence_id: "missing", offset: 9007199254740992, limit: 10 },
  { evidence_id: "missing", offset: 0, limit: 16385 },
  { evidence_id: "missing", offset: 0, limit: 1.5 },
])("enforces canonical paging constraints for %j", async (arguments_) => {
  const { client, peer } = await open();
  const result = await client.callTool({
    name: "read_debugger_evidence",
    arguments: arguments_,
  });
  expect(result.isError).toBe(true);
  expect(JSON.stringify(result)).toContain(
    "do not match its advertised input schema",
  );
  expect(peer.requests.filter((r) => r.rpc === "tools/call")).toHaveLength(0);
});

it("delivers original failed observation Evidence with untrusted provenance", async () => {
  const { client, peer } = await open({
    status: () => x64dbgFixture("modules-no-target"),
  });
  const result = await client.callTool({
    name: "observe_debugger_status",
    arguments: {},
  });
  expect(result.isError).toBe(true);
  expect(result._meta).toMatchObject({
    provenance: { untrusted_content: true },
  });
  const content = result.content[0];
  if (content?.type !== "text") throw new Error("failure text missing");
  const decoded = JSON.parse(content.text);
  const retained = decoded.error.details.partial_observation;
  expect(retained).toMatchObject({
    kind: "retained-evidence",
    evidence_id: expect.stringMatching(/^ev_[a-f0-9]{64}$/u),
  });
  const page = await client.callTool({
    name: "read_debugger_evidence",
    arguments: { evidence_id: retained.evidence_id, offset: 0, limit: 16384 },
  });
  const value = page.structuredContent as {
    text: string;
    next_offset: number | null;
  };
  expect(value.next_offset).toBeNull();
  expect(JSON.parse(value.text)).toMatchObject({
    operation: "observe_debugger_status",
    raw_result: { raw_result: await x64dbgFixture("modules-no-target") },
  });
  expect(peer.requests.filter((r) => r.rpc === "tools/call")).toHaveLength(1);
});
