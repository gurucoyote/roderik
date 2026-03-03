#!/usr/bin/env bash
set -euo pipefail

echo "Cross-compiling roderik for Windows..."

: "${CACHE_ROOT:=$(pwd)/.cache}"
export GOCACHE="${GOCACHE:-$CACHE_ROOT/go-build}"
export GOMODCACHE="${GOMODCACHE:-$CACHE_ROOT/go-mod}"

mkdir -p "$GOCACHE" "$GOMODCACHE"

# Windows may keep the UNC-backed executable mapped while a daemon is running.
# Stop those processes first so rebuilds and relaunches are reliable.
if command -v tasklist.exe >/dev/null 2>&1 && command -v taskkill.exe >/dev/null 2>&1; then
  if tasklist.exe 2>/dev/null | tr -d '\r' | rg -q '^roderik\.exe[[:space:]]'; then
    echo "Stopping running roderik.exe processes..."
    taskkill.exe /F /IM roderik.exe >/dev/null 2>&1 || true
    sleep 1
  fi
fi

GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o roderik.exe .
echo "Build complete: roderik.exe"
