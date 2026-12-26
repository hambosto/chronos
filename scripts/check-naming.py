#!/usr/bin/env python3
"""Fail if reference-branded names appear in code surfaces outside the
allowed locations: docs/parity/**, scripts/parity/**, internal/wire/**.
Code surfaces are source/config files (.go/.proto/.sql/.ts/.tsx/.js/.jsx/
.css/.py/.yaml/.yml/.toml/.json/.html); documentation prose (.md) is not
scanned — reference names in docs are governed by review, and banned
pattern words such as "visibility"/"memo" are ordinary English in prose.
Usage: python scripts/check-naming.py
"""
import os
import re
import sys
from pathlib import Path

pat = re.compile(
    r'(\btemporal\b|temporalio|temporal_|temporal\.io|\bnexus\b|nexus[a-z0-9_]*|'
    r'\bsticky\b|\bmemo\b|search[ -]attribute|continue[- ]as[- ]new|continueasnew|'
    r'\bvisibility\b|deployment[ -]version|\btctl\b)',
    re.I,
)
root = Path(__file__).resolve().parent.parent
CODE_EXTS = {'.go', '.proto', '.sql', '.ts', '.tsx', '.js', '.jsx', '.css', '.py', '.yaml', '.yml', '.toml', '.json', '.html'}
allowed_prefixes = (Path('docs/parity'), Path('scripts/parity'), Path('internal/wire'))
allowed_files = {Path('docs/prd/01-tech-stack-and-glossary.md'), Path('docs/PARITY_AUDIT.md')}
skip_files = {Path('scripts/check-naming.py')}
bad = []
for dirpath, dirnames, filenames in os.walk(root):
    dirnames[:] = [d for d in dirnames if d not in ('.git', 'node_modules', 'vendor')]
    for name in filenames:
        p = Path(dirpath) / name
        rel = p.relative_to(root)
        if name == 'doc.go':
            bad.append((str(rel), 0, 'doc.go', 'banned file name (DECISIONS §67)'))
            continue
        if name.endswith('.go') and not name.endswith(('.pb.go', '.sql.go')) \
                and rel.parts[0] not in ('api',) \
                and rel.parts[:3] != ('internal', 'persistence', 'query'):
            stem = name[:-3]
            for suf in ('_example_test', '_bench_test', '_test'):
                if stem.endswith(suf):
                    stem = stem[:-len(suf)]
                    break
            if len(stem.split('_')) > 2:
                bad.append((str(rel), 0, name, 'banned file name: more than two words, <domain>_<concern>.go only (DECISIONS §68)'))
                continue
        if p.suffix.lower() not in CODE_EXTS:
            continue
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
                bad.append((str(rel), n, m.group(0), line.strip()[:160]))
                break
if bad:
    for rel, n, term, line in bad[:200]:
        print(f'{rel}:{n}: banned term {term!r}: {line}')
    print(f'FAIL: {len(bad)} banned reference-branded occurrence(s)', file=sys.stderr)
    sys.exit(1)
print('naming check passed')
