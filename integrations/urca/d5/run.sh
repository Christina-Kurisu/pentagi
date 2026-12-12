#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../../.."
root=$PWD
export PATH="$root/integrations/x64dbg/.local/toolchains/go/bin:$PATH"
export GOMODCACHE="$root/integrations/urca/.local/go-mod" GOCACHE="$root/integrations/urca/.local/go-cache" GOPROXY=off GOTOOLCHAIN=local
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
export URCA_D5_FIXTURE=$tmp
cp -r urca "$tmp/urca"
cp integrations/urca/d5/fixture.go "$tmp/urca/fixture.go"
cd "$tmp/urca"
go build -race -o "$tmp/urcafile" ./cmd/urcafile
go build -race -o "$tmp/fixture" fixture.go
ln -s "$root/frontend/node_modules" "$tmp/node_modules"
cd "$root/frontend"
if [[ ${1:-} == --frontend ]]; then
    files=(src/features/flows/urca/{manual-research,flow-urca-assistant}.tsx e2e/tools/urca-d5.mjs)
    node_modules/.bin/eslint --max-warnings 0 "${files[@]}"
    node_modules/.bin/prettier --check "${files[@]}"
    node_modules/.bin/tsc -b
    node_modules/.bin/vitest run src/features/flows/urca
    node_modules/.bin/vite build --outDir "$tmp/web" --logLevel warn
    echo "frontend checks passed"
    exit 0
fi
node e2e/tools/urca-d5.mjs build
cd "$root/backend"
export GOMODCACHE="$root/integrations/x64dbg/.local/go-work/pkg/mod"
export GIN_MODE=release
if [[ ${1:-} == --mutations ]]; then
    python3 -B "$root/integrations/urca/d5/mutations.py"
    exit 0
fi
go test -race -count=1 -timeout=140s -v ./pkg/server/services -run '^TestURCA_ManualRun'
if [[ ${1:-} == --browser ]]; then exit 0; fi
unset URCA_D5_FIXTURE
go test -race -count=1 -timeout=240s ./pkg/urca ./pkg/controller ./pkg/server/services
go vet ./pkg/urca ./pkg/controller ./pkg/server/services
echo "host vet passed"
