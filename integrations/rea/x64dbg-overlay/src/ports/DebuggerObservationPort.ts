import type { AnalysisError } from "../domain/analysisErrorBase.js";
import type { Result } from "../domain/result.js";
import type {
  DebuggerStatusObservation,
  DebuggerModulesObservation,
  ScopedDebuggerObservation,
} from "../domain/debuggerObservation.js";

/** Observes an operator-owned debugger; closing releases only local connections. */
export interface DebuggerObservationPort {
  connect(signal?: AbortSignal): Promise<Result<void, AnalysisError>>;
  status(
    signal?: AbortSignal,
  ): Promise<
    Result<ScopedDebuggerObservation<DebuggerStatusObservation>, AnalysisError>
  >;
  modules(
    signal?: AbortSignal,
  ): Promise<
    Result<ScopedDebuggerObservation<DebuggerModulesObservation>, AnalysisError>
  >;
  close(): Promise<void>;
}
