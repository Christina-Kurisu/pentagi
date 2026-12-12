import { ProviderAdapterError } from "../../domain/providerAdapterError.js";
import { AnalysisProtocolError, AnalysisInputError } from "../../domain/analysisErrorCore.js";
import type { AnalysisError } from "../../domain/analysisErrorBase.js";
import { err, ok, type Result } from "../../domain/result.js";
import type { JsonValue } from "../../domain/jsonValue.js";
import type { DebuggerObservationPort } from "../../ports/DebuggerObservationPort.js";
import type {
  DebuggerObservation,
  ScopedDebuggerObservation,
  DebuggerStatusObservation,
  DebuggerModulesObservation,
} from "../../domain/debuggerObservation.js";
import {
  parseX64dbgStatus,
  parseX64dbgModules,
  validDebuggerPid,
} from "./parseX64dbgObservation.js";
import {
  X64dbgMcpConnection,
  x64dbgFailure,
  type X64dbgConnectionOptions,
} from "./X64dbgMcpConnection.js";

/** A read-only local fork seam; no CLI, model tool or BinarySession is registered. */
export class X64dbgObservationAdapter implements DebuggerObservationPort {
  readonly #connection: X64dbgMcpConnection;
  readonly #expectedPid: string | null;
  #busy = false;

  constructor(options: X64dbgConnectionOptions & { readonly expectedPid: string | null }) {
    if (options.expectedPid !== null && !validDebuggerPid(options.expectedPid))
      throw new AnalysisInputError(
        "Select a canonical Windows process ID or leave target identity unknown",
      );
    this.#expectedPid = options.expectedPid;
    this.#connection = new X64dbgMcpConnection(options);
  }

  connect(signal?: AbortSignal): Promise<Result<void, AnalysisError>> {
    return this.#connection.connect(signal);
  }
  close(): Promise<void> {
    return this.#connection.close();
  }

  #scope<Data>(
    observation: DebuggerObservation<Data>,
  ): Result<ScopedDebuggerObservation<Data>, AnalysisError> {
    const connection = this.#connection.identity();
    return connection === undefined
      ? err(x64dbgFailure("observe", "unconnected"))
      : ok({
          observation,
          connection,
          expectedPid: this.#expectedPid,
          identity: "unverified",
          processGeneration: null,
          debuggerGeneration: null,
        });
  }

  async #status(
    signal?: AbortSignal,
  ): Promise<Result<DebuggerObservation<DebuggerStatusObservation>, AnalysisError>> {
    const raw = await this.#connection.read("GetDebugState", signal);
    if (!raw.ok) return raw;
    const parsed = parseX64dbgStatus(raw.value);
    if (!parsed.ok && parsed.error instanceof AnalysisProtocolError) this.#connection.seal();
    return parsed;
  }

  async status(
    signal?: AbortSignal,
  ): Promise<Result<ScopedDebuggerObservation<DebuggerStatusObservation>, AnalysisError>> {
    if (this.#busy) return err(x64dbgFailure("status", "adapter_busy"));
    this.#busy = true;
    try {
      const observed = await this.#status(signal);
      return observed.ok ? this.#scope(observed.value) : observed;
    } finally {
      this.#busy = false;
    }
  }

  async modules(
    signal?: AbortSignal,
  ): Promise<Result<ScopedDebuggerObservation<DebuggerModulesObservation>, AnalysisError>> {
    if (this.#busy) return err(x64dbgFailure("modules", "adapter_busy"));
    this.#busy = true;
    try {
      const before = await this.#status(signal);
      if (!before.ok) return before;
      const blocked: DebuggerModulesObservation = {
        disposition: "blocked",
        before: before.value,
        inventory: null,
        after: null,
      };
      const limitations = ["native_target_generation_and_artifact_identity_unverified"];
      if (
        before.value.data.state !== "paused" ||
        this.#expectedPid === null ||
        before.value.data.pid !== this.#expectedPid
      )
        return this.#scope({
          data: blocked,
          rawResult: before.value.rawResult,
          limitations: [...limitations, "operator_preparation_or_target_selection_required"],
        });
      const raw = await this.#connection.read("ListModules", signal);
      if (!raw.ok) return raw;
      const inventory = parseX64dbgModules(raw.value);
      if (!inventory.ok) {
        if (inventory.error instanceof AnalysisProtocolError) this.#connection.seal();
        return inventory;
      }
      const after = await this.#status(signal);
      if (!after.ok)
        return err(
          new ProviderAdapterError("x64dbg", "modules", {
            cause: after.error,
            userMessage:
              "The module reply was retained, but the final debugger status could not be established. Do not treat it as a verified target snapshot.",
            diagnostics: {
              reason: "post_observation_status_failed",
              outcome: "unknown",
              retained_before: before.value.rawResult,
              retained_modules: inventory.value.rawResult,
            },
          }),
        );
      const changed =
        after.value.data.state !== "paused" ||
        after.value.data.pid !== before.value.data.pid ||
        after.value.data.address !== before.value.data.address ||
        after.value.data.stackPointer !== before.value.data.stackPointer ||
        after.value.data.module !== before.value.data.module ||
        (inventory.value.data.appendedState !== null &&
          inventory.value.data.appendedState !== "paused");
      const data: DebuggerModulesObservation = {
        disposition: changed ? "changed" : "observed_unverified",
        before: before.value,
        inventory: inventory.value,
        after: after.value,
      };
      return this.#scope({
        data,
        rawResult: [
          before.value.rawResult,
          inventory.value.rawResult,
          after.value.rawResult,
        ] as JsonValue,
        limitations: [
          ...limitations,
          ...inventory.value.limitations,
          ...(changed
            ? ["target_or_state_changed_during_observation"]
            : ["matching_pid_and_state_do_not_prove_atomic_snapshot"]),
        ],
      });
    } finally {
      this.#busy = false;
    }
  }
}
