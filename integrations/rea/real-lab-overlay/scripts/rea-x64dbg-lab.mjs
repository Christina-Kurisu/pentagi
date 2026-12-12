#!/usr/bin/env node
import { startX64dbgLab } from "../dist/main/X64dbgLabRuntime.js";

if (process.argv.length !== 4 || process.argv[2] !== "--config") {
  console.error("Usage: node scripts/rea-x64dbg-lab.mjs --config /absolute/private/lab.json");
  process.exitCode = 2;
} else {
  try {
    const selected = await startX64dbgLab(process.argv[3]);
    console.log(JSON.stringify({ profile: "rea_lab", endpoint: selected.endpoint, native_identity: "unverified", transport: "direct_qemu_tcp_unencrypted", automation: "operator_scripted_only" }));
    let closing = false;
    const close = async () => {
      if (closing) return;
      closing = true;
      const deadline = setTimeout(() => process.exit(1), 30000);
      try {
        await selected.runtime.close({ checkpoint: { path: selected.checkpoint, overwrite: false } });
        console.log(JSON.stringify({ phase: selected.runtime.state().phase, debugger_ownership: "operator" }));
      } catch { console.error("Lab finalization incomplete; retain the private state for operator review."); process.exitCode = 1; }
      finally { clearTimeout(deadline); }
    };
    process.once("SIGINT", () => void close());
    process.once("SIGTERM", () => void close());
  } catch { console.error("The x64dbg lab did not start; review private configuration, ownership and downstream compatibility."); process.exitCode = 1; }
}
