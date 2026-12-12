import { z } from "zod";
import { AnalysisProtocolError } from "../../domain/analysisErrorCore.js";
import type { AnalysisError } from "../../domain/analysisErrorBase.js";
import { ProviderAdapterError } from "../../domain/providerAdapterError.js";
import { jsonValueSchema, type JsonValue } from "../../domain/jsonValue.js";
import { err, ok, type Result } from "../../domain/result.js";
import type {
  DebuggerObservation,
  DebuggerStatusObservation,
  DebuggerModuleInventory,
  DebuggerReadiness,
} from "../../domain/debuggerObservation.js";

const envelope = z
  .object({
    content: z.array(z.object({ type: z.literal("text"), text: z.string() }).passthrough()).min(1),
    isError: z.boolean().optional(),
  })
  .passthrough();
const uint64 = (value: string): boolean =>
  /^0x[0-9a-f]+$/iu.test(value) && BigInt(value) <= 0xffffffffffffffffn;
export const validDebuggerPid = (value: string): boolean =>
  /^[1-9][0-9]{0,9}$/u.test(value) && BigInt(value) <= 4294967295n;

const invalid = (reason: string, raw: JsonValue): AnalysisProtocolError =>
  new AnalysisProtocolError("x64dbg response could not be normalized", {
    diagnostics: { reason, raw_result: raw },
  });

const read = (
  input: unknown,
): Result<{ raw: JsonValue; primary: string; suffix: readonly string[] }, AnalysisError> => {
  const json = jsonValueSchema.safeParse(input);
  if (!json.success) return err(invalid("non_json_result", null));
  const parsed = envelope.safeParse(input);
  if (!parsed.success) return err(invalid("invalid_text_envelope", json.data));
  if (parsed.data.isError === true)
    return err(
      new ProviderAdapterError("x64dbg", "observe", {
        userMessage:
          "The debugger endpoint reported a tool error. Ask the operator to review the prepared target.",
        diagnostics: { reason: "tool_error", outcome: "returned", raw_result: json.data },
      }),
    );
  if (Object.hasOwn(parsed.data, "structuredContent"))
    return err(invalid("unqualified_structured_result", json.data));
  const primary = parsed.data.content[0]?.text ?? "";
  if (Buffer.byteLength(primary, "utf8") > 65536)
    return err(invalid("producer_buffer_extent", json.data));
  return ok({
    raw: json.data,
    primary,
    suffix: parsed.data.content.slice(1).map((block) => block.text),
  });
};

const appended = (
  suffix: readonly string[],
): { state: DebuggerReadiness | null; limitations: string[] } => {
  let state: DebuggerReadiness | null = null;
  const limitations: string[] = [];
  for (const text of suffix) {
    if (text.startsWith("[event:")) {
      limitations.push("appended_events_are_untrusted_and_may_be_consumed_by_this_read");
      continue;
    }
    const observed = text.startsWith("[state] NO_TARGET")
      ? "no_target"
      : text.startsWith("[state] RUNNING")
        ? "running"
        : text.startsWith("[state] PAUSED at ")
          ? "paused"
          : null;
    if (observed === null || state !== null)
      limitations.push("unrecognized_or_multiple_appended_blocks");
    if (state !== null && observed !== state) state = "unknown";
    else if (observed !== null) state = observed;
  }
  return { state, limitations };
};

export const parseX64dbgStatus = (
  input: unknown,
): Result<DebuggerObservation<DebuggerStatusObservation>, AnalysisError> => {
  const source = read(input);
  if (!source.ok) return source;
  const { raw, primary, suffix } = source.value;
  const values = new Map<string, string>();
  for (const line of primary.split(/\r?\n/u)) {
    const separator = line.indexOf(": ");
    if (separator < 1) return err(invalid("malformed_status_line", raw));
    const key = line.slice(0, separator);
    if (values.has(key)) return err(invalid("duplicate_status_field", raw));
    values.set(key, line.slice(separator + 2));
  }
  const extra = appended(suffix);
  const limitations = [...extra.limitations, "pid_and_labels_do_not_verify_native_target_identity"];
  const status = values.get("status");
  if (
    status === "NO_TARGET" &&
    values.get("isDebugging") === "false" &&
    !["pid", "isRunning", "currentAddress", "currentModule", "stackPointer"].some((key) =>
      values.has(key),
    )
  ) {
    return ok({
      data: { state: "no_target", pid: null, address: null, module: null, stackPointer: null },
      rawResult: raw,
      limitations,
    });
  }
  const pid = values.get("pid") ?? "";
  if (
    values.get("isDebugging") !== "true" ||
    !validDebuggerPid(pid) ||
    !["RUNNING", "PAUSED", "LOCKED"].includes(status ?? "")
  )
    return err(invalid("invalid_debugger_state", raw));
  const running = status === "RUNNING";
  if (values.get("isRunning") !== String(running))
    return err(invalid("contradictory_debugger_state", raw));
  const address = values.get("currentAddress") ?? null,
    module = values.get("currentModule") ?? null,
    stackPointer = values.get("stackPointer") ?? null;
  if (
    running
      ? address !== null || module !== null || stackPointer !== null
      : address === null ||
        !uint64(address) ||
        module === null ||
        module.length === 0 ||
        stackPointer === null ||
        !uint64(stackPointer)
  )
    return err(invalid("invalid_state_location", raw));
  const known = new Set([
    "isDebugging",
    "isRunning",
    "pid",
    "status",
    "currentAddress",
    "currentModule",
    "stackPointer",
  ]);
  if ([...values.keys()].some((key) => !known.has(key)))
    limitations.push("unrecognized_status_fields");
  let state: DebuggerReadiness = running ? "running" : status === "LOCKED" ? "locked" : "paused";
  if (extra.state !== null && extra.state !== state) {
    state = "unknown";
    limitations.push("appended_state_conflicts");
  }
  return ok({ data: { state, pid, address, module, stackPointer }, rawResult: raw, limitations });
};

export const parseX64dbgModules = (
  input: unknown,
): Result<DebuggerObservation<DebuggerModuleInventory>, AnalysisError> => {
  const source = read(input);
  if (!source.ok) return source;
  const { raw, primary, suffix } = source.value;
  const extra = appended(suffix);
  const modules: { base: string; size: string; path: string }[] = [];
  let partial = false;
  if (primary !== "No modules loaded.") {
    const lines = primary.split(/\r?\n/u);
    if (lines.at(-1) === "") lines.pop();
    for (const line of lines) {
      const match = /^(0x[0-9a-f]+) \| (0x[0-9a-f]+) \| (.+)$/iu.exec(line);
      const base = match?.[1],
        size = match?.[2],
        path = match?.[3];
      if (
        base === undefined ||
        size === undefined ||
        path === undefined ||
        !uint64(base) ||
        !uint64(size) ||
        BigInt(base) + BigInt(size) > 0x10000000000000000n
      ) {
        partial = true;
        continue;
      }
      modules.push({ base, size, path });
    }
  }
  return ok({
    data: { modules, coverage: partial ? "partial" : "unknown", appendedState: extra.state },
    rawResult: raw,
    limitations: [
      ...extra.limitations,
      "producer_does_not_attest_inventory_completeness",
      ...(partial ? ["some_module_rows_could_not_be_normalized"] : []),
    ],
  });
};
