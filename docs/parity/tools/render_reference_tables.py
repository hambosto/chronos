#!/usr/bin/env python3
"""Generate the long reference tables in the PRD appendices from docs/parity CSVs.

This script is deterministic and idempotent: it replaces the marked generated block
in each target file. Run it after docs/parity/tools/generate_inventories.py and then run
scripts/sync-prd.sh.
"""
from __future__ import annotations
import csv, re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
PARITY = ROOT / 'docs' / 'parity'

def read_csv(name):
    with (PARITY / f'{name}.csv').open(newline='') as f:
        return list(csv.DictReader(f))

def num_from_notes(notes, key='number='):
    m = re.search(rf'{re.escape(key)}(-?\d+)', notes)
    return int(m.group(1)) if m else None

def default_scope(notes):
    m = re.search(r'; scope=([^;]+); default=(.*)$', notes)
    return (m.group(1).strip(), m.group(2).strip()) if m else ('global', '')

def md_cell(s):
    s = str(s).replace('\n', ' ')
    return s.replace('|', '\\|')

def upsert_block(path: Path, marker: str, block: str):
    begin = f'<!-- BEGIN {marker} -->'
    end = f'<!-- END {marker} -->'
    text = path.read_text()
    wrapped = f'{begin}\n{block.rstrip()}\n{end}'
    if begin in text and end in text:
        text = re.sub(re.escape(begin) + r'.*?' + re.escape(end), lambda m: wrapped, text, flags=re.S)
    else:
        text = text.rstrip() + '\n\n' + wrapped + '\n'
    path.write_text(text)

def render_dynamic_config():
    rows = [r for r in read_csv('dynamic-config') if r['status'] not in ('excluded', 'internal-only', 'unverified')]
    rows.sort(key=lambda r: r['chronos_name'])
    out = ['### A.1 Dynamic configuration reference (D01)', '',
           'Every key is a Chronos dynamic configuration key with its scope and default. Keys may be overridden by file or `dynamic_config` table entries, constrained by `namespace`, `taskQueueName` and `taskType` (`workflow` or `activity`) with most-specific constraint winning. A deployment that lowers an error threshold rejects operations or fails tasks with the corresponding cause in Appendix D; warning thresholds log and set a flag. The one reference key excluded for using a non-PostgreSQL listing backend is recorded in `docs/parity/dynamic-config.csv` with its exclusion reason.', '',
           '| Key | Scope | Default |', '| --- | --- | --- |']
    for r in rows:
        scope, default = default_scope(r['notes'])
        # Keep defaults human-readable and safe inside inline code.
        out.append(f"| `{md_cell(r['chronos_name'])}` | {md_cell(scope)} | `{md_cell(default)}` |")
    upsert_block(ROOT / 'docs/prd/26-appendix-a-limits-and-defaults.md', 'GENERATED A.1 DYNAMIC CONFIG', '\n'.join(out))

def render_events():
    rows = [r for r in read_csv('events-commands') if r['kind'] == 'event']
    rows.sort(key=lambda r: num_from_notes(r['notes']) or 0)
    notes_map = {
        'Unspecified': 'Reserved enum sentinel; never emitted in history.',
        'UpdateRejectedCompatibility': 'Compatibility enum value only; validator rejections produce no event and are returned in the update response and stored on the update record so attached callbacks can fire.',
        'AnnotationsModifiedExternallyCompatibility': 'Compatibility enum value for legacy external workflow-property modification; normal property changes use `AnnotationsModified` and execution options updates.',
        'ActivityPropertiesUpdated': 'Compatibility catalog event for external activity-property changes; normal activity pause, unpause, reset and update-options emit no history event.',
        'ExecutionVirtualTimeTransitioned': 'Event type 60; appended for each virtual-time skip with target time, disabled-after-fast-forward flag and wall-clock time.',
    }
    out = ['### C.1 Complete event type enumeration', '',
           'All 61 event-type enum values from the pinned API are listed with their Chronos event name and number. Descriptions and attributes of the events used in history are in the table above. `UpdateRejectedCompatibility` is never written to history; `AnnotationsModifiedExternallyCompatibility` and `ActivityPropertiesUpdated` are compatibility-only entries whose product behavior is described above and in section 7.15/7.16; event 60 is the virtual-time transition.', '',
           '| # | Event | Note |', '| --- | --- | --- |']
    for r in rows:
        n = num_from_notes(r['notes'])
        name = r['chronos_name']
        note = notes_map.get(name, '')
        if r['status'] == 'internal-only':
            note = note or 'Reserved enum sentinel; never emitted.'
        out.append(f'| {n} | `{md_cell(name)}` | {md_cell(note)} |')
    upsert_block(ROOT / 'docs/prd/28-appendix-c-event-catalog.md', 'GENERATED C.1 EVENT TYPES', '\n'.join(out))

def render_commands_and_failures():
    cmd_rows = [r for r in read_csv('events-commands') if r['kind'] == 'command']
    cmd_rows.sort(key=lambda r: num_from_notes(r['notes']) or 0)
    cmd_note = {
        'Unspecified': 'Reserved enum sentinel; never emitted.',
        'UpdateProtocol': 'Wire protocol-message command; Chronos models its messages with the `UpdateResponse` (one acceptance, rejection or response) and `UpdateProtocol` (ordered batch) internal forms in D.1, both mapped to this single wire command type in T10.',
        'ModifyAnnotations': 'Merges annotations; an empty payload value deletes the key.',
        'UpsertIndexedAttributes': 'Upserts registered typed indexed attributes.',
        'ScheduleBridgeCall': 'Schedules a bridge operation call.',
        'RequestCancelBridgeCall': 'Requests cancellation of a scheduled bridge call.',
    }
    out = ['### D.4 Complete command type enumeration', '',
           'All 18 command-type enum values from the pinned API are listed with their Chronos command name and number; number 15 is not present in the pinned enum. `UpdateResponse` in D.1 is the single-message internal form of the one `UpdateProtocol` wire command type, not a separate enum value. Attribute and validation rules for the commands are in D.1.', '',
           '| # | Command | Note |', '| --- | --- | --- |']
    for r in cmd_rows:
        n = num_from_notes(r['notes'])
        name = r['chronos_name']
        note = cmd_note.get(name, 'Reserved enum sentinel; never emitted.' if r['status'] == 'internal-only' else '')
        out.append(f'| {n} | `{md_cell(name)}` | {md_cell(note)} |')

    fail_rows = [r for r in read_csv('failure-causes') if r['kind'] == 'failure-cause']
    cats = {
        'WorkflowTaskFailedCause': 'Workflow task failure cause',
        'ActivityTaskFailedCause': 'Activity task failure cause',
        'StartChildWorkflowExecutionFailedCause': 'Child workflow start failure cause',
        'CancelExternalWorkflowExecutionFailedCause': 'Cancel-external failure cause',
        'SignalExternalWorkflowExecutionFailedCause': 'Signal-external failure cause',
        'ResourceExhaustedCause': 'Resource-exhaustion cause',
        'ResourceExhaustedScope': 'Resource-exhaustion scope',
    }
    grouped = []
    for r in fail_rows:
        enum = r['item'].split('.', 1)[0]
        grouped.append((list(cats).index(enum) if enum in cats else 99, num_from_notes(r['notes']) or 0, enum, r))
    grouped.sort(key=lambda x: (x[0], x[1]))
    out += ['', '### D.5 Complete failure-cause and resource-exhaustion catalog', '',
            'Every workflow-task, activity-task, child-workflow-start, cancel-external and signal-external failure cause and every gateway resource-exhaustion cause and scope from the pinned API is listed by category, number and Chronos name. The workflow-task, activity, child-start and signal-external additions recorded as corrected in the audit are included here; the workflow-task cause `WorkflowPauseRequestedBeforeTaskStarted` is emitted when a pause is requested while a workflow task is scheduled but not yet started, and the task is recreated fresh on unpause.', '',
            '| Category | # | Cause | Note |', '| --- | --- | --- | --- |']
    seen = set()
    for _, n, enum, r in grouped:
        name = r['chronos_name']
        note = ''
        if r['status'] == 'internal-only':
            note = 'Reserved enum sentinel; never emitted.'
        elif r['status'] == 'corrected':
            note = 'Corrected in this pass: added to the catalog.'
        if name == 'WorkflowPauseRequestedBeforeTaskStarted':
            note = 'A pause requested while a workflow task is scheduled but not yet started fails that task; the task attempt is reset so unpause creates a normal immediate task.'
        elif name == 'InvalidVersioningOverride':
            note = 'Child start fails when the versioning override structure is invalid.'
        elif name == 'SignalCountLimitExceeded':
            note = 'External signal fails when the target execution signal count limit is exceeded.'
        elif name in ('BandwidthLimit', 'CallerRpsLimit', 'ShardPersistenceLimit'):
            note = 'Resource-exhaustion cause added in this pass.'
        key = (enum, n, name)
        if key in seen:
            continue
        seen.add(key)
        out.append(f'| {cats.get(enum, enum)} | {n} | `{md_cell(name)}` | {md_cell(note)} |')

    api_errors = [r for r in read_csv('errors-and-limits') if r['kind'] == 'api-error']
    out += ['', '### D.6 Typed API error details catalog', '',
            'The 20 typed error-detail messages returned alongside Connect/gRPC status errors are listed below. Each detail carries the structured fields of its message; `WorkflowTaskCompletionBufferLostFailure` is the transient pagination detail from Q16 and `MultiOperationExecutionFailure` carries per-operation failures for update-or-start.', '',
            '| Error detail | Purpose |', '| --- | --- |']
    for r in api_errors:
        name = r['chronos_name']
        if 'AlreadyStarted' in name or 'AlreadyExists' in name:
            purpose = 'ID, namespace or execution conflict on a create/start request.'
        elif 'Namespace' in name:
            purpose = 'Namespace state, activity, availability or lookup failure.'
        elif name == 'WorkflowTaskCompletionBufferLostFailure':
            purpose = 'Transient completion-pagination buffer/page loss (Q16).'
        elif name == 'MultiOperationExecutionFailure':
            purpose = 'Per-operation failure detail for update-or-start (W19).'
        elif name == 'QueryFailedFailure':
            purpose = 'Query rejected or failed with a reject condition or worker failure.'
        elif name == 'ResourceExhaustedFailure':
            purpose = 'Structured resource-exhaustion cause and scope.'
        else:
            purpose = 'Typed API error detail with message-specific structured fields.'
        out.append(f'| `{md_cell(name)}` | {purpose} |')
    upsert_block(ROOT / 'docs/prd/29-appendix-d-commands-and-failures.md', 'GENERATED D.4 D.6 ENUMS AND FAILURES', '\n'.join(out))

def render_metrics():
    rows = read_csv('metrics')
    svc = sorted([r for r in rows if r['kind'] == 'service-metric'], key=lambda r: r['chronos_name'])
    sdk = sorted([r for r in rows if r['kind'].startswith('sdk-metric')], key=lambda r: r['chronos_name'])
    def typ(r):
        m = re.search(r'type=([a-z]+)', r['notes'])
        return m.group(1) if m else ''
    out = ['### I.5 Complete service and SDK metric reference', '',
           'Every service and SDK metric in the pinned source is mapped to its `chronos_` or `chronos_sdk_` name. Service names derive from the pinned metric definitions with Chronos terminology (`catalog`, `affinity`, `annotations`, `bridge`, `rollover`, `inline activity`); SDK names cover the Go constants plus the documented Core/Java metrics. Counters end in `_total` and timers/histograms end in `_seconds` where appropriate. Labels and failure reasons are specified in I.1 and I.2.', '',
           f'#### I.5.1 Service metrics ({len(svc)})', '',
           '| Chronos metric | Type |', '| --- | --- |']
    for r in svc:
        out.append(f"| `{md_cell(r['chronos_name'])}` | {typ(r)} |")
    out += ['', f'#### I.5.2 SDK metrics ({len(sdk)})', '',
            '| Chronos SDK metric | Type |', '| --- | --- |']
    for r in sdk:
        out.append(f"| `{md_cell(r['chronos_name'])}` | {typ(r)} |")
    upsert_block(ROOT / 'docs/prd/34-appendix-i-metrics-ui-security.md', 'GENERATED I.5 METRIC REFERENCE', '\n'.join(out))

def main():
    render_dynamic_config()
    render_events()
    render_commands_and_failures()
    render_metrics()
    print('reference tables rendered')

if __name__ == '__main__':
    main()
