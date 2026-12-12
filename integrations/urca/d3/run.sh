#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../../.."
root=$PWD
export PATH="$root/integrations/x64dbg/.local/toolchains/go/bin:$PATH"
export GOMODCACHE="$root/integrations/urca/.local/go-mod" GOCACHE="$root/integrations/urca/.local/go-cache" GOPROXY=off GOTOOLCHAIN=local
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
export URCA_D3_FIXTURE=$tmp
cp -r urca "$tmp/urca"
cp integrations/urca/d3/seed.go "$tmp/urca/seed.go"
cd "$tmp/urca"
go version
go build -race -o "$tmp/urcafile" ./cmd/urcafile
go run -race seed.go "$tmp/state" > "$tmp/ops"
export GOMODCACHE="$root/integrations/x64dbg/.local/go-work/pkg/mod"
cd "$root/backend"
if [[ ${1:-} == --mutations ]]; then
    python3 -B "$root/integrations/urca/d3/mutations.py"
    exit 0
fi
go test -race -count=1 -v -timeout=100s ./pkg/urca -run '^TestProject_'
go test -race -count=1 -timeout=180s ./pkg/urca ./pkg/controller ./pkg/server/services
go vet ./pkg/urca
echo "host vet passed"
