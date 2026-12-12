import { chmod, symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { request as httpRequest } from "node:http";
import {
  Client,
  StreamableHTTPClientTransport,
} from "@modelcontextprotocol/client";
import { describe, expect, it, onTestFinished } from "vitest";
import { z } from "zod";
import { createTestTempDirectory } from "../../../tests/fixtures/temporaryDirectory.js";
import { RequestTrackingMcpServer } from "../RequestTrackingMcpServer.js";
import { serveStreamableHttp } from "./serveStreamableHttp.js";
import { IntegratedAdmission } from "./integratedAdmission.js";

const token =
  "synthetic-fixed-owner-credential-00000000000000000000000000000000";
const scope = {
  "X-Pentagi-Tenant": "lab",
  "X-Pentagi-User": "7",
  "X-Pentagi-Flow": "41",
  "X-Pentagi-Workspace": "workspace-a",
  "X-Pentagi-Instance": "instance-a",
  "X-Pentagi-Generation": "1",
};
const authorized = { ...scope, Authorization: `Bearer ${token}` };
const load = (environment: Readonly<NodeJS.ProcessEnv>) =>
  IntegratedAdmission.load(environment, process.platform);
const configured = async () => {
  const root = await createTestTempDirectory("rea-integrated-admission-");
  const path = join(root, "owner.json");
  const credential = join(root, "token");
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
  await writeFile(credential, token + "\n", { mode: 0o600 });
  await writeFile(path, JSON.stringify(config), { mode: 0o600 });
  return { root, path, credential, config };
};

describe.skipIf(process.platform !== "linux")(
  "fixed-owner Linux admission",
  () => {
    it.each([
      "blank path",
      "relative path",
      "missing file",
      "malformed",
      "unknown version",
      "unknown field",
      "invalid tenant",
      "zero user",
      "leading zero generation",
      "oversized flow",
      "unsafe generation",
      "relative credential",
      "public configuration",
      "public credential",
      "configuration symlink",
      "credential symlink",
      "missing credential",
      "short credential",
      "invalid UTF-8",
      "oversized configuration",
      "oversized credential",
    ])(
      "refuses integrated configuration %s without exposing its values",
      async (name) => {
        const f = await configured();
        let path = f.path;
        if (name === "blank path") path = "";
        if (name === "relative path") path = "owner.json";
        if (name === "missing file") path = join(f.root, "absent");
        if (name === "unknown version") f.config.version = 2;
        if (name === "unknown field")
          Object.assign(f.config, { extra: "forbidden" });
        if (name === "invalid tenant")
          f.config.owner.tenant_id = "Foreign-Tenant";
        if (name === "zero user") f.config.owner.user_id = "0";
        if (name === "leading zero generation")
          f.config.workspace.generation = "01";
        if (name === "oversized flow")
          f.config.owner.flow_id = "9223372036854775808";
        if (name === "unsafe generation")
          f.config.workspace.generation = "18446744073709551616";
        if (name === "relative credential") f.config.credential_file = "token";
        if (name === "missing credential")
          f.config.credential_file = join(f.root, "absent");
        if (name === "credential symlink") {
          f.config.credential_file = join(f.root, "token-link");
          await symlink(f.credential, f.config.credential_file);
        }
        await writeFile(f.path, JSON.stringify(f.config));
        if (name === "malformed") await writeFile(f.path, "{private-value");
        if (name === "oversized configuration")
          await writeFile(f.path, " ".repeat(16385));
        if (name === "invalid UTF-8")
          await writeFile(f.credential, Buffer.from([255]));
        if (name === "short credential") await writeFile(f.credential, "short");
        if (name === "oversized credential")
          await writeFile(f.credential, "x".repeat(4097));
        if (name === "public configuration") await chmod(f.path, 0o644);
        if (name === "public credential") await chmod(f.credential, 0o644);
        if (name === "configuration symlink") {
          path = join(f.root, "config-link");
          await symlink(f.path, path);
        }
        const result = await load({
          REA_MCP_INTEGRATED_FILE: path,
        });
        expect(result.ok).toBe(false);
        if (!result.ok) {
          expect(result.error._tag).toBe("ConfigurationError");
          const serialized = JSON.stringify(result.error);
          expect(serialized).not.toContain(token);
          expect(serialized).not.toContain(f.root);
          expect(serialized).not.toContain("private-value");
        }
      },
    );

    it("keeps admission opt-in and accepts exact decimal identities beyond JavaScript safe integers", async () => {
      expect(await load({})).toEqual({
        ok: true,
        value: undefined,
      });
      const f = await configured();
      f.config.owner.user_id = "9223372036854775807";
      f.config.workspace.generation = "18446744073709551615";
      await writeFile(f.path, JSON.stringify(f.config));
      const loaded = await load({
        REA_MCP_INTEGRATED_FILE: f.path,
      });
      expect(loaded.ok).toBe(true);
      if (!loaded.ok || loaded.value === undefined)
        throw new Error("owner configuration refused");
      const request = new Request("http://127.0.0.1/mcp", {
        headers: {
          ...authorized,
          "X-Pentagi-User": "9223372036854775807",
          "X-Pentagi-Generation": "18446744073709551615",
        },
      });
      expect(loaded.value.refuse(request)).toBeUndefined();
    });

    it("fences all listener routes before effects and retains the fixed owner through session replacement", async () => {
      const f = await configured();
      const loaded = await load({
        REA_MCP_INTEGRATED_FILE: f.path,
      });
      if (!loaded.ok || loaded.value === undefined)
        throw new Error("owner configuration refused");
      let calls = 0,
        reads = 0,
        routes = 0,
        shutdowns = 0;
      const server = new RequestTrackingMcpServer({
        name: "fixed-owner-fixture",
        version: "1",
      });
      server.registerTool("observe", { inputSchema: z.object({}) }, () => {
        calls += 1;
        return { content: [{ type: "text", text: "original-observation" }] };
      });
      server.registerResource("retained", "rea://evidence/retained", {}, () => {
        reads += 1;
        return {
          contents: [
            { uri: "rea://evidence/retained", text: "original-observation" },
          ],
        };
      });
      server.server.onclose = () => {
        shutdowns += 1;
      };
      const served = await serveStreamableHttp({
        host: "127.0.0.1",
        port: 0,
        integratedAdmission: loaded.value,
        createMcpServer: () => server,
        routes: [
          {
            method: "GET",
            path: "/retained",
            handle: () => {
              routes += 1;
              return new Response("original-observation");
            },
          },
        ],
      });
      onTestFinished(() => served.close());
      const open = async () => {
        const transport = new StreamableHTTPClientTransport(
          new URL(served.url),
          {
            requestInit: { headers: authorized },
            fetch: async (url, init) => {
              const response = await fetch(url, init);
              if (response.ok) {
                expect(
                  response.headers.get("X-Pentagi-Workspace-Profile"),
                ).toBe("fixed-owner-v1");
                for (const [name, value] of Object.entries(scope))
                  expect(response.headers.get(name)).toBe(value);
              }
              return response;
            },
          },
        );
        const client = new Client({ name: "approved-flow", version: "1" });
        onTestFinished(() => client.close());
        await client.connect(transport);
        return { transport, client };
      };
      const first = await open();
      const oldSession = first.transport.sessionId;
      expect(
        (await first.client.callTool({ name: "observe", arguments: {} }))
          .content,
      ).toEqual([{ type: "text", text: "original-observation" }]);
      const attempts = [
        { method: "POST", rpc: "initialize" },
        { method: "POST", rpc: "tools/list" },
        { method: "POST", rpc: "tools/call" },
        { method: "POST", rpc: "resources/read" },
        { method: "DELETE" },
        { method: "GET" },
        { method: "GET", path: "/retained" },
        { method: "GET", path: "/unknown" },
      ];
      for (const altered of [
        "Authorization",
        ...Object.keys(scope),
        "X-Pentagi-Workspace-Profile",
      ]) {
        for (const attempt of attempts) {
          const headers = new Headers({
            ...authorized,
            accept: "application/json, text/event-stream",
            "content-type": "application/json",
          });
          headers.set(altered, "foreign");
          if (attempt.rpc !== "initialize")
            headers.set("mcp-session-id", oldSession ?? "absent");
          const response = await fetch(
            new URL(attempt.path ?? "/mcp", served.url),
            {
              method: attempt.method,
              headers,
              signal: AbortSignal.timeout(5000),
              ...(attempt.rpc === undefined
                ? {}
                : {
                    body: JSON.stringify({
                      jsonrpc: "2.0",
                      id: 9,
                      method: attempt.rpc,
                      params: {
                        name: "observe",
                        arguments: {},
                        uri: "rea://evidence/retained",
                      },
                    }),
                  }),
            },
          );
          expect(
            response.status,
            `${altered} ${attempt.method} ${attempt.rpc ?? attempt.path}`,
          ).toBe(altered === "Authorization" ? 401 : 403);
          expect(await response.text()).not.toContain("original-observation");
        }
      }
      const duplicates = await new Promise<number>((resolve, reject) => {
        const request = httpRequest(
          new URL("/retained", served.url),
          {
            headers: {
              ...authorized,
              Authorization: [authorized.Authorization, "Bearer foreign"],
            },
          },
          (response) => {
            response.resume();
            response.once("end", () => resolve(response.statusCode ?? 0));
            response.once("error", reject);
          },
        );
        request.setTimeout(5000, () =>
          request.destroy(new Error("duplicate-header request timed out")),
        );
        request.once("error", reject);
        request.end();
      });
      expect(duplicates).toBe(401);
      const anonymous = await fetch(served.url, {
        headers: { "mcp-session-id": oldSession ?? "absent" },
      });
      expect(anonymous.status).toBe(401);
      await anonymous.text();
      expect({ calls, reads, routes, shutdowns }).toEqual({
        calls: 1,
        reads: 0,
        routes: 0,
        shutdowns: 0,
      });
      f.config.owner.flow_id = "42";
      await writeFile(f.path, JSON.stringify(f.config));
      await writeFile(
        f.credential,
        "replacement-fixed-owner-credential-0000000000000000000000000000",
      );
      const foreign = await fetch(new URL("/retained", served.url), {
        headers: { ...authorized, "X-Pentagi-Flow": "42" },
      });
      expect(foreign.status).toBe(403);
      await foreign.text();
      expect(
        (await first.client.callTool({ name: "observe", arguments: {} }))
          .isError,
      ).not.toBe(true);
      const second = await open();
      expect(second.transport.sessionId).not.toBe(oldSession);
      const stale = await fetch(served.url, {
        method: "DELETE",
        headers: { ...authorized, "mcp-session-id": oldSession ?? "absent" },
      });
      expect(stale.status).toBe(404);
      await stale.text();
      const retained = await second.client.readResource({
        uri: "rea://evidence/retained",
      });
      expect(retained.contents).toEqual([
        { uri: "rea://evidence/retained", text: "original-observation" },
      ]);
      const plain = await fetch(new URL("/retained", served.url), {
        headers: authorized,
      });
      expect(await plain.text()).toBe("original-observation");
      expect({ calls, reads, routes, shutdowns }).toEqual({
        calls: 2,
        reads: 1,
        routes: 1,
        shutdowns: 0,
      });
    });

    it("refuses an integrated non-loopback bind before constructing the server", async () => {
      const f = await configured();
      const loaded = await load({
        REA_MCP_INTEGRATED_FILE: f.path,
      });
      if (!loaded.ok || loaded.value === undefined)
        throw new Error("owner configuration refused");
      let constructed = false;
      await expect(
        serveStreamableHttp({
          host: "0.0.0.0",
          port: 0,
          integratedAdmission: loaded.value,
          createMcpServer: () => {
            constructed = true;
            return new RequestTrackingMcpServer({
              name: "unreachable",
              version: "1",
            });
          },
        }),
      ).rejects.toThrow("Integrated MCP requires a literal loopback bind");
      expect(constructed).toBe(false);
    });
  },
);
