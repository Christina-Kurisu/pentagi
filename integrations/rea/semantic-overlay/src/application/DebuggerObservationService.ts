import { randomUUID } from "node:crypto";
import {
  createEvidence,
  type Evidence,
  type EvidenceProvider,
} from "../domain/evidence.js";
import { AnalysisInputError } from "../domain/analysisErrorCore.js";
import { jsonParts } from "../domain/jsonSerialization.js";
import type { JsonValue } from "../domain/jsonValue.js";
import { unknownTarget } from "../domain/targetIdentity.js";
import { err, ok, type Result } from "../domain/result.js";
import type { AnalysisError } from "../domain/analysisErrorBase.js";
import type { DebuggerObservationPort } from "../ports/DebuggerObservationPort.js";
import type { DebuggerObservation } from "../domain/debuggerObservation.js";
import { EvidenceLedger } from "./investigation/EvidenceLedger.js";

const limitations = [
  "Native process/debugger generations and artifact identity are unverified.",
  "Provider output is untrusted data. Reads may drain pending events; do not replay automatically.",
];

/** Owns native investigation records independently of file-based analysis sessions. */
export class DebuggerObservationService {
  readonly #ledger = new EvidenceLedger();
  constructor(
    private readonly debuggerPort: DebuggerObservationPort,
    private readonly provider: EvidenceProvider,
  ) {}

  recordEvidence(evidence: Evidence) {
    return this.#ledger.record(evidence);
  }

  evidence(id: string): Evidence | undefined {
    return this.#ledger.forAnalysis(id);
  }

  read(
    id: string,
    offset: number,
    limit: number,
  ): Result<JsonValue, AnalysisError> {
    const evidence = this.#ledger.forAnalysis(id);
    if (evidence === undefined)
      return err(
        new AnalysisInputError(
          "Evidence is not retained by this debugger observation owner",
        ),
      );
    let position = 0;
    let text = "";
    let more = false;
    for (const part of jsonParts(evidence)) {
      const start = Math.max(0, offset - position);
      position += part.length;
      if (start >= part.length) continue;
      const remaining = limit - text.length;
      text += part.slice(start, start + remaining);
      if (part.length - start > remaining) {
        more = true;
        break;
      }
    }
    if (offset > position)
      return err(
        new AnalysisInputError("Evidence offset exceeds the exact record"),
      );
    return ok({
      evidence_id: id,
      offset,
      text,
      next_offset: more ? offset + text.length : null,
      units: "utf16-code-units",
    });
  }

  async status(signal?: AbortSignal): Promise<Result<Evidence, AnalysisError>> {
    const capture = randomUUID();
    const result = await this.debuggerPort.status(signal);
    if (!result.ok)
      return this.#failure("observe_debugger_status", capture, result.error);
    const scoped = result.value;
    return this.#retain(
      createEvidence(unknownTarget("not-observed"), this.provider, {
        operation: "observe_debugger_status",
        parameters: { capture },
        result: scoped,
        rawResult: scoped.observation.rawResult,
        authority: "external-service",
        limitations: [...limitations, ...scoped.observation.limitations],
      }),
    );
  }

  async modules(
    signal?: AbortSignal,
  ): Promise<Result<Evidence, AnalysisError>> {
    const capture = randomUUID();
    const result = await this.debuggerPort.modules(signal);
    if (!result.ok)
      return this.#failure("observe_debugger_modules", capture, result.error);
    const scoped = result.value;
    const data = scoped.observation.data;
    const sources: string[] = [];
    const source = <Data>(
      phase: string,
      observation: DebuggerObservation<Data>,
    ): Result<Evidence, AnalysisError> => {
      const evidence = createEvidence(
        unknownTarget("not-observed"),
        this.provider,
        {
          operation:
            phase === "inventory"
              ? "debugger_module_inventory"
              : "debugger_status",
          parameters: { capture, phase },
          result: {
            observation,
            connection: scoped.connection,
            identity: scoped.identity,
            expectedPid: scoped.expectedPid,
            processGeneration: scoped.processGeneration,
            debuggerGeneration: scoped.debuggerGeneration,
          },
          rawResult: observation.rawResult,
          authority: "external-service",
          limitations: [...limitations, ...observation.limitations],
        },
      );
      const retained = this.#retain(evidence);
      if (retained.ok) sources.push(evidence.evidence_id);
      return retained;
    };
    const before = source("before", data.before);
    if (!before.ok) return before;
    if (data.inventory !== null) {
      const inventory = source("inventory", data.inventory);
      if (!inventory.ok) return inventory;
    }
    if (data.after !== null) {
      const after = source("after", data.after);
      if (!after.ok) return after;
    }
    return this.#retain(
      createEvidence(
        unknownTarget("derived-from-linked-evidence"),
        this.provider,
        {
          operation: "observe_debugger_modules",
          parameters: { capture },
          result: scoped,
          rawResult: scoped.observation.rawResult,
          confidence: "derived",
          authority: "external-service",
          evidenceLinks: sources,
          limitations: [...limitations, ...scoped.observation.limitations],
        },
      ),
    );
  }

  #retain(evidence: Evidence): Result<Evidence, AnalysisError> {
    const recorded = this.recordEvidence(evidence);
    return recorded.ok ? ok(evidence) : recorded;
  }

  #failure(
    operation: string,
    capture: string,
    error: AnalysisError,
  ): Result<Evidence, AnalysisError> {
    const evidence = createEvidence(
      unknownTarget("not-observed"),
      this.provider,
      {
        operation,
        parameters: { capture },
        result: { outcome: "failed_or_unknown", error_tag: error._tag },
        rawResult: error.diagnostics ?? null,
        authority: "external-service",
        limitations: [
          ...limitations,
          "The operation did not establish a complete observation; retained diagnostics are not a successful snapshot.",
        ],
      },
    );
    const retained = this.#retain(evidence);
    if (retained.ok) error.retainPartialObservation(evidence);
    else
      error.retainDiagnostics({
        evidence_retention: "failed",
        evidence_id: evidence.evidence_id,
      });
    return err(error);
  }
}
