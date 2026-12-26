#! /usr/bin/env bash
# Builds the web version of GCS, client included, into ./gcsweb at the root of the source tree.
set -eEuo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/ui"
npm ci --no-fund --no-audit
npm test
npm run build
cd ../..
GOEXPERIMENT=simd CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "gcsweb$(go env GOEXE)" ./cmd/gcsweb
