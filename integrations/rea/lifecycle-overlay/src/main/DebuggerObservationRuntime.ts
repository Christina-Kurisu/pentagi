import { HOST_PLATFORM } from "../platform/HostPlatform.js";
import { isAbsolute } from "node:path";
import { lstat } from "node:fs/promises";
import type { DebuggerObservationPort } from "../ports/DebuggerObservationPort.js";
import type { Evidence, EvidenceProvider } from "../domain/evidence.js";
import {
  EvidenceFileError,
  type PublishedEvidenceFile,
} from "../domain/evidenceErrors.js";
import {
  AnalysisInputError,
  cancelledBy,
  OwnerCancellation,
} from "../domain/analysisErrorCore.js";
import { ProviderCleanupError } from "../domain/providerCleanupError.js";
import {
  ArtifactResourceScope,
  fileAccessFailureReason,
} from "../resources/index.js";
import {
  readImmutableEvidenceBundle,
  writeEvidenceBundle,
} from "../application/EvidenceBundleFiles.js";
import { DebuggerObservationService } from "../application/DebuggerObservationService.js";
import { createDebuggerObservationServerForService } from "../server/createDebuggerObservationServer.js";
import {
  serveStreamableHttp,
  type StreamableHttpServer,
} from "../server/http/serveStreamableHttp.js";
import type { IntegratedAdmission } from "../server/http/integratedAdmission.js";
import type { EvidenceBundle } from "../domain/evidenceBundle.js";

interface CheckpointPlan {
  readonly path: string;
  readonly overwrite: boolean;
}

/** A trusted local owner; protocol-session replacement never reconnects its port. */
export class DebuggerObservationRuntime {
  readonly #files = new ArtifactResourceScope();
  readonly #lifetime = new AbortController();
  readonly #service: DebuggerObservationService;
  readonly #server: ReturnType<
    typeof createDebuggerObservationServerForService
  >;
  #listener: StreamableHttpServer | undefined;
  #startAttempt: Promise<string> | undefined;
  #closeAttempt: Promise<void> | undefined;
  #closing = false;
  #startFailed = false;
  #closed = false;
  #prepared = false;
  #portClosed = false;
  #listenerClosed = false;
  #serverClosed = false;
  #filesClosed = false;
  #filesNeedRetry = false;
  #checkpointPlan: CheckpointPlan | undefined;
  #checkpointBundle: EvidenceBundle | undefined;
  #published: PublishedEvidenceFile | undefined;

  constructor(
    private readonly port: DebuggerObservationPort,
    provider: EvidenceProvider,
    private readonly admission: IntegratedAdmission,
  ) {
    this.#service = new DebuggerObservationService(port, provider);
    this.#server = createDebuggerObservationServerForService(this.#service);
  }

  state() {
    return {
      phase: this.#closed
        ? "closed"
        : this.#closing
          ? "closing"
          : this.#listener === undefined
            ? this.#startFailed
              ? "failed"
              : this.#startAttempt === undefined
                ? "new"
                : "starting"
            : "ready",
      endpoint: this.#listener?.url ?? null,
      checkpoint: this.#published === undefined ? null : { ...this.#published },
      pending: this.#closed
        ? []
        : [
            ...(!this.#prepared ? ["request-drain"] : []),
            ...(!this.#portClosed ? ["debugger-connection"] : []),
            ...(!this.#listenerClosed || !this.#serverClosed
              ? ["mcp-listener"]
              : []),
            ...(this.#checkpointPlan !== undefined &&
            this.#published === undefined
              ? ["checkpoint-publication"]
              : []),
            ...(!this.#filesClosed ? ["checkpoint-file-owners"] : []),
          ],
    };
  }

  evidence(id: string): Evidence | undefined {
    return this.#service.evidence(id);
  }

  start(
    options: { readonly port?: number; readonly restorePath?: string },
    signal?: AbortSignal,
  ): Promise<string> {
    if (this.#closing || this.#startAttempt !== undefined)
      return Promise.reject(
        new AnalysisInputError("Debugger runtime can start only once"),
      );
    const joined =
      signal === undefined
        ? this.#lifetime.signal
        : AbortSignal.any([signal, this.#lifetime.signal]);
    this.#startAttempt = Promise.resolve()
      .then(async () => {
        if (joined.aborted) throw cancelledBy("start_debugger_runtime", joined);
        if (options.restorePath !== undefined) {
          const path = options.restorePath;
          if (!isAbsolute(path))
            throw new AnalysisInputError(
              "Select an absolute debugger checkpoint path",
            );
          const info = await lstat(path).catch((cause: unknown) => {
            throw new EvidenceFileError(
              "read",
              fileAccessFailureReason(cause),
              { cause, path },
            );
          });
          if (
            !info.isFile() ||
            info.isSymbolicLink() ||
            HOST_PLATFORM.platform !== "linux" ||
            info.uid !== process.getuid?.() ||
            (info.mode & 0o077) !== 0
          )
            throw new AnalysisInputError(
              "Restore a private regular checkpoint owned by the serving Linux user",
            );
          const loaded = await readImmutableEvidenceBundle(
            path,
            joined,
            this.#files,
            "restore_debugger_checkpoint",
          );
          if (!loaded.ok) {
            this.#filesNeedRetry ||= loaded.error.cleanupIncomplete;
            throw loaded.error;
          }
          const restored = this.#service.restoreCheckpoint(
            loaded.value,
            this.admission.identity(),
          );
          if (!restored.ok) throw restored.error;
        }
        if (joined.aborted) throw cancelledBy("start_debugger_runtime", joined);
        const connected = await this.port.connect(joined);
        if (!connected.ok) throw connected.error;
        if (joined.aborted || this.#closing)
          throw cancelledBy("start_debugger_runtime", joined);
        this.#listener = await serveStreamableHttp({
          host: "127.0.0.1",
          port: options.port ?? 0,
          integratedAdmission: this.admission,
          createMcpServer: () => this.#server,
          closeInstance: false,
          signal: joined,
        });
        return this.#listener.url;
      })
      .catch((cause: unknown) => {
        this.#startFailed = true;
        throw cause;
      });
    return this.#startAttempt;
  }

  close(
    options: {
      readonly checkpoint?: CheckpointPlan;
      readonly signal?: AbortSignal;
    } = {},
  ): Promise<void> {
    const selected = options.checkpoint;
    if (
      selected !== undefined &&
      (!isAbsolute(selected.path) ||
        (this.#closing &&
          (selected.path !== this.#checkpointPlan?.path ||
            selected.overwrite !== this.#checkpointPlan.overwrite)))
    )
      return Promise.reject(
        new AnalysisInputError(
          "The close attempt retains its original absolute checkpoint selection",
        ),
      );
    if (!this.#closing)
      this.#checkpointPlan =
        selected === undefined ? undefined : { ...selected };
    this.#closing = true;
    this.#lifetime.abort(OwnerCancellation.ownerClosed);
    if (this.#closed) return Promise.resolve();
    if (this.#closeAttempt !== undefined) return this.#closeAttempt;
    const attempt = Promise.resolve().then(() =>
      this.#finishClose(options.signal),
    );
    this.#closeAttempt = attempt;
    void attempt.then(
      () => {
        this.#closeAttempt = undefined;
      },
      () => {
        this.#closeAttempt = undefined;
      },
    );
    return attempt;
  }

  async #finishClose(signal?: AbortSignal): Promise<void> {
    await this.#startAttempt?.catch(() => undefined);
    if (!this.#prepared) {
      await this.#listener?.prepareShutdown();
      this.#prepared = true;
    }
    const failures: unknown[] = [];
    let checkpointFailed = false;
    try {
      if (this.#filesNeedRetry) {
        await this.#files.retryCleanup();
        this.#filesNeedRetry = false;
      }
      if (this.#checkpointPlan !== undefined && this.#published === undefined) {
        this.#checkpointBundle ??= this.#service.checkpoint(
          this.admission.identity(),
        );
        const saved = await writeEvidenceBundle(
          this.#checkpointBundle,
          this.#checkpointPlan.path,
          this.#checkpointPlan.overwrite,
          this.#files,
          signal,
          "checkpoint_debugger_runtime",
        );
        if (!saved.ok) {
          this.#filesNeedRetry ||= saved.error.cleanupIncomplete;
          if (
            saved.error instanceof EvidenceFileError &&
            saved.error.published !== undefined
          )
            this.#published = {
              path: this.#checkpointPlan.path,
              bytes: saved.error.published.bytes,
            };
          throw saved.error;
        }
        this.#published = saved.value;
      }
      if (signal?.aborted)
        throw cancelledBy("close_debugger_runtime", signal, {
          diagnostics: {
            published_checkpoint:
              this.#published === undefined ? null : { ...this.#published },
          },
        });
    } catch (cause: unknown) {
      checkpointFailed = true;
      failures.push(cause);
    }
    const settle = async (
      complete: boolean,
      release: () => Promise<void>,
      mark: () => void,
    ) => {
      if (complete) return;
      try {
        await release();
        mark();
      } catch (cause: unknown) {
        failures.push(cause);
      }
    };
    await Promise.all([
      settle(
        this.#portClosed,
        () => this.port.close(),
        () => {
          this.#portClosed = true;
        },
      ),
      (async () => {
        await settle(
          this.#listenerClosed,
          async () => {
            await this.#listener?.close();
          },
          () => {
            this.#listenerClosed = true;
          },
        );
        if (this.#listenerClosed)
          await settle(
            this.#serverClosed,
            () => this.#server.close(),
            () => {
              this.#serverClosed = true;
            },
          );
      })(),
    ]);
    if (!checkpointFailed)
      await settle(
        this.#filesClosed,
        () => this.#files.close(),
        () => {
          this.#filesClosed = true;
        },
      );
    this.#closed =
      this.#prepared &&
      this.#portClosed &&
      this.#listenerClosed &&
      this.#serverClosed &&
      this.#filesClosed &&
      (this.#checkpointPlan === undefined || this.#published !== undefined);
    if (failures.length === 1) throw failures[0];
    if (failures.length > 1) {
      const runtime = this;
      const failure = new ProviderCleanupError(
        "rea-debugger-runtime",
        this.state().pending,
        { reason: "runtime_finalization_incomplete" },
        {
          cause: new AggregateError(failures),
          operation: "close_debugger_runtime",
        },
      );
      failure.bindCleanupReleaseClaim({
        get cleanupReleased() {
          return runtime.#closed;
        },
      });
      failure.bindCleanupResourceOwner({
        get cleanupResources() {
          return runtime.state().pending;
        },
      });
      throw failure;
    }
  }
}
