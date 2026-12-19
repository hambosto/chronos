#!/usr/bin/env bash
# Fail if reference-branded names appear outside the allowed locations:
#   docs/prd/01-tech-stack-and-glossary.md (glossary), docs/PARITY_AUDIT.md,
#   docs/parity/**, internal/compat/**. PRD.md is a generated mirror; flagged
#   lines are allowed only when they also exist in an allowed source file.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
PY="$(command -v python3 || command -v python)"
"$PY" - <<'PY'
import os, re, sys
from pathlib import Path
pat = re.compile(
    r'(\btemporal\b|temporalio|temporal_|temporal\.io|\bnexus\b|nexus[a-z0-9_]*|'
    r'\bsticky\b|\bmemo\b|search[ -]attribute|continue[- ]as[- ]new|'
    r'\bvisibility\b|deployment[ -]version|\btctl\b)',
    re.I,
)
root = Path('.')
allowed_prefixes = (Path('docs/parity'), Path('internal/compat'))
allowed_files = {Path('docs/prd/01-tech-stack-and-glossary.md'), Path('docs/PARITY_AUDIT.md')}
skip_files = {Path('scripts/check-naming.sh')}
allowed_lines = set()
for f in list(allowed_files) + list(Path('docs/parity').rglob('*')) if Path('docs/parity').exists() else list(allowed_files):
    if f.is_file():
        try:
            allowed_lines.update(f.read_text(errors='ignore').splitlines())
        except Exception:
            pass
bad = []
for dirpath, dirnames, filenames in os.walk('.'):
    dirnames[:] = [d for d in dirnames if d not in ('.git', 'node_modules', 'vendor')]
    for name in filenames:
        p = Path(dirpath) / name
        rel = p.relative_to('.')
        if rel in skip_files or rel in allowed_files:
            continue
        if any(rel == pref or pref in rel.parents for pref in allowed_prefixes):
            continue
        try:
            raw = p.read_bytes()
            if b'\x00' in raw[:1024]:
                continue
            text = raw.decode('utf-8', 'ignore')
        except Exception:
            continue
        for n, line in enumerate(text.splitlines(), 1):
            for m in pat.finditer(line):
                if rel == Path('PRD.md') and line in allowed_lines:
                    continue
                bad.append((str(rel), n, m.group(0), line.strip()[:160]))
                break
if bad:
    for rel, n, term, line in bad[:200]:
        print(f'{rel}:{n}: banned term {term!r}: {line}')
    print(f'FAIL: {len(bad)} banned reference-branded occurrence(s)', file=sys.stderr)
    sys.exit(1)
print('naming check passed')
PY
