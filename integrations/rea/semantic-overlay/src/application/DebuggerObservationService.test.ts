import { expect, it } from "vitest";
import { DebuggerObservationService } from "./DebuggerObservationService.js";
import {
  connectedDebuggerMock,
  debuggerEvidenceProvider,
} from "../../tests/fixtures/debuggerSemantic.js";
import { x64dbgFixture } from "../../tests/fixtures/x64dbgMcp.js";

it("retains original status with external authority and unknown subject", async () => {
  const { port } = await connectedDebuggerMock();
  const service = new DebuggerObservationService(
    port,
    debuggerEvidenceProvider,
  );
  const result = await service.status();
  expect(result.ok).toBe(true);
  if (!result.ok) throw result.error;
  const e = result.value;
  expect(e).toMatchObject({
    operation: "observe_debugger_status",
    confidence: "observed",
    authority: "external-service",
    subject: { identity: { kind: "unknown", reason: "not-observed" } },
    normalized_result: {
      identity: "unverified",
      processGeneration: null,
      debuggerGeneration: null,
      observation: {
        data: {
          state: "paused",
          pid: "4242",
          address: "0x140001000",
          module: "synthetic.exe",
          stackPointer: "0x100000",
        },
      },
    },
  });
  expect(e.raw_result).toEqual(await x64dbgFixture("status-paused"));
  expect(service.evidence(e.evidence_id)).toEqual(e);
  const repeated = await service.status();
  if (!repeated.ok) throw repeated.error;
  expect(repeated.value.evidence_id).not.toBe(e.evidence_id);
  expect(repeated.value.raw_result).toEqual(e.raw_result);
});

it("retains the module parent and three original ordered sources without promoting coverage", async () => {
  const { port } = await connectedDebuggerMock();
  const service = new DebuggerObservationService(
    port,
    debuggerEvidenceProvider,
  );
  const result = await service.modules();
  expect(result.ok).toBe(true);
  if (!result.ok) throw result.error;
  const parent = result.value;
  expect(parent).toMatchObject({
    operation: "observe_debugger_modules",
    confidence: "derived",
    authority: "external-service",
    subject: {
      identity: { kind: "unknown", reason: "derived-from-linked-evidence" },
    },
    normalized_result: {
      identity: "unverified",
      observation: {
        data: {
          disposition: "observed_unverified",
          inventory: {
            data: {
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
            },
          },
        },
      },
    },
  });
  const children = parent.evidence_links.map((id) => service.evidence(id));
  expect(children).toHaveLength(3);
  expect(children.map((e) => e?.parameters.phase)).toEqual([
    "before",
    "inventory",
    "after",
  ]);
  expect(children.map((e) => e?.raw_result)).toEqual([
    await x64dbgFixture("status-paused"),
    await x64dbgFixture("modules-events-state"),
    await x64dbgFixture("status-paused"),
  ]);
  expect(parent.raw_result).toEqual(children.map((e) => e?.raw_result));
  expect(
    children.every(
      (e) =>
        e?.subject.identity.kind === "unknown" &&
        e.authority === "external-service",
    ),
  ).toBe(true);
});

it.each(["blocked", "partial", "changed"])(
  "preserves %s module disposition and sources",
  async (kind) => {
    let status = 0;
    const { port, peer } = await connectedDebuggerMock({
      status: () =>
        x64dbgFixture(
          kind === "blocked"
            ? "status-no-target"
            : kind === "changed" && status++ > 0
              ? "status-running"
              : "status-paused",
        ),
      modules: async () =>
        kind === "partial"
          ? {
              content: [
                {
                  type: "text",
                  text: "0x140000000 | 0x2000 | C:\\fixture\\synthetic.exe\ninvalid row\n",
                },
              ],
            }
          : x64dbgFixture("modules-events-state"),
    });
    const service = new DebuggerObservationService(
      port,
      debuggerEvidenceProvider,
    );
    const result = await service.modules();
    expect(result.ok).toBe(true);
    if (!result.ok) throw result.error;
    expect(result.value.normalized_result).toMatchObject({
      identity: "unverified",
      observation: {
        data: {
          disposition: kind === "partial" ? "observed_unverified" : kind,
        },
      },
    });
    if (kind === "partial")
      expect(result.value.normalized_result).toMatchObject({
        observation: { data: { inventory: { data: { coverage: "partial" } } } },
      });
    expect(result.value.evidence_links).toHaveLength(
      kind === "blocked" ? 1 : 3,
    );
    expect(
      peer.requests.filter((r) => r.rpc === "tools/call").map((r) => r.tool),
    ).toEqual(
      kind === "blocked"
        ? ["GetDebugState"]
        : ["GetDebugState", "ListModules", "GetDebugState"],
    );
  },
);

it("retains failed final status diagnostics as partial Evidence without replay", async () => {
  let status = 0;
  const { port, peer } = await connectedDebuggerMock({
    status: () =>
      x64dbgFixture(status++ === 0 ? "status-paused" : "modules-no-target"),
  });
  const service = new DebuggerObservationService(
    port,
    debuggerEvidenceProvider,
  );
  const result = await service.modules();
  expect(result.ok).toBe(false);
  if (result.ok) throw new Error("failure expected");
  expect(result.error).toMatchObject({
    _tag: "ProviderAdapterError",
    diagnostics: {
      reason: "post_observation_status_failed",
      outcome: "unknown",
    },
  });
  const e = result.error.partialObservation;
  expect(e).toMatchObject({
    operation: "observe_debugger_modules",
    normalized_result: { outcome: "failed_or_unknown" },
    raw_result: {
      retained_before: await x64dbgFixture("status-paused"),
      retained_modules: await x64dbgFixture("modules-events-state"),
    },
  });
  if (e === undefined || !("evidence_id" in e))
    throw new Error("partial Evidence missing");
  expect(service.evidence(e.evidence_id)).toEqual(e);
  expect(peer.requests.filter((r) => r.rpc === "tools/call")).toHaveLength(3);
});

it("pages exact retained JSON including Unicode and refuses unavailable records", async () => {
  const raw = (await x64dbgFixture("status-paused")) as object;
  const { port, peer } = await connectedDebuggerMock({
    status: async () => ({ ...raw, untrusted: "🙂漢字".repeat(3000) }),
  });
  const service = new DebuggerObservationService(
    port,
    debuggerEvidenceProvider,
  );
  const result = await service.status();
  if (!result.ok) throw result.error;
  const id = result.value.evidence_id;
  let offset: number | null = 0;
  let text = "";
  let pages = 0;
  while (offset !== null && pages++ < 1000) {
    const page = service.read(id, offset, 73);
    if (!page.ok) throw page.error;
    const value = page.value as {
      text: string;
      next_offset: number | null;
      units: string;
    };
    expect(value.units).toBe("utf16-code-units");
    expect(value.text.length).toBeLessThanOrEqual(73);
    text += value.text;
    offset = value.next_offset;
  }
  expect(offset).toBeNull();
  expect(pages).toBeGreaterThan(1);
  expect(JSON.parse(text)).toEqual(result.value);
  expect(service.read(id, text.length + 1, 1)).toMatchObject({
    ok: false,
    error: { _tag: "AnalysisInputError" },
  });
  expect(service.read("missing", 0, 1)).toMatchObject({
    ok: false,
    error: { _tag: "AnalysisInputError" },
  });
  expect(peer.requests.filter((r) => r.rpc === "tools/call")).toHaveLength(1);
});
