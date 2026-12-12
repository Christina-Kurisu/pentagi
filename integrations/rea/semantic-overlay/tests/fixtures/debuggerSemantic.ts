import { onTestFinished } from "vitest";
import { X64dbgObservationAdapter } from "../../src/providers/x64dbg/X64dbgObservationAdapter.js";
import {
  startX64dbgMock,
  X64DBG_TEST_TOKEN,
  type X64dbgMockOptions,
} from "./x64dbgMcp.js";

export const debuggerEvidenceProvider = {
  id: "x64dbg",
  name: "x64dbg MCP observation",
  version: "1.9",
};

export const connectedDebuggerMock = async (
  options: X64dbgMockOptions = {},
  expectedPid: string | null = "4242",
) => {
  const peer = await startX64dbgMock(options);
  const port = new X64dbgObservationAdapter({
    endpoint: peer.endpoint,
    token: X64DBG_TEST_TOKEN,
    timeoutMs: 5000,
    expectedPid,
  });
  onTestFinished(() => port.close());
  const connected = await port.connect();
  if (!connected.ok) throw connected.error;
  return { peer, port };
};
