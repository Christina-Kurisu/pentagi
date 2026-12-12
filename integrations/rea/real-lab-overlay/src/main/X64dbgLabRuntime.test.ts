import { writeFile, chmod } from "node:fs/promises";
import { join } from "node:path";
import { expect, it, onTestFinished } from "vitest";
import { startX64dbgLab } from "./X64dbgLabRuntime.js";
import {
  debuggerOwner,
  debuggerClient,
} from "../../tests/fixtures/debuggerLifecycle.js";
import {
  startX64dbgMock,
  x64dbgFixture,
  X64DBG_TEST_TOKEN,
} from "../../tests/fixtures/x64dbgMcp.js";

it.each([
  "normal",
  "no acknowledgement",
  "foreign endpoint",
  "missing PID",
  "readable credential",
  "duplicate",
  "shared credential",
])(
  "starts the fixed-owner lab only with valid %s configuration",
  async (mode) => {
    const owner = await debuggerOwner();
    const peer = await startX64dbgMock({
      status: () => x64dbgFixture("status-locked"),
    });
    const credential = join(owner.root, "downstream-token");
    await writeFile(
      credential,
      mode === "shared credential"
        ? "synthetic-lifecycle-credential-0000000000000000000000000000000000\n"
        : X64DBG_TEST_TOKEN,
      { mode: 0o600 },
    );
    if (mode === "readable credential") await chmod(credential, 0o640);
    const config = {
      version: 1,
      profile: "rea_lab",
      transport: "direct_qemu_tcp",
      acknowledge_plaintext_lab: mode !== "no acknowledgement",
      endpoint:
        mode === "foreign endpoint" ? "http://192.0.2.1:9094/" : peer.endpoint,
      credential_file: credential,
      owner_file: owner.path,
      expected_pid: mode === "missing PID" ? "0" : "4242",
      port: 0,
      checkpoint: join(owner.root, "checkpoint.json"),
    };
    const path = join(owner.root, "lab.json");
    let raw = JSON.stringify(config);
    if (mode === "duplicate")
      raw = raw.replace('"version":1', '"version":1,"version":1');
    await writeFile(path, raw, { mode: 0o600 });
    if (mode !== "normal") {
      let failure: unknown;
      try {
        const unexpected = await startX64dbgLab(path);
        onTestFinished(() => unexpected.runtime.close({}));
      } catch (cause) {
        failure = cause;
      }
      expect(failure).toMatchObject({ _tag: "AnalysisInputError" });
      expect(peer.requests).toEqual([]);
      return;
    }
    const selected = await startX64dbgLab(path);
    onTestFinished(() => selected.runtime.close({}));
    const { client } = await debuggerClient(selected.endpoint, owner.headers);
    const observed = await client.callTool({
      name: "observe_debugger_modules",
      arguments: {},
    });
    expect(observed.isError).not.toBe(true);
    expect(JSON.stringify(observed)).toContain("observed_unverified");
    expect(JSON.stringify(observed)).not.toContain(X64DBG_TEST_TOKEN);
    expect(
      peer.requests
        .filter((request) => request.rpc === "tools/call")
        .map((request) => request.tool),
    ).toEqual(["GetDebugState", "ListModules", "GetDebugState"]);
    await selected.runtime.close({});
    expect(selected.runtime.state()).toMatchObject({
      phase: "closed",
      pending: [],
    });
  },
);
