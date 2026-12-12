import { createHash, timingSafeEqual } from "node:crypto";
import { isAbsolute } from "node:path";
import { z } from "zod";
import { ConfigurationError } from "../../domain/configurationErrors.js";
import { err, ok, type Result } from "../../domain/result.js";
import { decodeStrictUtf8 } from "../../domain/strictUtf8.js";
import {
  RegularFileCleanupFailure,
  withOwnedRegularFile,
} from "../../filesystem/OwnedRegularFile.js";
import { readStableFileBytes } from "../../filesystem/readStableFileBytes.js";

const setting = "REA_MCP_INTEGRATED_FILE";
const identifier = z.string().regex(/^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$/u);
const decimal = (maximum: bigint) =>
  z
    .string()
    .regex(/^[1-9][0-9]{0,19}$/u)
    .refine((value) => BigInt(value) <= maximum);
const configurationSchema = z.strictObject({
  version: z.literal(1),
  credential_file: z.string().refine(isAbsolute),
  owner: z.strictObject({
    tenant_id: z.union([
      z.literal(""),
      z.string().regex(/^[a-z][a-z0-9_]{0,31}$/u),
    ]),
    user_id: decimal(9223372036854775807n),
    flow_id: decimal(9223372036854775807n),
  }),
  workspace: z.strictObject({
    workspace_id: identifier,
    instance_id: identifier,
    generation: decimal(18446744073709551615n),
  }),
});

const refusal = (cause?: RegularFileCleanupFailure): ConfigurationError =>
  new ConfigurationError(
    "Integrated MCP admission configuration is unavailable or invalid.",
    {
      ...(cause === undefined ? {} : { cause }),
      settings: [
        {
          setting,
          constraint:
            "Use an absolute private regular configuration file and credential file, owned by the serving Linux user, with a version 1 fixed owner and workspace.",
        },
      ],
    },
  );

const privateFile = async (
  path: string,
  maximum: number,
  platform: NodeJS.Platform,
): Promise<Buffer> => {
  if (!isAbsolute(path) || platform !== "linux") throw refusal();
  return withOwnedRegularFile(
    path,
    { symlinks: "reject" },
    async ({ handle: file }) => {
      const stat = await file.stat();
      if (stat.uid !== process.getuid?.() || (stat.mode & 0o077) !== 0)
        throw refusal();
      return readStableFileBytes(file, path, maximum, { symlinks: "reject" });
    },
  );
};

/** One immutable credential-to-context binding for the entire listener lifetime. */
export class IntegratedAdmission {
  private constructor(
    private readonly credentialDigest: Buffer,
    private readonly headers: Readonly<Record<string, string>>,
  ) {}

  static async load(
    environment: Readonly<NodeJS.ProcessEnv>,
    platform: NodeJS.Platform,
  ): Promise<Result<IntegratedAdmission | undefined, ConfigurationError>> {
    const path = environment[setting];
    if (path === undefined) return ok(undefined);
    try {
      const raw: unknown = JSON.parse(
        decodeStrictUtf8(await privateFile(path, 16384, platform), "preserve"),
      );
      const parsed = configurationSchema.safeParse(raw);
      if (!parsed.success) return err(refusal());
      const config = parsed.data;
      const bytes = await privateFile(config.credential_file, 4096, platform);
      let token: string;
      try {
        token = decodeStrictUtf8(bytes, "preserve").replace(/\r?\n$/u, "");
      } finally {
        bytes.fill(0);
      }
      if (!/^[A-Za-z0-9._~+/-]{32,4094}={0,2}$/u.test(token))
        return err(refusal());
      const digest = createHash("sha256").update(`Bearer ${token}`).digest();
      return ok(
        new IntegratedAdmission(
          digest,
          Object.freeze({
            "X-Pentagi-Workspace-Profile": "fixed-owner-v1",
            "X-Pentagi-Tenant": config.owner.tenant_id,
            "X-Pentagi-User": config.owner.user_id,
            "X-Pentagi-Flow": config.owner.flow_id,
            "X-Pentagi-Workspace": config.workspace.workspace_id,
            "X-Pentagi-Instance": config.workspace.instance_id,
            "X-Pentagi-Generation": config.workspace.generation,
          }),
        ),
      );
    } catch (cause: unknown) {
      if (cause instanceof RegularFileCleanupFailure) {
        if (
          cause.outcome.kind === "completed" &&
          Buffer.isBuffer(cause.outcome.value)
        )
          cause.outcome.value.fill(0);
        return err(refusal(cause));
      }
      return err(refusal());
    }
  }

  refuse(request: Request): Response | undefined {
    const received = createHash("sha256")
      .update(request.headers.get("authorization") ?? "")
      .digest();
    if (!timingSafeEqual(received, this.credentialDigest))
      return this.denied(401);
    for (const [name, value] of Object.entries(this.headers)) {
      // PentAGI sends the profile as a response attestation, not a required request field.
      if (name === "X-Pentagi-Workspace-Profile" && !request.headers.has(name))
        continue;
      if (request.headers.get(name) !== value) return this.denied(403);
    }
    return undefined;
  }

  stamp(response: Response): Response {
    const headers = new Headers(response.headers);
    for (const [name, value] of Object.entries(this.headers))
      headers.set(name, value);
    return new Response(response.body, {
      status: response.status,
      statusText: response.statusText,
      headers,
    });
  }

  private denied(status: 401 | 403): Response {
    return Response.json(
      {
        jsonrpc: "2.0",
        error: { code: -32001, message: "Integrated MCP access denied" },
        id: null,
      },
      {
        status,
        headers: {
          "Cache-Control": "no-store",
          ...(status === 401 ? { "WWW-Authenticate": "Bearer" } : {}),
        },
      },
    );
  }
}
