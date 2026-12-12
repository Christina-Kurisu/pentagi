import { expect, it, onTestFinished } from "vitest";
import { DebuggerObservationService } from "../application/DebuggerObservationService.js";
import { createDebuggerObservationServerForService } from "./createDebuggerObservationServer.js";
import { ToolResultDelivery } from "./ToolResultDelivery.js";
import { serveStreamableHttp } from "./http/serveStreamableHttp.js";
import { readRetainedEvidenceResource } from "./retainedEvidenceResource.js";
import {
  connectedDebuggerMock,
  debuggerEvidenceProvider,
} from "../../tests/fixtures/debuggerSemantic.js";
import { debuggerClient } from "../../tests/fixtures/debuggerLifecycle.js";

it("offers an advertised exact reader when the debugger resource exceeds one response", async () => {
  const { port, peer } = await connectedDebuggerMock();
  const service = new DebuggerObservationService(
    port,
    debuggerEvidenceProvider,
  );
  const observed = await service.modules();
  if (!observed.ok) throw observed.error;
  const server = createDebuggerObservationServerForService(
    service,
    new ToolResultDelivery(4096),
  );
  const listener = await serveStreamableHttp({
    host: "127.0.0.1",
    port: 0,
    createMcpServer: () => server,
  });
  onTestFinished(() => listener.close());
  const { client } = await debuggerClient(listener.url, {});
  const catalog = await client.listTools();
  const template = await client.listResourceTemplates();
  expect(template.resourceTemplates[0]?.description).toContain(
    "read_debugger_evidence",
  );
  const failure = await client
    .readResource({ uri: `rea://evidence/${observed.value.evidence_id}` })
    .catch((cause: unknown) => cause);
  expect(failure).toMatchObject({
    data: {
      reason: "response-budget",
      next: {
        operation: "read_debugger_evidence",
        arguments: { evidence_id: observed.value.evidence_id, offset: 0 },
      },
    },
  });
  const next = (
    failure as {
      data: {
        next: {
          operation: string;
          arguments: { evidence_id: string; offset: number; limit: number };
        };
      };
    }
  ).data.next;
  expect(catalog.tools.some((tool) => tool.name === next.operation)).toBe(true);
  let offset: number | null = 0,
    pages = 0,
    exact = "";
  const count = peer.requests.length;
  while (offset !== null && pages++ < 1000) {
    const page = await client.callTool({
      name: next.operation,
      arguments: { ...next.arguments, offset },
    });
    expect(page.isError).not.toBe(true);
    expect(page._meta).toMatchObject({
      provenance: { untrusted_content: true },
    });
    const content = page.structuredContent as {
      text: string;
      next_offset: number | null;
    };
    exact += content.text;
    offset = content.next_offset;
  }
  expect(offset).toBeNull();
  expect(pages).toBeGreaterThan(1);
  expect(exact).toBe(JSON.stringify(observed.value));
  expect(peer.requests).toHaveLength(count);
  const missing = await client
    .readResource({ uri: "rea://evidence/missing" })
    .catch((cause: unknown) => cause);
  expect(String(missing)).toContain("matching checkpoint");
  expect(String(missing)).not.toContain("get_evidence_bundle");
});

it("retains the native resource recovery for callers using the default catalog", () => {
  expect(() =>
    readRetainedEvidenceResource(
      new URL("rea://evidence/missing"),
      "missing",
      undefined,
      4096,
    ),
  ).toThrow("get_evidence_bundle");
});
