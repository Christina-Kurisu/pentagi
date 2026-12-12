import { createMcpSchemaValidation } from "./mcpSchemaValidation.ts";
import { readFile } from "node:fs/promises";
import {
  Client,
  StreamableHTTPClientTransport,
} from "@modelcontextprotocol/client";
import { DebuggerObservationRuntime } from "../../dist/main/DebuggerObservationRuntime.js";
import { X64dbgObservationAdapter } from "../../dist/providers/x64dbg/X64dbgObservationAdapter.js";
import { IntegratedAdmission } from "../../dist/server/http/integratedAdmission.js";

const request = JSON.parse(process.argv[2]);
const loaded = await IntegratedAdmission.load(
  { REA_MCP_INTEGRATED_FILE: request.owner },
  process.platform,
);
if (!loaded.ok) throw loaded.error;
if (loaded.value === undefined) throw new Error("fixed owner missing");
const admission = loaded.value;
const owner = JSON.parse(await readFile(request.owner, "utf8"));
const token = (await readFile(owner.credential_file, "utf8")).trim();
const port = new X64dbgObservationAdapter({
  endpoint: request.endpoint,
  token: request.downstreamToken,
  timeoutMs: 5000,
  expectedPid: "4242",
});
const runtime = new DebuggerObservationRuntime(
  port,
  { id: "x64dbg", name: "x64dbg MCP observation", version: "1.9" },
  admission,
);
const client = new Client(
  { name: "compiled-checkpoint-process", version: "1" },
  { jsonSchemaValidator: createMcpSchemaValidation() },
);
try {
  const url = await runtime.start(
    request.mode === "restore" ? { restorePath: request.checkpoint } : {},
  );
  await client.connect(
    new StreamableHTTPClientTransport(new URL(url), {
      requestInit: {
        headers: { ...admission.identity(), Authorization: `Bearer ${token}` },
      },
      reconnectionOptions: {
        maxRetries: 0,
        maxReconnectionDelay: 1000,
        initialReconnectionDelay: 100,
        reconnectionDelayGrowFactor: 1.5,
      },
    }),
  );
  let parent;
  if (request.mode === "capture") {
    const response = await client.callTool({
      name: "observe_debugger_modules",
      arguments: {},
    });
    if (response.isError) throw new Error("module observation failed");
    parent = response.structuredContent;
  } else {
    const response = await client.callTool({
      name: "read_debugger_evidence",
      arguments: { evidence_id: request.evidenceId, offset: 0, limit: 16384 },
    });
    if (response.isError || response.structuredContent.next_offset !== null)
      throw new Error("complete retained parent unavailable");
    parent = JSON.parse(response.structuredContent.text);
  }
  const records = [
    parent,
    ...parent.evidence_links.map((id) => runtime.evidence(id)),
  ];
  await client.close();
  await runtime.close(
    request.mode === "capture"
      ? { checkpoint: { path: request.checkpoint, overwrite: false } }
      : {},
  );
  process.stdout.write(
    JSON.stringify({
      mode: request.mode,
      parent,
      records,
      state: runtime.state(),
    }) + "\n",
  );
} finally {
  await client.close();
  await runtime.close();
}
