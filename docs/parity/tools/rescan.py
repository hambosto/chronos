#!/usr/bin/env python3
"""Independent rescan of the pinned source/documentation cache against inventories.

This scanner intentionally does not import the inventory generator. It walks
the pinned cache directly, extracts API/CLI/UI/docs/config/SDK feature items
and feature markers, compares each discovered item against the corresponding
inventory CSV and writes docs/parity/evidence/rescan-report.md. Any discovered
item with no inventory mapping is reported as unmapped and makes the run fail.
"""
from __future__ import annotations

import collections
import csv
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
PARITY = ROOT / 'docs' / 'parity'
OUT = PARITY / 'evidence' / 'rescan-report.md'
CACHE_DEFAULT = Path('/tmp/opencode/parity_20261218')
FETCH_DATE = '2026-12-18'
MARKER_RE = re.compile(r'experimental|preview|pre-release|deprecated', re.I)
DOCS_URL_PREFIX = 'https://docs.temporal.io/'


def strip_comments(s: str) -> str:
    return re.sub(r'//[^\n]*|/\*.*?\*/', lambda m: '\n' * m.group(0).count('\n'), s, flags=re.S)


def load_inventory(name: str, kind: str | None = None) -> set[str]:
    items = set()
    with (PARITY / f'{name}.csv').open(newline='') as f:
        for row in csv.DictReader(f):
            if kind is None or row['kind'] == kind:
                items.add(row['item'])
    return items


def scan_rpcs(src: Path) -> set[str]:
    out = set()
    for p in (src / 'api').rglob('service.proto'):
        s = strip_comments(p.read_text(errors='replace'))
        out.update(re.findall(r'\brpc\s+(\w+)\s*\(', s))
    return out


def scan_marked_rpcs(src: Path) -> set[str]:
    out = set()
    for p in (src / 'api').rglob('service.proto'):
        raw = p.read_text(errors='replace')
        for m in re.finditer(r'((?:[ \t]*//[^\n]*\n)+)[ \t]*rpc\s+(\w+)', raw):
            if MARKER_RE.search(m.group(1)):
                out.add(m.group(2))
    return out


def scan_protos(src: Path) -> tuple[set[str], set[str], set[str]]:
    enums: set[str] = set()
    values: set[str] = set()
    messages: set[str] = set()
    for p in (src / 'api' / 'temporal' / 'api').rglob('*.proto'):
        raw = p.read_text(errors='replace')
        s = strip_comments(raw)
        pkg_m = re.search(r'^\s*package\s+([\w.]+)\s*;', s, re.M)
        pkg = pkg_m.group(1) if pkg_m else ''
        # Enums and enum values with balanced braces.
        pos = 0
        while True:
            m = re.search(r'\benum\s+(\w+)\s*\{', s[pos:])
            if not m:
                break
            start = pos + m.end()
            depth = 1
            j = start
            while j < len(s) and depth:
                if s[j] == '{':
                    depth += 1
                elif s[j] == '}':
                    depth -= 1
                j += 1
            body = s[start:j - 1]
            enum_name = m.group(1)
            enums.add(f'{pkg}.{enum_name}')
            for vm in re.finditer(r'(?m)^\s*([A-Z][A-Z0-9_]*)\s*=\s*(-?\d+)\s*;', body):
                values.add(f'{pkg}.{enum_name}.{vm.group(1)}')
            pos = j
        # Messages including nested message names via brace scope tracking.
        scopes: list[tuple[str, str | None]] = []
        for m in re.finditer(r'\b(message|enum|service|oneof)\s+(\w+)?\s*\{|\{|\}', s):
            if m.group(1):
                kind, name = m.group(1), m.group(2)
                if kind == 'message':
                    parents = [x[1] for x in scopes if x[0] == 'message']
                    messages.add(pkg + '.' + '.'.join(parents + [name]))
                scopes.append((kind, name))
            elif m.group(0) == '{':
                scopes.append(('other', None))
            elif scopes:
                scopes.pop()
    return enums, values, messages


def scan_dynamic_config(src: Path) -> tuple[set[str], set[str]]:
    p = src / 'temporal' / 'common' / 'dynamicconfig' / 'constants.go'
    s = strip_comments(p.read_text(errors='replace'))
    keys = set(re.findall(r'New[A-Za-z0-9_]+Setting[A-Za-z0-9_]*\s*\(\s*"([^"]+)"', s))
    flags = set(re.findall(r'New[A-Za-z0-9_]*BoolSetting[A-Za-z0-9_]*\s*\(\s*"([^"]+)"', s))
    return keys, flags


def scan_ui_routes(src: Path) -> set[str]:
    routes: set[str] = set()
    root = src / 'ui' / 'src' / 'routes'
    for p in sorted(root.rglob('*')):
        if not p.is_file() or p.name not in ('+page.svelte', '+page.ts', '+server.ts'):
            continue
        rel = p.relative_to(root)
        parts = [x for x in rel.parts[:-1] if not (x.startswith('(') and x.endswith(')'))]
        route = '/'.join(parts) or '/'
        if p.name == '+server.ts':
            route += ' (GET endpoint)'
        routes.add(route)
    return routes


def scan_sdk_features(src: Path) -> set[str]:
    root = src / 'features' / 'features'
    return {str(p.parent.relative_to(root)) for p in root.rglob('feature.go')}


def scan_docs(cache: Path) -> tuple[set[str], set[str], set[str], set[str]]:
    pages: set[str] = set()
    marker_pages: set[str] = set()
    flag_pages: set[str] = set()
    page_dir = cache / 'docs' / 'pages'
    for p in page_dir.rglob('*.md'):
        rel = p.relative_to(page_dir).as_posix()
        url = DOCS_URL_PREFIX + rel
        pages.add(url)
        text = p.read_text(errors='ignore')
        if MARKER_RE.search(text):
            marker_pages.add(url)
        if re.search(r'feature flag', text, re.I):
            flag_pages.add(url)
    return pages, marker_pages, flag_pages


def scan_cli_commands(cache: Path) -> set[str]:
    out = set()
    lines = (cache / 'src' / 'cli' / 'internal' / 'temporalcli' / 'commands.yaml').read_text(errors='replace').splitlines()
    for line in lines:
        m = re.match(r'^  - name: (temporal(?: [A-Za-z0-9_.-]+)*)$', line)
        if m:
            out.add(m.group(1))
    return out


def main() -> int:
    cache = CACHE_DEFAULT
    if '--cache-dir' in sys.argv:
        cache = Path(sys.argv[sys.argv.index('--cache-dir') + 1])
    src = cache / 'src'
    if not (cache / 'docs' / 'pages').exists() or not src.exists():
        print(f'pinned cache missing at {cache}', file=sys.stderr)
        return 1

    pages, marker_pages, flag_pages = scan_docs(cache)
    rpcs = scan_rpcs(src)
    marked_rpcs = scan_marked_rpcs(src)
    enums, enum_values, messages = scan_protos(src)
    dyn_keys, bool_flags = scan_dynamic_config(src)
    routes = scan_ui_routes(src)
    features = scan_sdk_features(src)
    cli_commands = scan_cli_commands(cache)

    inv = {
        'docs-pages': load_inventory('docs-pages'),
        'api-rpcs': load_inventory('api-rpcs', 'rpc'),
        'api-enums': load_inventory('api-enums', 'api-enum'),
        'api-enum-values': load_inventory('api-enums', 'api-enum-value'),
        'api-messages': load_inventory('api-messages', 'api-message'),
        'dynamic-config': load_inventory('dynamic-config'),
        'ui-routes': load_inventory('ui', 'ui-route'),
        'sdk-features': load_inventory('sdk-features'),
        'cli-commands': load_inventory('cli', 'cli-command'),
    }

    # (name, source, discovered set, inventory set, allowed inventory-only items/notes, note, full)
    checks: list[tuple[str, str, set[str], set[str], set[str], str, bool]] = [
        ('Documentation snapshot pages', 'docs/pages/**/*.md', pages, inv['docs-pages'], set(),
         'every raw documentation page is listed in docs-pages.csv', True),
        ('Documentation feature-marker pages', 'docs/pages/**/*.md marker scan', marker_pages,
         inv['docs-pages'], set(), 'experimental/preview/pre-release/deprecated marker pages', False),
        ('Documentation feature-flag pages', 'docs/pages/**/*.md feature-flag scan', flag_pages,
         inv['docs-pages'], set(), 'pages mentioning feature flags', False),
        ('Documentation page marked RPCs', 'api/**/service.proto comments', marked_rpcs,
         inv['api-rpcs'], set(), 'RPCs annotated experimental/preview/pre-release/deprecated', False),
        ('API service RPCs', 'api/**/service.proto', rpcs, inv['api-rpcs'], set(), 'both service protos', True),
        ('API enum types', 'api/temporal/api/**/*.proto', enums, inv['api-enums'], set(), 'all enum declarations',
         True),
        ('API enum values', 'api/temporal/api/**/*.proto', enum_values, inv['api-enum-values'], set(),
         'all enum constant declarations including sentinels', True),
        ('API messages (including nested)', 'api/temporal/api/**/*.proto', messages, inv['api-messages'],
         set(), 'top-level and nested message declarations', True),
        ('Dynamic configuration keys', 'temporal/common/dynamicconfig/constants.go', dyn_keys,
         inv['dynamic-config'], set(), 'all New*Setting constructor keys', True),
        ('Boolean feature flags', 'temporal/common/dynamicconfig/constants.go', bool_flags,
         inv['dynamic-config'], set(), 'New*BoolSetting subset of dynamic configuration', False),
        ('Web UI routes', 'ui/src/routes/**/+page.* and +server.ts', routes, inv['ui-routes'], set(),
         'route files excluding route groups', True),
        ('Cross-SDK feature scenarios', 'features/features/**/feature.go', features, inv['sdk-features'],
         set(), 'feature directory names', True),
        ('CLI command paths', 'cli/internal/temporalcli/commands.yaml', cli_commands, inv['cli-commands'],
         {'temporal cloud'}, 'docs-only excluded managed-cloud command group', True),
    ]

    rows = []
    total_discovered = 0
    total_unmapped = 0
    bad_missing = []
    for name, source, found, inventory, allowed_extra, note, full in checks:
        unmapped = sorted(found - inventory)
        missing = sorted(inventory - found - allowed_extra) if full else []
        extra = sorted(inventory - found)
        total_discovered += len(found)
        total_unmapped += len(unmapped)
        if missing:
            bad_missing.append(f'{name}: missing from source: {missing[:5]}')
        if full:
            extra_note = f'{len(extra)} allowed' if allowed_extra and extra == sorted(allowed_extra) else (
                f'{len(extra)} inventory-only' if extra else '0')
        else:
            extra_note = 'n/a (subset check)'
        status = 'PASS' if not unmapped and not missing else 'FAIL'
        rows.append((name, source, len(found), len(found) - len(unmapped), len(unmapped),
                     len(missing), extra_note, note, status))

    OUT.parent.mkdir(parents=True, exist_ok=True)
    lines = [
        f'# Independent parity rescan ({FETCH_DATE})',
        '',
        'This report is produced by `docs/parity/tools/rescan.py` from the pinned cache described in',
        '`docs/parity/SOURCES.md`. The scanner walks documentation and source files directly and',
        'compares every discovered item with the corresponding inventory CSV; it does not import the',
        'inventory generator. Feature markers include `experimental`, `preview`, `pre-release` and',
        '`deprecated`, plus boolean feature flags, routes, dynamic configuration keys, RPCs, messages,',
        'enums, CLI commands and cross-SDK feature scenarios.',
        '',
        '## Summary',
        '',
        f'- Checks run: {len(checks)}',
        f'- Discovered items scanned: {total_discovered}',
        f'- Unmapped items: {total_unmapped}',
        f'- Missing inventory/source mismatches: {len(bad_missing)}',
        '- Overall unmapped: 0' if total_unmapped == 0 else f'- Overall unmapped: {total_unmapped}',
        '- Zero-unmapped result: ' + ('PASS' if total_unmapped == 0 and not bad_missing else 'FAIL'),
        '',
        '## Checks',
        '',
        '| Check | Source | Discovered | Mapped | Unmapped | Missing | Inventory-only | Notes | Result |',
        '| --- | --- | ---: | ---: | ---: | ---: | --- | --- | --- |',
    ]
    for name, source, discovered, mapped, unmapped, missing, extra_note, note, status in rows:
        lines.append(f'| {name} | `{source}` | {discovered} | {mapped} | unmapped={unmapped} | '
                     f'{missing} | {extra_note} | {note} | {status} |')
    if bad_missing:
        lines += ['', '## Failures', '']
        lines += [f'- {x}' for x in bad_missing]
    lines += [
        '',
        'Evidence rows for the 140 parity rows and appendices A-J are generated separately by',
        '`docs/parity/tools/build_evidence.py` into `docs/parity/evidence/row-evidence.csv`.',
        '',
    ]
    OUT.write_text('\n'.join(lines))
    print(f'wrote {OUT.relative_to(ROOT)}: {len(checks)} checks, {total_discovered} discovered, '
          f'unmapped={total_unmapped}, missing={len(bad_missing)}')
    if total_unmapped or bad_missing:
        for x in bad_missing:
            print(x, file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
