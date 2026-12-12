#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../../.."
root=$PWD
export PATH="$root/integrations/x64dbg/.local/toolchains/go/bin:$PATH"
export GOMODCACHE="$root/integrations/urca/.local/go-mod" GOCACHE="$root/integrations/urca/.local/go-cache" GOPROXY=off GOTOOLCHAIN=local
if [[ ${1:-} == --mutations ]]; then
    python3 -B integrations/urca/d4/mutations.py
    exit 0
fi
cd urca
go version
go test -race -count=1 -timeout=100s -v ./internal/{providers,adapters/registration,adapters/composition,adapters/providers,capabilities/functionanalysis,application,fileanalysis} -run 'TestRegistry_|TestRegistration_|TestComposition_|TestFixture_|TestProvider_|TestREA_|UsesRegisteredMCPProvider|RejectsMissingOrForeign|RejectsUnrelatedProvider|RefusesChangedEffects|PrincipalNamespace|NarrowedRights'
cd ..
bash integrations/urca/standalone/run.sh
cd backend
export GOMODCACHE="$root/integrations/x64dbg/.local/go-work/pkg/mod"
go test -race -count=1 -timeout=90s -v ./pkg/urca -run 'TestClient_Observe_|TestFile_Client_'
