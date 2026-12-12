import { writeFile } from "node:fs/promises";
import { join } from "node:path";
import {
  Client,
  StreamableHTTPClientTransport,
} from "@modelcontextprotocol/client";
import { onTestFinished } from "vitest";
import { IntegratedAdmission } from "../../src/server/http/integratedAdmission.js";
import { createTestTempDirectory } from "./temporaryDirectory.js";
import { createMcpSchemaValidation } from "./mcpSchemaValidation.js";

export const debuggerOwner = async (load = IntegratedAdmission.load) => {
  const root = await createTestTempDirectory("rea-debugger-lifecycle-");
  const token =
    "synthetic-lifecycle-credential-0000000000000000000000000000000000";
  const credential = join(root, "token");
  const path = join(root, "owner.json");
  await writeFile(credential, token + "\n", { mode: 0o600 });
  const config = {
    version: 1,
    credential_file: credential,
    owner: { tenant_id: "lab", user_id: "7", flow_id: "41" },
    workspace: {
      workspace_id: "workspace-a",
      instance_id: "instance-a",
      generation: "1",
    },
  };
  await writeFile(path, JSON.stringify(config), { mode: 0o600 });
  const result = await load(
    { REA_MCP_INTEGRATED_FILE: path },
    process.platform,
  );
  if (!result.ok) throw result.error;
  if (result.value === undefined) throw new Error("owner admission missing");
  return {
    root,
    path,
    credential,
    config,
    admission: result.value,
    headers: { ...result.value.identity(), Authorization: `Bearer ${token}` },
  };
};

export const debuggerClient = async (
  url: string,
  headers: Readonly<Record<string, string>>,
) => {
  const client = new Client(
    { name: "debugger-lifecycle-test", version: "1" },
    { jsonSchemaValidator: createMcpSchemaValidation() },
  );
  const transport = new StreamableHTTPClientTransport(new URL(url), {
    requestInit: { headers },
    reconnectionOptions: {
      maxRetries: 0,
      maxReconnectionDelay: 1000,
      initialReconnectionDelay: 100,
      reconnectionDelayGrowFactor: 1.5,
    },
  });
  await client.connect(transport);
  onTestFinished(() => client.close());
  return { client, transport };
};
