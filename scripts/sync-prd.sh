#!/usr/bin/env bash
# Regenerate PRD.md as the verbatim concatenation of docs/prd/*.md.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
tmp="$(mktemp)"
for f in docs/prd/*.md; do
  cat "$f" >> "$tmp"
done
mv "$tmp" PRD.md
echo "PRD.md regenerated from $(find docs/prd -maxdepth 1 -name '*.md' | wc -l) chapter files"
