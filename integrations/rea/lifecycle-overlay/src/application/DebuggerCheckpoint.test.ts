import { expect, it } from "vitest";
import { DebuggerObservationService } from "./DebuggerObservationService.js";
import { createDebuggerCheckpoint } from "./DebuggerCheckpoint.js";
import {
  connectedDebuggerMock,
  debuggerEvidenceProvider,
} from "../../tests/fixtures/debuggerSemantic.js";
import { phaseGate } from "../../tests/support/lifecycleHarness.js";
import { x64dbgFixture } from "../../tests/fixtures/x64dbgMcp.js";

const binding = {
  "X-Pentagi-Workspace-Profile": "fixed-owner-v1",
  "X-Pentagi-Tenant": "lab",
  "X-Pentagi-User": "7",
  "X-Pentagi-Flow": "41",
  "X-Pentagi-Workspace": "workspace-a",
  "X-Pentagi-Instance": "instance-a",
  "X-Pentagi-Generation": "1",
};

it("restores original native IDs and complete source records without debugger reads", async () => {
  const { port, peer } = await connectedDebuggerMock();
  const first = new DebuggerObservationService(port, debuggerEvidenceProvider);
  const observed = await first.modules();
  if (!observed.ok) throw observed.error;
  const checkpoint = first.checkpoint(binding);
  expect(checkpoint.records).toHaveLength(5);
  const original = [
    observed.value,
    ...observed.value.evidence_links.map((id) => first.evidence(id)),
  ];
  const restored = new DebuggerObservationService(
    port,
    debuggerEvidenceProvider,
  );
  expect(restored.restoreCheckpoint(checkpoint, binding)).toEqual({
    ok: true,
    value: undefined,
  });
  expect(
    original.map((record) => restored.evidence(record!.evidence_id)),
  ).toEqual(original);
  expect(restored.restoreCheckpoint(checkpoint, binding)).toMatchObject({
    ok: false,
    error: { _tag: "AnalysisInputError" },
  });
  expect(peer.requests.filter((r) => r.rpc === "tools/call")).toHaveLength(3);
});

it.each([
  "foreign flow",
  "stale generation",
  "changed content",
  "missing source",
  "ordinary bundle",
])("refuses %s checkpoint atomically", async (kind) => {
  const { port } = await connectedDebuggerMock();
  const first = new DebuggerObservationService(port, debuggerEvidenceProvider);
  const observed = await first.modules();
  if (!observed.ok) throw observed.error;
  let checkpoint: unknown = first.checkpoint(binding);
  let selected = { ...binding };
  if (kind === "foreign flow") selected["X-Pentagi-Flow"] = "42";
  if (kind === "stale generation") selected["X-Pentagi-Generation"] = "2";
  if (kind === "changed content") {
    const changed = JSON.parse(JSON.stringify(checkpoint));
    changed.records.find(
      (record: { operation: string }) =>
        record.operation === "observe_debugger_modules",
    ).normalized_result.identity = "verified";
    checkpoint = changed;
  }
  if (kind === "missing source")
    checkpoint = createDebuggerCheckpoint([observed.value], binding);
  if (kind === "ordinary bundle") checkpoint = { records: [observed.value] };
  const restored = new DebuggerObservationService(
    port,
    debuggerEvidenceProvider,
  );
  expect(restored.restoreCheckpoint(checkpoint, selected)).toMatchObject({
    ok: false,
    error: { _tag: "EvidenceIntegrityError" },
  });
  expect(restored.evidence(observed.value.evidence_id)).toBeUndefined();
  expect(
    restored.restoreCheckpoint(first.checkpoint(binding), binding).ok,
  ).toBe(true);
});

it("refuses checkpoint and restore during an admitted observation", async () => {
  const gate = phaseGate();
  const { port } = await connectedDebuggerMock({
    status: async () => {
      await gate.hold();
      return x64dbgFixture("status-paused");
    },
  });
  const service = new DebuggerObservationService(
    port,
    debuggerEvidenceProvider,
  );
  const pending = service.status();
  try {
    await gate.reached(pending, "status reply held");
    expect(() => service.checkpoint(binding)).toThrow(
      "Drain debugger observations",
    );
    expect(
      service.restoreCheckpoint(createDebuggerCheckpoint([], binding), binding),
    ).toMatchObject({ ok: false, error: { _tag: "AnalysisInputError" } });
  } finally {
    gate.release();
  }
  const result = await pending;
  expect(result.ok).toBe(true);
  expect(service.checkpoint(binding).records).toHaveLength(2);
});
