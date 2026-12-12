import { expect, it, onTestFinished } from "vitest";
import { X64dbgObservationAdapter } from "./X64dbgObservationAdapter.js";
import {
  startX64dbgMock,
  X64DBG_TEST_TOKEN,
  x64dbgFixture,
  awaitX64dbgPhase,
} from "../../../tests/fixtures/x64dbgMcp.js";

it.each(["status-running", "status-locked", "status-no-target", "wrong PID", "unselected PID"])(
  "blocks module reads for %s without executing readiness repair",
  async (mode) => {
    const peer = await startX64dbgMock({
      status: () => x64dbgFixture(mode.startsWith("status-") ? mode : "status-paused"),
    });
    const adapter = new X64dbgObservationAdapter({
      endpoint: peer.endpoint,
      token: X64DBG_TEST_TOKEN,
      timeoutMs: 5000,
      expectedPid: mode === "unselected PID" ? null : mode === "wrong PID" ? "4243" : "4242",
    });
    onTestFinished(() => adapter.close());
    expect((await adapter.connect()).ok).toBe(true);
    const result = await adapter.modules();
    expect(result.ok).toBe(true);
    if (!result.ok) throw result.error;
    expect(result.value.observation.data.disposition).toBe("blocked");
    expect(result.value.observation.data.inventory).toBeNull();
    expect(result.value).toMatchObject({
      identity: "unverified",
      processGeneration: null,
      debuggerGeneration: null,
    });
    expect(peer.requests.filter((x) => x.rpc === "tools/call").map((x) => x.tool)).toEqual([
      "GetDebugState",
    ]);
  },
);

it.each(["modules-events-state", "modules-partial"])(
  "preserves %s as an unverified observation between status reads",
  async (mode) => {
    const peer = await startX64dbgMock({ modules: () => x64dbgFixture(mode) });
    const adapter = new X64dbgObservationAdapter({
      endpoint: peer.endpoint,
      token: X64DBG_TEST_TOKEN,
      timeoutMs: 5000,
      expectedPid: "4242",
    });
    onTestFinished(() => adapter.close());
    expect((await adapter.connect()).ok).toBe(true);
    const result = await adapter.modules();
    expect(result.ok).toBe(true);
    if (!result.ok) throw result.error;
    expect(result.value.observation.data.disposition).toBe("observed_unverified");
    expect(result.value.observation.data.inventory?.data.coverage).toBe("unknown");
    expect(result.value.observation.data.inventory?.rawResult).toEqual(await x64dbgFixture(mode));
    expect(result.value).toMatchObject({
      identity: "unverified",
      processGeneration: null,
      debuggerGeneration: null,
    });
    expect(peer.requests.filter((x) => x.rpc === "tools/call").map((x) => x.tool)).toEqual([
      "GetDebugState",
      "ListModules",
      "GetDebugState",
    ]);
  },
);

it.each(["pid", "address", "state", "no target", "appended state"])(
  "detects a changed %s while retaining module data",
  async (mode) => {
    let reads = 0;
    const peer = await startX64dbgMock({
      status: async () => {
        const value = (await x64dbgFixture("status-paused")) as {
          content: { type: string; text: string }[];
        };
        if (++reads === 1) return value;
        if (mode === "no target") return x64dbgFixture("status-no-target");
        if (mode === "state") return x64dbgFixture("status-running");
        if (mode === "pid")
          value.content[0]!.text = value.content[0]!.text.replace("pid: 4242", "pid: 4243");
        if (mode === "address")
          value.content[0]!.text = value.content[0]!.text.replace(
            "currentAddress: 0x140001000",
            "currentAddress: 0x140002000",
          );
        return value;
      },
      modules: async () => {
        const value = (await x64dbgFixture("modules-events-state")) as {
          content: { type: string; text: string }[];
        };
        if (mode === "appended state")
          value.content[2]!.text = "[state] RUNNING — call WaitForPause before inspecting";
        return value;
      },
    });
    const adapter = new X64dbgObservationAdapter({
      endpoint: peer.endpoint,
      token: X64DBG_TEST_TOKEN,
      timeoutMs: 5000,
      expectedPid: "4242",
    });
    onTestFinished(() => adapter.close());
    expect((await adapter.connect()).ok).toBe(true);
    const result = await adapter.modules();
    expect(result.ok).toBe(true);
    if (result.ok) {
      expect(result.value.observation.data.disposition).toBe("changed");
      expect(result.value.observation.data.inventory?.data.modules).toHaveLength(2);
      expect(result.value.identity).toBe("unverified");
    }
  },
);

it("returns tool errors and seals malformed normalized replies", async () => {
  let malformed = false;
  const peer = await startX64dbgMock({
    status: async () =>
      malformed
        ? {
            content: [
              {
                type: "text",
                text: "isDebugging: true\nisRunning: false\npid: 4242\nstatus: UNQUALIFIED",
              },
            ],
          }
        : await x64dbgFixture("modules-no-target"),
  });
  const adapter = new X64dbgObservationAdapter({
    endpoint: peer.endpoint,
    token: X64DBG_TEST_TOKEN,
    timeoutMs: 5000,
    expectedPid: "4242",
  });
  onTestFinished(() => adapter.close());
  expect((await adapter.connect()).ok).toBe(true);
  const error = await adapter.status();
  expect(error.ok).toBe(false);
  if (!error.ok) expect(error.error.diagnostics?.reason).toBe("tool_error");
  malformed = true;
  expect((await adapter.status()).ok).toBe(false);
  const count = peer.requests.length;
  expect((await adapter.status()).ok).toBe(false);
  expect(peer.requests).toHaveLength(count);
});

it("cancels a serialized in-flight read and closes only its local connection", async () => {
  let release = (): void => undefined;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  const peer = await startX64dbgMock({
    status: async () => {
      await gate;
      return x64dbgFixture("status-paused");
    },
  });
  const adapter = new X64dbgObservationAdapter({
    endpoint: peer.endpoint,
    token: X64DBG_TEST_TOKEN,
    timeoutMs: 5000,
    expectedPid: "4242",
  });
  onTestFinished(() => adapter.close());
  expect((await adapter.connect()).ok).toBe(true);
  try {
    const controller = new AbortController();
    const pending = adapter.status(controller.signal);
    await awaitX64dbgPhase(() => peer.requests.some((x) => x.rpc === "tools/call"));
    expect((await adapter.modules()).ok).toBe(false);
    controller.abort();
    const cancelledAt = performance.now();
    expect((await pending).ok).toBe(false);
    expect(performance.now() - cancelledAt).toBeLessThan(3000);
    release();
    await adapter.close();
    expect(peer.requests.filter((x) => x.rpc === "tools/call").map((x) => x.tool)).toEqual([
      "GetDebugState",
    ]);
  } finally {
    release();
  }
});

it.each(["modules-no-target", "malformed-content"])(
  "stops after a failed module read: %s",
  async (mode) => {
    const peer = await startX64dbgMock({ modules: () => x64dbgFixture(mode) });
    const adapter = new X64dbgObservationAdapter({
      endpoint: peer.endpoint,
      token: X64DBG_TEST_TOKEN,
      timeoutMs: 5000,
      expectedPid: "4242",
    });
    onTestFinished(() => adapter.close());
    expect((await adapter.connect()).ok).toBe(true);
    const result = await adapter.modules();
    expect(result.ok).toBe(false);
    if (!result.ok) expect(result.error._tag).toBe("ProviderAdapterError");
    expect(peer.requests.filter((x) => x.rpc === "tools/call").map((x) => x.tool)).toEqual([
      "GetDebugState",
      "ListModules",
    ]);
  },
);

it("retains a returned inventory when the final status read fails", async () => {
  let statuses = 0;
  const peer = await startX64dbgMock({
    status: () => x64dbgFixture(++statuses === 1 ? "status-paused" : "malformed-content"),
  });
  const adapter = new X64dbgObservationAdapter({
    endpoint: peer.endpoint,
    token: X64DBG_TEST_TOKEN,
    timeoutMs: 5000,
    expectedPid: "4242",
  });
  onTestFinished(() => adapter.close());
  expect((await adapter.connect()).ok).toBe(true);
  const result = await adapter.modules();
  expect(result.ok).toBe(false);
  if (!result.ok) {
    expect(result.error.diagnostics?.reason).toBe("post_observation_status_failed");
    expect(result.error.diagnostics?.retained_before).toEqual(await x64dbgFixture("status-paused"));
    expect(result.error.diagnostics?.retained_modules).toEqual(
      await x64dbgFixture("modules-events-state"),
    );
  }
  expect(peer.requests.filter((x) => x.rpc === "tools/call").map((x) => x.tool)).toEqual([
    "GetDebugState",
    "ListModules",
    "GetDebugState",
  ]);
});
