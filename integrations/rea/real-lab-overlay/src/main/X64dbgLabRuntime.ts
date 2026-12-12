import { isAbsolute } from "node:path";
import { z } from "zod";
import { HOST_PLATFORM } from "../platform/HostPlatform.js";
import { withOwnedRegularFile } from "../filesystem/OwnedRegularFile.js";
import { readStableFileBytes } from "../filesystem/readStableFileBytes.js";
import { decodeStrictUtf8 } from "../domain/strictUtf8.js";
import { parseJsonWithDuplicatePolicy } from "../domain/jsonDuplicateMember.js";
import { AnalysisInputError } from "../domain/analysisErrorCore.js";
import { IntegratedAdmission } from "../server/http/integratedAdmission.js";
import { X64dbgObservationAdapter } from "../providers/x64dbg/X64dbgObservationAdapter.js";
import { validDebuggerPid } from "../providers/x64dbg/parseX64dbgObservation.js";
import { DebuggerObservationRuntime } from "./DebuggerObservationRuntime.js";

const schema = z.strictObject({
  version: z.literal(1),
  profile: z.literal("rea_lab"),
  transport: z.literal("direct_qemu_tcp"),
  acknowledge_plaintext_lab: z.literal(true),
  endpoint: z
    .string()
    .regex(/^http:\/\/127\.0\.0\.1:[1-9][0-9]{0,4}\/$/u)
    .refine((value) => Number(new URL(value).port) <= 65535),
  credential_file: z.string().refine(isAbsolute),
  owner_file: z.string().refine(isAbsolute),
  expected_pid: z.string().refine(validDebuggerPid),
  port: z.number().int().min(0).max(65535),
  checkpoint: z.string().refine(isAbsolute),
});

const refused = () =>
  new AnalysisInputError(
    "Select a private, fixed-owner local x64dbg lab configuration with explicit plaintext acknowledgement",
  );

const privateBytes = async (path: string, maximum: number): Promise<Buffer> => {
  if (!isAbsolute(path) || HOST_PLATFORM.platform !== "linux") throw refused();
  return withOwnedRegularFile(
    path,
    { symlinks: "reject" },
    async ({ handle }) => {
      const info = await handle.stat();
      if (info.uid !== process.getuid?.() || (info.mode & 0o077) !== 0)
        throw refused();
      return readStableFileBytes(handle, path, maximum, { symlinks: "reject" });
    },
  );
};

export const startX64dbgLab = async (path: string, signal?: AbortSignal) => {
  const parsed = parseJsonWithDuplicatePolicy(
    decodeStrictUtf8(await privateBytes(path, 16384), "preserve"),
    "reject",
  );
  if (!parsed.ok) throw refused();
  const selected = schema.safeParse(parsed.value);
  if (!selected.success) throw refused();
  const config = selected.data;
  const admission = await IntegratedAdmission.load(
    { REA_MCP_INTEGRATED_FILE: config.owner_file },
    HOST_PLATFORM.platform,
  );
  if (!admission.ok || admission.value === undefined) throw refused();
  const owner = parseJsonWithDuplicatePolicy(
    decodeStrictUtf8(await privateBytes(config.owner_file, 16384), "preserve"),
    "reject",
  );
  if (
    !owner.ok ||
    typeof owner.value !== "object" ||
    owner.value === null ||
    !("credential_file" in owner.value) ||
    typeof owner.value.credential_file !== "string"
  )
    throw refused();
  const northBytes = await privateBytes(owner.value.credential_file, 4096);
  const bytes = await privateBytes(config.credential_file, 4096);
  let token: string;
  try {
    token = decodeStrictUtf8(bytes, "preserve").replace(/\r?\n$/u, "");
  } finally {
    bytes.fill(0);
  }
  try {
    if (
      decodeStrictUtf8(northBytes, "preserve").replace(/\r?\n$/u, "") === token
    )
      throw refused();
  } finally {
    northBytes.fill(0);
  }
  const runtime = new DebuggerObservationRuntime(
    new X64dbgObservationAdapter({
      endpoint: config.endpoint,
      token,
      timeoutMs: 5000,
      expectedPid: config.expected_pid,
    }),
    { id: "x64dbg", name: "x64dbg MCP observation", version: "1.9" },
    admission.value,
  );
  try {
    const endpoint = await runtime.start({ port: config.port }, signal);
    return { runtime, endpoint, checkpoint: config.checkpoint };
  } catch (cause) {
    await runtime.close({});
    throw cause;
  }
};
