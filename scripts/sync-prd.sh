#!/usr/bin/env bash
# Regenerate PRD.md as the verbatim concatenation of docs/prd/*.md.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT
for f in docs/prd/*.md; do
  cat "$f" >> "$tmp"
  # Guard against a glued heading if a chapter lacks a trailing newline.
  if [ -s "$f" ] && [ -n "$(tail -c 1 "$f")" ]; then
    printf '\n' >> "$tmp"
  fi
done
mv "$tmp" PRD.md
trap - EXIT
echo "PRD.md regenerated from $(find docs/prd -maxdepth 1 -name '*.md' | wc -l) chapter files"
