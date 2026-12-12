import { isDeepStrictEqual } from "node:util";
import { createEvidence, type Evidence } from "../domain/evidence.js";
import {
  createImmutableEvidenceBundle,
  type EvidenceBundle,
} from "../domain/evidenceBundle.js";
import { EvidenceIntegrityError } from "../domain/evidenceErrors.js";
import { unknownTarget } from "../domain/targetIdentity.js";
import { err, ok, type Result } from "../domain/result.js";
import { authenticateEvidenceBundleValue } from "./EvidenceBundleFiles.js";
import type { AnalysisError } from "../domain/analysisErrorBase.js";

const checkpointProvider = {
  id: "rea-debugger-checkpoint",
  name: "REA debugger checkpoint",
  version: "1",
};

/** Fixed listener identity, excluding transport credentials and native target claims. */
export type DebuggerCheckpointBinding = Readonly<Record<string, string>>;

export const createDebuggerCheckpoint = (
  records: readonly Evidence[],
  binding: DebuggerCheckpointBinding,
): EvidenceBundle => {
  const scope = createEvidence(
    unknownTarget("derived-from-linked-evidence"),
    checkpointProvider,
    {
      operation: "debugger_checkpoint_scope",
      parameters: {},
      result: { version: 1, binding },
      confidence: "derived",
      authority: "analyst-inference",
      evidenceLinks: records.map((record) => record.evidence_id),
      limitations: [
        "This scope binds historical records to the fixed listener owner. It establishes no current debugger, target or transport readiness.",
      ],
    },
  );
  return createImmutableEvidenceBundle([...records, scope], []);
};

export const restoreDebuggerCheckpoint = (
  input: unknown,
  binding: DebuggerCheckpointBinding,
): Result<EvidenceBundle, AnalysisError> => {
  const authenticated = authenticateEvidenceBundleValue(
    input,
    "debugger-checkpoint",
    { operation: "restore_debugger_checkpoint", immutable: true },
  );
  if (!authenticated.ok) return authenticated;
  const bundle = authenticated.value;
  const scopes = bundle.records.filter(
    (record) => record.provider.id === "rea-debugger-checkpoint",
  );
  const scope = scopes[0];
  if (
    scopes.length !== 1 ||
    scope === undefined ||
    scope.operation !== "debugger_checkpoint_scope" ||
    !isDeepStrictEqual(scope.provider, checkpointProvider) ||
    !isDeepStrictEqual(scope.normalized_result, { version: 1, binding }) ||
    bundle.unknowns.length !== 0
  )
    return err(
      new EvidenceIntegrityError(
        "Debugger checkpoint scope does not match this fixed owner and workspace",
      ),
    );
  const records = bundle.records.filter((record) => record !== scope);
  const ids = new Set(records.map((record) => record.evidence_id));
  if (
    scope.evidence_links.length !== ids.size ||
    scope.evidence_links.some((id) => !ids.has(id)) ||
    records.some((record) => record.evidence_links.some((id) => !ids.has(id)))
  )
    return err(
      new EvidenceIntegrityError(
        "Debugger checkpoint does not retain its complete original source closure",
      ),
    );
  return ok(createImmutableEvidenceBundle(records, []));
};
