import type { JsonValue } from "./jsonValue.js";

export type DebuggerReadiness =
  | "paused"
  | "running"
  | "locked"
  | "no_target"
  | "unknown";

export interface DebuggerStatusObservation {
  readonly state: DebuggerReadiness;
  readonly pid: string | null;
  readonly address: string | null;
  readonly module: string | null;
  readonly stackPointer: string | null;
}

export interface DebuggerModuleObservation {
  readonly base: string;
  readonly size: string;
  readonly path: string;
}

export interface DebuggerModuleInventory {
  readonly modules: readonly DebuggerModuleObservation[];
  readonly coverage: "unknown" | "partial";
  readonly appendedState: DebuggerReadiness | null;
}

export interface DebuggerObservation<Data> {
  readonly data: Data;
  readonly rawResult: JsonValue;
  readonly limitations: readonly string[];
}

export interface DebuggerConnectionIdentity {
  readonly endpoint: string;
  readonly connectionGeneration: string;
  readonly serverName: string;
  readonly serverVersion: string;
  readonly protocol: string;
}

export interface ScopedDebuggerObservation<Data> {
  readonly observation: DebuggerObservation<Data>;
  readonly connection: DebuggerConnectionIdentity;
  readonly expectedPid: string | null;
  readonly identity: "unverified";
  readonly processGeneration: null;
  readonly debuggerGeneration: null;
}

export interface DebuggerModulesObservation {
  readonly disposition: "observed_unverified" | "blocked" | "changed";
  readonly before: DebuggerObservation<DebuggerStatusObservation>;
  readonly inventory: DebuggerObservation<DebuggerModuleInventory> | null;
  readonly after: DebuggerObservation<DebuggerStatusObservation> | null;
}
