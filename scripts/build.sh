#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

# MyGo desktop app for the current platform.
go tool mygo build

# Pure-Go CLI for the current platform.
CGO_ENABLED=0 go build ./cmd/unmoji-cli
