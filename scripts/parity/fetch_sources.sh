#!/usr/bin/env bash
# Recreate the pinned source cache documented in docs/parity/SOURCES.md.
set -euo pipefail
root="$(cd "$(dirname "$0")/../.." && pwd)"
exec bash "$root/docs/parity/tools/fetch_sources.sh" "$@"
