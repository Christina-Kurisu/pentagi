#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../../.."
root=$PWD
release="$root/integrations/urca/.local/r4-provider-release-v2"
export PATH="$root/integrations/x64dbg/.local/toolchains/go/bin:$PATH"
export GOMODCACHE="$root/integrations/urca/.local/go-mod" GOCACHE="$root/integrations/urca/.local/go-cache" GOPROXY=off GOTOOLCHAIN=local
export URCA_D1_GATEWAY="$release/bin/agentgateway"
export URCA_PREDECESSOR_FILE_BINARY="$release/bin/urcafile"
echo "b11210c085a4e7a64b7231081d32152ee320c0f1286d3b54fa36c777c2ec9e32  $release/payload/agentgateway" | sha256sum -c -
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
export URCA_D1_BINARY="$tmp/urcafile"
cd urca
go version
go build -race -o "$URCA_D1_BINARY" ./cmd/urcafile
go test -race -count=1 -timeout=90s -v ./internal/fileanalysis -run 'TestDeployment_Open_StandaloneGatewayContinuity|TestService_Close_|TestService_Submit_(RetainsImmutable|FencesBefore)'
go test -race -count=1 -timeout=120s ./...
go vet ./...
echo "go vet passed"
python3 -B "$root/integrations/urca/standalone/mutations.py"
