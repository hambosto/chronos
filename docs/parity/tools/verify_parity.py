#!/usr/bin/env python3
"""Verify parity inventories, evidence/rescan artifacts, generated tables and PRD invariants.

Re-runnable after regenerating inventories, evidence and reference tables. Exits
non-zero with a list of failures when any invariant is broken.
"""
from __future__ import annotations

import collections
import csv
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
PARITY = ROOT / 'docs' / 'parity'
PRD = ROOT / 'docs' / 'prd'
EVIDENCE = PARITY / 'evidence' / 'row-evidence.csv'
RESCAN = PARITY / 'evidence' / 'rescan-report.md'

INVENTORIES = [
    'api-rpcs', 'api-messages', 'api-enums', 'events-commands', 'failure-causes',
    'dynamic-config', 'metrics', 'server-config', 'system-workflows', 'admin-tools',
    'cli', 'ui', 'sdk-go-api', 'sdk-features', 'tests', 'docs-pages', 'releases',
    'search-attributes', 'errors-and-limits',
]
EXPECTED = {
    'admin-tools': {'total': 54, 'statuses': {'added': 52, 'excluded': 2}},
    'api-enums': {'total': 544, 'statuses': {'covered': 467, 'internal-only': 77}},
    'api-messages': {'total': 3649, 'statuses': {'covered': 3646, 'internal-only': 3}},
    'api-rpcs': {'total': 138, 'statuses': {'covered': 138}},
    'cli': {'total': 1369, 'statuses': {'covered': 1107, 'corrected': 259, 'excluded': 3}},
    'docs-pages': {'total': 834, 'statuses': {'covered': 736, 'corrected': 9, 'excluded': 89}},
    'dynamic-config': {'total': 684, 'statuses': {'covered': 683, 'excluded': 1}},
    'errors-and-limits': {'total': 187, 'statuses': {'covered': 186, 'excluded': 1}},
    'events-commands': {'total': 79, 'statuses': {'covered': 77, 'internal-only': 2}},
    'failure-causes': {'total': 138, 'statuses': {'covered': 116, 'corrected': 15, 'internal-only': 7}},
    'metrics': {'total': 732, 'statuses': {'covered': 732}},
    'releases': {'total': 9772, 'statuses': {'covered': 9365, 'corrected': 127, 'internal-only': 280}},
    'sdk-features': {'total': 95, 'statuses': {'covered': 93, 'corrected': 2}},
    'sdk-go-api': {'total': 1085, 'statuses': {'covered': 1083, 'corrected': 2}},
    'search-attributes': {'total': 70, 'statuses': {'covered': 40, 'corrected': 8, 'excluded': 4, 'internal-only': 18}},
    'server-config': {'total': 1886, 'statuses': {'covered': 1540, 'corrected': 24, 'excluded': 322}},
    'system-workflows': {'total': 45, 'statuses': {'covered': 44, 'internal-only': 1}},
    'tests': {'total': 5971, 'statuses': {'covered': 5907, 'excluded': 64}},
    'ui': {'total': 308, 'statuses': {'covered': 302, 'corrected': 3, 'excluded': 3}},
}
COLUMNS = ['item', 'kind', 'source_path_or_url', 'source_version', 'notes',
           'chronos_name', 'prd_location', 'status']
EVIDENCE_COLUMNS = ['row_id', 'prd_location', 'inventory_ref_count', 'inventory_files',
                    'evidence', 'status', 'notes']
STATUSES = {'covered', 'added', 'corrected', 'excluded', 'internal-only', 'unverified'}
BANNED = re.compile(
    r'(\btemporal\b|temporalio|temporal_|temporal\.io|\bnexus\b|nexus[a-z0-9_]*|'
    r'\bsticky\b|\bmemo\b|search[ -]attribute|continue[- ]as[- ]new|'
    r'\bvisibility\b|deployment[ -]version|\btctl\b)', re.I)
FORBIDDEN = re.compile(r'\bTBD\b|placeholder|confirm in audit|see Temporal docs', re.I)

errors: list[str] = []


def fail(msg: str):
    errors.append(msg)


def read_csv(name: str) -> list[dict]:
    path = PARITY / f'{name}.csv'
    if not path.exists():
        fail(f'missing inventory {path}')
        return []
    with path.open(newline='') as f:
        reader = csv.DictReader(f)
        if reader.fieldnames != COLUMNS:
            fail(f'{name}: wrong columns {reader.fieldnames}')
        rows = list(reader)
    if not rows:
        fail(f'{name}: empty inventory')
    for i, r in enumerate(rows, 2):
        for c in COLUMNS:
            if r.get(c) is None or not str(r[c]).strip():
                fail(f'{name}:{i}: blank column {c}')
        st = r.get('status', '')
        if st not in STATUSES:
            fail(f'{name}:{i}: bad status {st!r}')
        if st == 'unverified':
            fail(f'{name}:{i}: unverified row is not allowed in a complete pass')
        if st in ('excluded', 'internal-only', 'unverified'):
            if not re.search(r'(reason|justification|needs|exclusion)', r.get('notes', ''), re.I):
                fail(f'{name}:{i}: {st} row lacks reason/justification in notes')
        if BANNED.search((r.get('chronos_name', '') + ' ' + r.get('prd_location', ''))):
            fail(f'{name}:{i}: reference-branded token in product columns: {r.get("chronos_name")} | {r.get("prd_location")}')
        refs = re.findall(r'docs/prd/[A-Za-z0-9./_-]+\.md', r.get('prd_location', ''))
        if not refs:
            fail(f'{name}:{i}: prd_location lacks a docs/prd/*.md reference')
        for md in refs:
            if not (ROOT / md).exists():
                fail(f'{name}:{i}: missing PRD path in mapping: {md}')
    items = [r['item'] for r in rows]
    dups = [k for k, v in collections.Counter(items).items() if v > 1]
    if dups:
        fail(f'{name}: duplicate item rows: {dups[:5]}')
    return rows


def verify_evidence(matrix_rows: list[tuple[str, str]], all_rows: dict[str, list[dict]]):
    if not EVIDENCE.exists():
        fail(f'missing evidence CSV {EVIDENCE.relative_to(ROOT)}')
        return
    with EVIDENCE.open(newline='') as f:
        reader = csv.DictReader(f)
        if reader.fieldnames != EVIDENCE_COLUMNS:
            fail(f'row-evidence.csv: wrong columns {reader.fieldnames}')
        rows = list(reader)
    if len(rows) != 150:
        fail(f'row-evidence.csv: expected 150 rows (140 parity + 10 appendices), got {len(rows)}')
    ids = [r.get('row_id', '') for r in rows]
    if len(ids) != len(set(ids)):
        fail('row-evidence.csv: duplicate row_id values')
    expected_ids = [rid for rid, _ in matrix_rows] + [f'Appendix {c}' for c in 'ABCDEFGHIJ']
    missing = [i for i in expected_ids if i not in set(ids)]
    extra = [i for i in set(ids) - set(expected_ids)]
    if missing:
        fail(f'row-evidence.csv: missing row IDs: {missing[:10]}')
    if extra:
        fail(f'row-evidence.csv: unexpected row IDs: {sorted(extra)[:10]}')
    for idx, r in enumerate(rows, 2):
        for c in EVIDENCE_COLUMNS:
            if r.get(c) is None or not str(r[c]).strip():
                fail(f'row-evidence.csv:{idx}: blank column {c}')
        if r.get('status') != 'mapped':
            fail(f'row-evidence.csv:{idx}: status must be mapped, got {r.get("status")!r}')
        for md in re.findall(r'docs/prd/[A-Za-z0-9./_-]+\.md', r.get('prd_location', '')):
            if not (ROOT / md).exists():
                fail(f'row-evidence.csv:{idx}: missing PRD path: {md}')
    # Recompute inventory references and validate evidence kinds.
    joined = []
    for name in INVENTORIES:
        for row in all_rows.get(name, []):
            joined.append((name, ' '.join(row.values())))
    by_id = {r['row_id']: r for r in rows}
    for rid, _ in matrix_rows:
        r = by_id.get(rid)
        if not r:
            continue
        actual = sum(1 for _, text in joined if re.search(r'\b' + re.escape(rid) + r'\b', text))
        if r.get('inventory_ref_count') != str(actual):
            fail(f'row-evidence.csv: {rid} inventory_ref_count={r.get("inventory_ref_count")} actual={actual}')
        ev = r.get('evidence', '')
        if rid.startswith('X'):
            if not ev.startswith('intentional Chronos+ extra; PRD section 10'):
                fail(f'row-evidence.csv: {rid} lacks intentional Chronos+ extra citation')
            if actual and 'cross-references:' not in ev:
                fail(f'row-evidence.csv: {rid} has inventory refs but no cross-references')
        elif actual > 0:
            if not ev.startswith('inventory references:'):
                fail(f'row-evidence.csv: {rid} lacks inventory evidence')
        else:
            if not ev.startswith('curated pinned references:'):
                fail(f'row-evidence.csv: {rid} has zero refs and lacks curated pinned evidence')
    for c in 'ABCDEFGHIJ':
        r = by_id.get(f'Appendix {c}')
        if r and not r.get('evidence', '').startswith('generated reference tables and inventory CSVs:'):
            fail(f'row-evidence.csv: Appendix {c} evidence lacks generated-table citation')


def verify_rescan():
    if not RESCAN.exists():
        fail(f'missing rescan report {RESCAN.relative_to(ROOT)}')
        return
    report = RESCAN.read_text()
    for needle in [
        '- Unmapped items: 0', '- Missing inventory/source mismatches: 0', '- Overall unmapped: 0',
        '- Zero-unmapped result: PASS',
        'Documentation snapshot pages', 'Documentation feature-marker pages',
        'Documentation feature-flag pages', 'Documentation page marked RPCs',
        'API service RPCs', 'API enum types', 'API enum values', 'API messages (including nested)',
        'Dynamic configuration keys', 'Boolean feature flags', 'Web UI routes',
        'Cross-SDK feature scenarios', 'CLI command paths',
    ]:
        if needle not in report:
            fail(f'rescan-report.md missing required marker: {needle}')
    check_rows = [l for l in report.splitlines() if l.startswith('| ') and l.endswith('|')]
    data_rows = [l for l in check_rows if not l.startswith('| Check ') and '---' not in l]
    if len(data_rows) < 13:
        fail(f'rescan-report.md has only {len(data_rows)} check rows, expected at least 13')
    for line in data_rows:
        if '| FAIL |' in line or 'unmapped=0' not in line:
            fail(f'rescan-report.md non-passing or nonzero-unmapped check row: {line[:120]}')
    for m in re.finditer(r'unmapped=(\d+)', report):
        if m.group(1) != '0':
            fail(f'rescan-report.md has nonzero unmapped count: {m.group(0)}')


def main() -> int:
    actual_csvs = {p.stem for p in PARITY.glob('*.csv')}
    if actual_csvs != set(INVENTORIES):
        fail(f'inventory files mismatch: extra={sorted(actual_csvs-set(INVENTORIES))} missing={sorted(set(INVENTORIES)-actual_csvs)}')
    all_rows: dict[str, list[dict]] = {}
    total = collections.Counter()
    n_total = 0
    for name in INVENTORIES:
        rows = read_csv(name)
        all_rows[name] = rows
        c = collections.Counter(r.get('status', '') for r in rows)
        total.update(c)
        n_total += len(rows)
        exp = EXPECTED[name]
        if len(rows) != exp['total'] or dict(c) != exp['statuses']:
            fail(f'{name}: counts {len(rows)} {dict(c)} != expected {exp["total"]} {exp["statuses"]}')
    print('Inventory rows:', n_total, ' '.join(f'{k}={total[k]}' for k in sorted(total)))
    if n_total != 27640 or total['unverified'] != 0:
        fail(f'overall inventory totals mismatch: total={n_total} unverified={total["unverified"]}')

    # SOURCES pins and snapshot facts.
    sources = (PARITY / 'SOURCES.md').read_text()
    if '2026-12-18' not in sources or '834' not in sources or re.search(r'\b830\b', sources):
        fail('SOURCES.md missing fetch date or 834-page snapshot, or retains stale 830 count')
    sha_rows = re.findall(r'^\| `([^`]+)` \| (?:tag `[^`]+`|`main`) \| `([0-9a-f]{40})`', sources, re.M)
    if len(sha_rows) < 20:
        fail(f'SOURCES.md has only {len(sha_rows)} pinned repository commits')
    if 'restore-namespace' not in sources and 'restorenamespace' not in sources:
        fail('SOURCES.md missing namespace restore reference-version gap note')
    if not (ROOT / 'docs/parity/tools/generate_inventories.py').exists():
        fail('missing generator implementation')
    for tool in ['fetch_sources.sh', 'generate_inventories.py', 'render_reference_tables.py',
                 'build_evidence.py', 'rescan.py', 'verify_parity.py']:
        if not (ROOT / 'docs/parity/tools' / tool).exists():
            fail(f'missing docs/parity/tools/{tool}')

    # Generated reference tables must match inventory counts.
    def block(path: Path, marker: str) -> str:
        text = path.read_text()
        m = re.search(r'<!-- BEGIN ' + re.escape(marker) + r' -->\n(.*?)\n<!-- END ' + re.escape(marker) + r' -->', text, re.S)
        if not m:
            fail(f'missing generated block {marker} in {path.name}')
            return ''
        return m.group(1)

    def table_rows(text: str) -> int:
        lines = text.splitlines()
        rows = 0
        for i, l in enumerate(lines):
            if l.startswith('| ') and i + 1 < len(lines) and re.match(r'^\| ---', lines[i+1]):
                continue
            if l.startswith('| ') and not l.startswith('| ---'):
                rows += 1
        return rows

    dyn = block(PRD / '26-appendix-a-limits-and-defaults.md', 'GENERATED A.1 DYNAMIC CONFIG')
    dyn_expected = len([r for r in all_rows['dynamic-config'] if r['status'] not in ('excluded', 'internal-only', 'unverified')])
    if table_rows(dyn) != dyn_expected or dyn_expected != 683:
        fail(f'Appendix A.1 dynamic config rows={table_rows(dyn)} expected={dyn_expected}')
    ev = block(PRD / '28-appendix-c-event-catalog.md', 'GENERATED C.1 EVENT TYPES')
    if table_rows(ev) != len([r for r in all_rows['events-commands'] if r['kind'] == 'event']) or table_rows(ev) != 61:
        fail(f'Appendix C.1 event rows={table_rows(ev)} expected=61')
    cmdf = block(PRD / '29-appendix-d-commands-and-failures.md', 'GENERATED D.4 D.6 ENUMS AND FAILURES')
    parts = re.split(r'\n### D\.[456] ', '\n### D.4 ' + cmdf)

    def section_count(text: str, heading: str, next_heading: str | None) -> int:
        start = text.find(heading)
        if start < 0:
            return -1
        end = text.find(next_heading, start + len(heading)) if next_heading else len(text)
        return table_rows(text[start:end])

    d4 = section_count(cmdf, '### D.4', '### D.5')
    d5 = section_count(cmdf, '### D.5', '### D.6')
    d6 = section_count(cmdf, '### D.6', None)
    if d4 != len([r for r in all_rows['events-commands'] if r['kind'] == 'command']) or d4 != 18:
        fail(f'Appendix D.4 command rows={d4} expected=18')
    if d5 != len([r for r in all_rows['failure-causes'] if r['kind'] == 'failure-cause']) or d5 != 73:
        fail(f'Appendix D.5 failure rows={d5} expected=73')
    if d6 != len([r for r in all_rows['errors-and-limits'] if r['kind'] == 'api-error']) or d6 != 20:
        fail(f'Appendix D.6 API error rows={d6} expected=20')
    met = block(PRD / '34-appendix-i-metrics-ui-security.md', 'GENERATED I.5 METRIC REFERENCE')
    svc_n = len([r for r in all_rows['metrics'] if r['kind'] == 'service-metric'])
    sdk_n = len([r for r in all_rows['metrics'] if r['kind'].startswith('sdk-metric')])
    i5 = section_count(met, '#### I.5.1', '#### I.5.2') + section_count(met, '#### I.5.2', None)
    if svc_n != 678 or sdk_n != 54 or i5 != 732:
        fail(f'Appendix I.5 rows={i5} expected=732 (service {svc_n}=678, sdk {sdk_n}=54)')

    # Parity matrix counts and cross references.
    matrix = (PRD / '02-parity-matrix-and-scope.md').read_text()
    m31 = re.search(r'### 3\.1 .*?(?=\n### 3\.2 )', matrix, re.S)
    m32 = re.search(r'### 3\.2 .*?(?=\n### 3\.3 )', matrix, re.S)
    rows31 = re.findall(r'^\| ([A-Z]\d\d) \| .*? \| ([123]) \|$', m31.group(0) if m31 else '', re.M)
    rows32 = re.findall(r'^\| ([A-Z]\d\d) \| .*? \| ([123]) \|$', m32.group(0) if m32 else '', re.M)
    if len(rows31) != 124:
        fail(f'section 3.1 has {len(rows31)} rows, expected 124')
    tier31 = collections.Counter(t for _, t in rows31)
    if tier31 != {'1': 35, '2': 65, '3': 24}:
        fail(f'section 3.1 tier counts {dict(tier31)} != 35/65/24')
    if len(rows32) != 16:
        fail(f'section 3.2 has {len(rows32)} rows, expected 16')
    ids = [i for i, _ in rows31 + rows32]
    if len(ids) != 140 or len(ids) != len(set(ids)):
        fail(f'combined matrix IDs count/unique mismatch: {len(ids)}/{len(set(ids))}')
    if ('T37', '2') not in rows31:
        fail('T37 missing from section 3.1 as Tier 2')
    sem09 = (PRD / '09-execution-semantics-32-37.md').read_text()
    sem08 = (PRD / '08-execution-semantics-24-31.md').read_text()
    if '7.38: T37' not in (PRD / '06-execution-semantics-01-14.md').read_text():
        fail('section 7 row index missing 7.38: T37')
    if '### 7.38 Diagnostic administration tool (T37)' not in sem09:
        fail('section 7.38 missing')
    milestones = (PRD / '22-milestones-and-acceptance.md').read_text()
    tasks = (ROOT / 'TASKS.md').read_text()
    for rid in ids:
        if not re.search(r'(?<![A-Z0-9])' + rid + r'(?![0-9])', milestones):
            fail(f'parity row {rid} missing from milestone table')
        if not re.search(r'(?<![A-Z0-9])' + rid + r'(?![0-9])', tasks):
            fail(f'parity row {rid} missing from TASKS.md')
    if 'M13b.35 Diagnostic administration tool (T37)' not in tasks or 'all 124 section 3.1 rows' not in tasks:
        fail('TASKS.md missing T37 task or 124-row count')
    for token, where in [('--region-id', sem08), ('chronos admin db', sem09)]:
        if token not in where:
            fail(f'expected {token} in semantics')
    if 'scan-bridge-state' not in sem09:
        fail('T37 bridge-state scan name missing in 7.38')
    extra_bad = [r['chronos_name'] for r in all_rows['cli'] if 'unpause' in r['item'] and 'region-id' in r['item']]
    if extra_bad:
        fail(f'bogus unpause region-id CLI rows: {extra_bad[:3]}')

    verify_evidence([(i, '3.1' if (i, t) in rows31 else '3.2') for i, t in rows31 + rows32], all_rows)
    verify_rescan()

    # PRD mirror and forbidden deferral text.
    expected_prd = ''.join(p.read_text() for p in sorted(PRD.glob('*.md')))
    if (ROOT / 'PRD.md').read_text() != expected_prd:
        fail('PRD.md is out of sync with docs/prd/*.md (run scripts/sync-prd.sh)')
    for p in list(PRD.glob('*.md')) + [ROOT / 'TASKS.md', ROOT / 'docs/DECISIONS.md', ROOT / 'docs/PARITY_AUDIT.md']:
        text = p.read_text()
        m = FORBIDDEN.search(text)
        if m:
            fail(f'forbidden deferral text {m.group(0)!r} in {p.relative_to(ROOT)}')

    # Global documented counts must match the generated inventories.
    summary = f'Counts across all CSVs are {n_total:,} rows: {total["covered"]:,} covered, {total["added"]:,} added, {total["corrected"]:,} corrected, {total["excluded"]:,} excluded, {total["internal-only"]:,} internal-only, {total["unverified"]:,} unverified.'
    audit = (ROOT / 'docs/PARITY_AUDIT.md').read_text()
    if summary not in audit:
        fail(f'PARITY_AUDIT.md missing current count summary: {summary}')
    dec = (ROOT / 'docs/DECISIONS.md').read_text()
    dec_summary = f'Final inventory counts for this pass are {n_total:,} rows: {total["covered"]:,} covered, {total["added"]:,} added, {total["corrected"]:,} corrected, {total["excluded"]:,} excluded, {total["internal-only"]:,} internal-only, {total["unverified"]:,} unverified.'
    if dec_summary not in dec:
        fail(f'DECISIONS.md missing current count summary: {dec_summary}')
    for needle in ['834 raw documentation pages', 'row-evidence.csv', 'rescan-report.md', 'restore-namespace']:
        if needle not in audit:
            fail(f'PARITY_AUDIT.md missing source-complete pass marker: {needle}')
    for needle in ['834-page', 'row-evidence.csv', 'rescan-report.md', 'restore-namespace']:
        if needle not in dec:
            fail(f'DECISIONS.md missing source-complete pass marker: {needle}')
    if 'All 19 parity inventories' not in matrix:
        fail('PRD section 3 summary missing 19-inventory statement')

    # Naming check.
    proc = subprocess.run(['bash', str(ROOT / 'scripts/check-naming.sh')], cwd=ROOT, capture_output=True, text=True)
    if proc.returncode != 0:
        fail('naming check failed:\n' + proc.stdout + proc.stderr)

    if errors:
        print(f'FAILED ({len(errors)}):', file=sys.stderr)
        for e in errors[:80]:
            print(' -', e, file=sys.stderr)
        return 1
    print('verify passed: 19 inventories,', n_total, 'rows, 140 parity rows, 10 appendices, '
          'evidence/rescan clean, generated tables and PRD checks clean')
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
