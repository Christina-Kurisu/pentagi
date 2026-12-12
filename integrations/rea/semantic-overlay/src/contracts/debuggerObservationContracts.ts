import { z } from "zod";
import { evidenceSchema } from "../domain/evidence.js";
import type { ToolContract } from "./toolContractTypes.js";
import { toolContractMetadata, toolEffects } from "./toolEffects.js";

const inputSchema = z.strictObject({});
const effects = toolEffects({
  mutatesSession: true,
  accessesNetwork: true,
  mayDiscardData: true,
  idempotent: false,
});

export const OBSERVE_DEBUGGER_STATUS = {
  name: "observe_debugger_status",
  description:
    "Observe the operator-selected debugger state without launching or controlling a target. Retains original Evidence. Native target identity is unverified; provider reads can drain pending events. No automatic retry.",
  kind: "application",
  inputSchema,
  outputSchema: evidenceSchema,
  ...toolContractMetadata("observe_debugger_status", effects),
  examples: [{ title: "Observe prepared debugger", input: {} }],
} as const satisfies ToolContract;

export const OBSERVE_DEBUGGER_MODULES = {
  name: "observe_debugger_modules",
  description:
    "Observe modules from the prepared, paused debugger matching the operator-selected PID, bracketed by state reads. Retains original Evidence and sources. Coverage and native identity remain unverified. Reads can drain events. No automatic retry.",
  kind: "application",
  inputSchema,
  outputSchema: evidenceSchema,
  ...toolContractMetadata("observe_debugger_modules", effects),
  examples: [{ title: "Observe prepared modules", input: {} }],
} as const satisfies ToolContract;

export const READ_DEBUGGER_EVIDENCE = {
  name: "read_debugger_evidence",
  description:
    "Read exact retained debugger Evidence JSON without contacting the debugger. Concatenate text pages in offset order; offsets and limit count UTF-16 code units. Complete only when next_offset is null. A page is not a complete record. evidence_id has 1–128 characters; offset is a nonnegative safe integer; limit is an integer from 1 to 16384. The canonical validator enforces these bounds.",
  kind: "application",
  inputSchema: z.strictObject({
    evidence_id: z
      .string()
      .refine((value) => value.length >= 1 && value.length <= 128),
    offset: z
      .number()
      .refine((value) => Number.isSafeInteger(value) && value >= 0),
    limit: z
      .number()
      .refine(
        (value) => Number.isSafeInteger(value) && value >= 1 && value <= 16384,
      ),
  }),
  outputSchema: z.strictObject({
    evidence_id: z.string(),
    offset: z.int(),
    text: z.string(),
    next_offset: z.int().nullable(),
    units: z.literal("utf16-code-units"),
  }),
  ...toolContractMetadata("read_debugger_evidence", toolEffects()),
  examples: [
    {
      title: "Read the first exact JSON page",
      input: {
        evidence_id: "evidence-id-from-observation",
        offset: 0,
        limit: 16384,
      },
    },
  ],
} as const satisfies ToolContract;

export const DEBUGGER_OBSERVATION_CONTRACTS = [
  OBSERVE_DEBUGGER_STATUS,
  OBSERVE_DEBUGGER_MODULES,
  READ_DEBUGGER_EVIDENCE,
] as const;
