import { expect, it } from "vitest";
import { registerContractTools } from "./contractToolBindings.js";
import { EvidenceMcpServerCore } from "./EvidenceMcpServerCore.js";
import { ToolResultDelivery } from "./ToolResultDelivery.js";
import { OBSERVE_DEBUGGER_STATUS } from "../contracts/debuggerObservationContracts.js";
import { AnalysisInputError } from "../domain/analysisErrorCore.js";
import { err } from "../domain/result.js";
import { silentLogger } from "../logger.js";

it.each(["duplicate", "unbound"])(
  "refuses a %s explicit local contract registry before serving",
  (kind) => {
    const server = new EvidenceMcpServerCore(
      { name: "local-contract-test", version: "1" },
      {},
      undefined,
      new ToolResultDelivery(1048576),
    );
    expect(() =>
      registerContractTools(
        server,
        {
          observe_debugger_modules: {
            admission: "sdk",
            run: async () =>
              err(
                new AnalysisInputError("must not execute during registration"),
              ),
          },
        },
        { logger: silentLogger },
        kind === "duplicate"
          ? [OBSERVE_DEBUGGER_STATUS, OBSERVE_DEBUGGER_STATUS]
          : [OBSERVE_DEBUGGER_STATUS],
      ),
    ).toThrow(
      kind === "duplicate" ? "duplicate names" : "name no registered contract",
    );
  },
);
