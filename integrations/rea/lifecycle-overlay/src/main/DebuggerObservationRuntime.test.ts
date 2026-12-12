import { join } from "node:path";
import { chmod, readFile, writeFile, symlink, unlink } from "node:fs/promises";
import { expect, it, onTestFinished, vi, describe } from "vitest";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/client";
import { DebuggerObservationRuntime } from "./DebuggerObservationRuntime.js";
import { X64dbgObservationAdapter } from "../providers/x64dbg/X64dbgObservationAdapter.js";
import { IntegratedAdmission } from "../server/http/integratedAdmission.js";
import { OwnedStagedOutput } from "../filesystem/OwnedStagedOutput.js";
import { EvidenceMcpServerCore } from "../server/EvidenceMcpServerCore.js";
import { evidenceSchema } from "../domain/evidence.js";
import {
  debuggerOwner,
  debuggerClient,
} from "../../tests/fixtures/debuggerLifecycle.js";
import {
  startX64dbgMock,
  X64DBG_TEST_TOKEN,
  x64dbgFixture,
} from "../../tests/fixtures/x64dbgMcp.js";
import { phaseGate } from "../../tests/support/lifecycleHarness.js";

const provider = {
  id: "x64dbg",
  name: "x64dbg MCP observation",
  version: "1.9",
};
const adapter = (endpoint: string) =>
  new X64dbgObservationAdapter({
    endpoint,
    token: X64DBG_TEST_TOKEN,
    timeoutMs: 5000,
    expectedPid: "4242",
  });

describe.skipIf(process.platform !== "linux")(
  "fixed-owner debugger runtime",
  () => {
    it("retains references across session replacement and denies stale or foreign access", async () => {
      const peer = await startX64dbgMock();
      const owner = await debuggerOwner();
      const runtime = new DebuggerObservationRuntime(
        adapter(peer.endpoint),
        provider,
        owner.admission,
      );
      onTestFinished(() => runtime.close());
      const url = await runtime.start({});
      const first = await debuggerClient(url, owner.headers);
      const observed = await first.client.callTool({
        name: "observe_debugger_modules",
        arguments: {},
      });
      const parent = evidenceSchema.parse(observed.structuredContent);
      const stale = first.transport.sessionId;
      const second = await debuggerClient(url, owner.headers);
      const before = peer.requests.length;
      for (const id of [parent.evidence_id, ...parent.evidence_links]) {
        const resource = await second.client.readResource({
          uri: `rea://evidence/${id}`,
        });
        const content = resource.contents[0];
        if (content === undefined || !("text" in content))
          throw new Error("retained record missing");
        expect(JSON.parse(content.text)).toEqual(runtime.evidence(id));
      }
      const probe = (headers: Record<string, string>) =>
        fetch(url, {
          method: "POST",
          headers: {
            ...headers,
            "Content-Type": "application/json",
            Accept: "application/json, text/event-stream",
          },
          body: JSON.stringify({
            jsonrpc: "2.0",
            id: 91,
            method: "tools/call",
            params: {
              name: "read_debugger_evidence",
              arguments: {
                evidence_id: parent.evidence_id,
                offset: 0,
                limit: 256,
              },
            },
          }),
        });
      expect(
        (
          await probe({
            ...owner.headers,
            "Mcp-Session-Id": stale ?? "missing",
          })
        ).status,
      ).toBe(404);
      expect(
        (
          await probe({
            ...owner.headers,
            "X-Pentagi-Flow": "42",
            "Mcp-Session-Id": second.transport.sessionId ?? "missing",
          })
        ).status,
      ).toBe(403);
      expect(peer.requests).toHaveLength(before);
      await runtime.close();
      expect(runtime.state()).toMatchObject({ phase: "closed", pending: [] });
      await expect(runtime.start({})).rejects.toThrow("start only once");
    });

    it("closes during a held late handshake without acquiring a listener or replaying startup", async () => {
      const gate = phaseGate();
      const peer = await startX64dbgMock({ initialize: () => gate.hold() });
      const owner = await debuggerOwner();
      const port = adapter(peer.endpoint);
      const connect = vi.spyOn(port, "connect");
      const runtime = new DebuggerObservationRuntime(
        port,
        provider,
        owner.admission,
      );
      const started = runtime.start({}).catch((cause: unknown) => cause);
      try {
        await gate.reached(started, "downstream initialize held");
        await runtime.close();
        expect(await started).toMatchObject({ _tag: "ProviderAdapterError" });
        expect(connect.mock.calls[0]?.[0]?.aborted).toBe(true);
        expect(runtime.state()).toMatchObject({
          phase: "closed",
          endpoint: null,
          pending: [],
        });
        expect(peer.requests.map((r) => r.rpc)).toEqual(["initialize"]);
      } finally {
        gate.release();
        await runtime.close();
      }
    });

    it.each(["handover", "shutdown"])(
      "retains partial module observations during %s and ignores a late final reply",
      async (transition) => {
        const gate = phaseGate();
        let status = 0;
        const peer = await startX64dbgMock({
          status: async () => {
            if (++status === 3) await gate.hold();
            return x64dbgFixture("status-paused");
          },
        });
        const owner = await debuggerOwner();
        const runtime = new DebuggerObservationRuntime(
          adapter(peer.endpoint),
          provider,
          owner.admission,
        );
        const checkpoint = join(owner.root, "checkpoint.json");
        const url = await runtime.start({});
        const first = await debuggerClient(url, owner.headers);
        const prior = evidenceSchema.parse(
          (
            await first.client.callTool({
              name: "observe_debugger_status",
              arguments: {},
            })
          ).structuredContent,
        );
        const caller = new AbortController();
        const pending = first.client
          .callTool(
            { name: "observe_debugger_modules", arguments: {} },
            { signal: caller.signal },
          )
          .catch((cause: unknown) => cause);
        try {
          await gate.reached(pending, "final debugger status held");
          if (transition === "handover") {
            const second = await debuggerClient(url, owner.headers);
            const read = await second.client.callTool({
              name: "read_debugger_evidence",
              arguments: {
                evidence_id: prior.evidence_id,
                offset: 0,
                limit: 16384,
              },
            });
            expect(
              JSON.parse((read.structuredContent as { text: string }).text),
            ).toEqual(prior);
            const unavailable = await second.client.callTool({
              name: "observe_debugger_status",
              arguments: {},
            });
            expect(unavailable.isError).toBe(true);
          }
          await runtime.close({
            checkpoint: { path: checkpoint, overwrite: false },
          });
          const saved = JSON.parse(await readFile(checkpoint, "utf8"));
          const failed = saved.records.find(
            (record: { operation: string }) =>
              record.operation === "observe_debugger_modules",
          );
          expect(failed).toMatchObject({
            normalized_result: { outcome: "failed_or_unknown" },
            raw_result: {
              reason: "post_observation_status_failed",
              outcome: "unknown",
              retained_before: await x64dbgFixture("status-paused"),
              retained_modules: await x64dbgFixture("modules-events-state"),
            },
          });
          const bytes = await readFile(checkpoint, "utf8");
          gate.release();
          caller.abort("superseded request has no reply");
          await pending;
          expect(await readFile(checkpoint, "utf8")).toBe(bytes);
          expect(runtime.evidence(prior.evidence_id)).toEqual(prior);
          expect(
            peer.requests
              .filter((r) => r.rpc === "tools/call")
              .map((r) => r.tool),
          ).toEqual([
            "GetDebugState",
            "GetDebugState",
            "ListModules",
            "GetDebugState",
          ]);
          expect(runtime.state()).toMatchObject({
            phase: "closed",
            pending: [],
          });
        } finally {
          caller.abort();
          gate.release();
          await pending;
          await runtime.close();
        }
      },
    );

    it.each([
      "foreign flow",
      "stale generation",
      "changed content",
      "public file",
      "symlink",
      "missing",
    ])("refuses %s restore before downstream initialization", async (kind) => {
      const peer = await startX64dbgMock();
      const owner = await debuggerOwner();
      const first = new DebuggerObservationRuntime(
        adapter(peer.endpoint),
        provider,
        owner.admission,
      );
      const checkpoint = join(owner.root, "checkpoint.json");
      await first.start({});
      await first.close({ checkpoint: { path: checkpoint, overwrite: false } });
      let selected = owner.admission;
      let path = checkpoint;
      if (kind === "foreign flow" || kind === "stale generation") {
        if (kind === "foreign flow") owner.config.owner.flow_id = "42";
        else owner.config.workspace.generation = "2";
        await writeFile(owner.path, JSON.stringify(owner.config));
        const loaded = await IntegratedAdmission.load(
          { REA_MCP_INTEGRATED_FILE: owner.path },
          process.platform,
        );
        if (!loaded.ok || loaded.value === undefined)
          throw new Error("test owner invalid");
        selected = loaded.value;
      }
      if (kind === "changed content") {
        const changed = JSON.parse(await readFile(checkpoint, "utf8"));
        changed.records[0].normalized_result.version = 2;
        await writeFile(checkpoint, JSON.stringify(changed));
      }
      if (kind === "public file") await chmod(checkpoint, 0o644);
      if (kind === "symlink") {
        path = join(owner.root, "checkpoint-link");
        await symlink(checkpoint, path);
      }
      if (kind === "missing") path = join(owner.root, "missing");
      const count = peer.requests.length;
      const second = new DebuggerObservationRuntime(
        adapter(peer.endpoint),
        provider,
        selected,
      );
      onTestFinished(() => second.close());
      const failed = await second
        .start({ restorePath: path })
        .catch((cause: unknown) => cause);
      expect(failed).toBeInstanceOf(Error);
      if (
        ["foreign flow", "stale generation", "changed content"].includes(kind)
      )
        expect(failed).toMatchObject({ _tag: "EvidenceIntegrityError" });
      else if (kind === "missing")
        expect(failed).toMatchObject({
          _tag: "EvidenceFileError",
          reason: "missing",
        });
      else expect(failed).toMatchObject({ _tag: "AnalysisInputError" });
      expect(second.state().phase).toBe("failed");
      expect(peer.requests).toHaveLength(count);
      await second.close();
      expect(second.state()).toMatchObject({ phase: "closed", pending: [] });
    });

    it("retains publication and completed peers across mixed cleanup failures and explicit retries", async () => {
      const peer = await startX64dbgMock();
      const owner = await debuggerOwner();
      const runtime = new DebuggerObservationRuntime(
        adapter(peer.endpoint),
        provider,
        owner.admission,
      );
      await runtime.start({});
      const path = join(owner.root, "checkpoint.json");
      const closeFile = OwnedStagedOutput.prototype.close;
      const closeTransport = StreamableHTTPClientTransport.prototype.close;
      let refuseFile = true,
        refusePort = true,
        fileAttempts = 0;
      const fileSpy = vi
        .spyOn(OwnedStagedOutput.prototype, "close")
        .mockImplementation(function (this: OwnedStagedOutput) {
          fileAttempts++;
          return refuseFile
            ? Promise.reject(new Error("held staged cleanup"))
            : closeFile.call(this);
        });
      const transportSpy = vi
        .spyOn(StreamableHTTPClientTransport.prototype, "close")
        .mockImplementation(function (this: StreamableHTTPClientTransport) {
          return refusePort
            ? Promise.reject(new Error("held connection cleanup"))
            : closeTransport.call(this);
        });
      const serverSpy = vi.spyOn(EvidenceMcpServerCore.prototype, "close");
      try {
        const aggregate = await runtime
          .close({ checkpoint: { path, overwrite: false } })
          .catch((cause: unknown) => cause);
        expect(aggregate).toMatchObject({
          cleanupIncomplete: true,
          cause: {
            errors: [
              {
                _tag: "EvidenceFileError",
                published: { path },
                cleanupIncomplete: true,
              },
              { cleanupIncomplete: true },
            ],
          },
        });
        const children = (aggregate as { cause: AggregateError }).cause.errors;
        const bytes = await readFile(path, "utf8");
        const snapshot = runtime.state();
        if (snapshot.checkpoint !== null)
          Object.assign(snapshot.checkpoint, { path: "caller-mutated" });
        expect(runtime.state().checkpoint?.path).toBe(path);
        expect(fileAttempts).toBe(1);
        expect(serverSpy).toHaveBeenCalledTimes(1);
        refuseFile = false;
        const again = await runtime.close().catch((cause: unknown) => cause);
        expect(again).toMatchObject({ cleanupIncomplete: true });
        expect(children[0]).toMatchObject({ cleanupIncomplete: false });
        expect(aggregate).toMatchObject({ cleanupIncomplete: true });
        expect(serverSpy).toHaveBeenCalledTimes(1);
        expect(fileAttempts).toBe(2);
        refusePort = false;
        await runtime.close();
        expect(aggregate).toMatchObject({ cleanupIncomplete: false });
        expect(children[1]).toMatchObject({ cleanupIncomplete: false });
        expect(await readFile(path, "utf8")).toBe(bytes);
        expect(fileAttempts).toBe(2);
        expect(serverSpy).toHaveBeenCalledTimes(1);
        expect(runtime.state()).toMatchObject({
          phase: "closed",
          checkpoint: { path },
          pending: [],
        });
        expect(
          peer.requests.filter((r) => r.rpc === "tools/call"),
        ).toHaveLength(0);
      } finally {
        refuseFile = false;
        refusePort = false;
        fileSpy.mockRestore();
        transportSpy.mockRestore();
        serverSpy.mockRestore();
        await runtime.close();
      }
    });

    it("preserves a published checkpoint when cancellation arrives inside final file cleanup", async () => {
      const peer = await startX64dbgMock();
      const owner = await debuggerOwner();
      const runtime = new DebuggerObservationRuntime(
        adapter(peer.endpoint),
        provider,
        owner.admission,
      );
      await runtime.start({});
      const path = join(owner.root, "checkpoint.json");
      const gate = phaseGate();
      const original = OwnedStagedOutput.prototype.close;
      const controller = new AbortController();
      const spy = vi
        .spyOn(OwnedStagedOutput.prototype, "close")
        .mockImplementation(async function (this: OwnedStagedOutput) {
          await gate.hold();
          return original.call(this);
        });
      const pending = runtime
        .close({
          checkpoint: { path, overwrite: false },
          signal: controller.signal,
        })
        .catch((cause: unknown) => cause);
      try {
        await gate.reached(pending, "post-publication staged cleanup held");
        expect(JSON.parse(await readFile(path, "utf8")).records).toHaveLength(
          1,
        );
        controller.abort("operator cancelled finalization");
        gate.release();
        expect(await pending).toMatchObject({
          _tag: "AnalysisCancelledError",
          diagnostics: { published_checkpoint: { path } },
        });
        expect(runtime.state()).toMatchObject({
          phase: "closing",
          checkpoint: { path },
        });
        const bytes = await readFile(path, "utf8");
        await runtime.close();
        expect(await readFile(path, "utf8")).toBe(bytes);
        expect(runtime.state()).toMatchObject({ phase: "closed", pending: [] });
      } finally {
        gate.release();
        spy.mockRestore();
        await runtime.close();
      }
    });
  },
);

it("preserves original records after checkpoint overwrite refusal and retries only the selected publication", async () => {
  const peer = await startX64dbgMock();
  const owner = await debuggerOwner();
  const runtime = new DebuggerObservationRuntime(
    adapter(peer.endpoint),
    provider,
    owner.admission,
  );
  const url = await runtime.start({});
  const { client } = await debuggerClient(url, owner.headers);
  const parent = evidenceSchema.parse(
    (await client.callTool({ name: "observe_debugger_modules", arguments: {} }))
      .structuredContent,
  );
  const path = join(owner.root, "checkpoint.json");
  await writeFile(path, "operator-selected existing file", { mode: 0o600 });
  const failure = await runtime
    .close({ checkpoint: { path, overwrite: false } })
    .catch((cause: unknown) => cause);
  expect(failure).toMatchObject({
    _tag: "EvidenceFileError",
    reason: "exists",
  });
  expect(await readFile(path, "utf8")).toBe("operator-selected existing file");
  expect(runtime.evidence(parent.evidence_id)).toEqual(parent);
  await expect(
    runtime.close({
      checkpoint: { path: join(owner.root, "other.json"), overwrite: false },
    }),
  ).rejects.toThrow("original absolute checkpoint selection");
  await unlink(path);
  await runtime.close();
  const saved = JSON.parse(await readFile(path, "utf8"));
  expect(
    saved.records.find(
      (record: { evidence_id: string }) =>
        record.evidence_id === parent.evidence_id,
    ),
  ).toEqual(parent);
  expect(runtime.state()).toMatchObject({ phase: "closed", pending: [] });
  expect(peer.requests.filter((r) => r.rpc === "tools/call")).toHaveLength(3);
});

it("retains records on cancellation before publication and completes an explicit close retry", async () => {
  const peer = await startX64dbgMock();
  const owner = await debuggerOwner();
  const runtime = new DebuggerObservationRuntime(
    adapter(peer.endpoint),
    provider,
    owner.admission,
  );
  const url = await runtime.start({});
  const { client } = await debuggerClient(url, owner.headers);
  const original = evidenceSchema.parse(
    (await client.callTool({ name: "observe_debugger_status", arguments: {} }))
      .structuredContent,
  );
  const path = join(owner.root, "checkpoint.json");
  const controller = new AbortController();
  controller.abort("cancel before publication");
  const result = await runtime
    .close({
      checkpoint: { path, overwrite: false },
      signal: controller.signal,
    })
    .catch((cause: unknown) => cause);
  expect(result).toMatchObject({ _tag: "AnalysisCancelledError" });
  await expect(readFile(path)).rejects.toMatchObject({ code: "ENOENT" });
  expect(runtime.evidence(original.evidence_id)).toEqual(original);
  expect(runtime.state().checkpoint).toBeNull();
  await runtime.close();
  expect(runtime.state()).toMatchObject({
    phase: "closed",
    checkpoint: { path },
  });
  expect(peer.requests.filter((r) => r.rpc === "tools/call")).toHaveLength(1);
});
