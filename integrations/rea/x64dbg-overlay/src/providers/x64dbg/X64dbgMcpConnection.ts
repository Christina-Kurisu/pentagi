import { randomUUID } from "node:crypto";
import { isIP } from "node:net";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/client";
import { OwnedMcpClient } from "../../process/OwnedMcpClient.js";
import { AnalysisCleanupLease } from "../../resources/index.js";
import { ProviderCleanupError } from "../../domain/providerCleanupError.js";
import { ProviderAdapterError } from "../../domain/providerAdapterError.js";
import { AnalysisInputError, OwnerCancellation } from "../../domain/analysisErrorCore.js";
import type { AnalysisError } from "../../domain/analysisErrorBase.js";
import { err, ok, type Result } from "../../domain/result.js";
import type { JsonValue } from "../../domain/jsonValue.js";
import type { DebuggerConnectionIdentity } from "../../domain/debuggerObservation.js";
import { validateMcpHttpResponse, MCP_HTTP_MAX_MESSAGE_BYTES } from "../Utf8McpResponse.js";

const READ_TOOLS = ["GetDebugState", "ListModules"] as const;
export type X64dbgRead = (typeof READ_TOOLS)[number];
const permittedRead = (name: string): name is X64dbgRead =>
  READ_TOOLS.some((read) => read === name);
export interface X64dbgConnectionOptions {
  readonly endpoint: string;
  readonly token: string;
  readonly timeoutMs: number;
}

export const x64dbgFailure = (
  operation: string,
  reason: string,
  outcome: "not_dispatched" | "unknown" = "not_dispatched",
): ProviderAdapterError =>
  new ProviderAdapterError("x64dbg", operation, {
    userMessage:
      "The x64dbg observation connection is unavailable. Ask the operator to review it; no repair or automatic replay was attempted.",
    diagnostics: { reason, outcome },
  });

/** Owns only an authenticated local HTTP connection, never the debugger process. */
export class X64dbgMcpConnection {
  readonly #client = new OwnedMcpClient(
    { name: "rea-x64dbg-observation", version: "1" },
    { versionNegotiation: { mode: "legacy" } },
  );
  readonly #transport: StreamableHTTPClientTransport;
  readonly #lifetime = new AbortController();
  readonly #lease: AnalysisCleanupLease;
  readonly #endpoint: string;
  readonly #timeoutMs: number;
  readonly #generation = randomUUID();
  readonly #redact: (input: unknown) => JsonValue;
  #state: "new" | "connecting" | "connected" | "sealed" = "new";
  #active: Promise<unknown> | undefined;
  #expectedTool: X64dbgRead | undefined;
  #attempted = false;
  #lastRequestID: string | undefined;
  #initialized = false;
  #catalogRequests = 0;
  #clientClosed = false;
  #transportClosed = false;
  #identity: DebuggerConnectionIdentity | undefined;

  constructor(options: X64dbgConnectionOptions) {
    let endpoint: URL;
    try {
      endpoint = new URL(options.endpoint);
    } catch {
      throw new AnalysisInputError("Select an absolute x64dbg mock HTTP endpoint");
    }
    const host = endpoint.hostname.replace(/^\[|\]$/gu, "");
    if (
      endpoint.protocol !== "http:" ||
      !(host === "::1" || (isIP(host) === 4 && host.startsWith("127."))) ||
      endpoint.username ||
      endpoint.password ||
      endpoint.search ||
      endpoint.hash ||
      !Number.isSafeInteger(options.timeoutMs) ||
      options.timeoutMs < 1 ||
      !/^[A-Za-z0-9._~+/-]{32,4094}={0,2}$/u.test(options.token)
    )
      throw new AnalysisInputError(
        "The x64dbg observation profile requires a literal loopback HTTP endpoint, a dedicated credential and a positive deadline",
      );
    this.#endpoint = endpoint.href;
    this.#timeoutMs = options.timeoutMs;
    const token = options.token;
    this.#redact = (input) =>
      JSON.parse(
        JSON.stringify(input).split(token).join("[redacted transport credential]"),
      ) as JsonValue;
    this.#transport = new StreamableHTTPClientTransport(endpoint, {
      requestInit: { headers: { Authorization: `Bearer ${token}` }, redirect: "error" },
      reconnectionOptions: {
        maxRetries: 0,
        initialReconnectionDelay: 1000,
        maxReconnectionDelay: 1000,
        reconnectionDelayGrowFactor: 1,
      },
      onInsufficientScope: "throw",
      fetch: async (input, init) => {
        if (String(input) !== this.#endpoint || this.#state === "sealed")
          throw x64dbgFailure("transport", "sealed_or_foreign_destination");
        if (init?.method === "GET") return new Response(null, { status: 405 });
        if (init?.method !== "POST" || typeof init.body !== "string")
          throw x64dbgFailure("transport", "unsupported_transport_request");
        const message = JSON.parse(init.body) as {
          id?: unknown;
          method?: string;
          params?: { name?: string };
        };
        const id = message.id === undefined ? undefined : JSON.stringify(message.id);
        if (id !== undefined && id === this.#lastRequestID)
          throw x64dbgFailure("transport", "replay_refused");
        const method = message.method;
        if (method === "initialize") {
          if (this.#state !== "connecting" || this.#initialized)
            throw x64dbgFailure("connect", "initialize_replay_refused");
          this.#initialized = true;
        } else if (method === "tools/list") {
          if (this.#state !== "connecting" || ++this.#catalogRequests > 32)
            throw x64dbgFailure("catalog", "catalog_phase_or_page_limit");
        } else if (method === "tools/call") {
          if (
            this.#state !== "connected" ||
            this.#attempted ||
            this.#expectedTool === undefined ||
            message.params?.name !== this.#expectedTool ||
            !permittedRead(this.#expectedTool)
          )
            throw x64dbgFailure("observe", "unapproved_or_replayed_tool");
          this.#attempted = true;
        } else if (method !== "notifications/initialized" && method !== "notifications/cancelled")
          throw x64dbgFailure("transport", "unapproved_rpc_method");
        this.#lastRequestID = id;
        const signal = AbortSignal.any([
          this.#lifetime.signal,
          AbortSignal.timeout(this.#timeoutMs),
          ...(init.signal == null ? [] : [init.signal]),
        ]);
        const response = await fetch(input, { ...init, redirect: "error", signal });
        if (!response.ok) {
          await response.body?.cancel();
          throw x64dbgFailure(
            method ?? "transport",
            `http_${response.status}`,
            this.#attempted ? "unknown" : "not_dispatched",
          );
        }
        if (
          response.ok &&
          response.status !== 202 &&
          !/^application\/json(?:\s*;|$)/iu.test(response.headers.get("content-type") ?? "")
        ) {
          await response.body?.cancel();
          throw x64dbgFailure("transport", "unqualified_response_media_type", "unknown");
        }
        return validateMcpHttpResponse(
          response,
          () => {
            this.seal();
            void this.#transport.close().catch(() => undefined);
          },
          { label: "x64dbg MCP", maxMessageBytes: MCP_HTTP_MAX_MESSAGE_BYTES },
        );
      },
    });
    this.#lease = AnalysisCleanupLease.forCloseOwner(
      {
        close: () => this.#dispose(),
        get cleanupResources() {
          return ["x64dbg HTTP connection"];
        },
      },
      this.#endpoint,
    );
  }

  identity(): DebuggerConnectionIdentity | undefined {
    return this.#identity === undefined ? undefined : { ...this.#identity };
  }
  seal(): void {
    this.#state = "sealed";
    this.#lifetime.abort(OwnerCancellation.ownerClosed);
  }

  connect(signal?: AbortSignal): Promise<Result<void, AnalysisError>> {
    if (signal?.aborted)
      return Promise.resolve(err(x64dbgFailure("connect", "cancelled_before_dispatch")));
    if (this.#state !== "new" || this.#active !== undefined)
      return Promise.resolve(err(x64dbgFailure("connect", "connection_not_new")));
    this.#state = "connecting";
    return this.#track(async () => {
      try {
        await this.#client.connect(this.#transport, {
          timeout: this.#timeoutMs,
          signal: this.#requestSignal(signal),
        });
        const server = this.#client.getServerVersion();
        if (
          server?.name !== "x64dbg-MCP Server" ||
          server.version !== "1.9" ||
          this.#transport.protocolVersion !== "2024-11-05"
        )
          throw x64dbgFailure("connect", "incompatible_identity_or_protocol");
        const names = new Set<string>(),
          cursors = new Set<string>();
        let cursor: string | undefined;
        do {
          const page = await this.#client.request(
            { method: "tools/list", params: cursor === undefined ? {} : { cursor } },
            {
              timeout: this.#timeoutMs,
              signal: this.#requestSignal(signal),
            },
          );
          for (const tool of page.tools) {
            if (names.has(tool.name) || names.size >= 1024)
              throw x64dbgFailure("catalog", "duplicate_or_excess_tools");
            names.add(tool.name);
            if (permittedRead(tool.name)) {
              const schema = tool.inputSchema;
              if (
                tool.outputSchema !== undefined ||
                schema.type !== "object" ||
                Object.keys(schema.properties ?? {}).length !== 0 ||
                (schema.required?.length ?? 0) !== 0 ||
                Object.keys(schema).some(
                  (key) =>
                    ![
                      "type",
                      "properties",
                      "required",
                      "additionalProperties",
                      "$schema",
                      "description",
                      "title",
                    ].includes(key),
                )
              )
                throw x64dbgFailure("catalog", "incompatible_read_schema");
            }
          }
          cursor = page.nextCursor;
          if (cursor !== undefined) {
            if (cursors.has(cursor)) throw x64dbgFailure("catalog", "cursor_cycle");
            cursors.add(cursor);
          }
        } while (cursor !== undefined);
        if (
          !names.has("GetDebugState") ||
          !names.has("ListModules") ||
          this.#lifetime.signal.aborted ||
          signal?.aborted
        )
          throw x64dbgFailure("connect", "missing_reads_or_cancelled_startup");
        this.#identity = Object.freeze({
          endpoint: this.#endpoint,
          connectionGeneration: this.#generation,
          serverName: server.name,
          serverVersion: server.version,
          protocol: this.#transport.protocolVersion,
        });
        this.#state = "connected";
        return ok(undefined);
      } catch (cause: unknown) {
        this.seal();
        if (cause instanceof ProviderAdapterError) return err(cause);
        return err(
          x64dbgFailure(
            "connect",
            signal?.aborted ? "cancelled" : "connect_or_catalog_failed",
            "unknown",
          ),
        );
      }
    });
  }

  read(name: X64dbgRead, signal?: AbortSignal): Promise<Result<JsonValue, AnalysisError>> {
    if (
      this.#state !== "connected" ||
      this.#active !== undefined ||
      signal?.aborted ||
      !permittedRead(name)
    )
      return Promise.resolve(
        err(x64dbgFailure(name, "not_connected_busy_cancelled_or_unapproved")),
      );
    this.#expectedTool = name;
    this.#attempted = false;
    return this.#track(async () => {
      try {
        const result = await this.#client.callTool(
          { name, arguments: {} },
          {
            timeout: this.#timeoutMs,
            signal: this.#requestSignal(signal),
          },
        );
        if (this.#lifetime.signal.aborted || signal?.aborted)
          throw x64dbgFailure(name, "cancelled_after_dispatch", "unknown");
        return ok(this.#redact(result));
      } catch (cause: unknown) {
        this.seal();
        if (cause instanceof ProviderAdapterError) return err(cause);
        return err(
          x64dbgFailure(
            name,
            signal?.aborted ? "cancelled_after_dispatch" : "protocol_or_transport_failure",
            this.#attempted ? "unknown" : "not_dispatched",
          ),
        );
      } finally {
        this.#expectedTool = undefined;
      }
    });
  }

  #requestSignal(caller: AbortSignal | undefined): AbortSignal {
    return caller === undefined
      ? this.#lifetime.signal
      : AbortSignal.any([this.#lifetime.signal, caller]);
  }

  #track<Value>(
    run: () => Promise<Result<Value, AnalysisError>>,
  ): Promise<Result<Value, AnalysisError>> {
    const pending = Promise.resolve().then(run);
    this.#active = pending;
    return pending.finally(() => {
      if (this.#active === pending) this.#active = undefined;
    });
  }

  async close(): Promise<void> {
    this.seal();
    await this.#active;
    await this.#lease.release();
  }

  async #dispose(): Promise<void> {
    const failures: unknown[] = [];
    if (!this.#clientClosed) {
      try {
        const attached = this.#client.transport === this.#transport;
        await this.#client.close();
        this.#clientClosed = true;
        if (attached) this.#transportClosed = true;
      } catch (cause: unknown) {
        failures.push(cause);
      }
    }
    if (!this.#transportClosed) {
      try {
        await this.#transport.close();
        this.#transportClosed = true;
      } catch (cause: unknown) {
        failures.push(cause);
      }
    }
    if (failures.length !== 0) {
      const failure = new ProviderCleanupError(
        "x64dbg",
        [this.#endpoint],
        { reason: "local_connection_cleanup_unconfirmed" },
        { operation: "close_x64dbg_connection" },
      ).bindCleanupResourceOwner(this.#lease);
      this.#lease.bindCleanupError(failure);
      throw failure;
    }
  }
}
