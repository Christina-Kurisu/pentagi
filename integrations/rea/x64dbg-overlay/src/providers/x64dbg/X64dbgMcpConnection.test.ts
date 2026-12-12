import { expect, it, onTestFinished, vi } from "vitest";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/client";
import { X64dbgMcpConnection, type X64dbgRead } from "./X64dbgMcpConnection.js";
import {
  startX64dbgMock,
  X64DBG_TEST_TOKEN,
  awaitX64dbgPhase,
} from "../../../tests/fixtures/x64dbgMcp.js";

it("negotiates the selected protocol and allows only named empty-argument reads", async () => {
  const peer = await startX64dbgMock({
    catalog: (cursor) =>
      cursor === undefined
        ? { tools: [{ name: "ListModules", inputSchema: { type: "object" } }], nextCursor: "two" }
        : {
            tools: [
              { name: "GetDebugState", inputSchema: { type: "object" } },
              { name: "ExecuteCommand", inputSchema: { type: "object" } },
            ],
          },
  });
  const connection = new X64dbgMcpConnection({
    endpoint: peer.endpoint,
    token: X64DBG_TEST_TOKEN,
    timeoutMs: 5000,
  });
  onTestFinished(() => connection.close());
  expect((await connection.connect()).ok).toBe(true);
  expect(connection.identity()).toMatchObject({
    protocol: "2024-11-05",
    serverName: "x64dbg-MCP Server",
    serverVersion: "1.9",
  });
  expect((await connection.read("ExecuteCommand" as X64dbgRead)).ok).toBe(false);
  expect((await connection.read("GetDebugState")).ok).toBe(true);
  expect((await connection.read("ListModules")).ok).toBe(true);
  expect(
    peer.requests.filter((x) => x.rpc === "tools/call").map((x) => [x.tool, x.arguments]),
  ).toEqual([
    ["GetDebugState", {}],
    ["ListModules", {}],
  ]);
  expect(peer.requests.some((x) => x.method !== "POST")).toBe(false);
});

it.each(["identity", "protocol", "missing reads", "cursor cycle", "schema"])(
  "refuses %s before any native read",
  async (mode) => {
    const peer = await startX64dbgMock({
      ...(mode === "identity" ? { version: "unqualified" } : {}),
      ...(mode === "protocol" ? { protocol: "2025-11-25" } : {}),
      ...(mode === "missing reads" ? { catalog: () => ({ tools: [] }) } : {}),
      ...(mode === "cursor cycle" ? { catalog: () => ({ tools: [], nextCursor: "cycle" }) } : {}),
      ...(mode === "schema"
        ? {
            catalog: () => ({
              tools: [
                {
                  name: "GetDebugState",
                  inputSchema: { type: "object", properties: { command: { type: "string" } } },
                },
              ],
            }),
          }
        : {}),
    });
    const connection = new X64dbgMcpConnection({
      endpoint: peer.endpoint,
      token: X64DBG_TEST_TOKEN,
      timeoutMs: 5000,
    });
    onTestFinished(() => connection.close());
    const connected = await connection.connect();
    expect(connected.ok).toBe(false);
    if (!connected.ok)
      expect(connected.error.diagnostics?.reason).toBe(
        mode === "identity" || mode === "protocol"
          ? "incompatible_identity_or_protocol"
          : mode === "schema"
            ? "incompatible_read_schema"
            : mode === "cursor cycle"
              ? "cursor_cycle"
              : "missing_reads_or_cancelled_startup",
      );
    expect((await connection.read("GetDebugState")).ok).toBe(false);
    expect(peer.requests.filter((x) => x.rpc === "tools/call")).toHaveLength(0);
  },
);

it.each(["unauthorized", "disconnect", "malformed", "invalid_utf8", "redirect"] as const)(
  "contains %s without replay or unauthenticated fallback",
  async (fault) => {
    const options: Parameters<typeof startX64dbgMock>[0] = {};
    const peer = await startX64dbgMock(options);
    const connection = new X64dbgMcpConnection({
      endpoint: peer.endpoint,
      token: X64DBG_TEST_TOKEN,
      timeoutMs: 1000,
    });
    onTestFinished(() => connection.close());
    expect((await connection.connect()).ok).toBe(true);
    options.fault = fault;
    const result = await connection.read("GetDebugState");
    expect(result.ok).toBe(false);
    if (!result.ok) {
      expect(JSON.stringify(result.error)).not.toContain(X64DBG_TEST_TOKEN);
      expect(result.error.diagnostics?.outcome).toBe("unknown");
    }
    expect((await connection.read("GetDebugState")).ok).toBe(false);
    expect(peer.requests.filter((x) => x.rpc === "tools/call")).toHaveLength(1);
  },
);

it("redacts only the known transport credential from returned data", async () => {
  const peer = await startX64dbgMock({
    status: async () => ({
      content: [{ type: "text", text: `token-name preserved; ${X64DBG_TEST_TOKEN}` }],
    }),
  });
  const connection = new X64dbgMcpConnection({
    endpoint: peer.endpoint,
    token: X64DBG_TEST_TOKEN,
    timeoutMs: 5000,
  });
  onTestFinished(() => connection.close());
  expect((await connection.connect()).ok).toBe(true);
  const result = await connection.read("GetDebugState");
  expect(result.ok).toBe(true);
  if (result.ok)
    expect(result.value).toEqual({
      content: [{ type: "text", text: "token-name preserved; [redacted transport credential]" }],
    });
});

it("seals a cancelled late handshake and refuses concurrent reads", async () => {
  let release = (): void => undefined;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  const peer = await startX64dbgMock({ initialize: () => gate });
  const connection = new X64dbgMcpConnection({
    endpoint: peer.endpoint,
    token: X64DBG_TEST_TOKEN,
    timeoutMs: 5000,
  });
  onTestFinished(() => connection.close());
  try {
    const controller = new AbortController();
    const pending = connection.connect(controller.signal);
    await awaitX64dbgPhase(() => peer.requests.some((x) => x.rpc === "initialize"));
    expect((await connection.read("GetDebugState")).ok).toBe(false);
    controller.abort();
    const cancelledAt = performance.now();
    expect((await pending).ok).toBe(false);
    expect(performance.now() - cancelledAt).toBeLessThan(3000);
    release();
    await connection.close();
    expect(connection.identity()).toBeUndefined();
    expect((await connection.connect()).ok).toBe(false);
  } finally {
    release();
  }
});

it("retains failed local cleanup and releases its claim only after a successful retry", async () => {
  const peer = await startX64dbgMock();
  const connection = new X64dbgMcpConnection({
    endpoint: peer.endpoint,
    token: X64DBG_TEST_TOKEN,
    timeoutMs: 5000,
  });
  onTestFinished(() => connection.close());
  expect((await connection.connect()).ok).toBe(true);
  const original = StreamableHTTPClientTransport.prototype.close;
  let fail = true;
  const spy = vi
    .spyOn(StreamableHTTPClientTransport.prototype, "close")
    .mockImplementation(function (this: StreamableHTTPClientTransport) {
      return fail ? Promise.reject(new Error("synthetic close failure")) : original.call(this);
    });
  try {
    const failure = await connection.close().catch((error: unknown) => error);
    expect(failure).toMatchObject({ _tag: "ProviderAdapterError", cleanupIncomplete: true });
    expect((await connection.read("GetDebugState")).ok).toBe(false);
    fail = false;
    await connection.close();
    expect(failure).toMatchObject({ cleanupIncomplete: false });
  } finally {
    fail = false;
    spy.mockRestore();
    await connection.close();
  }
});

it.each([
  { endpoint: "http://192.0.2.1/", token: X64DBG_TEST_TOKEN, timeoutMs: 5000 },
  { endpoint: "http://localhost/", token: X64DBG_TEST_TOKEN, timeoutMs: 5000 },
  { endpoint: "http://127.0.0.1/?secret=unqualified", token: X64DBG_TEST_TOKEN, timeoutMs: 5000 },
  { endpoint: "http://user:secret@127.0.0.1/", token: X64DBG_TEST_TOKEN, timeoutMs: 5000 },
  { endpoint: "http://127.0.0.1/", token: "short", timeoutMs: 5000 },
  { endpoint: "http://127.0.0.1/", token: X64DBG_TEST_TOKEN, timeoutMs: 0 },
])("refuses out-of-profile operator connection input before networking", (options) => {
  expect(() => new X64dbgMcpConnection(options)).toThrow("literal loopback HTTP endpoint");
});

it("expires an unanswered read without replaying it", async () => {
  let release = (): void => undefined;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  const peer = await startX64dbgMock({
    status: async () => {
      await gate;
      return { content: [{ type: "text", text: "late" }] };
    },
  });
  const connection = new X64dbgMcpConnection({
    endpoint: peer.endpoint,
    token: X64DBG_TEST_TOKEN,
    timeoutMs: 500,
  });
  onTestFinished(() => connection.close());
  expect((await connection.connect()).ok).toBe(true);
  try {
    const requestedAt = performance.now();
    const pending = connection.read("GetDebugState");
    await awaitX64dbgPhase(() => peer.requests.some((x) => x.rpc === "tools/call"));
    const result = await pending;
    expect(performance.now() - requestedAt).toBeGreaterThanOrEqual(300);
    expect(performance.now() - requestedAt).toBeLessThan(2000);
    expect(result.ok).toBe(false);
    if (!result.ok) expect(result.error.diagnostics?.outcome).toBe("unknown");
    expect((await connection.read("GetDebugState")).ok).toBe(false);
    expect(peer.requests.filter((x) => x.rpc === "tools/call")).toHaveLength(1);
  } finally {
    release();
  }
});
