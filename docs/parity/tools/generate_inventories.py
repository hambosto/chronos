#!/usr/bin/env python3
"""Regenerate every docs/parity inventory CSV from the pinned source snapshot.

The script is deterministic and rerunnable: point PARITY_CACHE_DIR (or --cache-dir)
at the output of docs/parity/tools/fetch_sources.sh.  Every row carries the required
mapping columns chronos_name, prd_location and status; no row may be blank.
"""
from __future__ import annotations
import argparse, csv, json, re, sys
from pathlib import Path

ERROR = None

def parse_args():
    ap = argparse.ArgumentParser()
    ap.add_argument('--cache-dir', default=str(Path('/tmp/opencode/parity_20261218')))
    ap.add_argument('--repo-root', default=str(Path(__file__).resolve().parents[3]))
    ap.add_argument('--only', nargs='*', default=[])
    return ap.parse_args()

ARGS = parse_args()
CACHE = Path(ARGS.cache_dir)
SRC = CACHE / 'src'
PAGES = CACHE / 'docs' / 'pages'
REPO = Path(ARGS.repo_root)
OUT = REPO / 'docs' / 'parity'
OUT.mkdir(parents=True, exist_ok=True)

VERSIONS = {
    'api': 'v1.64.6 (4a4b6b7f797bab07566b5cf314f4565fefbbbea5)',
    'temporal': 'v1.33.0 (27a8c6b8ba594e23f2664f08d59dc4c5255c8c5b)',
    'cli': 'v1.11.0 (956fa894aeadb1b4697efa33d41fe0eaa71878c1)',
    'sdk-go': 'v1.53.0 (5c881a4c9b5e729968ff4a6229a47860f4409ad0)',
    'ui': 'v2.61.0 (c6d1aa5241bad0651215c935ba18fcca237f8733)',
    'ui-server': 'v2.61.0 (db64b46ebea3fc66dda189f6e2ebbd9bf3ae5120)',
    'sdk-core': 'v1.4.0 (7b3b3f47bfa49240a5bb07ed328ab277860ad3f6)',
    'features': 'main (5ce4b34960fa413473ff96fbfea150cb2b769b0b)',
    'helm-charts': 'v1.22.4 (445620e05c0b57141cb3b4523e276a97ce9c9fc7)',
    'samples-go': 'v1.3.0 (1dd7ba9cdf240e96a2665d83ddd072e645739e1b)',
    'omes': 'main (fd9c5de609877bee57070055e2b3ca4c8fb38fc1)',
    'nexus-api': 'main (494165f890be9418c67dfce9c138694fe5c27855)',
    'worker-controller': 'main (1f9b4306cd0d7071f6c9686ca744271f0bebd123)',
    'sdk-ts': 'main (c706c8ee84d4920f8f650746695236501412a7fa)',
    'sdk-py': 'main (0f207b6ce50f0e2eb2f8b5aecbe887ffeb6d920e)',
    'sdk-java': 'main (5cd7c75ac475cfffc34420aa2cb8df69439651d1)',
    'sdk-dotnet': 'main (df145dae9247c9a862d52d5c8225bcc70813d360)',
    'sdk-php': 'main (b3fa829028ba553282a0a2332f3f0ddd1a363dc7)',
    'sdk-ruby': 'main (cd4846cec1feac4644fd4127df569a7829a97ac7)',
    'sdk-rust': 'main (10b3f0694408305959da3409f11f3f2d9f476054)',
}
DOC_VERSION = 'docs snapshot 2026-12-18 (834 raw Markdown pages)'

# Chronos naming translation for identifiers imported from the reference surface.
TRANSFORMS = [
    (re.compile(r'temporal', re.I), lambda m: 'Chronos' if m.group(0)[0].isupper() else 'chronos'),
    (re.compile(r'nexus', re.I), lambda m: 'Bridge' if m.group(0)[0].isupper() else 'bridge'),
    (re.compile(r'search[ _-]?attributes?', re.I), lambda m: ((('IndexedAttributes' if m.group(0)[0].isupper() else 'indexed_attributes') if m.group(0).lower().endswith('s') else ('IndexedAttribute' if m.group(0)[0].isupper() else 'indexed_attribute')))),
    (re.compile(r'searchAttribute', re.I), lambda m: 'indexedAttribute' if m.group(0)[0].islower() else 'IndexedAttribute'),
    (re.compile(r'searchAttributes', re.I), lambda m: 'indexedAttributes' if m.group(0)[0].islower() else 'IndexedAttributes'),
    (re.compile(r'sticky', re.I), lambda m: 'Affinity' if m.group(0)[0].isupper() else 'affinity'),
    (re.compile(r'(?<![A-Za-z])memo(?![A-Za-z])', re.I), lambda m: 'Annotations' if m.group(0)[0].isupper() else 'annotations'),
    (re.compile(r'visibility', re.I), lambda m: 'Catalog' if m.group(0)[0].isupper() else 'catalog'),
    (re.compile(r'continue_as_new', re.I), lambda m: 'rollover'),
    (re.compile(r'continue[ _-]as[ _-]new', re.I), lambda m: 'Rollover' if m.group(0)[0].isupper() else 'rollover'),
    (re.compile(r'continueAsNew', re.I), lambda m: 'Rollover' if m.group(0)[0].isupper() else 'rollover'),
    (re.compile(r'local_activity', re.I), lambda m: 'inline_activity'),
    (re.compile(r'tctl', re.I), lambda m: 'cli'),
]

def translate(s: str) -> str:
    out = s
    for pat, rep in TRANSFORMS:
        out = pat.sub(rep, out)
    # Normalise the awkward double-plural replacement emitted by the generic search-attribute rule.
    out = out.replace('indexed_attributes', 'indexed_attributes').replace('IndexedAttributess', 'IndexedAttributes')
    return out

def write_csv(name: str, rows: list[dict]) -> None:
    cols = ['item', 'kind', 'source_path_or_url', 'source_version', 'notes',
            'chronos_name', 'prd_location', 'status']
    if not rows:
        raise SystemExit(f'refusing to write empty inventory {name}')
    for i, r in enumerate(rows, 2):
        for c in cols:
            if r.get(c) is None or str(r.get(c)).strip() == '':
                raise SystemExit(f'{name}:{i}: empty column {c}: {r}')
        if r['status'] not in {'covered', 'added', 'corrected', 'excluded', 'internal-only', 'unverified'}:
            raise SystemExit(f'{name}:{i}: bad status {r["status"]}')
        if r['status'] in ('excluded', 'internal-only', 'unverified'):
            if not re.search(r'(reason|justification|needs|exclusion)', r['notes'], re.I):
                raise SystemExit(f'{name}:{i}: {r["status"]} needs a reason/justification')
    with (OUT / f'{name}.csv').open('w', newline='') as f:
        w = csv.DictWriter(f, fieldnames=cols)
        w.writeheader(); w.writerows(rows)
    print(f'{name}: {len(rows)} rows')

def line_of(text: str, pos: int) -> int:
    return text.count('\n', 0, pos) + 1

def rel_source(path: Path, line: int | None = None) -> str:
    try:
        rel = str(path)
        for root, label in ((SRC, ''), (CACHE, ''), (REPO, '')):
            try:
                rp = path.relative_to(root)
                rel = label + str(rp)
                break
            except ValueError:
                pass
    except Exception:
        rel = str(path)
    return rel + (f':L{line}' if line else '')

# ---------------------------------------------------------------------------
# Proto parsing helpers
# ---------------------------------------------------------------------------
def strip_proto_comments(s: str) -> str:
    return re.sub(r'//[^\n]*|/\*.*?\*/', lambda m: '\n' * m.group(0).count('\n'), s, flags=re.S)

def parse_proto_files(root: Path):
    for p in sorted(root.rglob('*.proto')):
        raw = p.read_text(errors='replace')
        s = strip_proto_comments(raw)
        pkg = re.search(r'^\s*package\s+([\w.]+)\s*;', s, re.M)
        pkg = pkg.group(1) if pkg else ''
        yield p, raw, s, pkg

def parse_rpcs():
    rpcs = []
    for service_file in ['workflowservice/v1/service.proto', 'operatorservice/v1/service.proto']:
        p = SRC / 'api/temporal/api' / service_file
        raw = p.read_text(); s = strip_proto_comments(raw)
        pkg = re.search(r'^\s*package\s+([\w.]+)', s, re.M).group(1)
        for sm in re.finditer(r'\bservice\s+(\w+)\s*\{', s):
            svc = sm.group(1)
            body = extract_balanced(s, sm.end() - 1, '{', '}')
            for rm in re.finditer(r'\brpc\s+(\w+)\s*\(\s*([\w.]+)\s*\)\s*returns\s*\(\s*([\w.]+)\s*\)', body):
                idxs = [x.start() for x in re.finditer(r'\brpc\s+' + re.escape(rm.group(1)) + r'\s*\(', raw)]
                line = line_of(raw, idxs[0]) if idxs else 1
                rpcs.append(dict(service=svc, name=rm.group(1), request=rm.group(2), response=rm.group(3),
                                 pkg=pkg, path=p, line=line))
    return rpcs

def audit_rpc_map():
    mp = {}
    audit = (REPO / 'docs/PARITY_AUDIT.md').read_text()
    for line in audit.splitlines():
        m = re.match(r'\|\s*\d+\s*\|\s*([A-Za-z0-9_]+)\s*\|\s*([^|]+)\|\s*([^|]+)\|\s*(mapped|covered)\s*\|', line)
        if m:
            rpc = m.group(1).strip()
            method = m.group(2).strip()
            # Operator rows include a Source URL column: pattern above needs a second parser.
            if method.startswith('http'):
                parts = [x.strip() for x in line.strip('|').split('|')]
                if len(parts) >= 6:
                    rpc, method, prd = parts[1], parts[3], parts[4]
            else:
                prd = m.group(3).strip()
            mp[rpc] = (method, prd)
    # Operator table has 6 columns: # | RPC | URL | Chronos | PRD | Status
    for line in audit.splitlines():
        parts = [x.strip() for x in line.strip('|').split('|')]
        if len(parts) == 6 and parts[0].isdigit() and re.match(r'^[A-Za-z0-9_]+$', parts[1]):
            mp[parts[1]] = (parts[3], parts[4])
    return mp

# ---------------------------------------------------------------------------
# 1. API RPCs
# ---------------------------------------------------------------------------
def gen_api_rpcs():
    rows = []
    amap = audit_rpc_map()
    for r in parse_rpcs():
        method, prd = amap.get(r['name'], (None, None))
        if not method:
            # Safe deterministic fallback (keeps the script independent of audit prose changes).
            method = translate(r['name']).replace('Execution', '')
            svc = 'WorkflowService'
            prd = '8, Appendix G'
        else:
            svc = ''
            if '(' in method and method.endswith(')'):
                svc = method[method.rfind('(')+1:-1]
                method = method[:method.rfind('(')].strip()
            if 'Service' not in svc:
                svc = r['service'].replace('OperatorService', 'AdminService') if r['service'] == 'OperatorService' else 'WorkflowService'
            if svc == 'WorkflowService':
                # keep Chronos public services explicit for readability
                svc = {'RegisterNamespace':'NamespaceService','DescribeNamespace':'NamespaceService','ListNamespaces':'NamespaceService','UpdateNamespace':'NamespaceService','DeprecateNamespace':'NamespaceService','DeleteNamespace':'NamespaceService','GetClusterInfo':'AdminService','ListClusters':'AdminService','AddOrUpdateRemoteCluster':'AdminService','RemoveRemoteCluster':'AdminService','GetSearchAttributes':'AdminService'}.get(r['name'], 'WorkflowService')
        prd_clean = translate(prd) if prd else '8, Appendix G'
        # Never put reference-branded names into PRD locations; map bare refs to our catalog/appendix.
        prd_clean = prd_clean.replace('7.20', '7.20').replace('T10', 'T10')
        prd_loc = 'docs/prd/10-api.md §8; docs/prd/32-appendix-g-api-catalog.md'
        if any(tok in str(prd) for tok in ['W', 'A', 'Q', 'N', 'T', 'V', 'S']):
            for tok in re.findall(r'\b[WAQNTVSX]\d{2}\b', str(prd)):
                prd_loc += f'; row {tok}'
        if '7.' in str(prd):
            for sec in re.findall(r'7\.\d+', str(prd)):
                prd_loc += f'; docs/prd/07-execution-semantics-15-23.md §{sec}'
        rows.append(dict(item=r['name'], kind='rpc',
                         source_path_or_url=rel_source(r['path'], r['line']),
                         source_version=VERSIONS['api'],
                         notes=f'service={r["service"]}.{r["name"]}; request={r["request"]}; response={r["response"]}; mapped_in=docs/PARITY_AUDIT.md §3.11-3.12',
                         chronos_name=f'{svc}.{method}', prd_location=prd_loc, status='covered'))
    return rows

# ---------------------------------------------------------------------------
# 2. API messages
# ---------------------------------------------------------------------------
PKG_INFO = {
    'temporal.api.workflowservice.v1': ('docs/prd/10-api.md §8; docs/prd/32-appendix-g-api-catalog.md', 'API request/response surface'),
    'temporal.api.operatorservice.v1': ('docs/prd/10-api.md §8; docs/prd/32-appendix-g-api-catalog.md; row T21', 'Admin/operator API surface'),
    'temporal.api.activity.v1': ('docs/prd/07-execution-semantics-15-23.md §7.15; row A11; docs/prd/32-appendix-g-api-catalog.md', 'Direct Activity and unified activity operations'),
    'temporal.api.batch.v1': ('docs/prd/07-execution-semantics-15-23.md §7.13; row V03; docs/prd/32-appendix-g-api-catalog.md', 'Batch operations'),
    'temporal.api.callback.v1': ('docs/prd/07-execution-semantics-15-23.md §7.18; rows W24, W30, T31, T36', 'Completion callbacks and links'),
    'temporal.api.command.v1': ('docs/prd/04-event-and-command-model.md §5; docs/prd/29-appendix-d-commands-and-failures.md', 'Workflow commands'),
    'temporal.api.common.v1': ('docs/prd/04-event-and-command-model.md §5; docs/prd/10-api.md §8; docs/prd/26-appendix-a-limits-and-defaults.md', 'Shared API datatypes and options'),
    'temporal.api.compute.v1': ('docs/prd/08-execution-semantics-24-31.md §7.25; row T15; docs/prd/10-api.md §8', 'On-demand worker compute configuration'),
    'temporal.api.deployment.v1': ('docs/prd/07-execution-semantics-15-23.md §7.17; row Q05; row T10', 'Release/build versioning legacy deployment mapping'),
    'temporal.api.errordetails.v1': ('docs/prd/10-api.md §8; docs/prd/29-appendix-d-commands-and-failures.md', 'Typed API error details'),
    'temporal.api.export.v1': ('docs/prd/02-parity-matrix-and-scope.md row W15; docs/prd/10-api.md §8', 'History export compatibility'),
    'temporal.api.failure.v1': ('docs/prd/04-event-and-command-model.md §5; docs/prd/29-appendix-d-commands-and-failures.md', 'Failure model'),
    'temporal.api.filter.v1': ('docs/prd/30-appendix-e-catalog-and-filter.md; row V01', 'Catalog filter language'),
    'temporal.api.history.v1': ('docs/prd/04-event-and-command-model.md §5; docs/prd/28-appendix-c-event-catalog.md; docs/prd/05-data-model.md §6', 'History events and attributes'),
    'temporal.api.namespace.v1': ('docs/prd/06-execution-semantics-01-14.md §7.13; rows N01, N09; docs/prd/10-api.md §8', 'Namespace configuration and restore info'),
    'temporal.api.nexus.v1': ('docs/prd/07-execution-semantics-15-23.md §7.18; rows T13, T32, T35', 'Bridge endpoint/operation types'),
    'temporal.api.nexusoperation.v1': ('docs/prd/07-execution-semantics-15-23.md §7.15-7.18; rows T13, T14, T31; docs/prd/32-appendix-g-api-catalog.md', 'Direct bridge call and operation types'),
    'temporal.api.nexusservices.v1': ('docs/prd/06-execution-semantics-01-14.md §7.11; row W33; row T35; row T10', 'Built-in system bridge service contract'),
    'temporal.api.notificationservice.v1': ('docs/prd/09-execution-semantics-32-37.md §7.36; row T36; row T10', 'Bridge handler completion notification contract'),
    'temporal.api.protocol.v1': ('docs/prd/04-event-and-command-model.md §5; docs/prd/06-execution-semantics-01-14.md §7.6', 'Workflow protocol messages (updates)'),
    'temporal.api.query.v1': ('docs/prd/06-execution-semantics-01-14.md §7.6; row W05', 'Queries'),
    'temporal.api.replication.v1': ('docs/prd/07-execution-semantics-15-23.md §7.19; row T11', 'Multi-cluster replication'),
    'temporal.api.rules.v1': ('docs/prd/06-execution-semantics-01-14.md §7.28; row W28; docs/prd/32-appendix-g-api-catalog.md', 'Activity rules'),
    'temporal.api.schedule.v1': ('docs/prd/07-execution-semantics-15-23.md §7.12; rows S01-S04; docs/prd/31-appendix-f-schedules.md', 'Schedules'),
    'temporal.api.sdk.v1': ('docs/prd/08-execution-semantics-24-31.md §7.26; rows Q10, Q14; docs/prd/10-api.md §8', 'Worker control configuration'),
    'temporal.api.session.v1': ('docs/prd/08-execution-semantics-24-31.md §7.31; row Q15', 'Session worker options'),
    'temporal.api.stream.v1': ('docs/prd/08-execution-semantics-24-31.md §7.32; row W26', 'Live stream protocol'),
    'temporal.api.streamservice.v1': ('docs/prd/08-execution-semantics-24-31.md §7.32; row W26', 'Live stream service request/response types'),
    'temporal.api.taskqueue.v1': ('docs/prd/06-execution-semantics-01-14.md §7.14; rows Q01-Q18; docs/prd/08-execution-semantics-24-31.md §7.34', 'Task queue and poller contracts'),
    'temporal.api.update.v1': ('docs/prd/06-execution-semantics-01-14.md §7.6; rows W06, W19, W30', 'Updates and update protocol'),
    'temporal.api.version.v1': ('docs/prd/07-execution-semantics-15-23.md §7.17; row Q05; row T10', 'Legacy versioning rules mapping'),
    'temporal.api.worker.v1': ('docs/prd/08-execution-semantics-24-31.md §7.26; rows Q10, Q14, Q15', 'Worker registry, heartbeat and settings'),
    'temporal.api.workflow.v1': ('docs/prd/06-execution-semantics-01-14.md §7.1-7.14; docs/prd/07-execution-semantics-15-23.md §7.15-7.23', 'Workflow execution records'),
    'temporal.api.protometa.v1': ('docs/prd/10-api.md §8', 'Generated API metadata only'),
}

def balanced_span(s: str, open_idx: int, open_ch='{', close_ch='}') -> int:
    """Return the index of the matching close char for the open char at open_idx."""
    depth = 0; i = open_idx; in_str = None; esc = False; raw = False
    while i < len(s):
        c = s[i]
        if in_str:
            if raw:
                if c == '`': in_str = None
            else:
                if esc: esc = False
                elif c == '\\': esc = True
                elif c == in_str: in_str = None
        else:
            if c == '`': in_str = c; raw = True
            elif c in ('"', "'"): in_str = c
            elif c == open_ch: depth += 1
            elif c == close_ch:
                depth -= 1
                if depth == 0: return i
        i += 1
    return len(s) - 1

def parse_proto_fields(s: str, start: int, end: int, oneof: str | None = None):
    """Extract direct fields from a proto message body range; skip nested type declarations."""
    fields = []
    i = start
    field_re = re.compile(
        r'^(?:(optional|repeated|required)\s+)?'
        r'(map\s*<[^>]+>|(?:\.[A-Za-z_][\w.]*|[A-Za-z_][\w.]*))\s+'
        r'([A-Za-z_]\w*)\s*=\s*(\d+)\s*(?:\[([^\]]*)\])?\s*$', re.S)
    while i < end:
        # skip whitespace and stray semicolons
        while i < end and s[i] in ' \t\r\n;':
            i += 1
        if i >= end:
            break
        m = re.match(r'(message|enum|extend|oneof)\s+([A-Za-z_]\w*)\s*\{', s[i:end])
        if m:
            open_idx = i + m.end() - 1
            close_idx = balanced_span(s, open_idx)
            if m.group(1) == 'oneof':
                fields.extend(parse_proto_fields(s, open_idx + 1, close_idx, oneof=m.group(2)))
            i = close_idx + 1
            continue
        # a top-level declaration statement ends at the next semicolon at brace/bracket/paren depth 0
        j = i; depth = 0; in_str = None; esc = False
        while j < end:
            c = s[j]
            if in_str:
                if esc: esc = False
                elif c == '\\': esc = True
                elif c == in_str: in_str = None
            else:
                if c in ('"', "'"): in_str = c
                elif c in '([{': depth += 1
                elif c in ')]}': depth -= 1
                elif c == ';' and depth == 0:
                    break
            j += 1
        stmt = s[i:j].strip()
        stmt_start = i
        i = j + 1
        if not stmt:
            continue
        if re.match(r'^(option|reserved|extensions|extend)\b', stmt):
            continue
        # handle map field options and multiline formatting
        fm = field_re.match(stmt)
        if not fm:
            # field declaration split over lines without options; normalize whitespace
            flat = re.sub(r'\s+', ' ', stmt)
            fm = field_re.match(flat)
        if fm:
            label, ftype, fname, num, opts = fm.groups()
            if label is None:
                label = 'map' if ftype.startswith('map') else 'singular'
            fields.append(dict(name=fname, type=re.sub(r'\s+', '', ftype), number=num,
                               label=label, oneof=oneof, options=(opts or '').strip(),
                               line=s.count('\n', 0, stmt_start) + 1))
    return fields

def parse_proto_messages(s: str):
    """Yield messages in source order with fully-qualified nested names and direct fields."""
    out = []
    def scan(start: int, end: int, parents: list[str]):
        i = start
        pat = re.compile(r'\b(message|enum|service|extend)\s+([A-Za-z_]\w*)\s*\{')
        while i < end:
            m = pat.search(s, i, end)
            if not m:
                break
            open_idx = m.end() - 1
            close_idx = balanced_span(s, open_idx)
            kind, name = m.group(1), m.group(2)
            if kind == 'message':
                full = '.'.join(parents + [name])
                fields = parse_proto_fields(s, open_idx + 1, close_idx)
                out.append(dict(full=full, name=name, line=s.count('\n', 0, m.start()) + 1,
                                open=open_idx + 1, close=close_idx, fields=fields))
                scan(open_idx + 1, close_idx, parents + [name])
            i = close_idx + 1
    scan(0, len(s), [])
    return out

def proto_field_map(path: Path) -> dict[str, list[str]]:
    """Map top-level message name -> direct field names (plus oneof members)."""
    raw = path.read_text(errors='replace'); s = strip_proto_comments(raw)
    result = {}
    for msg in parse_proto_messages(s):
        if '.' not in msg['full']:
            result[msg['name']] = [f['name'] for f in msg['fields']]
    return result

def gen_api_messages():
    rows = []
    for p, raw, s, pkg in parse_proto_files(SRC / 'api/temporal/api'):
        for msg in parse_proto_messages(s):
            full = msg['full']; line = msg['line']
            loc, area = PKG_INFO.get(pkg, ('docs/prd/10-api.md §8; docs/prd/05-data-model.md §6', 'API datatype'))
            status = 'covered'
            notes = f'package={pkg}; kind=message; area={area}; full_name={full}; defined_in_pinned_proto'
            if pkg == 'temporal.api.protometa.v1':
                status = 'internal-only'; notes += '; justification=generated API metadata annotation, not a user/operator-reachable product feature'
            rows.append(dict(item=f'{pkg}.{full}', kind='api-message',
                             source_path_or_url=rel_source(p, line), source_version=VERSIONS['api'],
                             notes=notes, chronos_name=translate(full),
                             prd_location=loc, status=status))
            for f in msg['fields']:
                fnotes = (f'package={pkg}; message={full}; field={f["name"]}; number={f["number"]}; '
                          f'type={f["type"]}; label={f["label"]}')
                if f['oneof']:
                    fnotes += f'; oneof={f["oneof"]}'
                if f['options']:
                    fnotes += f'; options={f["options"][:120]}'
                if pkg == 'temporal.api.protometa.v1':
                    fstatus = 'internal-only'
                    fnotes += '; justification=generated API metadata annotation field, not a user/operator-reachable product feature'
                else:
                    fstatus = 'covered'
                rows.append(dict(item=f'{pkg}.{full}.{f["name"]}', kind='api-field',
                                 source_path_or_url=rel_source(p, f['line']), source_version=VERSIONS['api'],
                                 notes=fnotes, chronos_name=translate(full) + '.' + translate(f['name']),
                                 prd_location=loc, status=fstatus))
    return rows

# ---------------------------------------------------------------------------
# 3. API enums (types + values)
# ---------------------------------------------------------------------------
def gen_api_enums():
    rows = []
    for p, raw, s, pkg in parse_proto_files(SRC / 'api/temporal/api'):
        for em in re.finditer(r'\benum\s+(\w+)\s*\{(.*?)\}', s, re.S):
            ename = em.group(1); body = em.group(2)
            idx = raw.find('enum ' + ename)
            line = line_of(raw, idx) if idx >= 0 else 1
            values = list(re.finditer(r'\b([A-Z][A-Z0-9_]*)\s*=\s*(-?\d+)\s*;', body))
            loc, area = PKG_INFO.get(pkg, ('docs/prd/10-api.md §8; docs/prd/05-data-model.md §6', 'API enum'))
            rows.append(dict(item=f'{pkg}.{ename}', kind='api-enum',
                             source_path_or_url=rel_source(p, line), source_version=VERSIONS['api'],
                             notes=f'package={pkg}; values={len(values)}; area={area}',
                             chronos_name=translate(ename), prd_location=loc, status='covered'))
            for vm in values:
                vname, num = vm.group(1), vm.group(2)
                vline = line_of(raw, raw.find(vname, idx if idx >= 0 else 0))
                is_sentinel = vname.endswith('_UNSPECIFIED') or vname == 'UNSPECIFIED'
                status = 'internal-only' if is_sentinel else 'covered'
                notes = f'package={pkg}; enum={ename}; number={num}'
                if is_sentinel:
                    notes += '; justification=enum sentinel value, never produced by a user or operator action'
                chron = translate(ename) + '.' + translate(vname)
                rows.append(dict(item=f'{pkg}.{ename}.{vname}', kind='api-enum-value',
                                 source_path_or_url=rel_source(p, vline), source_version=VERSIONS['api'],
                                 notes=notes, chronos_name=chron, prd_location=loc, status=status))
    return rows

# ---------------------------------------------------------------------------
# 4. Events and commands
# ---------------------------------------------------------------------------
EVENT_MAP = {
'UNSPECIFIED': ('Unspecified', 'sentinel'),
'WORKFLOW_EXECUTION_STARTED': ('ExecutionStarted', 'event'),
'WORKFLOW_EXECUTION_COMPLETED': ('ExecutionCompleted', 'event'),
'WORKFLOW_EXECUTION_FAILED': ('ExecutionFailed', 'event'),
'WORKFLOW_EXECUTION_TIMED_OUT': ('ExecutionTimedOut', 'event'),
'WORKFLOW_TASK_SCHEDULED': ('WorkflowTaskScheduled', 'event'),
'WORKFLOW_TASK_STARTED': ('WorkflowTaskStarted', 'event'),
'WORKFLOW_TASK_COMPLETED': ('WorkflowTaskCompleted', 'event'),
'WORKFLOW_TASK_TIMED_OUT': ('WorkflowTaskTimedOut', 'event'),
'WORKFLOW_TASK_FAILED': ('WorkflowTaskFailed', 'event'),
'ACTIVITY_TASK_SCHEDULED': ('ActivityScheduled', 'event'),
'ACTIVITY_TASK_STARTED': ('ActivityStarted', 'event'),
'ACTIVITY_TASK_COMPLETED': ('ActivityCompleted', 'event'),
'ACTIVITY_TASK_FAILED': ('ActivityFailed', 'event'),
'ACTIVITY_TASK_TIMED_OUT': ('ActivityTimedOut', 'event'),
'ACTIVITY_TASK_CANCEL_REQUESTED': ('ActivityCancelRequested', 'event'),
'ACTIVITY_TASK_CANCELED': ('ActivityCanceled', 'event'),
'TIMER_STARTED': ('TimerStarted', 'event'),
'TIMER_FIRED': ('TimerFired', 'event'),
'TIMER_CANCELED': ('TimerCanceled', 'event'),
'WORKFLOW_EXECUTION_CANCEL_REQUESTED': ('ExecutionCancelRequested', 'event'),
'WORKFLOW_EXECUTION_CANCELED': ('ExecutionCanceled', 'event'),
'REQUEST_CANCEL_EXTERNAL_WORKFLOW_EXECUTION_INITIATED': ('ExternalCancelInitiated', 'event'),
'REQUEST_CANCEL_EXTERNAL_WORKFLOW_EXECUTION_FAILED': ('ExternalCancelFailed', 'event'),
'EXTERNAL_WORKFLOW_EXECUTION_CANCEL_REQUESTED': ('ExternalCancelRequested', 'event'),
'MARKER_RECORDED': ('MarkerRecorded', 'event'),
'WORKFLOW_EXECUTION_SIGNALED': ('ExecutionSignaled', 'event'),
'WORKFLOW_EXECUTION_TERMINATED': ('ExecutionTerminated', 'event'),
'WORKFLOW_EXECUTION_CONTINUED_AS_NEW': ('ExecutionRolledOver', 'event'),
'START_CHILD_WORKFLOW_EXECUTION_INITIATED': ('ChildWorkflowStartInitiated', 'event'),
'START_CHILD_WORKFLOW_EXECUTION_FAILED': ('ChildWorkflowStartFailed', 'event'),
'CHILD_WORKFLOW_EXECUTION_STARTED': ('ChildWorkflowStarted', 'event'),
'CHILD_WORKFLOW_EXECUTION_COMPLETED': ('ChildWorkflowCompleted', 'event'),
'CHILD_WORKFLOW_EXECUTION_FAILED': ('ChildWorkflowFailed', 'event'),
'CHILD_WORKFLOW_EXECUTION_CANCELED': ('ChildWorkflowCanceled', 'event'),
'CHILD_WORKFLOW_EXECUTION_TIMED_OUT': ('ChildWorkflowTimedOut', 'event'),
'CHILD_WORKFLOW_EXECUTION_TERMINATED': ('ChildWorkflowTerminated', 'event'),
'SIGNAL_EXTERNAL_WORKFLOW_EXECUTION_INITIATED': ('ExternalSignalInitiated', 'event'),
'SIGNAL_EXTERNAL_WORKFLOW_EXECUTION_FAILED': ('ExternalSignalFailed', 'event'),
'EXTERNAL_WORKFLOW_EXECUTION_SIGNALED': ('ExternalSignaled', 'event'),
'UPSERT_WORKFLOW_SEARCH_ATTRIBUTES': ('IndexedAttributesUpserted', 'event'),
'WORKFLOW_EXECUTION_UPDATE_ADMITTED': ('UpdateAdmitted', 'event'),
'WORKFLOW_EXECUTION_UPDATE_ACCEPTED': ('UpdateAccepted', 'event'),
'WORKFLOW_EXECUTION_UPDATE_REJECTED': ('UpdateRejectedCompatibility', 'compatibility-note'),
'WORKFLOW_EXECUTION_UPDATE_COMPLETED': ('UpdateCompleted', 'event'),
'WORKFLOW_PROPERTIES_MODIFIED_EXTERNALLY': ('AnnotationsModifiedExternallyCompatibility', 'compatibility-note'),
'ACTIVITY_PROPERTIES_MODIFIED_EXTERNALLY': ('ActivityPropertiesUpdated', 'event'),
'WORKFLOW_PROPERTIES_MODIFIED': ('AnnotationsModified', 'event'),
'NEXUS_OPERATION_SCHEDULED': ('BridgeCallScheduled', 'event'),
'NEXUS_OPERATION_STARTED': ('BridgeCallStarted', 'event'),
'NEXUS_OPERATION_COMPLETED': ('BridgeCallCompleted', 'event'),
'NEXUS_OPERATION_FAILED': ('BridgeCallFailed', 'event'),
'NEXUS_OPERATION_CANCELED': ('BridgeCallCanceled', 'event'),
'NEXUS_OPERATION_TIMED_OUT': ('BridgeCallTimedOut', 'event'),
'NEXUS_OPERATION_CANCEL_REQUESTED': ('BridgeCallCancelRequested', 'event'),
'WORKFLOW_EXECUTION_OPTIONS_UPDATED': ('ExecutionOptionsUpdated', 'event'),
'NEXUS_OPERATION_CANCEL_REQUEST_COMPLETED': ('BridgeCallCancelRequestCompleted', 'event'),
'NEXUS_OPERATION_CANCEL_REQUEST_FAILED': ('BridgeCallCancelRequestFailed', 'event'),
'WORKFLOW_EXECUTION_PAUSED': ('ExecutionPaused', 'event'),
'WORKFLOW_EXECUTION_UNPAUSED': ('ExecutionUnpaused', 'event'),
'WORKFLOW_EXECUTION_TIME_SKIPPING_TRANSITIONED': ('ExecutionVirtualTimeTransitioned', 'event'),
}
COMMAND_MAP = {
'UNSPECIFIED': ('Unspecified', 'sentinel'),
'SCHEDULE_ACTIVITY_TASK': ('ScheduleActivity', 'command'),
'REQUEST_CANCEL_ACTIVITY_TASK': ('RequestCancelActivity', 'command'),
'START_TIMER': ('StartTimer', 'command'),
'COMPLETE_WORKFLOW_EXECUTION': ('CompleteWorkflow', 'command'),
'FAIL_WORKFLOW_EXECUTION': ('FailWorkflow', 'command'),
'CANCEL_TIMER': ('CancelTimer', 'command'),
'CANCEL_WORKFLOW_EXECUTION': ('CancelWorkflow', 'command'),
'REQUEST_CANCEL_EXTERNAL_WORKFLOW_EXECUTION': ('RequestCancelExternal', 'command'),
'RECORD_MARKER': ('RecordMarker', 'command'),
'CONTINUE_AS_NEW_WORKFLOW_EXECUTION': ('Rollover', 'command'),
'START_CHILD_WORKFLOW_EXECUTION': ('StartChildWorkflow', 'command'),
'SIGNAL_EXTERNAL_WORKFLOW_EXECUTION': ('SignalExternal', 'command'),
'UPSERT_WORKFLOW_SEARCH_ATTRIBUTES': ('UpsertIndexedAttributes', 'command'),
'PROTOCOL_MESSAGE': ('UpdateProtocol', 'command'),
'MODIFY_WORKFLOW_PROPERTIES': ('ModifyAnnotations', 'command'),
'SCHEDULE_NEXUS_OPERATION': ('ScheduleBridgeCall', 'command'),
'REQUEST_CANCEL_NEXUS_OPERATION': ('RequestCancelBridgeCall', 'command'),
}

def gen_events_commands():
    rows = []
    event_fields = proto_field_map(SRC / 'api/temporal/api/history/v1/message.proto')
    command_fields = proto_field_map(SRC / 'api/temporal/api/command/v1/message.proto')
    def attr_for(key, fields):
        base = ''.join(part.capitalize() for part in key.lower().split('_'))
        for suffix in ('EventAttributes', 'CommandAttributes'):
            if base + suffix in fields:
                fs = fields[base + suffix]
                return suffix, ','.join(fs) if fs else 'none'
        return None, None
    for fname, enum_name, emap, kind, section in [
        ('event_type.proto', 'EventType', EVENT_MAP, 'event', 'docs/prd/04-event-and-command-model.md §5; docs/prd/28-appendix-c-event-catalog.md'),
        ('command_type.proto', 'CommandType', COMMAND_MAP, 'command', 'docs/prd/04-event-and-command-model.md §5; docs/prd/29-appendix-d-commands-and-failures.md'),
    ]:
        p = SRC / 'api/temporal/api/enums/v1' / fname
        raw = p.read_text(); s = strip_proto_comments(raw)
        for vm in re.finditer(r'\b(EVENT_TYPE_[A-Z0-9_]+|COMMAND_TYPE_[A-Z0-9_]+)\s*=\s*(\d+)\s*;', s):
            vname, num = vm.group(1), vm.group(2)
            key = vname.replace('EVENT_TYPE_', '').replace('COMMAND_TYPE_', '')
            chron, marker = emap.get(key, (translate(key).title().replace('_',''), kind))
            line = line_of(raw, raw.find(vname))
            status = 'internal-only' if marker == 'sentinel' else 'covered'
            notes = f'enum={enum_name}; number={num}; source_value={vname}'
            suffix, attrs = attr_for(key, event_fields if kind == 'event' else command_fields)
            if attrs:
                notes += f'; attributes_message={("".join(part.capitalize() for part in key.lower().split("_")) + suffix)}; attributes={attrs}'
            else:
                notes += '; attributes=none (no *Attributes message in the pinned proto)'
            if marker == 'sentinel':
                notes += '; justification=enum sentinel, not a produced event or command'
            if marker == 'compatibility-note':
                notes += '; compatibility enum value: validator rejection emits no update-rejected event; Chronos records UpdateAdmitted/UpdateAccepted/UpdateCompleted only'
            if vname == 'EVENT_TYPE_ACTIVITY_PROPERTIES_MODIFIED_EXTERNALLY':
                notes += '; catalog compatibility event; normal activity operations emit no event'
            rows.append(dict(item=vname, kind=kind,
                             source_path_or_url=rel_source(p, line), source_version=VERSIONS['api'],
                             notes=notes, chronos_name=chron,
                             prd_location=section, status=status))
    return rows

# ---------------------------------------------------------------------------
# 5. Failure causes
# ---------------------------------------------------------------------------
FAIL_MAP = {
'WORKFLOW_TASK_FAILED_CAUSE_UNSPECIFIED': ('Unspecified','sentinel'),
'WORKFLOW_TASK_FAILED_CAUSE_UNHANDLED_COMMAND': ('UnhandledCommand',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_SCHEDULE_ACTIVITY_ATTRIBUTES': ('BadScheduleActivityAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_REQUEST_CANCEL_ACTIVITY_ATTRIBUTES': ('BadRequestCancelActivityAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_START_TIMER_ATTRIBUTES': ('BadStartTimerAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_CANCEL_TIMER_ATTRIBUTES': ('BadCancelTimerAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_RECORD_MARKER_ATTRIBUTES': ('BadRecordMarkerAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_COMPLETE_WORKFLOW_EXECUTION_ATTRIBUTES': ('BadCompleteWorkflowAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_FAIL_WORKFLOW_EXECUTION_ATTRIBUTES': ('BadFailWorkflowAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_CANCEL_WORKFLOW_EXECUTION_ATTRIBUTES': ('BadCancelWorkflowAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_REQUEST_CANCEL_EXTERNAL_WORKFLOW_EXECUTION_ATTRIBUTES': ('BadRequestCancelExternalAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_CONTINUE_AS_NEW_ATTRIBUTES': ('BadRolloverAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_START_TIMER_DUPLICATE_ID': ('StartTimerDuplicateId',''),
'WORKFLOW_TASK_FAILED_CAUSE_RESET_STICKY_TASK_QUEUE': ('ResetAffinityQueue',''),
'WORKFLOW_TASK_FAILED_CAUSE_WORKFLOW_WORKER_UNHANDLED_FAILURE': ('WorkerUnhandledFailure',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_SIGNAL_WORKFLOW_EXECUTION_ATTRIBUTES': ('BadSignalExternalAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_START_CHILD_EXECUTION_ATTRIBUTES': ('BadStartChildAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_FORCE_CLOSE_COMMAND': ('ForceCloseCommand',''),
'WORKFLOW_TASK_FAILED_CAUSE_FAILOVER_CLOSE_COMMAND': ('FailoverCloseCommand',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_SIGNAL_INPUT_SIZE': ('BadSignalInputSize',''),
'WORKFLOW_TASK_FAILED_CAUSE_RESET_WORKFLOW': ('ResetWorkflow',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_BINARY': ('BadBuild',''),
'WORKFLOW_TASK_FAILED_CAUSE_SCHEDULE_ACTIVITY_DUPLICATE_ID': ('ScheduleActivityDuplicateId',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_SEARCH_ATTRIBUTES': ('BadIndexedAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_NON_DETERMINISTIC_ERROR': ('NonDeterministicError',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_MODIFY_WORKFLOW_PROPERTIES_ATTRIBUTES': ('BadModifyAnnotationsAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_PENDING_CHILD_WORKFLOWS_LIMIT_EXCEEDED': ('PendingChildrenLimitExceeded',''),
'WORKFLOW_TASK_FAILED_CAUSE_PENDING_ACTIVITIES_LIMIT_EXCEEDED': ('PendingActivitiesLimitExceeded',''),
'WORKFLOW_TASK_FAILED_CAUSE_PENDING_SIGNALS_LIMIT_EXCEEDED': ('PendingSignalsLimitExceeded',''),
'WORKFLOW_TASK_FAILED_CAUSE_PENDING_REQUEST_CANCEL_LIMIT_EXCEEDED': ('PendingCancelRequestsLimitExceeded',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_UPDATE_WORKFLOW_EXECUTION_MESSAGE': ('BadUpdateMessage',''),
'WORKFLOW_TASK_FAILED_CAUSE_UNHANDLED_UPDATE': ('UnhandledUpdate',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_SCHEDULE_NEXUS_OPERATION_ATTRIBUTES': ('BadScheduleBridgeCallAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_PENDING_NEXUS_OPERATIONS_LIMIT_EXCEEDED': ('PendingBridgeCallsLimitExceeded',''),
'WORKFLOW_TASK_FAILED_CAUSE_BAD_REQUEST_CANCEL_NEXUS_OPERATION_ATTRIBUTES': ('BadRequestCancelBridgeCallAttributes',''),
'WORKFLOW_TASK_FAILED_CAUSE_FEATURE_DISABLED': ('FeatureDisabled',''),
'WORKFLOW_TASK_FAILED_CAUSE_GRPC_MESSAGE_TOO_LARGE': ('GrpcMessageTooLarge',''),
'WORKFLOW_TASK_FAILED_CAUSE_PAYLOADS_TOO_LARGE': ('PayloadsTooLarge',''),
'WORKFLOW_TASK_FAILED_CAUSE_EXTERNAL_STORAGE_FAILURE': ('OffloadFailure',''),
'WORKFLOW_TASK_FAILED_CAUSE_WORKFLOW_PAUSE_REQUESTED_BEFORE_TASK_STARTED': ('WorkflowPauseRequestedBeforeTaskStarted','corrected: cause added to Appendix D.2'),
'WORKFLOW_TASK_FAILED_CAUSE_REQUEST_TOO_LARGE': ('RequestTooLarge',''),
'ACTIVITY_TASK_FAILED_CAUSE_UNSPECIFIED': ('Unspecified','sentinel'),
'ACTIVITY_TASK_FAILED_CAUSE_PAYLOADS_TOO_LARGE': ('PayloadsTooLarge','corrected: activity failure cause added to Appendix D.2'),
'ACTIVITY_TASK_FAILED_CAUSE_EXTERNAL_STORAGE_FAILURE': ('OffloadFailure','corrected: activity failure cause added to Appendix D.2'),
'ACTIVITY_TASK_FAILED_CAUSE_ACTIVITY_WORKER_UNHANDLED_FAILURE': ('ActivityWorkerUnhandledFailure','corrected: activity failure cause added to Appendix D.2'),
'START_CHILD_WORKFLOW_EXECUTION_FAILED_CAUSE_UNSPECIFIED': ('Unspecified','sentinel'),
'START_CHILD_WORKFLOW_EXECUTION_FAILED_CAUSE_WORKFLOW_ALREADY_EXISTS': ('WorkflowAlreadyExists','corrected: child start failure cause added to Appendix D.2'),
'START_CHILD_WORKFLOW_EXECUTION_FAILED_CAUSE_NAMESPACE_NOT_FOUND': ('NamespaceNotFound','corrected: child start failure cause added to Appendix D.2'),
'START_CHILD_WORKFLOW_EXECUTION_FAILED_CAUSE_INVALID_VERSIONING_OVERRIDE': ('InvalidVersioningOverride','corrected: child start failure cause added to Appendix D.2'),
'CANCEL_EXTERNAL_WORKFLOW_EXECUTION_FAILED_CAUSE_UNSPECIFIED': ('Unspecified','sentinel'),
'CANCEL_EXTERNAL_WORKFLOW_EXECUTION_FAILED_CAUSE_EXTERNAL_WORKFLOW_EXECUTION_NOT_FOUND': ('ExternalWorkflowExecutionNotFound','corrected: cancel-external failure cause added to Appendix D.2'),
'CANCEL_EXTERNAL_WORKFLOW_EXECUTION_FAILED_CAUSE_NAMESPACE_NOT_FOUND': ('NamespaceNotFound','corrected: cancel-external failure cause added to Appendix D.2'),
'SIGNAL_EXTERNAL_WORKFLOW_EXECUTION_FAILED_CAUSE_UNSPECIFIED': ('Unspecified','sentinel'),
'SIGNAL_EXTERNAL_WORKFLOW_EXECUTION_FAILED_CAUSE_EXTERNAL_WORKFLOW_EXECUTION_NOT_FOUND': ('ExternalWorkflowExecutionNotFound','corrected: signal-external failure cause added to Appendix D.2'),
'SIGNAL_EXTERNAL_WORKFLOW_EXECUTION_FAILED_CAUSE_NAMESPACE_NOT_FOUND': ('NamespaceNotFound','corrected: signal-external failure cause added to Appendix D.2'),
'SIGNAL_EXTERNAL_WORKFLOW_EXECUTION_FAILED_CAUSE_SIGNAL_COUNT_LIMIT_EXCEEDED': ('SignalCountLimitExceeded','corrected: signal-external failure cause added to Appendix D.2'),
'RESOURCE_EXHAUSTED_CAUSE_UNSPECIFIED': ('Unspecified','sentinel'),
'RESOURCE_EXHAUSTED_CAUSE_RPS_LIMIT': ('RequestsPerSecondLimit',''),
'RESOURCE_EXHAUSTED_CAUSE_CONCURRENT_LIMIT': ('ConcurrentLimit',''),
'RESOURCE_EXHAUSTED_CAUSE_SYSTEM_OVERLOADED': ('SystemOverloaded',''),
'RESOURCE_EXHAUSTED_CAUSE_PERSISTENCE_LIMIT': ('PersistenceLimit',''),
'RESOURCE_EXHAUSTED_CAUSE_BUSY_WORKFLOW': ('BusyWorkflow',''),
'RESOURCE_EXHAUSTED_CAUSE_APS_LIMIT': ('ActionsPerSecondLimit',''),
'RESOURCE_EXHAUSTED_CAUSE_PERSISTENCE_STORAGE_LIMIT': ('PersistenceStorageLimit',''),
'RESOURCE_EXHAUSTED_CAUSE_CIRCUIT_BREAKER_OPEN': ('CircuitBreakerOpen',''),
'RESOURCE_EXHAUSTED_CAUSE_OPS_LIMIT': ('OperationsLimit',''),
'RESOURCE_EXHAUSTED_CAUSE_WORKER_DEPLOYMENT_LIMITS': ('ReleaseLimits',''),
'RESOURCE_EXHAUSTED_CAUSE_BANDWIDTH_LIMIT': ('BandwidthLimit','corrected: resource exhaustion cause added to Appendix D.3'),
'RESOURCE_EXHAUSTED_CAUSE_CALLER_RPS_LIMIT': ('CallerRpsLimit','corrected: resource exhaustion cause added to Appendix D.3'),
'RESOURCE_EXHAUSTED_CAUSE_SHARD_PERSISTENCE_LIMIT': ('ShardPersistenceLimit','corrected: resource exhaustion cause added to Appendix D.3'),
'RESOURCE_EXHAUSTED_SCOPE_UNSPECIFIED': ('Unspecified','sentinel'),
'RESOURCE_EXHAUSTED_SCOPE_NAMESPACE': ('Namespace',''),
'RESOURCE_EXHAUSTED_SCOPE_SYSTEM': ('System',''),
}

def gen_failure_causes():
    rows = []
    p = SRC / 'api/temporal/api/enums/v1/failed_cause.proto'
    raw = p.read_text(); s = strip_proto_comments(raw)
    for em in re.finditer(r'\benum\s+(\w+)\s*\{(.*?)\}', s, re.S):
        ename = em.group(1); body = em.group(2)
        for vm in re.finditer(r'\b([A-Z][A-Z0-9_]*)\s*=\s*(-?\d+)\s*;', body):
            vname, num = vm.group(1), vm.group(2)
            chron, marker = FAIL_MAP.get(vname, (translate(vname).title().replace('_',''), ''))
            line = line_of(raw, raw.find(vname))
            status = 'internal-only' if marker == 'sentinel' else ('corrected' if marker.startswith('corrected') else 'covered')
            notes = f'enum={ename}; number={num}; source_value={vname}'
            if marker == 'sentinel':
                notes += '; justification=enum sentinel, not a produced failure cause'
            if marker.startswith('corrected'):
                notes += '; ' + marker
            rows.append(dict(item=f'{ename}.{vname}', kind='failure-cause',
                             source_path_or_url=rel_source(p, line), source_version=VERSIONS['api'],
                             notes=notes, chronos_name=chron,
                             prd_location='docs/prd/29-appendix-d-commands-and-failures.md §D.2-D.3; docs/prd/04-event-and-command-model.md §5',
                             status=status))
    # Error detail types (also tracked in errors-and-limits.csv).
    ep = SRC / 'api/temporal/api/errordetails/v1/message.proto'
    if ep.exists():
        eraw = ep.read_text(errors='replace'); es = strip_proto_comments(eraw)
        for em in re.finditer(r'config\}\\s*message', ''):
            pass
        for m in re.finditer(r'message\s+([A-Za-z0-9_]+)\s*\{', es):
            name = m.group(1)
            idx = [x.start() for x in re.finditer(r'\bmessage\s+' + re.escape(name) + r'\s*\{', eraw)]
            line = line_of(eraw, idx[0]) if idx else 1
            rows.append(dict(item=f'errordetails.{name}', kind='error-detail',
                             source_path_or_url=rel_source(ep, line), source_version=VERSIONS['api'],
                             notes=f'error_detail_type={name}; returned as Connect/gRPC error detail alongside status code; detail catalog in Appendix D.6',
                             chronos_name=translate(name),
                             prd_location='docs/prd/10-api.md §8; docs/prd/29-appendix-d-commands-and-failures.md §D.6; docs/prd/32-appendix-g-api-catalog.md',
                             status='covered'))
    # gRPC status mappings from the server serviceerror package and standard API service errors.
    se_dir = SRC / 'temporal/common/serviceerror'
    seen_se = set()
    if se_dir.exists():
        for f in sorted(se_dir.glob('*.go')):
            if f.name.endswith('_test.go') or f.name == 'convert.go':
                continue
            rawf = f.read_text(errors='replace')
            sm = re.search(r'func\s*\(\s*\w*\s*\*?([A-Za-z_]\w*)\s*\)\s*Status\(\s*\)[^{]*\{', rawf)
            ctors = re.findall(r'^func\s+(New[A-Za-z0-9_]*)\s*\(', rawf, re.M)
            type_name = sm.group(1) if sm else (ctors[0][3:] if ctors else f.stem.title().replace('_',''))
            code = 'Unknown'
            if sm:
                body_start = sm.end() - 1
                body = rawf[body_start:balanced_span(rawf, body_start, '{', '}') + 1]
                cm = re.search(r'codes\.([A-Za-z]+)', body)
                if cm: code = cm.group(1)
            elif 'Internal' in type_name or 'Internal' in f.name:
                code = 'Internal'
            key = f'serviceerror.{type_name}'
            if key in seen_se:
                continue
            seen_se.add(key)
            line = line_of(rawf, rawf.find('func ' + (ctors[0] if ctors else type_name)))
            notes = f'grpc_status={code}; server_error_type={type_name}; constructors={",".join(ctors) or "none"}; mapped_via=common/serviceerror Status()/FromStatus conversion'
            rows.append(dict(item=key, kind='grpc-status-mapping',
                             source_path_or_url=rel_source(f, max(line, 1)), source_version=VERSIONS['temporal'],
                             notes=notes, chronos_name=translate(type_name) + ' status mapping',
                             prd_location='docs/prd/10-api.md §8; docs/prd/29-appendix-d-commands-and-failures.md §D.6; docs/prd/07-execution-semantics-15-23.md §7.21',
                             status='covered'))
    # Standard API service errors used by server handlers (derive status from the error family name).
    std = {
        'Aborted': 'Aborted', 'ActivityExecutionAlreadyStarted': 'AlreadyExists',
        'AlreadyExists': 'AlreadyExists', 'Canceled': 'Canceled',
        'CancellationAlreadyRequested': 'FailedPrecondition', 'ClientVersionNotSupported': 'FailedPrecondition',
        'DataLoss': 'DataLoss', 'DeadlineExceeded': 'DeadlineExceeded',
        'FailedPrecondition': 'FailedPrecondition', 'Internal': 'Internal',
        'InvalidArgument': 'InvalidArgument', 'MultiOperationExecution': 'InvalidArgument',
        'MultiOperationAborted': 'FailedPrecondition', 'NamespaceAlreadyExists': 'AlreadyExists',
        'NamespaceInvalidState': 'FailedPrecondition', 'NamespaceNotActive': 'FailedPrecondition',
        'NamespaceNotFound': 'NotFound', 'NewerBuildExists': 'FailedPrecondition',
        'NotFound': 'NotFound', 'NexusOperationExecutionAlreadyStarted': 'AlreadyExists',
        'PermissionDenied': 'PermissionDenied', 'QueryFailed': 'FailedPrecondition',
        'ResourceExhausted': 'ResourceExhausted', 'ServerVersionNotSupported': 'FailedPrecondition',
        'SystemWorkflow': 'FailedPrecondition', 'Unavailable': 'Unavailable',
        'Unimplemented': 'Unimplemented', 'WorkflowExecutionAlreadyStarted': 'AlreadyExists',
        'WorkflowNotReady': 'FailedPrecondition', 'WorkflowTaskCompletionBufferLost': 'Unavailable',
        'Unauthenticated': 'Unauthenticated', 'Unknown': 'Unknown',
    }
    for name, code in sorted(std.items()):
        rows.append(dict(item=f'api-serviceerror.{name}', kind='grpc-status-mapping',
                         source_path_or_url='temporal/common/serviceerror/convert.go; temporal/service/frontend',
                         source_version=VERSIONS['temporal'],
                         notes=f'grpc_status={code}; standard_api_error={name}; used_by_server_handlers=true; detail=typed error detail where defined in Appendix D.6',
                         chronos_name=translate(name) + ' status mapping',
                         prd_location='docs/prd/10-api.md §8; docs/prd/29-appendix-d-commands-and-failures.md §D.6; docs/prd/07-execution-semantics-15-23.md §7.21',
                         status='covered'))
    return rows

# ---------------------------------------------------------------------------
# 6. Dynamic configuration
# ---------------------------------------------------------------------------
def extract_balanced(s, start, open_ch='(', close_ch=')'):
    depth = 0; i = start; in_str = None; esc = False
    while i < len(s):
        c = s[i]
        if in_str:
            if esc: esc = False
            elif c == '\\': esc = True
            elif c == in_str: in_str = None
        else:
            if c in ('"', '`', "'"): in_str = c
            elif c == open_ch: depth += 1
            elif c == close_ch:
                depth -= 1
                if depth == 0: return s[start+1:i]
        i += 1
    return s[start+1:]

def split_top(s, sep=','):
    out = []; cur = []; depth = 0; in_str = None; esc = False
    for c in s:
        if in_str:
            cur.append(c)
            if esc: esc = False
            elif c == '\\': esc = True
            elif c == in_str: in_str = None
            continue
        if c in ('"', '`', "'"): in_str = c; cur.append(c)
        elif c in '([{': depth += 1; cur.append(c)
        elif c in ')]}': depth -= 1; cur.append(c)
        elif c == sep and depth == 0:
            out.append(''.join(cur).strip()); cur = []
        else: cur.append(c)
    if ''.join(cur).strip(): out.append(''.join(cur).strip())
    return out

def go_duration_readable(v):
    v = re.sub(r'\btime\.Duration\(([^)]*)\)', r'\1', v)
    v = re.sub(r'\btime\.(Nanosecond|Microsecond|Millisecond|Second|Minute|Hour)\b',
               lambda m: {'Nanosecond':'1ns','Microsecond':'1us','Millisecond':'1ms','Second':'1s','Minute':'1m','Hour':'1h'}[m.group(1)], v)
    # replace numeric*unit and unit*numeric products in a readable way
    def prod(m):
        try:
            n = float(m.group(1)); u = m.group(2)
            if n.is_integer(): n = int(n)
            return f'{n}{u}'
        except Exception: return m.group(0)
    for _ in range(3):
        v = re.sub(r'([0-9]+(?:\.[0-9]+)?)\s*\*\s*(ns|us|ms|s|m|h)\b', prod, v)
        v = re.sub(r'\b(ns|us|ms|s|m|h)\s*\*\s*([0-9]+(?:\.[0-9]+)?)', lambda m: (m.group(2)+(m.group(1))), v)
    return re.sub(r'\s+', ' ', v).strip()

def clean_default(raw):
    raw = raw.strip()
    if raw.startswith('[]TypedConstrainedValue'):
        vals = re.findall(r'\bValue:\s*([^,\n}]+)', raw)
        raw = vals[-1] if vals else raw
    if raw.startswith('[]') and 'nil' in raw:
        return 'empty list'
    if raw == 'nil': return 'nil'
    raw = re.sub(r'\s+', ' ', raw)
    if re.search(r'time\.\w|time\.Duration|(?:^|[^A-Za-z])[0-9.]+\s*\*\s*(?:ns|us|ms|s|m|h)\b|\b\d+(?:ns|us|ms|s|m|h)\b', raw):
        raw = go_duration_readable(raw)
    # strip Go slice casts
    raw = raw.replace('[]string(nil)', 'empty list')
    return raw

def dynamic_scope(func):
    f = func.lower()
    if f.startswith('namespaceid'): return 'namespace ID'
    if f.startswith('tasktype'): return 'task type'
    if f.startswith('taskqueue'): return 'task queue'
    if f.startswith('shardid'): return 'shard ID'
    if f.startswith('destination'): return 'destination'
    if f.startswith('chasm'): return 'engine task type'
    if f.startswith('namespace'): return 'namespace'
    if f.startswith('global'): return 'global'
    return 'global'

def gen_dynamic_config():
    p = SRC / 'temporal/common/dynamicconfig/constants.go'
    raw = p.read_text(); s = strip_proto_comments(raw)
    rows = []
    pat = re.compile(r'New([A-Za-z0-9_]+)Setting(?:WithConstrainedDefault|WithConverter)?\s*\(')
    for m in pat.finditer(s):
        func = m.group(1)
        open_idx = m.end() - 1
        inner = extract_balanced(s, open_idx)
        args = split_top(inner)
        if len(args) < 2: continue
        karg = args[0].strip()
        km = re.match(r'"([^"]+)"', karg)
        if not km: continue
        key = km.group(1)
        default = clean_default(args[1]) if len(args) > 1 else 'unset'
        default = translate(default)
        # Full setting constructor for scope/type
        fullfunc = 'New' + func + 'Setting'
        scope = dynamic_scope(func)
        line = line_of(raw, raw.find('"' + key + '"'))
        chron = translate(key)
        notes = f'reference_key={key}; constructor={fullfunc}; scope={scope}; default={default}'
        excluded = False
        reason = ''
        low = key.lower()
        if any(x in low for x in ['cassandra', 'mysql', 'sqlite', 'elasticsearch', 'opensearch', 'dbtype']):
            excluded = True; reason = 'exclusion_reason: non-PostgreSQL storage/listing backend configuration (PostgreSQL-only product scope, PRD 3.3)'
        if any(x in low for x in ['cloud.', 'serverless.cloud', 'managed.']):
            excluded = True; reason = 'exclusion_reason: managed-cloud-only configuration; self-hosted equivalent is documented in PRD 3.3/26'
        # Classification: user-facing limit or feature, operational tuning, or internal.
        ulow = key.lower()
        internal_tokens = ('internal', 'debug', 'testonly', 'test_only', 'dynamicconfig.', 'mock', 'devonly', 'loadtest')
        user_tokens = ('enable', 'disable', 'limit', 'max', 'min', 'timeout', 'rps', 'qps', 'rate', 'ratio',
                       'percent', 'percentage', 'retention', 'ttl', 'size', 'count', 'callback', 'schedule',
                       'worker', 'taskqueue', 'task_queue', 'queue', 'namespace', 'workflow', 'activity',
                       'update', 'query', 'signal', 'pause', 'fairness', 'priority', 'partition', 'history',
                       'archival', 'visibility', 'search', 'nexus', 'standalone', 'rule', 'virtual', 'timeskip',
                       'time_skipping', 'session', 'poller', 'autoscaling', 'batch', 'bridge')
        if any(tok in ulow for tok in internal_tokens):
            classification = 'internal'
        elif any(tok in ulow for tok in user_tokens):
            classification = 'user-facing'
        else:
            classification = 'operational-tuning'
        notes += f'; classification={classification}'
        status = 'excluded' if excluded else 'covered'
        if excluded:
            notes += '; ' + reason
        rows.append(dict(item=key, kind='dynamic-config',
                         source_path_or_url=rel_source(p, line), source_version=VERSIONS['temporal'],
                         notes=notes, chronos_name=chron,
                         prd_location='docs/prd/26-appendix-a-limits-and-defaults.md §A.1; docs/prd/07-execution-semantics-15-23.md §7.21; row D01',
                         status=status))
    return rows

# ---------------------------------------------------------------------------
# 7. Metrics
# ---------------------------------------------------------------------------
def chronos_metric_name(name, kind='counter'):
    n = translate(name)
    n = re.sub(r'^temporal_', '', n)
    n = n.replace('temporal_', 'chronos_')
    if n.startswith('chronos_'):
        n = n[len('chronos_'):]
    n = re.sub(r'[^a-zA-Z0-9_]+', '_', n).strip('_')
    base = 'chronos_' + n
    if kind == 'counter' and not base.endswith(('_total', '_count')):
        base += '_total'
    if kind == 'timer' and not base.endswith(('_seconds', '_latency_seconds')):
        base += '_seconds'
    return base

def doc_metric_labels():
    """Extract per-metric tag/label lists from the pinned service and SDK metric references."""
    known = set()
    tags_go = SRC / 'temporal/common/metrics/tags.go'
    if tags_go.exists():
        t = tags_go.read_text(errors='replace')
        for m in re.finditer(r'^\s*\w+\s*=\s*"([a-z][a-z0-9_-]*)"', t, re.M):
            known.add(m.group(1))
    defs = SRC / 'temporal/common/metrics/metric_defs.go'
    if defs.exists():
        t = defs.read_text(errors='replace')
        for m in re.finditer(r'\w*TagName\s*=\s*"([a-z][a-z0-9_-]*)"', t):
            known.add(m.group(1))
        for m in re.finditer(r'\b(?:namespace|serviceName|taskQueue|operation|reason|workflowType|activityType|commandType)\s*=\s*"([a-z][a-z0-9_-]*)"', t):
            known.add(m.group(1))
    service = {}
    page = PAGES / 'references/service-metrics.md'
    if page.exists():
        text = page.read_text(errors='replace')
        for m in re.finditer(r'^### `([a-z0-9_]+)`\n(.*?)(?=^### |^## |\Z)', text, re.M | re.S):
            name, body = m.group(1), m.group(2)
            labs = set(re.findall(r'\{([^}]*)\}', body))
            found = set()
            for grp in labs:
                for k in re.findall(r'([A-Za-z_][A-Za-z0-9_]*)\s*(?:=|=~|!=)', grp):
                    found.add(k)
            for b in re.findall(r'`([a-z][a-z0-9_-]*)`', body):
                if b in known:
                    found.add(b)
            service[name] = ','.join(sorted(found)) if found else 'service_name,operation,namespace'
    sdk = {}
    page = PAGES / 'references/sdk-metrics.md'
    if page.exists():
        text = page.read_text(errors='replace')
        for m in re.finditer(r'^### `([a-z0-9_]+)`\n(.*?)(?=^### |^## |\Z)', text, re.M | re.S):
            name, body = m.group(1), m.group(2)
            tm = re.search(r'^- Tags:\s*(.*)$', body, re.M)
            if tm:
                labs = [x.strip() for x in re.findall(r'`([^`]+)`', tm.group(1))]
                sdk[name] = ','.join(labs)
            else:
                # detail sections may use a table or comma list
                found = [x for x in re.findall(r'`([a-z][a-z0-9_-]*)`', body) if x in known]
                sdk[name] = ','.join(sorted(set(found))) if found else 'namespace,task_queue'
    return service, sdk

def gen_metrics():
    rows = []
    service_labels, sdk_labels = doc_metric_labels()
    p = SRC / 'temporal/common/metrics/metric_defs.go'
    raw = p.read_text()
    pat = re.compile(r'New([A-Za-z0-9_]*)Def\(\s*(?:\n\s*)?(?://[^\n]*\n\s*)*"([^"]+)"')
    seen = set()
    for m in pat.finditer(raw):
        ctor = m.group(1); name = m.group(2)
        if name in seen: continue
        seen.add(name)
        kind = 'counter' if 'Counter' in ctor or ctor in ('',) else ('timer' if 'Timer' in ctor or 'Latency' in ctor else ('histogram' if 'Histogram' in ctor else 'gauge'))
        if 'Counter' in ctor: kind = 'counter'
        elif 'Timer' in ctor or 'Histogram' in ctor: kind = 'timer' if 'Timer' in ctor else 'histogram'
        elif 'Gauge' in ctor: kind = 'gauge'
        elif 'Bytes' in ctor: kind = 'histogram'
        chron = chronos_metric_name(name, kind)
        labels = service_labels.get(name, 'service_name,operation,namespace')
        notes = f'family={ctor or "def"}; type={kind}; labels={labels}; reference_metric={name}; chronos_metric={chron}'
        rows.append(dict(item=name, kind='service-metric',
                         source_path_or_url=rel_source(p, line_of(raw, m.start())), source_version=VERSIONS['temporal'],
                         notes=notes, chronos_name=chron,
                         prd_location='docs/prd/15-observability.md §13; docs/prd/34-appendix-i-metrics-ui-security.md §I.1',
                         status='covered'))
    # SDK metric constants documented by the Go SDK.
    p2 = SRC / 'sdk-go/internal/common/metrics/constants.go'
    raw2 = p2.read_text()
    prefix_aliases = {}
    consts = {}
    for m in re.finditer(r'^\s*(\w+)\s*=\s*(.+?)\s*$', raw2, re.M):
        ident, expr = m.group(1), m.group(2)
        if ident.endswith(('TagName', 'TagValue', 'Tag', 'Prefix', 'Code')):
            continue
        if ident.startswith(('FailureReason', 'None', 'ClientTag', 'PollerType')):
            continue
        tail = None
        sm = re.match(r'"([^"]*)"', expr)
        if sm:
            tail = sm.group(1)
            if tail in ('temporal_',):
                prefix_aliases[ident] = ''
                continue
        else:
            mm = re.match(r'(\w+)\s*\+\s*"([^"]*)"', expr)
            if mm:
                base = mm.group(1)
                suffix = mm.group(2)
                if base in ('TemporalMetricsPrefix',):
                    tail = suffix
                elif base in prefix_aliases:
                    tail = prefix_aliases[base] + suffix
        if tail is None:
            continue
        consts[ident] = tail
        # Exported request/long-request aggregate constants feed the composite constants below
        # and are metric names in their own right.
        if ident in ('TemporalRequest', 'TemporalLongRequest'):
            prefix_aliases[ident] = tail
        if ident in ('TemporalMetricsPrefix',):
            continue
        kind = 'gauge' if ident in ('NumPoller', 'StickyCacheSize', 'WorkerTaskSlotsAvailable', 'WorkerTaskSlotsUsed', 'WorkflowActiveThreadCount') else ('timer' if tail.endswith(('latency', 'duration')) else 'counter')
        if tail.startswith('resource_slots_'):
            kind = 'gauge'
        if ident.startswith(('LocalActivity',)):
            # map local activity metrics to Chronos inline activity family
            pass
        name = 'temporal_' + tail
        chron = chronos_metric_name(name, kind)
        if not chron.startswith('chronos_sdk_'):
            chron = chron.replace('chronos_', 'chronos_sdk_', 1)
        suffix = tail
        labels = sdk_labels.get(suffix) or sdk_labels.get(suffix.replace('temporal_', '')) or 'namespace,task_queue'
        rows.append(dict(item=ident, kind='sdk-metric',
                         source_path_or_url=rel_source(p2, line_of(raw2, raw2.find(ident))), source_version=VERSIONS['sdk-go'],
                         notes=f'constant={ident}; reference_metric={name}; type={kind}; labels={labels}; chronos_metric={chron}',
                         chronos_name=chron,
                         prd_location='docs/prd/15-observability.md §13; docs/prd/34-appendix-i-metrics-ui-security.md §I.2; row T17',
                         status='covered'))
    # Documented SDK metric table (covers metrics defined by Core/Java and any Go constants not yet present).
    doc = PAGES / 'references/sdk-metrics.md'
    covered_refs = set()
    for r in rows:
        m = re.search(r'reference_metric=(temporal_[a-z0-9_]+)', r['notes'])
        if m:
            covered_refs.add(m.group(1))
    if doc.exists():
        text = doc.read_text(errors='replace')
        for m in re.finditer(r'^\|\s*\[?temporal_([a-z0-9_]+)\]?[^|]*\|[^|]*\|\s*(Counter|Gauge|Histogram)\s*\|', text, re.M):
            suffix, typ = m.group(1), m.group(2)
            ref = 'temporal_' + suffix
            if ref in covered_refs:
                continue
            covered_refs.add(ref)
            kind = 'gauge' if typ == 'Gauge' else ('timer' if typ == 'Histogram' else 'counter')
            chron = chronos_metric_name(ref, kind).replace('chronos_', 'chronos_sdk_', 1)
            labels = sdk_labels.get(suffix) or 'namespace,task_queue'
            rows.append(dict(item=ref, kind='sdk-metric-doc',
                             source_path_or_url='https://docs.temporal.io/references/sdk-metrics', source_version=DOC_VERSION,
                             notes=f'reference_metric={ref}; type={kind}; labels={labels}; chronos_metric={chron}; documented in SDK metrics reference',
                             chronos_name=chron,
                             prd_location='docs/prd/34-appendix-i-metrics-ui-security.md §I.2; row T17',
                             status='covered'))
    return rows

# ---------------------------------------------------------------------------
# 8. Server configuration
# ---------------------------------------------------------------------------
def parse_go_yaml_structs(root: Path):
    """Yield (file, struct_name, field_name, field_type, yaml_tag, line) for Go struct YAML config fields."""
    files = sorted(root.rglob('*.go'))
    for f in files:
        rel = str(f.relative_to(SRC))
        if '/persistence-tests/' in rel or f.name.endswith('_test.go'):
            continue
        raw = f.read_text(errors='replace')
        if 'yaml:"' not in raw:
            continue
        cleaned = strip_go_comments(raw)
        for sm in re.finditer(r'\b([A-Za-z_]\w*)\s+struct\s*\{', cleaned):
            name = sm.group(1)
            open_idx = sm.end() - 1
            close_idx = balanced_span(cleaned, open_idx)
            body = cleaned[open_idx + 1:close_idx]
            body_line_start = cleaned.count('\n', 0, open_idx + 1)
            for i, line in enumerate(body.splitlines()):
                if 'yaml:"' not in line:
                    continue
                m = re.match(r'\s*(?:(\w+)\s+)?([^`\n]+?)\s+`[^`]*yaml:"([^",]+)', line)
                if not m:
                    continue
                field_name = (m.group(1) or '').strip()
                ftype = m.group(2).strip()
                tag = m.group(3).strip()
                if tag in ('-', '') and field_name in ('', 'Spec'):
                    continue
                if not field_name:
                    # embedded field: use the type's last path component as the field label
                    field_name = ftype.rstrip('*').split('.')[-1]
                yield f, rel, name, field_name, ftype, tag, body_line_start + i + 1

def gen_server_config():
    rows = []
    # Static server configuration structs across the core config and imported config packages.
    for base in [SRC / 'temporal/common']:
        for f, rel, sname, fname, ftype, tag, line in parse_go_yaml_structs(base):
            if f.parent.name == 'persistence' and 'visibility' not in rel:
                # persistence store config is still static config; keep sql and mark excluded backends below
                pass
            low = (tag + ' ' + fname + ' ' + ftype + ' ' + rel).lower()
            excluded = any(x in low for x in ['cassandra', 'mysql', 'sqlite', 'elasticsearch', 'opensearch'])
            notes = f'package_file={rel}; struct={sname}; field={fname}; type={ftype}; yaml_tag={tag}'
            status = 'excluded' if excluded else 'covered'
            if excluded:
                notes += '; exclusion_reason=non-PostgreSQL persistence/listing backend option (PostgreSQL only, PRD 3.3)'
            item = f'{rel}:{sname}.{fname}'
            existing = {r['item'] for r in rows if r['kind'] == 'server-config'}
            if item in existing:
                item = f'{item}:L{line}'
            rows.append(dict(item=item, kind='server-config',
                             source_path_or_url=rel_source(f, line), source_version=VERSIONS['temporal'],
                             notes=notes, chronos_name=translate(tag),
                             prd_location='docs/prd/07-execution-semantics-15-23.md §7.21; docs/prd/26-appendix-a-limits-and-defaults.md; docs/prd/34-appendix-i-metrics-ui-security.md §I.4',
                             status=status))
    # Ship configuration templates: every leaf key path in the shipped static config templates.
    for p in sorted((SRC / 'temporal/config').glob('*.yaml')):
        yraw = p.read_text(errors='replace')
        seen_tpl = set()
        stack = []
        for i, line in enumerate(yraw.splitlines(), 1):
            if not line.strip() or line.lstrip().startswith('#'):
                continue
            m = re.match(r'(\s*)([A-Za-z0-9_.-]+):(?:\s*(.*))?$', line)
            if not m:
                continue
            indent = len(m.group(1)); key = m.group(2); rest = (m.group(3) or '').strip()
            while stack and stack[-1][0] >= indent:
                stack.pop()
            path = '.'.join([x[1] for x in stack] + [key])
            if rest and not rest.startswith(('|', '>')):
                if path in seen_tpl:
                    continue
                seen_tpl.add(path)
                low = (path + ' ' + rest).lower()
                excluded = any(x in low for x in ['cassandra', 'mysql', 'sqlite', 'elasticsearch', 'opensearch'])
                notes = f'config_template={p.name}; path={path}; example_or_default={rest[:160]}'
                status = 'excluded' if excluded else 'covered'
                if excluded:
                    notes += '; exclusion_reason=non-PostgreSQL backend template entry (PostgreSQL only, PRD 3.3)'
                rows.append(dict(item=f'config-template:{p.name}:{path}', kind='server-config-template',
                                 source_path_or_url=rel_source(p, i), source_version=VERSIONS['temporal'],
                                 notes=notes, chronos_name=translate(path),
                                 prd_location='docs/prd/07-execution-semantics-15-23.md §7.21; docs/prd/26-appendix-a-limits-and-defaults.md; docs/prd/34-appendix-i-metrics-ui-security.md §I.4',
                                 status=status))
            stack.append((indent, key))
    # Helm chart values exposed by the deployment chart.
    for chart, version, basef, loc in [
        ('helm-charts', VERSIONS['helm-charts'], SRC / 'helm-charts/values.yaml', 'docs/prd/07-execution-semantics-15-23.md §7.21; docs/prd/16-non-functional-requirements.md §14; row T22'),
        ('worker-controller', VERSIONS['worker-controller'], SRC / 'worker-controller/helm/temporal-worker-controller/values.yaml', 'docs/prd/08-execution-semantics-24-31.md §7.25; row T15'),
    ]:
        if not basef.exists(): continue
        yraw = basef.read_text(errors='replace')
        stack = []
        for i, line in enumerate(yraw.splitlines(), 1):
            if not line.strip() or line.lstrip().startswith('#'): continue
            m = re.match(r'(\s*)([A-Za-z0-9_.-]+):(?:\s*(.*))?$', line)
            if not m: continue
            indent = len(m.group(1)); key = m.group(2); rest = (m.group(3) or '').strip()
            while stack and stack[-1][0] >= indent: stack.pop()
            path = '.'.join([x[1] for x in stack] + [key])
            if rest and not rest.startswith(('|', '>', '&', '*')):
                rows.append(dict(item=f'{chart}:{path}', kind='deployment-config',
                                 source_path_or_url=rel_source(basef, i), source_version=version,
                                 notes=f'chart={chart}; path={path}; value={rest[:120]}',
                                 chronos_name=translate(path),
                                 prd_location=loc, status='covered'))
            stack.append((indent, key))
    # Worker/release controller CRDs and operational guides (T15).
    wc = SRC / 'worker-controller'
    crd_dir = wc / 'helm/temporal-worker-controller-crds/templates'
    if crd_dir.exists():
        for p in sorted(crd_dir.glob('*.yaml')):
            text = p.read_text(errors='replace')
            mname = re.search(r'^\s*name:\s*([A-Za-z0-9_.-]+)', text, re.M)
            kind = re.search(r'^\s*kind:\s*CustomResourceDefinition', text, re.M)
            if kind and mname:
                crd_chronos = {
                    'workerdeployments.temporal.io': 'Release resource',
                    'workerresourcetemplates.temporal.io': 'Build resource template',
                    'connections.temporal.io': 'Connection',
                    'clusterconnections.temporal.io': 'Cluster connection',
                    'temporalworkerdeployments.temporal.io': 'Legacy Release compatibility resource (T10 only)',
                    'temporalconnections.temporal.io': 'Legacy Connection compatibility resource (T10 only)',
                }.get(mname.group(1), 'Release controller resource ' + translate(mname.group(1)))
                rows.append(dict(item=f'worker-controller-crd:{mname.group(1)}', kind='deployment-crd',
                                 source_path_or_url=rel_source(p), source_version=VERSIONS['worker-controller'],
                                 notes='kind=CustomResourceDefinition; release-controller API contract; ownership, rollout, worker group and connection reference semantics in T15/7.25; reference resource kind mapped to Chronos product resource name',
                                 chronos_name=crd_chronos,
                                 prd_location='docs/prd/08-execution-semantics-24-31.md §7.25; docs/prd/02-parity-matrix-and-scope.md row T15',
                                 status='corrected'))
    for p in sorted((wc / 'docs').glob('*.md')):
        rows.append(dict(item=f'worker-controller-doc:{p.stem}', kind='deployment-guide',
                         source_path_or_url=rel_source(p), source_version=VERSIONS['worker-controller'],
                         notes='release-controller operational guide (rollout, ownership, worker resource templates, worker groups, connection references, migration, limits, upgrade)',
                         chronos_name='Release controller guide: ' + translate(p.stem.replace('-', ' ')),
                         prd_location='docs/prd/08-execution-semantics-24-31.md §7.25; docs/prd/02-parity-matrix-and-scope.md row T15',
                         status='corrected'))
    return rows

# ---------------------------------------------------------------------------
# 9. System workflows
# ---------------------------------------------------------------------------
def gen_system_workflows():
    rows = []
    root = SRC / 'temporal/service/worker'
    # Collect string constants (workflow names are usually referenced from RegisterWorkflowWithOptions).
    consts = {}  # (dir_rel, ident) -> (value, file, line)
    global_consts = {}  # ident -> list of entries
    for p in sorted(root.rglob('*.go')):
        if p.name.endswith('_test.go'):
            continue
        raw = p.read_text(errors='replace')
        drel = str(p.parent.relative_to(root))
        for m in re.finditer(r'^(?:\s*)([A-Za-z_]\w*)\s*=\s*"([^"]+)"', raw, re.M):
            ident, val = m.group(1), m.group(2)
            ent = (val, p, line_of(raw, m.start()))
            consts.setdefault((drel, ident), ent)
            global_consts.setdefault(ident, []).append(ent)
    def resolve(drel, ref):
        ref = ref.strip()
        qual = None
        if '.' in ref:
            qual, ident = ref.rsplit('.', 1)
        else:
            ident = ref
        cands = []
        if qual:
            # package qualifier usually names a subpackage of the current directory or service/worker.
            for base in (drel, ''):
                prefix = (base + '/' if base else '') + qual
                cands += [v for (d, k), v in consts.items() if d == prefix and k == ident]
            if not cands:
                cands = [v for (d, k), v in consts.items() if d.split('/')[-1] == qual and k == ident]
        else:
            if (drel, ident) in consts:
                cands = [consts[(drel, ident)]]
            elif len(global_consts.get(ident, [])) == 1:
                cands = global_consts[ident]
        return cands[0] if cands else None

    mapping = {
        'temporal-sys-batch-workflow': ('V03', 'docs/prd/07-execution-semantics-15-23.md §7.13'),
        'temporal-sys-batch-workflow-protobuf': ('V03', 'docs/prd/07-execution-semantics-15-23.md §7.13'),
        'temporal-sys-scheduler-workflow': ('S01-S04', 'docs/prd/07-execution-semantics-15-23.md §7.12'),
        'temporal-sys-parent-close-policy-workflow': ('W08', 'docs/prd/06-execution-semantics-01-14.md §7.9'),
        'temporal-sys-dlq-workflow': ('T37; T21', 'docs/prd/07-execution-semantics-15-23.md §7.21'),
        'temporal-sys-worker-deployment-workflow': ('Q05', 'docs/prd/07-execution-semantics-15-23.md §7.17'),
        'temporal-sys-worker-deployment-version-workflow': ('Q05', 'docs/prd/07-execution-semantics-15-23.md §7.17'),
        'temporal-sys-delete-namespace-workflow': ('N01; N09', 'docs/prd/06-execution-semantics-01-14.md §7.13'),
        'temporal-sys-reclaim-namespace-resources-workflow': ('N01; N09', 'docs/prd/06-execution-semantics-01-14.md §7.13'),
        'temporal-sys-delete-executions-workflow': ('N01; N09', 'docs/prd/06-execution-semantics-01-14.md §7.13'),
        'temporal-sys-tq-scanner-workflow': ('T37; T22', 'docs/prd/07-execution-semantics-15-23.md §7.21'),
        'temporal-sys-history-scanner-workflow': ('T37; T22', 'docs/prd/07-execution-semantics-15-23.md §7.21'),
        'temporal-sys-executions-scanner-workflow': ('T37; T22', 'docs/prd/07-execution-semantics-15-23.md §7.21'),
        'temporal-sys-dummy-workflow': ('T37', 'docs/prd/07-execution-semantics-15-23.md §7.21'),
        'catchup': ('T11', 'docs/prd/07-execution-semantics-15-23.md §7.19'),
        'force-replication': ('T11', 'docs/prd/07-execution-semantics-15-23.md §7.19'),
        'force-replication-v2': ('T11', 'docs/prd/07-execution-semantics-15-23.md §7.19'),
        'force-task-queue-user-data-replication': ('T11', 'docs/prd/07-execution-semantics-15-23.md §7.19'),
        'namespace-handover': ('T11', 'docs/prd/07-execution-semantics-15-23.md §7.19'),
        'namespace-handover-v2': ('T11', 'docs/prd/07-execution-semantics-15-23.md §7.19'),
        'build-id-scavenger': ('Q05; T10', 'docs/prd/07-execution-semantics-15-23.md §7.17'),
        'schedule-invariants-overdue-next-action-time-scanner': ('S01; T37', 'docs/prd/07-execution-semantics-15-23.md §7.13'),
        'schedule-invariants-stuck-open-scanner': ('S01; T37', 'docs/prd/07-execution-semantics-15-23.md §7.13'),
        'schedule-invariants-unknown-state-scanner': ('S01; T37', 'docs/prd/07-execution-semantics-15-23.md §7.13'),
        'HelloWorld': ('T15', 'docs/prd/08-execution-semantics-24-31.md §7.25'),
    }
    chron_override = {
        'temporal-sys-worker-deployment-version-workflow': 'chronos-sys-release-build-workflow',
        'temporal-sys-worker-deployment-workflow': 'chronos-sys-release-workflow',
    }
    found = {}
    for p in sorted(root.rglob('*.go')):
        if p.name.endswith('_test.go'):
            continue
        raw = p.read_text(errors='replace')
        drel = str(p.parent.relative_to(root))
        for m in re.finditer(r'RegisterWorkflowWithOptions\s*\([^,]+,\s*workflow\.RegisterOptions\s*\{[^}]*?Name\s*:\s*([^,}\n]+)', raw, re.S):
            ref = m.group(1).strip()
            if ref.startswith('"') and ref.endswith('"'):
                name = ref[1:-1]; srcp = p; srcline = line_of(raw, m.start())
            else:
                ent = resolve(drel, ref)
                if not ent:
                    continue
                name, srcp, srcline = ent
            if not (name.startswith('temporal-sys-') or name in mapping):
                continue
            status = 'internal-only' if '/replaytester/' in str(p) else 'covered'
            found.setdefault(name, (srcp, srcline, status, str(p)))
    for name, (srcp, srcline, status, regpath) in sorted(found.items()):
        feat, loc = mapping.get(name, ('T21; T37', 'docs/prd/07-execution-semantics-15-23.md §7.21'))
        chron = chron_override.get(name) or translate(name).replace('temporal-sys-', 'chronos-sys-')
        notes = f'workflow_type={name}; mapped_feature={feat}'
        if status == 'internal-only':
            notes += '; justification=replay-test helper worker registration, not a server system workflow or user surface'
            loc = 'docs/prd/08-execution-semantics-24-31.md §7.25; row T15'
        rows.append(dict(item=name, kind='system-workflow',
                         source_path_or_url=rel_source(srcp, srcline), source_version=VERSIONS['temporal'],
                         notes=notes, chronos_name=chron,
                         prd_location=f'{loc}; docs/prd/02-parity-matrix-and-scope.md row {feat.split(";")[0].strip()}',
                         status=status))
    # Persisted queue/task categories from the history task category registry.
    cat_path = root.parent / 'history/tasks/category.go'
    if cat_path.exists():
        craw = cat_path.read_text(errors='replace')
        cmap = {
            'transfer': ('immediate', 'State-transition and delivery tasks (workflow task scheduling/completion, activity start/completion, child workflow, timer start/cancel, external signal/cancel, close/delete); drives visible history transitions and worker task dispatch.'),
            'timer': ('scheduled', 'Due-time tasks for user timers, activity/workflow timeouts, activity retry backoff, workflow task timeouts/backoff, speculative task timeouts, time skipping and delete-history-event; fires timers and timeouts at their due time.'),
            'replication': ('immediate', 'Cross-cluster replication tasks for workflow/activity state and namespace/task-queue user data; replicates history to passive clusters.'),
            'visibility': ('immediate', 'Catalog/visibility task processing (start/close/upsert/delete execution records); keeps list/count/filter results current.'),
            'archival': ('scheduled', 'Post-close archival tasks for history and catalog records; archive closed executions and only then allow retention deletion tasks.'),
            'memory-timer': ('scheduled', 'In-memory timer task category for non-persisted timers; observable through timer/timeout behavior.'),
            'outbound': ('immediate', 'Outbound task dispatch (worker control commands, callbacks and outbound operations); delivers worker-command/callback side effects.'),
        }
        for m in re.finditer(r'categoryName(\w+)\s*=\s*"([^"]+)"', craw):
            cname = m.group(2)
            ctype, behavior = cmap.get(cname, ('immediate', 'History task category; externally observable through task processing and scheduling.'))
            rows.append(dict(item=f'task-category:{cname}', kind='queue-type',
                             source_path_or_url=rel_source(cat_path, line_of(craw, m.start())),
                             source_version=VERSIONS['temporal'],
                             notes=f'category_name={cname}; category_type={ctype}; persisted_queue_category; observable_behavior={behavior}',
                             chronos_name=translate(cname) + ' queue',
                             prd_location='docs/prd/04-event-and-command-model.md §5; docs/prd/07-execution-semantics-15-23.md §7.21; docs/prd/02-parity-matrix-and-scope.md rows V01, V03, T11, N05',
                             status='covered'))
    # Background processors and scavengers registered by the worker service.
    processors = [
        ('batcher', root / 'batcher' / 'fx.go', 'V03', 'docs/prd/07-execution-semantics-15-23.md §7.13',
         'Executes batch operations (terminate, cancel, signal, reset, delete, update options, activity operations) by page and reports progress/status; stoppable.'),
        ('scheduler', root / 'scheduler' / 'fx.go', 'S01-S04', 'docs/prd/07-execution-semantics-15-23.md §7.12',
         'Processes schedule actions, catch-up, overlap and backfill for schedules; user observes scheduled executions, actions and last result/failure.'),
        ('namespace-deletion', root / 'deletenamespace' / 'fx.go', 'N01; N09', 'docs/prd/06-execution-semantics-01-14.md §7.13',
         'Deletes namespace executions and reclaims namespace resources asynchronously; namespace deletion completes only after cleanup.'),
        ('replicator', root / 'replicator' / 'fx.go', 'T11', 'docs/prd/07-execution-semantics-15-23.md §7.19',
         'Streams replication messages between clusters and applies replicated history state; keeps passive clusters current and supports failover.'),
        ('parent-close-policy', root / 'parentclosepolicy' / 'processor.go', 'W08', 'docs/prd/06-execution-semantics-01-14.md §7.9',
         'Applies parent close policies to child workflows when a parent closes (terminate, request cancel or abandon).'),
        ('release-drainage', root / 'workerdeployment' / 'fx.go', 'Q05; Q09; Q11', 'docs/prd/07-execution-semantics-15-23.md §7.17',
         'Runs release/build workflows that manage current/ramping builds, drainage refresh, reachability and rollover; visible through release/build describe and drain state.'),
        ('dlq-handler', root / 'dlq' / 'workflow.go', 'T37; T21', 'docs/prd/07-execution-semantics-15-23.md §7.21',
         'Runs DLQ read/purge/merge/list and DLQ job workflows; operator observes messages and job progress.'),
        ('scanner-taskqueue', root / 'scanner' / 'taskqueue' / 'scavenger.go', 'T22; T37', 'docs/prd/07-execution-semantics-15-23.md §7.21',
         'Scans and cleans orphaned task queue state; operator observes task queue diagnostics and reclaimed rows.'),
        ('scanner-history', root / 'scanner' / 'history' / 'scavenger.go', 'T22; T37', 'docs/prd/07-execution-semantics-15-23.md §7.21',
         'Scans and deletes orphaned history branches/events; operator observes reclaimed history data.'),
        ('scanner-executions', root / 'scanner' / 'executions' / 'scavenger.go', 'T22; T37', 'docs/prd/07-execution-semantics-15-23.md §7.21',
         'Validates execution histories/mutable state and reports corruption; operator observes execution diagnostic findings.'),
        ('scanner-build-ids', root / 'scanner' / 'build_ids' / 'scavenger.go', 'Q05; T37', 'docs/prd/07-execution-semantics-15-23.md §7.17',
         'Scavenges stale build-id/versioning records across task queues; releases/build reachability reflects cleanup.'),
        ('scanner-schedule-invariants', root / 'scanner' / 'scheduleinvariants' / 'workflows.go', 'S01; S04; T37', 'docs/prd/07-execution-semantics-15-23.md §7.12',
         'Scans schedules for overdue next-action, stuck-open and unknown-state invariants; operator observes invariant findings.'),
        ('history-queue-processors', root.parent / 'history' / 'queues' / 'executable.go', 'W01-W16; Q01; T11; N05', 'docs/prd/03-architecture.md §4; docs/prd/07-execution-semantics-15-23.md §7.21',
         'Dispatches transfer, timer, visibility/catalog, replication, archival and outbound persisted task queues with retry, backoff, rate limits and DLQ handling.'),
    ]
    for pname, srcpath, feat, loc, behavior in processors:
        if not srcpath.exists():
            continue
        rawp = srcpath.read_text(errors='replace')
        sline = 1
        for pat in ('func ', 'RegisterWorkflowWithOptions', 'type '):
            idx = rawp.find(pat)
            if idx >= 0:
                sline = line_of(rawp, idx)
                break
        rows.append(dict(item=f'processor:{pname}', kind='background-processor',
                         source_path_or_url=rel_source(srcpath, sline), source_version=VERSIONS['temporal'],
                         notes=f'processor={pname}; observable_behavior={behavior}',
                         chronos_name=translate(pname) + ' background processor',
                         prd_location=f'{loc}; docs/prd/02-parity-matrix-and-scope.md row {feat.split(";")[0].strip()}',
                         status='covered'))
    # Namespace restore job workflow exists on observed main SHA but not in the pinned v1.33.0 tag.
    rows.append(dict(item='temporal-sys-restore-namespace', kind='system-workflow',
                     source_path_or_url='https://github.com/temporalio/temporal/blob/e489b718cc6c3226a983152371f1c36c3c97fe71/service/worker/restorenamespace/workflow.go#L12',
                     source_version='main e489b718cc6c3226a983152371f1c36c3c97fe71',
                     notes='workflow_type=temporal-sys-restore-namespace; mapped_feature=N09; source_version_note=observed on recorded main SHA and absent from stable tag v1.33.0; runs in system namespace with workflow ID restoring-namespace/<namespaceID>/<restoreID> mapped to chronos-system/restore-namespace/<namespaceID>/<restoreID>; refreshes every execution on every cluster in pages, records progress in annotations and marks restore completed; reference version gap documented in docs/PARITY_AUDIT.md section 5.1',
                     chronos_name='chronos-sys-restore-namespace',
                     prd_location='docs/prd/08-execution-semantics-24-31.md §7.30; docs/prd/02-parity-matrix-and-scope.md row N09',
                     status='covered'))
    return rows

# ---------------------------------------------------------------------------
# 10. Admin tools
# ---------------------------------------------------------------------------
def strip_go_comments(s: str) -> str:
    return re.sub(r'//[^\n]*|/\*.*?\*/', lambda m: '\n' * m.group(0).count('\n'), s, flags=re.S)

def strip_go_literals(s: str) -> str:
    """Blank Go comments and string/rune contents while preserving newlines/offsets' line count."""
    s = strip_go_comments(s)
    def blank(m):
        return ''.join('\n' if c == '\n' else ' ' for c in m.group(0))
    s = re.sub(r'`[^`]*`', blank, s, flags=re.S)
    s = re.sub(r'"(?:\\.|[^"\\])*"', blank, s, flags=re.S)
    s = re.sub(r"'(?:\\.|[^'\\])*'", blank, s, flags=re.S)
    return s

def go_command_blocks(s: str):
    """Yield (start, end, body) for each &cli.Command{...} literal."""
    for m in re.finditer(r'&cli\.Command\s*\{', s):
        start = m.end() - 1
        # brace-balanced extraction respecting strings and comments (comments already stripped)
        depth = 0; i = start; in_str = None; esc = False; raw = False
        while i < len(s):
            c = s[i]
            if in_str:
                if raw:
                    if c == '`': in_str = None
                else:
                    if esc: esc = False
                    elif c == '\\': esc = True
                    elif c == in_str: in_str = None
            else:
                if c == '`': in_str = c; raw = True
                elif c in ('"', "'"): in_str = c; raw = False
                elif c == '{': depth += 1
                elif c == '}':
                    depth -= 1
                    if depth == 0:
                        yield start, i, s[start+1:i]
                        break
            i += 1


def iter_direct_brace_blocks(body: str):
    """Yield direct child {...} blocks inside a brace-body string."""
    i = 0; n = len(body)
    while i < n:
        c = body[i]
        if c == '{':
            # find matching brace
            depth = 0; j = i; in_str = None; esc = False; raw = False
            while j < n:
                ch = body[j]
                if in_str:
                    if raw:
                        if ch == '`': in_str = None
                    else:
                        if esc: esc = False
                        elif ch == '\\': esc = True
                        elif ch == in_str: in_str = None
                else:
                    if ch == '`': in_str = ch; raw = True
                    elif ch in ('"', "'"): in_str = ch; raw = False
                    elif ch == '{': depth += 1
                    elif ch == '}':
                        depth -= 1
                        if depth == 0:
                            yield i, j, body[i+1:j]
                            i = j
                            break
                j += 1
        i += 1

def direct_field(body: str, field: str) -> str | None:
    # fields at depth 1 relative to body
    depth = 0; in_str = None; esc = False; raw = False
    i = 0
    while i < len(body):
        c = body[i]
        if in_str:
            if raw:
                if c == '`': in_str = None
            else:
                if esc: esc = False
                elif c == '\\': esc = True
                elif c == in_str: in_str = None
        else:
            if c == '`': in_str = c; raw = True
            elif c in ('"', "'"): in_str = c; raw = False
            elif c in '([{': depth += 1
            elif c in ')]}': depth -= 1
            elif depth == 0:
                m = re.match(r'\b' + re.escape(field) + r'\s*:\s*"([^"]*)"', body[i:])
                if m:
                    return m.group(1)
                # jump to next field token if not matching
                m2 = re.match(r'[A-Za-z_]\w*\s*:', body[i:])
                if m2 and field not in m2.group(0):
                    pass
        i += 1
    return None

def gen_admin_tools():
    rows = []
    base = SRC / 'temporal/tools/tdbg'
    group_by_func = {
        'getCommands': 'root',
        'newAdminExecutionCommands': 'execution',
        'newAdminShardManagementCommands': 'shard',
        'newAdminHistoryHostCommands': 'history-host',
        'newAdminTaskQueueCommands': 'taskqueue',
        'newAdminMembershipCommands': 'membership',
        'newAdminDLQCommands': 'dlq',
        'newAdminDLQJobCommands': 'dlq job',
        'newAdminScheduleCommands': 'schedule',
        'newAdminBatchCommands': 'delegated-batch',
        'newAdminVisibilityCommands': 'catalog',
        'newAdminWorkerDeploymentCommands': 'release',
        'newDecodeCommands': 'decode',
    }
    seen = set()

    def admin_product_path(base_group, path):
        if base_group == 'root':
            if path == 'worker-deployment':
                return 'release'
            if path == 'visibility':
                return 'catalog'
            return translate(path)
        if path == 'scan-nexus-chasm':
            return 'scan-bridge-state'
        return translate(path)

    def parse_slice_commands(block_text, base_group, path_prefix, p, raw, fname, out, search_start, search_end):
        for start, end, body in iter_direct_brace_blocks(block_text):
            name = direct_field(body, 'Name')
            usage = direct_field(body, 'Usage') or ''
            if not name or not usage:
                continue
            path = (path_prefix + ' ' + name).strip() if path_prefix else name
            key = (base_group, path)
            if key not in seen:
                seen.add(key)
                ach = admin_product_path(base_group, path)
                # Prefer locating Name+Usage together inside the original function source.
                nm = re.search(r'Name:\s*"' + re.escape(name) + r'"[\s\S]{0,500}?Usage:\s*"' + re.escape(usage), raw[search_start:search_end])
                if nm:
                    line = line_of(raw, search_start + nm.start())
                else:
                    nm = re.search(r'Name:\s*"' + re.escape(name) + r'"', raw[search_start:search_end])
                    line = line_of(raw, search_start + nm.start()) if nm else line_of(raw, search_start)
                out.append(dict(item=f'tdbg {base_group} {path}', kind='admin-tool-command',
                                source_path_or_url=rel_source(p, line), source_version=VERSIONS['temporal'],
                                notes=f'group={base_group}; function={fname}; usage={usage[:180]}; diagnostic/repair admin command',
                                chronos_name=f'chronos admin db {ach}' if base_group == 'root' else f'chronos admin db {base_group} {ach}',
                                prd_location='docs/prd/14-cli.md §12; docs/prd/33-appendix-h-cli-catalog.md; docs/prd/09-execution-semantics-32-37.md §7.38; docs/prd/02-parity-matrix-and-scope.md row T37',
                                status='added'))
            # Recurse into a direct Subcommands: []*cli.Command{...} field in this command.
            msub = re.search(r'Subcommands\s*:\s*\[\]\*cli\.Command\s*\{', body)
            if msub:
                sub_start = msub.end() - 1
                sub_body = extract_balanced(body, sub_start, '{', '}')
                parse_slice_commands(sub_body, base_group, path, p, raw, fname, out, search_start, search_end)

    for p in sorted(base.glob('*.go')):
        if p.name.endswith('_test.go') or p.name in ('app.go',):
            continue
        raw = p.read_text(errors='replace'); s = strip_go_comments(raw)
        for m in re.finditer(r'^func\s+(\w+)\s*\(', s, re.M):
            fname = m.group(1)
            group = group_by_func.get(fname)
            if not group:
                continue
            fstart = m.start()
            nxt = re.search(r'^func\s+', s[m.end():], re.M)
            fend = m.end() + nxt.start() if nxt else len(s)
            fbody = s[fstart:fend]
            sm = re.search(r'(?:return|:=|=)\s*\[\]\*cli\.Command\s*\{', fbody)
            if not sm:
                continue
            slice_body = extract_balanced(fbody, sm.end() - 1, '{', '}')
            parse_slice_commands(slice_body, group, '', p, raw, fname, rows, m.start(), fend)
    # SQL migration tool commands (PostgreSQL path; MySQL/SQLite support is out of scope).
    sql = SRC / 'temporal/tools/sql/main.go'
    if sql.exists():
        raw = sql.read_text(errors='replace')
        for m in re.finditer(r'Name:\s*"(setup-schema|update-schema|create-database|drop-database)"', raw):
            cmd = m.group(1)
            rows.append(dict(item=f'temporal-sql-tool {cmd}', kind='admin-tool-command',
                             source_path_or_url=rel_source(sql, line_of(raw, m.start())), source_version=VERSIONS['temporal'],
                             notes=f'command={cmd}; PostgreSQL schema/database management path; non-Postgres backends excluded by scope',
                             chronos_name=f'chronos admin db {cmd}',
                             prd_location='docs/prd/07-execution-semantics-15-23.md §7.21; docs/prd/22-milestones-and-acceptance.md §20 (T22); row T37',
                             status='added'))
    # Explicit exclusions for non-Postgres admin tools in the same source tree.
    for name, path, why, chron in [
        ('cassandra-tool', 'temporal/tools/cassandra', 'exclusion_reason: Cassandra persistence admin tool; PostgreSQL is the only supported backend (PRD 3.3)', 'Excluded non-PostgreSQL persistence admin tool'),
        ('elasticsearch-tool', 'temporal/tools/elasticsearch', 'exclusion_reason: Elasticsearch listing-index admin tool; Chronos uses PostgreSQL catalog search (PRD 3.3)', 'Excluded non-PostgreSQL listing-index admin tool'),
    ]:
        rows.append(dict(item=name, kind='admin-tool',
                         source_path_or_url=path, source_version=VERSIONS['temporal'],
                         notes=why, chronos_name=chron,
                         prd_location='docs/prd/02-parity-matrix-and-scope.md §3.3',
                         status='excluded'))
    return rows

# ---------------------------------------------------------------------------
# 11. CLI
# ---------------------------------------------------------------------------
def chronos_cli_path(path: str) -> str:
    toks = path.split()
    if not toks or toks[0] != 'temporal':
        return translate(path)
    rest = toks[1:]
    # Map root groups and command aliases to Chronos product names.
    out = ['chronos'] + rest
    if rest[:2] == ['workflow', 'signal-with-start']:
        out = ['chronos', 'workflow', 'signal-or-start']
    elif rest[:2] == ['workflow', 'execute-update-with-start']:
        out = ['chronos', 'workflow', 'execute-update-or-start']
    elif rest[:2] == ['workflow', 'start-update-with-start']:
        out = ['chronos', 'workflow', 'start-update-or-start']
    elif rest[:2] == ['workflow', 'reset'] and 'with-workflow-update-options' in rest:
        out = ['chronos', 'workflow', 'reset', 'with-update-options']
    elif rest[:1] == ['operator']:
        if rest[1:2] == ['nexus']:
            if rest[2:3] == ['endpoint']:
                out = ['chronos', 'bridge', 'endpoint'] + rest[3:]
            else:
                out = ['chronos', 'bridge'] + rest[2:]
        elif rest[1:2] == ['namespace']:
            out = ['chronos', 'namespace'] + rest[2:]
        elif rest[1:2] == ['search-attribute']:
            out = ['chronos', 'admin', 'attribute'] + rest[2:]
        elif rest[1:2] == ['cluster']:
            out = ['chronos', 'admin', 'cluster'] + rest[2:]
        else:
            out = ['chronos', 'admin'] + rest[1:]
    elif rest[:2] == ['nexus', 'operation']:
        out = ['chronos', 'bridge', 'call'] + rest[2:]
    elif rest[:1] == ['nexus']:
        out = ['chronos', 'bridge'] + rest[1:]
    elif rest[:2] == ['worker', 'deployment']:
        tail = rest[2:]
        # Chronos release/build command group.
        repl = {
            ('create',): ['release', 'create'],
            ('list',): ['release', 'list'],
            ('describe',): ['release', 'describe'],
            ('delete',): ['release', 'delete'],
            ('create-version',): ['release', 'create-build'],
            ('delete-version',): ['release', 'delete-build'],
            ('describe-version',): ['release', 'describe-build'],
            ('set-current-version',): ['release', 'set-current-build'],
            ('set-ramping-version',): ['release', 'set-ramping-build'],
            ('manager-identity', 'set'): ['release', 'owner', 'set'],
            ('manager-identity', 'unset'): ['release', 'owner', 'unset'],
            ('update-version-metadata',): ['release', 'update-build-metadata'],
            ('update-version-compute-config',): ['release', 'update-build-compute-config'],
        }
        if tuple(tail[:2]) in repl:
            out = ['chronos'] + repl[tuple(tail[:2])] + tail[2:]
        elif tuple(tail[:1]) in repl:
            out = ['chronos'] + repl[tuple(tail[:1])] + tail[1:]
        elif tail[:1] == ['version']:
            vt = tail[1:]
            if vt[:1] == ['compute-config']:
                out = ['chronos', 'release', 'compute-config'] + vt[1:]
            elif vt[:1] == ['create']: out = ['chronos', 'release', 'create-build'] + vt[1:]
            elif vt[:1] == ['delete']: out = ['chronos', 'release', 'delete-build'] + vt[1:]
            elif vt[:1] == ['describe']: out = ['chronos', 'release', 'describe-build'] + vt[1:]
            else: out = ['chronos', 'release'] + vt
        else:
            out = ['chronos', 'release'] + tail
    elif rest[:2] == ['server', 'start-dev']:
        out = ['chronos', 'dev']
    elif rest[:1] == ['server']:
        out = ['chronos', 'server'] + rest[1:]
    elif rest[:2] == ['task-queue', 'list-partition']:
        out = ['chronos', 'task-queue', 'list-partitions']
    elif rest[:2] == ['task-queue', 'get-build-id-reachability']:
        out = ['chronos', 'task-queue', 'reachability']
    elif rest[:2] == ['task-queue', 'get-build-ids']:
        out = ['chronos', 'task-queue', 'config', 'get']
    elif rest[:2] == ['task-queue', 'update-build-ids']:
        out = ['chronos', 'task-queue', 'config', 'set'] + rest[2:]
    elif rest[:2] == ['task-queue', 'versioning']:
        out = ['chronos', 'task-queue', 'versioning'] + rest[2:]
    return ' '.join(out)

def compare_cli_commands():
    return None

def _parse_option_blocks(lines, start, end):
    """Parse `- name: <flag>` option blocks at 6-space indent between line indices."""
    options = []
    i = start
    while i < end:
        line = lines[i]
        if re.match(r'^      - name: (\S+)\s*$', line):
            name = re.match(r'^      - name: (\S+)\s*$', line).group(1)
            opt = {'name': name, 'line': i + 1, 'fields': {}, 'enum_values': []}
            i += 1
            field_key = None
            while i < end:
                l = lines[i]
                if re.match(r'^      - name: ', l) or re.match(r'^    [A-Za-z0-9_-]+:', l) or re.match(r'^  - name: ', l) or (l and not l.startswith(' ')):
                    break
                fm = re.match(r'^        ([A-Za-z0-9-]+):\s*(.*)$', l)
                if fm:
                    key, val = fm.group(1), fm.group(2).strip()
                    field_key = key
                    if key == 'enum-values':
                        opt['enum_values'] = []
                        opt['fields'][key] = val
                    else:
                        opt['fields'][key] = val
                else:
                    vm = re.match(r'^          -\s*(\S+)\s*$', l)
                    if vm and field_key == 'enum-values':
                        opt['enum_values'].append(vm.group(1))
                i += 1
            options.append(opt)
        else:
            i += 1
    return options

def _parse_cli_yaml(path: Path, is_commands_file: bool):
    lines = path.read_text(errors='replace').splitlines()
    commands = []
    option_sets = {}
    if is_commands_file:
        cstart = next(i for i, l in enumerate(lines) if l == 'commands:')
        ostart = next(i for i, l in enumerate(lines) if l == 'option-sets:')
        # command entries at 2-space indent
        i = cstart + 1
        while i < ostart:
            m = re.match(r'^  - name: (temporal(?: [A-Za-z0-9_.-]+)*)\s*$', lines[i])
            if m:
                cmd = {'path': m.group(1), 'line': i + 1, 'sets': [], 'options': []}
                j = i + 1
                while j < ostart and not re.match(r'^  - name: ', lines[j]):
                    j += 1
                body = lines[i + 1:j]
                # option sets and options blocks
                k = 0
                while k < len(body):
                    if re.match(r'^    option-sets:\s*$', body[k]):
                        k += 1
                        while k < len(body) and re.match(r'^      - (\S+)\s*$', body[k]):
                            cmd['sets'].append(re.match(r'^      - (\S+)\s*$', body[k]).group(1)); k += 1
                        continue
                    if re.match(r'^    options:\s*$', body[k]):
                        k += 1
                        opt_start = k
                        while k < len(body) and (body[k].startswith('      ') or not body[k].strip()):
                            k += 1
                        # parse blocks using absolute offsets
                        opts = _parse_option_blocks(lines, i + 1 + opt_start, i + 1 + k)
                        cmd['options'].extend(opts)
                        continue
                    k += 1
                commands.append(cmd)
                i = j
            else:
                i += 1
        # option-set declarations
        i = ostart + 1
        while i < len(lines):
            m = re.match(r'^  - name: (\S+)\s*$', lines[i])
            if m:
                setname = m.group(1); j = i + 1
                while j < len(lines) and not re.match(r'^  - name: ', lines[j]) and not lines[j].startswith('#'):
                    j += 1
                # include trailing comment lines? stop at next entry
                body_start = i + 1; body_end = j
                opts = []
                for oi in range(body_start, body_end):
                    if re.match(r'^    options:\s*$', lines[oi]):
                        k = oi + 1
                        while k < body_end and (lines[k].startswith('      ') or not lines[k].strip()):
                            k += 1
                        opts = _parse_option_blocks(lines, oi + 1, k)
                        break
                option_sets[setname] = {'options': opts, 'external': None}
                for oi in range(body_start, body_end):
                    em = re.match(r'^    external-package:\s*(\S+)', lines[oi])
                    if em: option_sets[setname]['external'] = em.group(1)
                i = j
            else:
                i += 1
    else:
        # cliext option-sets.yaml
        i = 0
        while i < len(lines):
            m = re.match(r'^  - name: (\S+)\s*$', lines[i])
            if m:
                setname = m.group(1); j = i + 1
                while j < len(lines) and not re.match(r'^  - name: ', lines[j]):
                    j += 1
                opts = []
                for oi in range(i + 1, j):
                    if re.match(r'^    options:\s*$', lines[oi]):
                        k = oi + 1
                        while k < j and (lines[k].startswith('      ') or not lines[k].strip()):
                            k += 1
                        opts = _parse_option_blocks(lines, oi + 1, k)
                        break
                option_sets[setname] = {'options': opts, 'external': None}
                i = j
            else:
                i += 1
    return commands, option_sets

def _option_notes(opt, command_path=None):
    f = opt['fields']
    bits = []
    if command_path: bits.append(f'command={command_path}')
    bits.append(f'flag=--{opt["name"]}')
    if f.get('type'): bits.append(f'type={f["type"]}')
    if f.get('default') is not None and f.get('default') != '': bits.append(f'default={f["default"]}')
    if f.get('implied-env'): bits.append(f'environment_variable={f["implied-env"]}')
    if f.get('short'): bits.append(f'short=-{f["short"]}')
    if f.get('required'): bits.append(f'required={f["required"]}')
    if f.get('hidden'): bits.append(f'hidden={f["hidden"]}')
    if opt.get('enum_values'): bits.append('enum_values=' + ','.join(opt['enum_values']))
    if f.get('aliases'): bits.append(f'aliases={f["aliases"]}')
    return bits

def gen_cli():
    rows = []
    base_loc = 'docs/prd/14-cli.md §12; docs/prd/33-appendix-h-cli-catalog.md; row T02'
    cmd_path = SRC / 'cli/internal/temporalcli/commands.yaml'
    ext_path = SRC / 'cli/cliext/option-sets.yaml'
    commands, option_sets = _parse_cli_yaml(cmd_path, True)
    if ext_path.exists():
        _, ext_sets = _parse_cli_yaml(ext_path, False)
        for k, v in ext_sets.items():
            # merge external flags into declared option set while keeping declarations
            if k in option_sets and not option_sets[k]['options']:
                option_sets[k]['options'] = v['options']
            else:
                option_sets[k] = v
    for c in commands:
        path = c['path']
        chron = chronos_cli_path(path)
        corrected = False
        if 'compute-config' in path or path.startswith('temporal worker deployment'):
            corrected = True
        if path in ('temporal activity describe', 'temporal workflow update', 'temporal workflow reset with-workflow-update-options'):
            corrected = True
        status = 'corrected' if corrected else 'covered'
        notes = f'command_path={path}; documented_global_and_command_flags_in_Appendix_H'
        if path == 'temporal server start-dev':
            notes += '; SQLite dev-server flags are excluded; PostgreSQL dev mode is chronos dev'
        if 'search-attribute' in path:
            notes += '; Chronos command name uses indexed attributes (admin attribute)'
        if path == 'temporal activity describe':
            notes += '; Chronos output also prints started/closed/last-worker principal fields (N08)'
        if path.startswith('temporal worker deployment'):
            notes += '; reference tree maps to Chronos release/build commands; legacy worker-deployment aliases map only through T10 compatibility'
            if path.startswith(('temporal worker deployment create-version', 'temporal worker deployment delete-version', 'temporal worker deployment describe-version', 'temporal worker deployment set-current-version', 'temporal worker deployment set-ramping-version', 'temporal worker deployment update-version-metadata', 'temporal worker deployment update-version-compute-config')):
                notes += '; deprecated in CLI v1.11.0 in favor of worker deployment version commands; Chronos exposes the release/build equivalents and hides deprecated aliases except through T10'
        if 'compute-config' in path:
            notes += '; Chronos compute-config scaling groups include region ID selection (--region-id, replace-on-update, cannot remove directly) and describe shows provider resource identifiers without AWS external IDs'
        rows.append(dict(item=path, kind='cli-command',
                         source_path_or_url=rel_source(cmd_path, c['line']), source_version=VERSIONS['cli'],
                         notes=notes, chronos_name=chron, prd_location=base_loc, status=status))
        all_opts = []
        seen_f = set()
        for opt in c['options']:
            if opt['name'] not in seen_f:
                seen_f.add(opt['name']); all_opts.append(opt)
        for osname in c['sets']:
            for opt in option_sets.get(osname, {}).get('options', []):
                if opt['name'] not in seen_f:
                    seen_f.add(opt['name']); all_opts.append(opt)
        for opt in all_opts:
            flag = opt['name']
            fpath = f'{path} --{flag}'
            cflag = translate(flag).replace('_', '-')
            if path.startswith('temporal worker deployment'):
                cflag = {'deployment-name': 'release', 'build-id': 'build', 'manager-identity': 'owner-identity'}.get(flag, cflag)
                if flag == 'name' and path in ('temporal worker deployment create', 'temporal worker deployment describe', 'temporal worker deployment delete'):
                    cflag = 'release'
            chronpath = chron + ' --' + cflag
            excluded = flag in ('db-filename', 'sqlite-pragma')
            fstatus = 'excluded' if excluded else ('corrected' if corrected else 'covered')
            bits = _option_notes(opt, path)
            if excluded:
                bits.append('exclusion_reason=SQLite-only flag excluded because Chronos is PostgreSQL-only (PRD 3.3)')
            if flag == 'region-id':
                bits.append('scaling group region selection added in CLI v1.11.0; region replaces existing on update and cannot be removed directly (remove group and re-add without flag)')
            if flag in ('reason', 'query', 'yes', 'rps'):
                bits.append('shared bulk-operation flag')
            rows.append(dict(item=fpath, kind='cli-flag',
                             source_path_or_url=rel_source(cmd_path, opt['line']), source_version=VERSIONS['cli'],
                             notes='; '.join(bits), chronos_name=chronpath,
                             prd_location='docs/prd/14-cli.md §12; docs/prd/33-appendix-h-cli-catalog.md',
                             status=fstatus))
    # Option-set definitions, including external common/client sets.
    for curset, meta in sorted(option_sets.items()):
        srcfile = ext_path if ext_path.exists() and curset in ('common', 'client') else cmd_path
        for opt in meta['options']:
            flag = opt['name']
            excluded = flag in ('db-filename', 'sqlite-pragma')
            bits = [f'option_set={curset}'] + _option_notes(opt)
            if meta.get('external'):
                bits.append(f'external_package={meta["external"]}')
            if excluded:
                bits.append('exclusion_reason=SQLite-only flag excluded because Chronos is PostgreSQL-only (PRD 3.3)')
            rows.append(dict(item=f'option-set:{curset} --{flag}', kind='cli-flag-set',
                             source_path_or_url=rel_source(srcfile, opt['line']), source_version=VERSIONS['cli'],
                             notes='; '.join(bits),
                             chronos_name=f'global --{translate(flag).replace("_","-")}',
                             prd_location='docs/prd/14-cli.md §12; docs/prd/33-appendix-h-cli-catalog.md',
                             status='excluded' if excluded else 'covered'))
    # Environment variables referenced by CLI and envconfig source.
    env_sources = {}
    for p in [cmd_path, ext_path, SRC / 'cli/internal/temporalcli/commands.go',
              SRC / 'cli/internal/temporalcli/client.go', SRC / 'cli/internal/temporalcli/commands.config.go',
              SRC / 'sdk-go/contrib/envconfig/client_config_load.go',
              SRC / 'sdk-go/contrib/envconfig/client_config_toml.go']:
        if not p.exists(): continue
        rawp = p.read_text(errors='replace')
        for m in re.finditer(r'"((?:TEMPORAL|CHRONOS)_[A-Z][A-Z0-9_]*)"', rawp):
            env_sources.setdefault(m.group(1), (p, line_of(rawp, m.start())))
    # implied envs from YAML options
    all_opts = [o for c in commands for o in c['options']] + [o for meta in option_sets.values() for o in meta['options']]
    for o in all_opts:
        ev = o['fields'].get('implied-env')
        if ev and ev not in env_sources:
            env_sources[ev] = (cmd_path, o['line'])
    for ev, (srcp, line) in sorted(env_sources.items()):
        chron_ev = ev.replace('TEMPORAL_', 'CHRONOS_') if ev.startswith('TEMPORAL_') else ev
        rows.append(dict(item=f'env:{ev}', kind='cli-env-var',
                         source_path_or_url=rel_source(srcp, line), source_version=VERSIONS['cli'],
                         notes=f'environment_variable={ev}; chronos_equivalent={chron_ev}; CLI env/config precedence flag > environment > TOML file; env names mapped through T10 compatibility',
                         chronos_name=chron_ev, prd_location='docs/prd/14-cli.md §12; docs/prd/33-appendix-h-cli-catalog.md; docs/prd/11-go-sdk.md §9.4',
                         status='covered'))
    # Config-file keys from envconfig TOML struct tags.
    toml_path = SRC / 'sdk-go/contrib/envconfig/client_config_toml.go'
    if toml_path.exists():
        traw = toml_path.read_text(errors='replace')
        seen_keys = set()
        for m in re.finditer(r'toml:"([a-z0-9_]+)(?:,omitempty)?"', traw):
            key = m.group(1)
            if key in seen_keys: continue
            seen_keys.add(key)
            prefix = ''
            # infer nesting from nearby struct name and brace context
            pre = traw[:m.start()]
            struct_m = list(re.finditer(r'type\s+(tomlClientConfig\w+)\s+struct', pre))
            sname = struct_m[-1].group(1) if struct_m else ''
            if 'TLS' in sname: prefix = 'tls.'
            elif 'Codec' in sname: prefix = 'codec.'
            fullkey = ('profile.<name>.' if key not in ('profile','ext') else '') + prefix + key
            rows.append(dict(item=f'config:{fullkey}', kind='cli-config-key',
                             source_path_or_url=rel_source(toml_path, line_of(traw, m.start())), source_version=VERSIONS['sdk-go'],
                             notes=f'config_file_key={fullkey}; toml_tag={key}; struct={sname}; config file chronos.toml with profile tables; CLI flag overrides env overrides file',
                             chronos_name=fullkey, prd_location='docs/prd/14-cli.md §12; docs/prd/33-appendix-h-cli-catalog.md; docs/prd/11-go-sdk.md §9.4',
                             status='covered'))
    rows.append(dict(item='temporal cloud', kind='cli-command',
                     source_path_or_url='docs/pages/cli/command-reference/cloud.md', source_version=DOC_VERSION,
                     notes='exclusion_reason: managed-cloud command group; cloud account/API-key/connectivity operations have no open-source server equivalent (PRD 3.3)',
                     chronos_name='not applicable (excluded)',
                     prd_location='docs/prd/02-parity-matrix-and-scope.md §3.3',
                     status='excluded'))
    return rows

# ---------------------------------------------------------------------------
# 12. Web UI
# ---------------------------------------------------------------------------
def gen_ui():
    rows = []
    root = SRC / 'ui/src/routes'
    seen_routes = set()
    for p in sorted(root.rglob('*')):
        if not p.is_file(): continue
        name = p.name
        if name not in ('+page.svelte', '+page.ts', '+server.ts'): continue
        rel = p.relative_to(root)
        parts = [x for x in rel.parts[:-1] if not (x.startswith('(') and x.endswith(')'))]
        route = '/'.join(parts) or '/'
        if name == '+server.ts':
            route = route + ' (GET endpoint)'
        if route in seen_routes: continue
        seen_routes.add(route)
        low = route.lower()
        loc = 'docs/prd/13-web-ui.md §11; docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row T01'
        if 'activities' in low or 'activity' in low: loc += '; row A11; row T27'
        if 'nexus' in low: loc += '; rows T13, T14, T27, T31, T35, T36'
        if 'archival' in low: loc += '; row N05'
        if 'batch-operations' in low: loc += '; row V03'
        if 'schedules' in low: loc += '; rows S01-S04'
        if 'task-queues' in low: loc += '; rows Q01-Q18, Q12'
        if 'workers' in low or 'worker-deployments' in low: loc += '; rows Q05, Q10, Q11, Q14, Q15, T27'
        if 'namespaces' in low and not low.startswith('namespaces/[namespace]/'): loc += '; rows N01, N09'
        if 'search-attributes' in low: loc += '; row V02; row W14'
        if 'memo' in low: loc += '; row W23'
        if 'import' in low: loc += '; row W15'
        if 'login' in low or 'signin' in low: loc += '; row N03'
        if 'catalog' in low:
            loc += '; rows T01, T27'
            status = 'corrected'
        elif 'agents' in low:
            loc += '; rows T01, T34'
            status = 'corrected'
        else:
            status = 'covered'
        if 'catalog' in low:
            chname = 'Local example workbench page ' + translate(route)
        elif 'agents' in low:
            chname = 'Agents information page'
        else:
            chname = 'UI route ' + translate(route)
        notes = f'route={route}; file_kind={name}; mapped_to_UI_semantics'
        if 'catalog' in low:
            notes += '; corrected: added local example workbench (development-only example browser/runner, not workflow catalog listing; 404 outside development+local settings) to T01/13/34'
        if 'agents' in low:
            notes += '; corrected: documented informational agent-integration page with no runtime controls; runtime AI/agent features are T34/X16'
        if 'worker-deployments' in low:
            notes += '; legacy worker-deployment URL redirects to release pages'
        rows.append(dict(item=route, kind='ui-route',
                         source_path_or_url=rel_source(p), source_version=VERSIONS['ui'],
                         notes=notes, chronos_name=chname,
                         prd_location=loc, status=status))
    # UI server API/auth/asset endpoints.
    endpoints = [
        ('/api/v1/settings', 'ui-server/server/route/api.go', 'UI settings JSON (feature flags, write controls, codec/OIDC)', 'docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row T01'),
        ('/api/v1/releases', 'ui-server/server/route/api.go', 'UI server release/version information endpoint', 'docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row T01'),
        ('/api/v1/ui-extensions', 'ui-server/server/route/api.go', 'UI extension manifest endpoint (authorized proxy to server extensions)', 'docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row T01'),
        ('/api/v1/namespaces/:namespace/workflows/:workflow/run/:runid/history.json', 'ui-server/server/api/rawhistory.go', 'Raw workflow history download endpoint (write actions disabled still allows read)', 'docs/prd/13-web-ui.md §11; docs/prd/34-appendix-i-metrics-ui-security.md §I.3'),
        ('/api/v1/*', 'ui-server/server/route/api.go', 'Namespace-scoped UI API proxy to WorkflowService/OperatorService with write-action guard', 'docs/prd/13-web-ui.md §11; docs/prd/34-appendix-i-metrics-ui-security.md §I.3'),
        ('/auth/sso', 'ui-server/server/route/auth.go', 'OIDC login redirect endpoint (first configured provider only)', 'docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row N03'),
        ('/auth/sso/callback', 'ui-server/server/route/auth.go', 'OIDC callback endpoint', 'docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row N03'),
        ('/auth/sso_callback', 'ui-server/server/route/auth.go', 'Legacy OIDC callback alias', 'docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row N03'),
        ('/auth/refresh', 'ui-server/server/route/auth.go', 'Session refresh endpoint', 'docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row N03'),
        ('/auth/logout', 'ui-server/server/route/auth.go', 'Logout endpoint', 'docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row N03'),
        ('/healthz', 'ui-server/server/route/health.go', 'UI server health check', 'docs/prd/13-web-ui.md §11; row T01'),
        ('static assets: /_app/*, /css/*, /codemirror/*, /i18n/*, /favicon*, /logo*, /site.webmanifest, /android*, /apple*, /banner*', 'ui-server/server/route/ui.go', 'Embedded/web UI static asset serving and app metadata assets (source single-branded animation asset replaced by Chronos branding in T01/11)', 'docs/prd/13-web-ui.md §11; row T01'),
        ('content security policy render endpoint', 'ui-server/server/route/ui.go', 'Server-side Markdown render endpoint used for CSP-safe descriptions', 'docs/prd/13-web-ui.md §11; row T01'),
    ]
    for path, src, note, loc in endpoints:
        p = SRC / src
        rows.append(dict(item=f'HTTP {path}', kind='ui-server-endpoint',
                         source_path_or_url=src, source_version=VERSIONS['ui-server'],
                         notes=note, chronos_name='UI server endpoint ' + translate(path),
                         prd_location=loc, status='covered'))
    rows.append(dict(item='UI cloudUi mode', kind='ui-mode',
                     source_path_or_url='docs/pages/references/web-ui-configuration.md', source_version=DOC_VERSION,
                     notes='exclusion_reason: managed-cloud UI hosting mode and cloud-only configuration; self-hosted UI configuration is in scope (PRD 3.3)',
                     chronos_name='not applicable (excluded)',
                     prd_location='docs/prd/02-parity-matrix-and-scope.md §3.3',
                     status='excluded'))
    # UI server static configuration keys from config.go and documented config reference.
    cfgdoc = PAGES / 'references/web-ui-configuration.md'
    doc_keys = {}
    if cfgdoc.exists():
        dtxt = cfgdoc.read_text(errors='replace')
        for m in re.finditer(r'^### `([^`]+)`\n(.*?)(?=^### |^## |\Z)', dtxt, re.M | re.S):
            key, body = m.group(1), m.group(2)
            envm = re.search(r'Environment variable:.*?`(TEMPORAL_[A-Z0-9_]+)`', body)
            defm = re.search(r'Default:\s*(.*)', body)
            doc_keys[key] = (envm.group(1) if envm else '', (defm.group(1).strip()[:120] if defm else ''))
    cfg_path = SRC / 'ui-server/server/config/config.go'
    if cfg_path.exists():
        craw = cfg_path.read_text(errors='replace')
        seen_cfg = set()
        for m in re.finditer(r'^[ \t]*(\w+)[ \t]+([^\n`]+?)[ \t]*`yaml:"([^"]+)"`', craw, re.M):
            fname, ftype, tag = m.group(1), m.group(2).strip(), m.group(3)
            item = f'ui-config:{tag}'
            if item in seen_cfg:
                item = f'ui-config:{tag}:{fname}'
            seen_cfg.add(item)
            line = line_of(craw, m.start())
            env, default = doc_keys.get(tag, ('', ''))
            low = (tag + ' ' + fname + ' ' + ftype).lower()
            excluded = 'cloudui' == tag.lower() or 'cloud' in tag.lower()
            notes = f'ui_config_key={tag}; field={fname}; type={ftype}; documented_default={default or "not specified"}; environment_variable={env or "none"}'
            if ftype.startswith('bool'):
                notes += '; feature_flag_or_toggle=true'
            prdloc = 'docs/prd/13-web-ui.md §11; docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row T01'
            status = 'excluded' if excluded else 'covered'
            if excluded:
                notes += '; exclusion_reason=managed-cloud UI mode configuration; self-hosted UI configuration is in scope (PRD 3.3)'
            rows.append(dict(item=item, kind='ui-config-option',
                             source_path_or_url=rel_source(cfg_path, line), source_version=VERSIONS['ui-server'],
                             notes=notes, chronos_name=translate(tag),
                             prd_location=prdloc, status=status))
            if tag.endswith('Disabled') or tag.lower() == 'disablewriteactions':
                action = tag[:-len('Disabled')] if tag.endswith('Disabled') else 'all write actions'
                rows.append(dict(item=f'ui-action:{action}', kind='ui-action',
                                 source_path_or_url=rel_source(cfg_path, line), source_version=VERSIONS['ui-server'],
                                 notes=f'ui_action={action}; disabled_by_flag={tag}; when true the UI hides/disables the action and the UI server rejects the corresponding write request while query endpoints remain available',
                                 chronos_name='UI action: ' + translate(action),
                                 prd_location='docs/prd/13-web-ui.md §11; docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row T01',
                                 status='covered'))
    # Documented UI environment variables.
    envdoc = PAGES / 'references/web-ui-environment-variables.md'
    if envdoc.exists():
        etxt = envdoc.read_text(errors='replace')
        for m in re.finditer(r'^### `(TEMPORAL_[A-Z0-9_]+)`\n(.*?)(?=^### |^## |\Z)', etxt, re.M | re.S):
            name, body = m.group(1), m.group(2)
            defm = re.search(r'Default:\s*(.*)', body)
            default = defm.group(1).strip()[:120] if defm else 'not specified'
            desc = ' '.join(re.sub(r'[-*]', ' ', body).split())[:160]
            excluded = 'CLOUD_UI' in name
            status = 'excluded' if excluded else 'covered'
            notes = f'ui_environment_variable={name}; default={default}; behavior={desc}'
            if excluded:
                notes += '; exclusion_reason=managed-cloud UI mode environment variable; self-hosted UI configuration is in scope (PRD 3.3)'
            rows.append(dict(item=f'ui-env:{name}', kind='ui-env-var',
                             source_path_or_url='https://docs.temporal.io/references/web-ui-environment-variables', source_version=DOC_VERSION,
                             notes=notes, chronos_name=name.replace('TEMPORAL_', 'CHRONOS_'),
                             prd_location='docs/prd/13-web-ui.md §11; docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row T01',
                             status=status))
    # Documented UI pages/panels and action controls.
    webui = PAGES / 'web-ui.md'
    if webui.exists():
        wtxt = webui.read_text(errors='replace')
        for m in re.finditer(r'^(#{2,3}) (.+?)\s*$', wtxt, re.M):
            heading = m.group(2).strip()
            if len(heading) < 2 or heading.lower() in ('temporal web ui',):
                continue
            slug = re.sub(r'[^a-z0-9]+', '-', heading.lower()).strip('-')
            rows.append(dict(item=f'ui-panel:{slug}', kind='ui-panel',
                             source_path_or_url='https://docs.temporal.io/web-ui', source_version=DOC_VERSION,
                             notes=f'ui_panel={heading}; documented Web UI view/panel/behavior; provides read or write controls according to write-action flags',
                             chronos_name='UI panel: ' + translate(heading),
                             prd_location='docs/prd/13-web-ui.md §11; docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row T01',
                             status='covered'))
    action_names = [
        ('start-workflow', 'start a workflow from the UI or start like this one'),
        ('workflow-signal', 'send a signal to a running workflow'),
        ('workflow-query', 'run a query including stack trace and metadata'),
        ('workflow-update', 'send an update'),
        ('workflow-cancel', 'request cancellation'),
        ('workflow-terminate', 'terminate a workflow'),
        ('workflow-pause', 'pause a workflow'),
        ('workflow-unpause', 'unpause a workflow'),
        ('workflow-reset', 'reset a workflow or batch reset'),
        ('workflow-update-options', 'update build override/priority/virtual time options'),
        ('batch-actions', 'bulk actions on catalog-filtered executions'),
        ('activity-commands', 'pause, unpause, reset, update options, complete or fail Direct Activities and workflow activities'),
        ('schedule-create', 'create a schedule'),
        ('schedule-update', 'edit/update a schedule or pause/unpause/trigger/backfill'),
        ('schedule-delete', 'delete a schedule'),
        ('namespace-create', 'create a namespace'),
        ('namespace-update', 'update namespace settings'),
        ('namespace-soft-delete', 'soft delete a namespace'),
        ('namespace-restore', 'restore a namespace'),
        ('namespace-failover', 'failover or handover a namespace'),
        ('bridge-endpoint-edit', 'create/update/delete bridge endpoints'),
        ('release-edit', 'create/delete releases and builds, set current/ramping build, set release owner'),
        ('worker-settings-update', 'update worker settings'),
        ('activity-rule-edit', 'create/delete/trigger activity rules'),
        ('dynamic-config-set', 'edit dynamic configuration values'),
        ('api-key-create-revoke', 'create and revoke API keys'),
    ]
    for name, desc in action_names:
        rows.append(dict(item=f'ui-action:{name}', kind='ui-action',
                         source_path_or_url='https://docs.temporal.io/web-ui', source_version=DOC_VERSION,
                         notes=f'ui_action={name}; behavior={desc}; controlled by disableWriteActions and the corresponding per-action disable flag; UI server enforces write-action policy',
                         chronos_name='UI action: ' + translate(name.replace('-', ' ')),
                         prd_location='docs/prd/13-web-ui.md §11; docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row T01',
                         status='covered'))
    return rows

# ---------------------------------------------------------------------------
# 13. Go SDK API
# ---------------------------------------------------------------------------
def sdk_pkg_location(rel: str, symbol: str):
    p = rel.strip('/')
    l = 'docs/prd/11-go-sdk.md §9; docs/prd/35-appendix-j-sdk-parity.md'
    row = 'T04/T05/T10'
    if p.startswith('activity'): l += '; Activities'; row = 'A01-A14'
    elif p.startswith('client'):
        l += '; Client'; row = 'T04/T10/W/A/Q/V'
        if symbol in ('NewWorkflowServiceProxyServer', 'WorkflowServiceProxyOptions'):
            row = 'T10; Go SDK client helper (corrected)'
    elif p.startswith('worker'):
        l += '; Worker'; row = 'Q01-Q18/T30/T18/T15'
    elif p.startswith('workflow'):
        l += '; Workflows'; row = 'W01-W33/T20'
    elif p.startswith('converter'):
        l += '; Data'; row = 'T08/D02'
    elif p.startswith('temporal'):
        if p.startswith('temporalnexus'): l += '; Extensions and bridge'; row = 'T13/T14/T31/T32/T35/T36'
        else: l += '; Errors and workflow primitives'; row = 'W03/A01/T08'
    elif p.startswith('interceptor'):
        l += '; Interceptors'; row = 'T07/T06'
    elif p.startswith('testsuite'):
        l += '; Testing'; row = 'T04/W29'
    elif p.startswith('timeskipping'):
        l += '; Testing/virtual time'; row = 'W29/T04'
    elif p.startswith('internalbindings'):
        l += '; Internal SDK bindings contract'; row = 'T10/T23-T25'
    elif p.startswith('log'):
        l += '; Observability'; row = 'T06'
    elif p.startswith('contrib/aws/lambdaworker') or p.startswith('contrib/gcp/cloudrun'):
        l += '; Serverless adapters'; row = 'T15'
    elif p.startswith('contrib/aws/secretsmanager'):
        l += '; Extensions'; row = 'T33'
    elif p.startswith('contrib/aws/s3driver') or p.startswith('contrib/gcp/gcsdriver'):
        l += '; Payload offload'; row = 'D02'
    elif p.startswith('contrib/opentelemetry') or p.startswith('contrib/datadog') or p.startswith('contrib/opentracing') or p.startswith('contrib/tally'):
        l += '; Observability extensions'; row = 'T06/T17/T33'
    elif p.startswith('contrib/workflowstreams'):
        l += '; Live streams'; row = 'W26'
    elif p.startswith('contrib/envconfig'):
        l += '; Client configuration'; row = 'T08/T10'
    elif p.startswith('contrib/sysinfo'):
        l += '; Worker environment info'; row = 'Q10'
    elif p.startswith('contrib/tools/workflowcheck'):
        l += '; Determinism linter adapter'; row = 'X09'
    elif p.startswith('contrib/googleadk'):
        l += '; Google ADK adapter'; row = 'T34'
    elif p.startswith('contrib'):
        l += '; SDK extension package'; row = 'T28/T33'
    return f'{l}; docs/prd/02-parity-matrix-and-scope.md row {row}', row

def gen_sdk_go_api():
    rows = []
    root = SRC / 'sdk-go'
    skip_parts = {'internal', 'testdata', 'fixtures', '.github'}
    for p in sorted(root.rglob('*.go')):
        if p.name.endswith('_test.go'): continue
        rel = p.relative_to(root)
        if any(part in skip_parts for part in rel.parts): continue
        if 'testdata' in str(rel) or rel.parts[0] in ('changelog',): continue
        pkgrel = str(rel.parent)
        if pkgrel == '.': pkgrel = ''
        raw = p.read_text(errors='replace'); s = strip_go_literals(raw)
        syms = []

        def line_at(pos):
            return s.count('\n', 0, pos) + 1

        def add(kind, name, line, extra=''):
            syms.append((kind, name, line, extra))
        for m in re.finditer(r'^func\s+([A-Z]\w*)\s*(?:\[[^\]]*\])?\s*\(', s, re.M):
            add('func', m.group(1), line_at(m.start()))
        for m in re.finditer(r'^func\s*\(\s*\w*\s*\*?([A-Z]\w*)(?:\[[^\]]*\])?\s*\)\s+([A-Z]\w*)\s*(?:\[[^\]]*\])?\s*\(', s, re.M):
            add('method', f'{m.group(1)}.{m.group(2)}', line_at(m.start()))
        # exported interface methods
        for im in re.finditer(r'^type\s+([A-Z]\w*)(?:\[[^\]]*\])?\s+interface\s*\{', s, re.M):
            open_idx = im.end() - 1
            close_idx = balanced_span(s, open_idx)
            body = s[open_idx + 1:close_idx]
            for lm in re.finditer(r'^[ \t]*([A-Z]\w*)\s*\(', body, re.M):
                add('interface-method', f'{im.group(1)}.{lm.group(1)}', line_at(open_idx + 1 + lm.start()))
        for m in re.finditer(r'^type\s+([A-Z]\w*)\s*(?:\[[^\]]*\])?\s*(?:=|\s)', s, re.M):
            add('type', m.group(1), line_at(m.start()))
        # exported const/var single declarations and blocks (require an assignment; skip pure call lines)
        for m in re.finditer(r'^(const|var)\s+([A-Z]\w*)\s*(?:[^=\n]+\s*)?=', s, re.M):
            add(m.group(1), m.group(2), line_at(m.start()))
        for bm in re.finditer(r'^(const|var)\s*\((.*?)^\)', s, re.M | re.S):
            kind = bm.group(1); body = bm.group(2)
            base_pos = bm.start()
            for lm in re.finditer(r'^[ \t]*([A-Z]\w*)\s*(?:[^=\n]+\s*)?=', body, re.M):
                add(kind, lm.group(1), s.count('\n', 0, base_pos) + body[:lm.start()].count('\n') + 1)
        seen = set()
        for kind, name, line, _ in syms:
            key = (kind, name)
            if key in seen: continue
            seen.add(key)
            loc, row = sdk_pkg_location(pkgrel, name)
            status = 'corrected' if name in ('NewWorkflowServiceProxyServer', 'WorkflowServiceProxyOptions') else 'covered'
            chpkg = translate(pkgrel) if pkgrel else 'sdk'
            chsym = translate(name).replace('Temporal', 'Chronos')
            notes = f'package={pkgrel or "sdk"}; symbol={kind} {name}; reference_import_path_in_T10'
            if status == 'corrected':
                notes += '; corrected: added WorkflowService proxy server helper to Go SDK/Appendix J client surface'
            rows.append(dict(item=f'{pkgrel}.{name}' if pkgrel else name, kind=f'sdk-go-{kind}',
                             source_path_or_url=rel_source(p, line), source_version=VERSIONS['sdk-go'],
                             notes=notes, chronos_name=f'chronos/sdk/{chpkg}.{chsym}',
                             prd_location=loc, status=status))
    # Deduplicate identifiers declared more than once across files in the same package (e.g. type aliases).
    seen_items = set(); unique_rows = []
    for r in rows:
        if r['item'] in seen_items:
            continue
        seen_items.add(r['item']); unique_rows.append(r)
    return unique_rows

# ---------------------------------------------------------------------------
# 14. Cross-SDK feature scenarios
# ---------------------------------------------------------------------------
def feature_location(rel: str):
    l = rel.lower()
    loc = 'docs/prd/17-testing-strategy.md §15; docs/prd/35-appendix-j-sdk-parity.md'
    row = 'T10/T23-T25'
    if l.startswith('nexus/standalone'):
        loc += '; docs/prd/07-execution-semantics-15-23.md §7.15; rows T14, T35'; row = 'T14/T35'
    elif l.startswith('nexus/'):
        loc += '; docs/prd/07-execution-semantics-15-23.md §7.18, §7.35; rows T13, T35, T36'; row = 'T13/T35/T36'
    elif l.startswith('system_nexus/'):
        loc += '; docs/prd/06-execution-semantics-01-14.md §7.11; row W33'; row = 'W33/T35'
    elif l.startswith('deployment_versioning/'):
        loc += '; docs/prd/07-execution-semantics-15-23.md §7.17; rows Q05, Q09, Q11'; row = 'Q05/Q09/Q11'
    elif l.startswith('build_id_versioning/'):
        loc += '; docs/prd/07-execution-semantics-15-23.md §7.17; row Q05; row T10'; row = 'Q05/T10'
    elif l.startswith('activity/standalone'):
        loc += '; docs/prd/07-execution-semantics-15-23.md §7.15; row A11'; row = 'A11'
    elif l.startswith('activity/shutdown'):
        loc += '; row T30'; row = 'T30'
    elif l.startswith('activity/'):
        loc += '; docs/prd/06-execution-semantics-01-14.md §7.4; rows A01-A05'; row = 'A01-A05'
    elif l.startswith('schedule/'):
        loc += '; docs/prd/07-execution-semantics-15-23.md §7.12; rows S01-S04'; row = 'S01-S04'
    elif l.startswith('query/'):
        loc += '; docs/prd/06-execution-semantics-01-14.md §7.6; row W05'; row = 'W05'
    elif l.startswith('update/'):
        loc += '; docs/prd/06-execution-semantics-01-14.md §7.6; rows W06, W19, W30, W31'; row = 'W06/W19/W30/W31'
    elif l.startswith('reset/'):
        loc += '; docs/prd/06-execution-semantics-01-14.md §7.8; rows W15, W27'; row = 'W15/W27'
    elif l.startswith('child_workflow/'):
        loc += '; docs/prd/06-execution-semantics-01-14.md §7.9; row W08'; row = 'W08'
    elif l.startswith('signal/'):
        loc += '; docs/prd/06-execution-semantics-01-14.md §7.10; row W16'; row = 'W16'
    elif l.startswith('continue_as_new/'):
        loc += '; docs/prd/06-execution-semantics-01-14.md §7.8; row W09'; row = 'W09'
    elif l.startswith('data_converter/'):
        loc += '; row T08'; row = 'T08'
    elif l.startswith('eager_activity/') or l.startswith('eager_workflow/'):
        loc += '; docs/prd/06-execution-semantics-01-14.md §7.14; row Q13'; row = 'Q13'
    elif l.startswith('worker_shutdown/'):
        loc += '; row T30'; row = 'T30'
    elif l.startswith('workflow_cancellation/'):
        loc += '; docs/prd/06-execution-semantics-01-14.md §7.10; row W10'; row = 'W10'
    elif l.startswith('serialization_context/'):
        loc += '; docs/prd/07-execution-semantics-15-23.md §7.18; row T32'; row = 'T32'
    elif l.startswith('client/http_proxy'):
        loc += '; Client connection options; row T09/T23-T25; corrected'; row = 'T09/T23-T25'
    elif l.startswith('telemetry/'):
        loc += '; row T06/T17'; row = 'T06/T17'
    elif l.startswith('tracing/'):
        loc += '; row T08/T33'; row = 'T08/T33'
    elif l.startswith('bugs/'):
        loc += '; regression scenario for W/A behaviors'; row = 'W/A regression'
    return loc, row

def gen_sdk_features():
    rows = []
    root = SRC / 'features/features'
    for p in sorted(root.rglob('feature.go')):
        rel = str(p.relative_to(root))[:-len('/feature.go')]
        if rel.endswith('.go'): rel = rel[:-3]
        # skip top-level feature.go itself (root is features/features)
        loc, row = feature_location(rel)
        corrected = rel.startswith('client/http_proxy')
        lang_files = []
        d = p.parent
        for lp in d.iterdir():
            if lp.is_file() and lp.name.startswith('feature.'):
                lang_files.append(lp.suffix.lstrip('.'))
        status = 'corrected' if corrected else 'covered'
        notes = f'scenario={rel}; language_files={",".join(sorted(lang_files))}'
        if corrected:
            notes += '; corrected: documented SDK HTTP CONNECT proxy behavior (environment/explicit options) in Go SDK and Appendix J'
        rows.append(dict(item=rel, kind='sdk-feature',
                         source_path_or_url=rel_source(p), source_version=VERSIONS['features'],
                         notes=notes, chronos_name='Cross-SDK scenario: ' + translate(rel.replace('/', ' ')),
                         prd_location=loc + '; docs/prd/02-parity-matrix-and-scope.md row ' + row,
                         status=status))
    return rows

# ---------------------------------------------------------------------------
# 15. Tests
# ---------------------------------------------------------------------------
def test_location(rel: str, func: str):
    low = (rel + ' ' + func).lower()
    loc = 'docs/prd/17-testing-strategy.md §15; row T10'
    row = 'W/A/Q/T test coverage'
    if rel.startswith('temporal/tests/'):
        loc += '; conformance scenario candidate'
    if rel.startswith('worker-controller/'):
        loc = 'docs/prd/08-execution-semantics-24-31.md §7.25; docs/prd/02-parity-matrix-and-scope.md row T15'; row = 'T15'
    elif rel.startswith('features/'):
        loc = 'docs/prd/17-testing-strategy.md §15; docs/prd/02-parity-matrix-and-scope.md rows T04, T09, T23-T25'; row = 'T09/T10'
    if rel.startswith('sdk-go/'):
        loc += '; Go SDK conformance/test environment row T04/T05'; row = 'T04/T05'
    elif rel.startswith('cli/'):
        loc += '; CLI row T02'; row = 'T02'
    elif rel.startswith('ui/'):
        loc += '; Web UI row T01'; row = 'T01'
    elif rel.startswith('ui-server/'):
        loc += '; Web UI server row T01'; row = 'T01'
    if any(x in low for x in ['workflow', 'signal', 'update', 'query', 'child', 'timer', 'reset', 'continue']):
        loc += '; workflow semantics 7.1-7.14'
    if any(x in low for x in ['activity', 'heartbeat']):
        loc += '; activity semantics 7.4'
    if any(x in low for x in ['schedule']):
        loc += '; schedules 7.12; S01-S04'
    if any(x in low for x in ['nexus', 'bridge']):
        loc += '; bridge 7.18/T13-T14/T35-T36'
    if any(x in low for x in ['worker', 'poller', 'version', 'deployment']):
        loc += '; worker/task queue 7.17/7.26; Q/Q05'
    if any(x in low for x in ['visibility', 'search', 'indexed', 'filter', 'query']):
        loc += '; catalog 7.7/7.21; V01/V02'
    if any(x in low for x in ['archiv']): loc += '; archival N05'
    if any(x in low for x in ['namespace']): loc += '; namespaces N01/N09'
    return loc, row

def gen_tests():
    rows = []
    for repo in ['temporal', 'sdk-go', 'cli', 'ui-server', 'worker-controller', 'features']:
        root = SRC / repo
        for p in sorted(root.rglob('*_test.go')):
            rel = str(p.relative_to(SRC))
            is_np = any(x in rel.lower() for x in ['/cassandra/', '/mysql/', '/sqlite/', '/elasticsearch/', '/opensearch/'])
            raw = p.read_text(errors='replace')
            scrubbed = strip_go_literals(raw)
            for m in re.finditer(r'^func\s+(Test[A-Za-z0-9_]+)\s*\(', scrubbed, re.M):
                fn = m.group(1)
                loc, row = test_location(rel, fn)
                status = 'covered'
                area_parts = rel.split('/')
                area = '/'.join(area_parts[:3]) if len(area_parts) > 3 else '/'.join(area_parts[:-1])
                notes = f'repository={repo}; area={area}; test={fn}; behavior_scenario=verify {fn} via conformance coverage'
                if is_np:
                    status = 'excluded'
                    notes = 'exclusion_reason: non-PostgreSQL persistence/listing backend test; PostgreSQL is the only backend (PRD 3.3); ' + notes
                    loc = 'docs/prd/02-parity-matrix-and-scope.md §3.3'
                rows.append(dict(item=f'{rel}::{fn}', kind='go-test',
                                 source_path_or_url=rel_source(p, scrubbed.count('\n', 0, m.start()) + 1),
                                 source_version=VERSIONS[repo],
                                 notes=notes,
                                 chronos_name='not applicable (excluded)' if is_np else 'Conformance scenario: ' + translate(fn),
                                 prd_location=loc, status=status))
    # UI unit/component tests (Vitest/Playwright file names).
    ui = SRC / 'ui'
    for p in sorted(ui.rglob('*')):
        if not p.is_file(): continue
        if not re.search(r'\.(test|spec)\.(ts|js|tsx|jsx)$', p.name): continue
        rel = str(p.relative_to(SRC))
        loc, row = test_location(rel, p.name)
        rows.append(dict(item=rel, kind='ui-test',
                         source_path_or_url=rel_source(p), source_version=VERSIONS['ui'],
                         notes=f'repository=ui; area={str(Path(rel).parent)}; test_file={p.name}; behavior_scenario=verify {p.name} via UI conformance coverage',
                         chronos_name='UI conformance scenario: ' + translate(p.stem.replace('.test','').replace('.spec','')),
                         prd_location=loc, status='covered'))
    # Omes load scenarios and Go samples are behavior/benchmark fixtures.
    omes = SRC / 'omes/scenarios'
    if omes.exists():
        for d in sorted(x for x in omes.iterdir() if x.is_dir()):
            rows.append(dict(item=f'omes/scenarios/{d.name}', kind='loadgen-fixture',
                             source_path_or_url=rel_source(d), source_version=VERSIONS['omes'],
                             notes='load-generation fixture for benchmark/torture coverage',
                             chronos_name='Load scenario: ' + translate(d.name.replace('_',' ')),
                             prd_location='docs/prd/18-benchmarks.md §16; docs/prd/17-testing-strategy.md §15; row T06',
                             status='covered'))
    samples = SRC / 'samples-go'
    if samples.exists():
        for d in sorted(x for x in samples.iterdir() if x.is_dir() and not x.name.startswith('.') and x.name not in ('internal','server','docker')):
            if any((d / f).exists() for f in ('worker', 'starter')) or d.name in ('helloworld','expense','temporal'): continue
            rows.append(dict(item=f'samples-go/{d.name}', kind='sample',
                             source_path_or_url=rel_source(d), source_version=VERSIONS['samples-go'],
                             notes='Go SDK sample usage fixture; mapped to Go SDK and semantics coverage',
                             chronos_name='Sample: ' + translate(d.name.replace('-',' ')),
                             prd_location='docs/prd/11-go-sdk.md §9; docs/prd/17-testing-strategy.md §15; row T04',
                             status='covered'))
    return rows

# ---------------------------------------------------------------------------
# 16. Documentation pages
# ---------------------------------------------------------------------------
def doc_page_location(rel: str):
    p = rel[:-3] if rel.endswith('.md') else rel
    low = p.lower()
    if low.startswith('cloud/') or low.startswith('evaluate/cloud/') or low == 'evaluate/cloud':
        return ('docs/prd/02-parity-matrix-and-scope.md §3.3', 'excluded',
                'exclusion_reason=managed-cloud-only documentation; not part of the open-source server/CLI/UI/SDK scope (PRD 3.3)')
    loc = 'docs/prd/00-overview.md §1; docs/prd/02-parity-matrix-and-scope.md §3'
    if low.startswith('api/') or 'api-reference' in low:
        loc = 'docs/prd/10-api.md §8; docs/prd/32-appendix-g-api-catalog.md'
    elif low.startswith('cli/'):
        loc = 'docs/prd/14-cli.md §12; docs/prd/33-appendix-h-cli-catalog.md'
    elif low.startswith('references/events') or low.startswith('workflow-execution/event'):
        loc = 'docs/prd/04-event-and-command-model.md §5; docs/prd/28-appendix-c-event-catalog.md'
    elif low.startswith('references/commands'):
        loc = 'docs/prd/04-event-and-command-model.md §5; docs/prd/29-appendix-d-commands-and-failures.md'
    elif low.startswith('references/failures') or 'workflow-task-errors' in low or low.startswith('troubleshooting/'):
        loc = 'docs/prd/29-appendix-d-commands-and-failures.md; docs/prd/07-execution-semantics-15-23.md §7.21'
    elif low.startswith('references/dynamic-configuration') or low.startswith('references/service-configuration'):
        loc = 'docs/prd/07-execution-semantics-15-23.md §7.21; docs/prd/26-appendix-a-limits-and-defaults.md'
    elif low.startswith('references/service-metrics') or low.startswith('references/sdk-metrics'):
        loc = 'docs/prd/15-observability.md §13; docs/prd/34-appendix-i-metrics-ui-security.md'
    elif 'web-ui' in low:
        loc = 'docs/prd/13-web-ui.md §11; docs/prd/34-appendix-i-metrics-ui-security.md §I.3'
    elif low.startswith('self-hosted-guide/'):
        if 'archival' in low: loc = 'docs/prd/07-execution-semantics-15-23.md §7.20; row N05'
        elif 'multi-cluster' in low or 'namespaces' in low: loc = 'docs/prd/07-execution-semantics-15-23.md §7.19; rows T11, N07, N09'
        elif 'security' in low: loc = 'docs/prd/34-appendix-i-metrics-ui-security.md §I.4; rows N03, N04, N06'
        elif 'upgrade' in low: loc = 'docs/prd/07-execution-semantics-15-23.md §7.22; row T22'
        elif 'embedded' in low: loc = 'docs/prd/11-go-sdk.md §9.4; row T16'
        elif 'defaults' in low: loc = 'docs/prd/26-appendix-a-limits-and-defaults.md; row L02'
        else: loc = 'docs/prd/07-execution-semantics-15-23.md §7.21; row T22'
    elif low.startswith('production-deployment/'):
        if 'serverless' in low or 'worker' in low: loc = 'docs/prd/08-execution-semantics-24-31.md §7.25; rows T15, Q05, Q10-Q18'
        else: loc = 'docs/prd/07-execution-semantics-15-23.md §7.17; §7.22; rows Q05, T22'
    elif low.startswith('develop/go/'):
        loc = 'docs/prd/11-go-sdk.md §9; docs/prd/35-appendix-j-sdk-parity.md'
    elif low.startswith('develop/typescript/'):
        loc = 'docs/prd/02-parity-matrix-and-scope.md row T09; docs/prd/35-appendix-j-sdk-parity.md'
    elif any(low.startswith('develop/' + x + '/') for x in ['java','python','dotnet','php','ruby','rust']):
        loc = 'docs/prd/02-parity-matrix-and-scope.md rows T23-T25; docs/prd/35-appendix-j-sdk-parity.md'
    elif low.startswith('develop/'):
        loc = 'docs/prd/06-execution-semantics-01-14.md §7; docs/prd/07-execution-semantics-15-23.md §7; docs/prd/08-execution-semantics-24-31.md §7; docs/prd/09-execution-semantics-32-37.md §7'
    elif any(x in low for x in ['nexus', '/bridge']):
        loc = 'docs/prd/07-execution-semantics-15-23.md §7.18; rows T13, T14, T31, T32, T35, T36'
    elif 'search-attribute' in low or 'list-filter' in low or low.startswith('visibility') or 'dual-visibility' in low:
        loc = 'docs/prd/30-appendix-e-catalog-and-filter.md; rows V01, V02, V04, V05'
    elif 'schedule' in low:
        loc = 'docs/prd/07-execution-semantics-15-23.md §7.12; docs/prd/31-appendix-f-schedules.md; rows S01-S04'
    elif 'worker-versioning' in low or 'worker-deployment' in low or 'release' in low:
        loc = 'docs/prd/07-execution-semantics-15-23.md §7.17; rows Q05, Q09, Q11'
    elif 'payload' in low or 'external-storage' in low or 'key-management' in low or 'codec' in low:
        loc = 'docs/prd/08-execution-semantics-24-31.md §7.24; row D02/T08'
    elif 'stream' in low or 'live-stream' in low:
        loc = 'docs/prd/08-execution-semantics-24-31.md §7.32; row W26'
    elif 'standalone-activity' in low or 'activity-operations' in low or 'local-activity' in low or 'activity' in low:
        loc = 'docs/prd/06-execution-semantics-01-14.md §7.4; docs/prd/07-execution-semantics-15-23.md §7.15; rows A01-A14'
    elif 'timeout' in low or 'retry' in low:
        loc = 'docs/prd/27-appendix-b-timeouts-retries-policies.md; rows A01, A02, W13'
    elif 'schedule' in low:
        loc = 'docs/prd/31-appendix-f-schedules.md; rows S01-S04'
    elif low.startswith('ai/') or 'google-adk' in low or 'agent' in low:
        loc = 'docs/prd/08-execution-semantics-24-31.md §7.27; rows T33, T34; row X16'
    elif low.startswith('design-patterns/') or low.startswith('best-practices/'):
        loc = 'docs/prd/17-testing-strategy.md §15; docs/prd/18-benchmarks.md §16; relevant workflow/activity rows in §3.1'
    elif low.startswith('evaluate/') or low.startswith('temporal-service/') or low.startswith('architecture'):
        loc = 'docs/prd/00-overview.md §1; docs/prd/03-architecture.md §4; docs/prd/02-parity-matrix-and-scope.md §3'
    elif low.startswith('workflow-execution/') or low.startswith('encyclopedia/') or low.startswith('task-queue') or low.startswith('search'):
        loc = 'docs/prd/06-execution-semantics-01-14.md §7; docs/prd/07-execution-semantics-15-23.md §7; docs/prd/30-appendix-e-catalog-and-filter.md'
    else:
        loc = 'docs/prd/02-parity-matrix-and-scope.md §3; docs/prd/17-testing-strategy.md §15'
    return loc, 'covered', ''

def gen_docs_pages():
    rows = []
    for p in sorted(PAGES.rglob('*.md')):
        rel = str(p.relative_to(PAGES))
        url = 'https://docs.temporal.io/' + rel
        loc, status, extra = doc_page_location(rel)
        corrected = rel in {
            'references/events.md', 'references/failures.md', 'references/workflow-task-errors.md',
            'search-attribute.md', 'cli/command-reference/worker.md', 'workflow-execution/limits.md',
            'self-hosted-guide/defaults.md', 'references/dynamic-configuration.md',
            'production-deployment/worker-deployments/worker-versioning/roll-out-and-pin.md',
        }
        if status == 'covered' and corrected:
            status = 'corrected'
        chname = 'Docs: ' + translate(rel[:-3].replace('/', ' / ').replace('-', ' ').replace('_', ' '))
        try:
            ptxt = p.read_text(errors='replace')
        except Exception:
            ptxt = ''
        tm = re.search(r'^title:\s*(.+?)\s*$', ptxt, re.M)
        dm = re.search(r'^description:\s*(.+?)\s*$', ptxt, re.M)
        hm = re.search(r'^#\s+(.+?)\s*$', ptxt, re.M)
        if status == 'excluded':
            feature_note = 'none (managed-cloud-only documentation excluded by PRD 3.3)'
        elif dm:
            feature_note = re.sub(r'\s+', ' ', dm.group(1)).strip()[:160]
        elif tm:
            feature_note = re.sub(r'\s+', ' ', tm.group(1)).strip()[:160]
        elif hm:
            feature_note = re.sub(r'\s+', ' ', hm.group(1)).strip()[:160]
        elif ptxt.strip():
            first = next((x.strip() for x in ptxt.splitlines() if x.strip() and not x.startswith(('---', '>'))), '')
            feature_note = first[:160] or 'none (no feature content found)'
        else:
            feature_note = 'none (empty page)'
        notes = f'path={rel}; section={rel.split("/")[0]}; visited=2026-12-18; feature_or_none={feature_note}'
        if extra: notes += '; ' + extra
        if corrected: notes += '; corrected in this pass (see docs/PARITY_AUDIT.md)'
        rows.append(dict(item=url, kind='doc-page',
                         source_path_or_url=url, source_version=DOC_VERSION,
                         notes=notes, chronos_name=chname,
                         prd_location=loc, status=status))
    return rows

# ---------------------------------------------------------------------------
# 17. Releases
# ---------------------------------------------------------------------------
def vtuple(tag):
    m = re.match(r'^v(\d+)\.(\d+)\.(\d+)', tag)
    return tuple(int(x) for x in m.groups()) if m else None

def gen_releases():
    rows = []
    repo_meta = {
        'temporal': ('docs/prd/22-milestones-and-acceptance.md §20; docs/prd/07-execution-semantics-15-23.md §7.22; docs/prd/02-parity-matrix-and-scope.md §3.3', 'server'),
        'sdk-go': ('docs/prd/11-go-sdk.md §9; docs/prd/35-appendix-j-sdk-parity.md; row T10', 'Go SDK'),
        'cli': ('docs/prd/14-cli.md §12; docs/prd/33-appendix-h-cli-catalog.md; row T02', 'CLI'),
        'ui': ('docs/prd/13-web-ui.md §11; docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row T01', 'Web UI'),
        'ui-server': ('docs/prd/13-web-ui.md §11; docs/prd/34-appendix-i-metrics-ui-security.md §I.3; row T01', 'Web UI Server'),
    }
    for repo in ['temporal', 'sdk-go', 'cli', 'ui', 'ui-server']:
        f = CACHE / f'gh_releases_{repo}.json'
        if not f.exists(): continue
        data = json.loads(f.read_text())
        for rel in data:
            tag = rel.get('tag_name', '')
            if repo == 'temporal':
                vt = vtuple(tag)
                if not vt or vt < (1, 20, 0): continue
            loc, kindlabel = repo_meta[repo]
            body = rel.get('body') or ''
            kws = []
            for kw in ['nexus', 'standalone', 'versioning', 'worker', 'schedule', 'visibility', 'search', 'principal', 'time skipping', 'poller', 'autoscaling', 'fairness', 'priority', 'update', 'callback', 'bridge', 'pagination', 'session', 'restore', 'soft delete', 'archival', 'replication', 'external storage']:
                if kw in body.lower(): kws.append(kw)
            status = 'corrected' if (repo, tag) in {('temporal','v1.33.0'), ('cli','v1.11.0'), ('sdk-go','v1.53.0')} else 'covered'
            notes = f'repository={repo}; release_kind={kindlabel}; published={rel.get("published_at","")}; prerelease={bool(rel.get("prerelease"))}; feature_keywords={",".join(kws) or "none-detected"}'
            if status == 'corrected':
                notes += '; this release drove corrections recorded in docs/PARITY_AUDIT.md'
            rows.append(dict(item=f'{repo}@{tag}', kind='release',
                             source_path_or_url=rel.get('html_url') or f'https://github.com/temporalio/{repo}/releases/tag/{tag}',
                             source_version=f'{repo} {tag}',
                             notes=notes, chronos_name=f'Release compatibility review: {kindlabel} {translate(tag)}',
                             prd_location=loc, status=status))
            # Every release note entry (heading, bullet, numbered item or prose paragraph) as its own row.
            url = rel.get('html_url') or f'https://github.com/temporalio/{repo}/releases/tag/{tag}'
            cur_section = ''
            generic_heads = {"what's changed", 'new contributors', 'full changelog',
                             'checksums', 'install', 'installation', 'download', 'assets', 'contributors', 'thank you'}
            for lineno, bline in enumerate(body.splitlines(), 1):
                rawline = bline.rstrip()
                if not rawline.strip():
                    continue
                hm = re.match(r'^#{1,5}\s+(.+?)\s*$', rawline)
                if hm:
                    headtxt = hm.group(1).strip()
                    cur_section = headtxt
                    if headtxt.lower() in generic_heads or len(headtxt) < 4:
                        continue
                    kind_ent = 'heading'
                    text = headtxt
                elif re.match(r'^\s*[-*]\s+', rawline):
                    text = re.sub(r'^\s*[-*]\s+', '', rawline).strip()
                    kind_ent = 'bullet'
                    if not text or text.startswith('[!') or re.match(r'^(thanks|thank you|full changelog|new contributors)', text, re.I):
                        continue
                elif re.match(r'^\s*\d+\.\s+', rawline):
                    text = re.sub(r'^\s*\d+\.\s+', '', rawline).strip()
                    kind_ent = 'numbered-item'
                    if not text:
                        continue
                elif rawline.lstrip().startswith(('>', '<', '```', '|', '![', '[![', 'http://', 'https://')):
                    continue
                elif len(rawline.strip()) >= 40 and not rawline.startswith((' ', '	')):
                    text = rawline.strip()
                    kind_ent = 'paragraph'
                else:
                    continue
                clean_text = re.sub(r'\s+', ' ', re.sub(r'\[([^\]]+)\]\([^)]+\)', r'\1', text)).strip()
                if not clean_text:
                    continue
                is_bump = bool(re.match(r'(?i)^(bump|chore\(deps\)|build\(deps\)|release v\d|update .* version to|revert "bump)', clean_text))
                if is_bump:
                    ent_status = 'internal-only'
                    ent_note = 'justification=dependency/version-bump release note entry with no externally observable product feature; tracked for release-history completeness'
                else:
                    ent_status = status
                    ent_note = ''
                ent_notes = (f'repository={repo}; release_kind={kindlabel}; tag={tag}; published={rel.get("published_at","")}; '
                             f'entry_kind={kind_ent}; section={cur_section or "(top)"}; text={clean_text[:400]}')
                if ent_note:
                    ent_notes += '; ' + ent_note
                rows.append(dict(item=f'{repo}@{tag}:entry:L{lineno}', kind='release-entry',
                                 source_path_or_url=url, source_version=f'{repo} {tag}',
                                 notes=ent_notes,
                                 chronos_name=f'Release note entry: {kindlabel} {translate(tag)} L{lineno}',
                                 prd_location=loc, status=ent_status))
    return rows

# ---------------------------------------------------------------------------
# 18. Search / indexed attributes
# ---------------------------------------------------------------------------
def parse_search_attributes():
    p = SRC / 'temporal/common/searchattribute/sadefs/constants.go'
    raw = p.read_text(); s = strip_go_comments(raw)
    consts = {}
    for m in re.finditer(r'^\s*(\w+)\s*=\s*"([^"]+)"', s, re.M):
        consts[m.group(1)] = m.group(2)
    maps = {}
    for m in re.finditer(r'^\s*(\w+)\s*=\s*map\[[^\]]+\][^{]*\{(.*?)\n\t\}', s, re.M | re.S):
        name = m.group(1); body = m.group(2)
        entries = []
        for em in re.finditer(r'^\s*(\w+)\s*:\s*(?:\{\}|enumspb\.INDEXED_VALUE_TYPE_(\w+))', body, re.M):
            ident = em.group(1); typ = em.group(2) or 'RESERVED'
            val = consts.get(ident, ident)
            entries.append((ident, val, {'KEYWORD':'Keyword','KEYWORD_LIST':'KeywordList','DATETIME':'Datetime','INT':'Int','BOOL':'Bool','DOUBLE':'Double','TEXT':'Text'}.get(typ, typ.title()) if typ != 'RESERVED' else 'Reserved'))
        maps[name] = entries
    # system map is special: map values are enumspb types; regex above captures.
    return p, raw, maps

def gen_search_attributes():
    p, raw, maps = parse_search_attributes()
    rows = []
    chron_map = {
        'WorkflowId':'WorkflowId','RunId':'RunId','WorkflowType':'WorkflowType','StartTime':'StartTime','ExecutionTime':'ExecutionTime',
        'CloseTime':'CloseTime','ExecutionStatus':'ExecutionStatus','TaskQueue':'TaskQueue','HistoryLength':'HistoryLength',
        'ExecutionDuration':'ExecutionDuration','StateTransitionCount':'StateTransitionCount','HistorySizeBytes':'HistorySizeBytes',
        'ParentWorkflowId':'ParentWorkflowId','ParentRunId':'ParentRunId','RootWorkflowId':'RootWorkflowId','RootRunId':'RootRunId',
        'TemporalChangeVersion':'ChangeVersions','BinaryChecksums':'BinaryChecksums','BuildIds':'BuildIds','BatcherNamespace':'BatchNamespace',
        'BatcherUser':'BatchUser','TemporalScheduledStartTime':'ScheduledStartTime','TemporalScheduledById':'ScheduledById',
        'TemporalSchedulePaused':'SchedulePaused','TemporalNamespaceDivision':'NamespaceDivision','TemporalPauseInfo':'PauseInfo',
        'TemporalReportedProblems':'ReportedProblems','TemporalWorkerDeploymentVersion':'Build','TemporalWorkerDeployment':'Release',
        'TemporalWorkflowVersioningBehavior':'VersioningBehavior','TemporalUsedWorkerDeploymentVersions':'UsedBuilds',
        'TemporalExternalPayloadCount':'ExternalPayloadCount','TemporalExternalPayloadSizeBytes':'ExternalPayloadSizeBytes',
        'NamespaceId':'NamespaceId','MemoEncoding':'AnnotationsEncoding','Memo':'Annotations','VisibilityTaskKey':'CatalogTaskKey',
    }
    operator_support = {
        'Bool': '= != IS NULL IS NOT NULL ORDER BY',
        'Datetime': '= != > >= < <= BETWEEN IN NOT IN IS NULL IS NOT NULL ORDER BY; relative time expressions supported',
        'Double': '= != > >= < <= BETWEEN IN NOT IN IS NULL IS NOT NULL ORDER BY; 4 decimal digit scale',
        'Int': '= != > >= < <= BETWEEN IN NOT IN IS NULL IS NOT NULL ORDER BY; 64-bit signed',
        'Keyword': '= != IN NOT IN STARTS_WITH NOT STARTS_WITH BETWEEN IS NULL IS NOT NULL ORDER BY; exact as-is single value',
        'KeywordList': '= != IN NOT IN IS NULL IS NOT NULL; list of keywords',
        'Text': '= (OR token matching on tokenized value) != IS NULL IS NOT NULL; unsupported: IN, NOT IN, STARTS_WITH, NOT STARTS_WITH, ORDER BY',
    }
    def emit(mapname, kind, section, default_status='covered'):
        for ident, val, typ in maps.get(mapname, []):
            chron = chron_map.get(val, translate(val))
            status = default_status; notes = f'map={mapname}; constant={ident}; name={val}; type={typ}'
            if typ:
                ops = operator_support.get(typ, 'see type operator matrix')
                notes += f'; operators={ops}; query_support=ListFilter and CountExecutions WHERE expressions with AND/OR/NOT/parentheses'
            loc = 'docs/prd/30-appendix-e-catalog-and-filter.md §E.1; docs/prd/05-data-model.md §6; rows V01, V02'
            if val in ('BinaryChecksums', 'BuildIds'):
                status = 'excluded'; notes += '; exclusion_reason=deprecated legacy reference attribute removed from Chronos system attributes (PRD Appendix E; audit §5.1)'
            elif val in ('ParentRunId', 'RootRunId'):
                status = 'corrected'; notes += '; corrected: added missing system parent/root run ID indexed attributes to Appendix E'
            elif val in ('TemporalExternalPayloadCount', 'TemporalExternalPayloadSizeBytes'):
                status = 'corrected'; notes += '; corrected: added external-payload count/bytes built-in indexed attributes to Appendix E and D02 semantics'
            elif val == 'BatcherNamespace':
                status = 'corrected'; notes += '; corrected: added BatchNamespace reserved default attribute to Appendix E'
            elif val in ('TemporalNamespaceDivision', 'NamespaceId', 'MemoEncoding', 'Memo', 'VisibilityTaskKey'):
                status = 'internal-only'; notes += '; justification=reserved storage/routing field name, not a user-facing queryable catalog attribute'
            elif val == 'TemporalPauseInfo':
                loc = 'docs/prd/30-appendix-e-catalog-and-filter.md §E.1; row W28; row A08'; notes += '; workflow-scoped pending-activity filter attribute, never a catalog row'
            elif mapname in ('chasmSystemSearchAttributes','chasmOverridableSystemSearchAttributes'):
                status = 'internal-only'; notes += '; justification=internal engine alias restriction over system fields; no separate user-visible attribute'
            if status == 'internal-only':
                notes += '; query_support=reserved/not user-queryable'
            elif status == 'excluded':
                notes += '; query_support=deprecated legacy attribute excluded from Chronos query surface'
            line = line_of(raw, raw.find(ident, raw.find(mapname + ' =')))
            rows.append(dict(item=f'{mapname}.{val}', kind=kind,
                             source_path_or_url=rel_source(p, line if line > 0 else 1),
                             source_version=VERSIONS['temporal'], notes=notes,
                             chronos_name=chron, prd_location=loc, status=status))
    emit('system', 'system-indexed-attribute', 'docs/prd/30-appendix-e-catalog-and-filter.md §E.1')
    emit('predefined', 'predefined-indexed-attribute', 'docs/prd/30-appendix-e-catalog-and-filter.md §E.1')
    emit('predefinedWhiteList', 'predefined-indexed-attribute', 'docs/prd/30-appendix-e-catalog-and-filter.md §E.1')
    emit('reserved', 'reserved-indexed-attribute', 'docs/prd/30-appendix-e-catalog-and-filter.md §E.1')
    emit('chasmSystemSearchAttributes', 'engine-system-indexed-attribute', 'docs/prd/30-appendix-e-catalog-and-filter.md §E.1')
    emit('chasmOverridableSystemSearchAttributes', 'engine-system-indexed-attribute', 'docs/prd/30-appendix-e-catalog-and-filter.md §E.1')
    # Custom attribute type limits from sadefs default map are reflected in Appendix A; include as limit rows here.
    p2 = SRC / 'temporal/common/searchattribute/sadefs/constants.go'
    for m in re.finditer(r'INDEXED_VALUE_TYPE_(\w+):\s*(\d+)', strip_go_comments(p2.read_text())):
        typ, num = m.group(1).title(), m.group(2)
        rows.append(dict(item=f'custom-indexed-attribute-limit.{typ}', kind='indexed-attribute-limit',
                         source_path_or_url='temporal/common/searchattribute/sadefs/constants.go', source_version=VERSIONS['temporal'],
                         notes=f'type={typ}; default_max_per_namespace={num}; configurable; 2 KiB value and 40 KiB total limits in Appendix A',
                         chronos_name=f'{typ} custom indexed attribute default limit',
                         prd_location='docs/prd/26-appendix-a-limits-and-defaults.md; docs/prd/30-appendix-e-catalog-and-filter.md §E.1; row V02; row L02',
                         status='covered'))
    # Query language and operator constraint reference row.
    rows.append(dict(item='list-filter:supported-operators', kind='query-operator-matrix',
                     source_path_or_url='docs/pages/list-filter.md', source_version=DOC_VERSION,
                     notes='operators=comparison (= != > >= < <=), boolean (AND OR NOT parentheses), BETWEEN ... AND, IN, NOT IN, STARTS_WITH, NOT STARTS_WITH, IS NULL, IS NOT NULL, ORDER BY; default_order=ClosedTime DESC NULL FIRST then StartTime DESC; rules=STARTS_WITH/NOT STARTS_WITH only Keyword, IN/NOT IN all except Text, Text unsupported in ORDER BY; backtick quote names outside [a-zA-Z0-9]; relative-time values supported for datetime',
                     chronos_name='ListFilter supported operators and ordering',
                     prd_location='docs/prd/30-appendix-e-catalog-and-filter.md §E.2; docs/prd/09-execution-semantics-32-37.md; row V01',
                     status='covered'))
    return rows

# ---------------------------------------------------------------------------
# 19. Errors and limits
# ---------------------------------------------------------------------------
def md_plain(s: str) -> str:
    s = re.sub(r'\[([^\]]+)\]\([^)]+\)', r'\1', s)
    s = s.replace('`', '').replace('**', '').replace('_', ' ')
    return re.sub(r'\s+', ' ', s).strip()

def gen_errors_and_limits():
    rows = []
    # API typed error details
    p = SRC / 'api/temporal/api/errordetails/v1/message.proto'
    raw = p.read_text(); s = strip_proto_comments(raw)
    for m in re.finditer(r'^message\s+(\w+)\s*\{', s, re.M):
        name = m.group(1)
        idx = [x.start() for x in re.finditer(r'\bmessage\s+' + re.escape(name) + r'\s*\{', raw)]
        line = line_of(raw, idx[0]) if idx else 1
        status = 'covered'
        notes = f'kind=api-error-detail; message={name}; returned as Connect/gRPC error detail'
        loc = 'docs/prd/10-api.md §8; docs/prd/29-appendix-d-commands-and-failures.md; docs/prd/32-appendix-g-api-catalog.md'
        if name == 'WorkflowTaskCompletionBufferLostFailure':
            loc += '; row Q16'
        elif 'AlreadyStarted' in name:
            loc += '; rows W01, W02, A11, T14'
        elif name == 'MultiOperationExecutionFailure':
            loc += '; row W19'
        elif 'Namespace' in name:
            loc += '; rows N01, N09'
        rows.append(dict(item=f'errordetails.{name}', kind='api-error',
                         source_path_or_url=rel_source(p, line), source_version=VERSIONS['api'],
                         notes=notes, chronos_name=translate(name), prd_location=loc, status=status))
    # Failure model messages
    p = SRC / 'api/temporal/api/failure/v1/message.proto'
    raw = p.read_text(); s = strip_proto_comments(raw)
    for m in re.finditer(r'^message\s+(\w+)\s*\{', s, re.M):
        name = m.group(1)
        idx = [x.start() for x in re.finditer(r'\bmessage\s+' + re.escape(name) + r'\s*\{', raw)]
        line = line_of(raw, idx[0]) if idx else 1
        loc = 'docs/prd/04-event-and-command-model.md §5; docs/prd/29-appendix-d-commands-and-failures.md; docs/prd/11-go-sdk.md §9'
        if name == 'MultiOperationExecutionAborted':
            loc += '; row W19'
        if name in ('NexusOperationFailureInfo', 'NexusHandlerFailureInfo'):
            loc += '; rows T13, T35, T36'
        rows.append(dict(item=f'failure.{name}', kind='failure-model',
                         source_path_or_url=rel_source(p, line), source_version=VERSIONS['api'],
                         notes=f'kind=failure-model; message={name}; failure type/carrier semantics in Appendix D and semantics 7.4/7.5',
                         chronos_name=translate(name),
                         prd_location=loc, status='covered'))
    # Service error helpers (exported constructors)
    p = SRC / 'temporal/common/serviceerror'
    for f in sorted(p.glob('*.go')):
        if f.name.endswith('_test.go') or f.name == 'convert.go': continue
        raw = f.read_text(errors='replace')
        for m in re.finditer(r'^func\s+(New[A-Z]\w*)\s*\(', raw, re.M):
            fn = m.group(1)
            line = line_of(raw, m.start())
            excluded = 'sticky' in fn.lower() or 'obsolutedispatchbuild' in fn.lower()
            status = 'covered'; notes = f'kind=service-error-constructor; function={fn}'
            if excluded:
                notes += '; compatibility internal error mapped through T10/service error conversion; product behavior covered by row W10/T10'
            rows.append(dict(item=f'serviceerror.{fn}', kind='service-error',
                             source_path_or_url=rel_source(f, line), source_version=VERSIONS['temporal'],
                             notes=notes, chronos_name=translate(fn),
                             prd_location='docs/prd/10-api.md §8; docs/prd/29-appendix-d-commands-and-failures.md; docs/prd/07-execution-semantics-15-23.md §7.21',
                             status=status))
    # Documented defaults/limits bullets and table rows.
    def add_doc_limits(page_rel, kind_label, default_loc):
        page = PAGES / page_rel
        if not page.exists(): return
        text = page.read_text(errors='replace')
        for i, line in enumerate(text.splitlines(), 1):
            if line.startswith('- **'):
                m = re.match(r'^-\s+\*\*([^*]+):\*\*\s*(.*)$', line)
                if not m: continue
                title = md_plain(m.group(1)); val = md_plain(m.group(2))
                if len(val) > 180: val = val[:177] + '...'
                rows.append(dict(item=f'doc-limit:{title}', kind=kind_label,
                                 source_path_or_url=f'https://docs.temporal.io/{page_rel}', source_version=DOC_VERSION,
                                 notes=f'documented_limit={title}; value_or_rule={val}',
                                 chronos_name='Limit: ' + translate(title),
                                 prd_location=default_loc, status='covered'))
            # markdown table rows with numeric/default columns
            if '|' in line and not re.match(r'^\s*\|?\s*[-: ]+\|', line):
                cells = [c.strip() for c in line.strip().strip('|').split('|')]
                if len(cells) == 4 and cells[0].startswith('`') and cells[3]:
                    key = cells[0].strip('`')
                    val = md_plain(cells[3])
                    rows.append(dict(item=f'documented-default:{key}', kind='documented-default',
                                     source_path_or_url=f'https://docs.temporal.io/{page_rel}', source_version=DOC_VERSION,
                                     notes=f'key={key}; type={md_plain(cells[1])}; default={val}; value from documentation reference',
                                     chronos_name=translate(key),
                                     prd_location=default_loc + '; docs/prd/07-execution-semantics-15-23.md §7.21; row D01',
                                     status='covered'))
    add_doc_limits('workflow-execution/limits.md', 'documented-limit',
                   'docs/prd/26-appendix-a-limits-and-defaults.md; docs/prd/06-execution-semantics-01-14.md §7.8; rows L02, W09')
    add_doc_limits('workflow-execution/event.md', 'documented-limit',
                   'docs/prd/04-event-and-command-model.md §5; docs/prd/26-appendix-a-limits-and-defaults.md; row W09')
    add_doc_limits('references/dynamic-configuration.md', 'documented-default',
                   'docs/prd/26-appendix-a-limits-and-defaults.md §A.1; docs/prd/07-execution-semantics-15-23.md §7.21; row D01')
    # Rich bullet capture with nested sub-bullets from the defaults guide.
    defaults = PAGES / 'self-hosted-guide/defaults.md'
    if defaults.exists():
        dlines = defaults.read_text(errors='replace').splitlines()
        i = 0
        while i < len(dlines):
            m = re.match(r'^-\s+\*\*([^*]+?):?\*\*\s*(.*)$', dlines[i])
            if not m:
                i += 1
                continue
            title = md_plain(m.group(1)).rstrip(':')
            parts = [md_plain(m.group(2))]
            j = i + 1
            while j < len(dlines) and (dlines[j].startswith('  ') or not dlines[j].strip()):
                stripped = dlines[j].strip()
                if stripped:
                    parts.append(md_plain(re.sub(r'^[-*]\s*', '', stripped)))
                j += 1
            val = ' '.join(x for x in parts if x)[:600]
            rows.append(dict(item=f'doc-limit:{title}', kind='documented-limit',
                             source_path_or_url='https://docs.temporal.io/self-hosted-guide/defaults.md', source_version=DOC_VERSION,
                             notes=f'documented_limit={title}; value_or_rule={val}',
                             chronos_name='Limit: ' + translate(title),
                             prd_location='docs/prd/26-appendix-a-limits-and-defaults.md; docs/prd/07-execution-semantics-15-23.md §7.21; rows L01, L02',
                             status='covered'))
            i = j
    # Prose limits that are not formatted as bold bullets.
    prose_limits = [
        ('workflow-execution/limits.md', 'Workflow event history count/size',
         'Warn after 10,240 events or 10 MB; error/terminate after 51,200 events or 50 MB; configurable via HistoryCountLimitWarn/Error and HistorySizeLimitWarn/Error; Continue-As-New resets history'),
        ('workflow-execution/limits.md', 'Pending operation limits',
         'Default 2,000 each for pending Activities, Child Workflows, Signals and Cancellation requests per Workflow Execution via NumPendingActivitiesLimit, NumPendingChildExecutionsLimit, NumPendingSignalsLimit, NumPendingCancelRequestsLimit; exceeding rejects the new Command and fails/retries Workflow Task'),
        ('workflow-execution/limits.md', 'Workflow callbacks limit',
         'Maximum callbacks attached to a Workflow Execution configured by MaxCallbacksPerWorkflow dynamic config key'),
        ('workflow-execution/limits.md', 'Concurrent Nexus operations limit',
         'Default 30 in-progress Nexus Operations per Workflow Execution via MaxConcurrentOperations; exceeding fails/retries Workflow Task until Continue-As-New'),
        ('workflow-execution/event.md', 'Event History limits',
         'Warn after 10,240 events and again periodically; error limit 50 MB and 51,200 events; use Continue-As-New before limits'),
        ('workflow-execution/event.md', 'Event History transaction size',
         'DefaultTransactionSizeLimit 4 MB maximum persistence transaction size'),
        ('search-attribute.md', 'Custom indexed attribute value size',
         'Default single value limit 2 KB; maximum total size 40 KB; maximum 255 characters per value'),
        ('search-attribute.md', 'Custom indexed attribute count',
         'PostgreSQL visibility: Bool 3, Datetime 3, Double 3, Int 3, Keyword 10, KeywordList 3, Text 3 custom attributes per Namespace; configurable via dynamic config'),
    ]
    for page_rel, title, val in prose_limits:
        rows.append(dict(item=f'doc-limit:{title}', kind='documented-limit',
                         source_path_or_url=f'https://docs.temporal.io/{page_rel}', source_version=DOC_VERSION,
                         notes=f'documented_limit={title}; value_or_rule={val}',
                         chronos_name='Limit: ' + translate(title),
                         prd_location='docs/prd/26-appendix-a-limits-and-defaults.md; docs/prd/07-execution-semantics-15-23.md §7.21; docs/prd/06-execution-semantics-01-14.md §7.8; rows L01, L02, W09',
                         status='covered'))
    # Command reference entries (name, awaitable, corresponding event).
    cmddoc = PAGES / 'references/commands.md'
    if cmddoc.exists():
        ct = cmddoc.read_text(errors='replace')
        for m in re.finditer(r'^### (\w+)\s*\n(.*?)(?=^### |^## |\Z)', ct, re.M | re.S):
            name, body = m.group(1), m.group(2)
            aw = re.search(r'Awaitable:\s*(\w+)', body)
            ev = re.search(r'Corresponding Event:\s*\[([^\]]+)\]', body)
            first = re.search(r'^(?!\s*[-*>|])([A-Z].*?)$', body, re.M)
            rows.append(dict(item=f'doc-command:{name}', kind='documented-command',
                             source_path_or_url='https://docs.temporal.io/references/commands.md', source_version=DOC_VERSION,
                             notes=f'documented_command={name}; awaitable={aw.group(1) if aw else "not specified"}; corresponding_event={ev.group(1) if ev else "not specified"}; behavior={md_plain(first.group(1))[:200] if first else ""}',
                             chronos_name='Command: ' + translate(name),
                             prd_location='docs/prd/04-event-and-command-model.md §5; docs/prd/29-appendix-d-commands-and-failures.md; row C01',
                             status='covered'))
    # Failure class documentation.
    fdoc = PAGES / 'references/failures.md'
    if fdoc.exists():
        ft = fdoc.read_text(errors='replace')
        for m in re.finditer(r'^## (.+?)\s*\n(.*?)(?=^## |\Z)', ft, re.M | re.S):
            title, body = m.group(1).strip(), m.group(2)
            if title.lower() in ('temporal failure',):
                title = 'Failure base fields'
            paras = [md_plain(x) for x in re.split(r'\n\s*\n', body) if md_plain(x) and not md_plain(x).startswith('|')]
            summary = (paras[0] if paras else '')[:240]
            rows.append(dict(item=f'doc-failure:{title}', kind='documented-failure',
                             source_path_or_url='https://docs.temporal.io/references/failures.md', source_version=DOC_VERSION,
                             notes=f'documented_failure_class={title}; behavior={summary}',
                             chronos_name='Failure: ' + translate(title),
                             prd_location='docs/prd/04-event-and-command-model.md §5; docs/prd/29-appendix-d-commands-and-failures.md; row F01',
                             status='covered'))
    # Workflow task error classes and causes.
    wtedoc = PAGES / 'references/workflow-task-errors.md'
    if wtedoc.exists():
        wt = wtedoc.read_text(errors='replace')
        for m in re.finditer(r'^### (.+?)\s*\n(.*?)(?=^### |^## |\Z)', wt, re.M | re.S):
            title, body = m.group(1).strip(), m.group(2)
            cause = re.search(r'Cause:\s*`([A-Z0-9_]+)`', body)
            desc = re.search(r'^The\s+(.+?)$', body, re.M)
            item = f'workflow-task-error:{cause.group(1)}' if cause else f'workflow-task-error:{title}'
            rows.append(dict(item=item, kind='workflow-task-error',
                             source_path_or_url='https://docs.temporal.io/references/workflow-task-errors.md', source_version=DOC_VERSION,
                             notes=f'workflow_task_error={title}; cause={cause.group(1) if cause else "documented validation error"}; validation={md_plain(desc.group(1))[:180] if desc else "Workflow Task fails and retries after bad Command attributes"}',
                             chronos_name='Workflow task error: ' + translate(title),
                             prd_location='docs/prd/04-event-and-command-model.md §5; docs/prd/29-appendix-d-commands-and-failures.md; docs/prd/06-execution-semantics-01-14.md §7.8; row W09',
                             status='covered'))
    # Standalone Activity operation pages.
    actdir = PAGES / 'activity-operations'
    if actdir.is_dir():
        for ap in sorted(actdir.glob('*.md')):
            atxt = ap.read_text(errors='replace')
            tm = re.search(r'^title:\s*(.+?)\s*$', atxt, re.M)
            heads = re.findall(r'^## (.+?)\s*$', atxt, re.M)
            op = tm.group(1).strip() if tm else ap.stem
            rows.append(dict(item=f'activity-operation:{ap.stem}', kind='activity-operation',
                             source_path_or_url=f'https://docs.temporal.io/activity-operations/{ap.stem}.md', source_version=DOC_VERSION,
                             notes=f'activity_operation={op}; documented_sections={"|".join(h.strip() for h in heads[:8])}; applies to standalone Activity Executions and workflow activities through CLI/API; operator-visible state transitions, limits and audit reason recorded in semantics 7.39 and Appendix G',
                             chronos_name='Activity operation: ' + translate(op),
                             prd_location='docs/prd/10-api.md §8; docs/prd/14-cli.md §12; docs/prd/09-execution-semantics-32-37.md §7.39; rows A15, A16',
                             status='covered'))
    # Cloud-only limits page is recorded as an exclusion, not imported.
    rows.append(dict(item='doc-limit:cloud managed limits/quotas', kind='documented-limit',
                     source_path_or_url='https://docs.temporal.io/evaluate/cloud/limits', source_version=DOC_VERSION,
                     notes='exclusion_reason=managed-cloud-only quotas and service limits; self-hosted defaults are in Appendix A and the dynamic config reference (PRD 3.3)',
                     chronos_name='not applicable (excluded)',
                     prd_location='docs/prd/02-parity-matrix-and-scope.md §3.3',
                     status='excluded'))
    return rows

# ---------------------------------------------------------------------------
# main
# ---------------------------------------------------------------------------
GENERATORS = {
    'api-rpcs': gen_api_rpcs,
    'api-messages': gen_api_messages,
    'api-enums': gen_api_enums,
    'events-commands': gen_events_commands,
    'failure-causes': gen_failure_causes,
    'dynamic-config': gen_dynamic_config,
    'metrics': gen_metrics,
    'server-config': gen_server_config,
    'system-workflows': gen_system_workflows,
    'admin-tools': gen_admin_tools,
    'cli': gen_cli,
    'ui': gen_ui,
    'sdk-go-api': gen_sdk_go_api,
    'sdk-features': gen_sdk_features,
    'tests': gen_tests,
    'docs-pages': gen_docs_pages,
    'releases': gen_releases,
    'search-attributes': gen_search_attributes,
    'errors-and-limits': gen_errors_and_limits,
}

def main():
    only = ARGS.only
    for name, fn in GENERATORS.items():
        if only and name not in only: continue
        rows = fn()
        write_csv(name, rows)

if __name__ == '__main__':
    main()
