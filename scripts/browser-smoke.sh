#!/usr/bin/env bash
# Browser smoke suite: the before/after probe for a driver swap.
# Runs five paths against a real browser (snapshot, click, fill, capture,
# network events) and prints the failure detail instead of a bare FAIL.
set -euo pipefail

project_root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$project_root"

export RODERIK_RUN_BROWSER_TESTS=1
export GOCACHE="${GOCACHE:-$project_root/.cache/go-build}"
export GOMODCACHE="${GOMODCACHE:-$project_root/.cache/go-mod}"
# Unix sockets in the client tests fail on a long TMPDIR; keep it short.
export TMPDIR="${SMOKE_TMPDIR:-/tmp}"

echo "browser smoke suite"
echo "  binary: $(command -v chromium || command -v google-chrome || echo 'discovery via launcher')"
exec go test ./internal/agent/daemon -run TestBrowserSmoke -v -count=1 "$@"
