import { expect, it } from "vitest";
import { parseX64dbgStatus, parseX64dbgModules } from "./parseX64dbgObservation.js";
import { x64dbgFixture } from "../../../tests/fixtures/x64dbgMcp.js";

it.each([
  ["status-paused", "paused", "4242", "0x140001000"],
  ["status-running", "running", "4242", null],
  ["status-locked", "locked", "4242", "0x140001000"],
  ["status-no-target", "no_target", null, null],
])(
  "normalizes %s without treating hints or PID labels as identity",
  async (name, state, pid, address) => {
    const raw = await x64dbgFixture(name as string);
    const result = parseX64dbgStatus(raw);
    expect(result.ok).toBe(true);
    if (!result.ok) throw result.error;
    expect(result.value.data.state).toBe(state);
    expect(result.value.data.pid).toBe(pid);
    expect(result.value.data.address).toBe(address);
    expect(result.value.rawResult).toEqual(raw);
    expect(result.value.limitations).toContain(
      "pid_and_labels_do_not_verify_native_target_identity",
    );
  },
);

it.each(["malformed-content", "modules-no-target"])(
  "preserves failed %s payloads in typed diagnostics",
  async (name) => {
    const raw = await x64dbgFixture(name);
    const result = parseX64dbgStatus(raw);
    expect(result.ok).toBe(false);
    if (result.ok) throw new Error("invalid response accepted");
    expect(result.error._tag).toBe(
      name === "modules-no-target" ? "ProviderAdapterError" : "AnalysisProtocolError",
    );
    expect(result.error.diagnostics?.raw_result).toEqual(raw);
  },
);

it.each([
  "isDebugging: true\nisRunning: false\npid: 4242\nstatus: RUNNING",
  "isDebugging: true\nisRunning: true\npid: 4294967296\nstatus: RUNNING",
  "isDebugging: true\nisRunning: true\npid: 4242\npid: 4243\nstatus: RUNNING",
  "isDebugging: true\nisRunning: false\npid: 4242\nstatus: PAUSED\ncurrentAddress: 0x10000000000000000\ncurrentModule: fixture.exe\nstackPointer: 0x100",
])("refuses contradictory, duplicate or out-of-range state fields: %s", (text) => {
  const result = parseX64dbgStatus({ content: [{ type: "text", text }] });
  expect(result.ok).toBe(false);
  if (!result.ok) expect(result.error._tag).toBe("AnalysisProtocolError");
});

it.each(["modules-events-state", "modules-partial"])(
  "keeps %s module data and unknown completeness",
  async (name) => {
    const raw = await x64dbgFixture(name);
    const result = parseX64dbgModules(raw);
    expect(result.ok).toBe(true);
    if (!result.ok) throw result.error;
    expect(result.value.data.coverage).toBe("unknown");
    expect(result.value.data.modules[0]).toEqual({
      base: "0x140000000",
      size: "0x2000",
      path: "C:\\fixture\\synthetic.exe",
    });
    expect(result.value.data.modules).toHaveLength(name === "modules-events-state" ? 2 : 1);
    expect(result.value.data.appendedState).toBe(name === "modules-events-state" ? "paused" : null);
    expect(result.value.rawResult).toEqual(raw);
    expect(result.value.limitations).toContain("producer_does_not_attest_inventory_completeness");
  },
);

it("retains valid rows around malformed or overflowing rows without inventing coverage", () => {
  const result = parseX64dbgModules({
    content: [
      {
        type: "text",
        text: "0xFFFFFFFFFFFFF000 | 0x1000 | C:\\wide | name.dll\ntruncated row\n0xFFFFFFFFFFFFFFFF | 0x2 | overflow.dll\n",
      },
    ],
  });
  expect(result.ok).toBe(true);
  if (!result.ok) throw result.error;
  expect(result.value.data).toEqual({
    modules: [{ base: "0xFFFFFFFFFFFFF000", size: "0x1000", path: "C:\\wide | name.dll" }],
    coverage: "partial",
    appendedState: null,
  });
});
