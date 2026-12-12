#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../../.."
root=$PWD
export PATH="$root/integrations/x64dbg/.local/toolchains/go/bin:$PATH"
export GOMODCACHE="$root/integrations/urca/.local/go-mod" GOCACHE="$root/integrations/urca/.local/go-cache" GOPROXY=off GOTOOLCHAIN=local
if [[ ${1:-} == --mutations ]]; then
    exec python3 -B integrations/urca/d2/mutations.py
fi
cd urca
go test -race -count=1 -timeout=90s -v ./internal/application ./internal/fileanalysis -run 'RechecksDispatchReason|QueuedRevocation|PreservesFacts|BoundedPresentation|KilledProcess|UnknownQuarantines|CancellationBefore|TerminalWriteFailure|MapsProviderFailures|RetainsKnownExecution|PreservesDispatchBoundary'
cd ..
bash integrations/urca/standalone/run.sh
