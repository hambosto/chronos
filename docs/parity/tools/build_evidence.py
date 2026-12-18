#!/usr/bin/env python3
"""Build docs/parity/evidence/row-evidence.csv from the parity matrix and inventories.

Every parity row (section 3.1 and 3.2) and appendices A-J gets one mapped
evidence row. Rows referenced by inventory records list their inventory counts
and sampled pinned source references. Rows with no inventory reference carry a
curated list of pinned documentation pages and source paths (or, for Chronos+
extras, an explicit intentional-extension citation to PRD section 10).
"""
from __future__ import annotations

import collections
import csv
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
PARITY = ROOT / 'docs' / 'parity'
PRD = ROOT / 'docs' / 'prd'
OUT = PARITY / 'evidence' / 'row-evidence.csv'
CACHE_DEFAULT = Path('/tmp/opencode/parity_20261218')
COLUMNS = ['row_id', 'prd_location', 'inventory_ref_count', 'inventory_files',
           'evidence', 'status', 'notes']

# Curated pinned-source evidence for rows that do not naturally appear in a
# feature inventory (behaviour rows whose mappings live in semantics/tests).
# Paths are relative to the pinned cache; documentation pages use docs/pages
# and source paths use src/<repository>/... exactly as pinned in SOURCES.md.
CURATED = {
    'W04': ['docs/pages/sending-messages.md', 'docs/pages/design-patterns/signal-with-start.md',
            'docs/pages/encyclopedia/workflow-message-passing.md',
            'src/api/temporal/api/workflowservice/v1/service.proto',
            'src/temporal/service/history/api/signalworkflow/api.go'],
    'W07': ['docs/pages/workflow-execution/timers-delays.md', 'docs/pages/develop/go/workflows/timers.md',
            'src/temporal/service/history/timer_queue_active_task_executor.go',
            'src/sdk-go/workflow/workflow.go'],
    'W11': ['docs/pages/develop/go/workflows/side-effects.md', 'src/sdk-go/workflow/workflow.go'],
    'W12': ['docs/pages/patching.md', 'docs/pages/develop/go/workflows/versioning.md',
            'src/sdk-go/workflow/workflow.go'],
    'W17': ['docs/pages/cron-job.md', 'docs/pages/develop/go/workflows/schedules.md',
            'src/api/temporal/api/workflowservice/v1/request_response.proto',
            'src/temporal/service/history/historybuilder/event_factory.go'],
    'W18': ['docs/pages/encyclopedia/context-propagation.md',
            'src/temporal/common/headers/headers.go', 'src/sdk-go/internal/headers.go'],
    'W20': ['docs/pages/encyclopedia/workflow/workflow-pause.md',
            'docs/pages/workflow-execution/event.md',
            'src/api/temporal/api/workflowservice/v1/service.proto',
            'src/temporal/service/history/workflow/mutable_state_impl.go'],
    'W21': ['docs/pages/workflow-execution/timers-delays.md',
            'docs/pages/design-patterns/delayed-start.md',
            'src/api/temporal/api/workflowservice/v1/request_response.proto',
            'src/temporal/service/history/tasks/workflow_delay_timer.go'],
    'W22': ['docs/pages/workflow-execution/event.md', 'docs/pages/cli/command-reference/workflow.md',
            'src/api/temporal/api/workflowservice/v1/service.proto',
            'src/temporal/service/history/workflow/mutable_state_impl.go'],
    'W25': ['docs/pages/cli/command-reference/workflow.md',
            'src/api/temporal/api/workflowservice/v1/request_response.proto',
            'src/temporal/service/history/api/resetworkflow/api.go'],
    'A03': ['docs/pages/activity-execution.md', 'docs/pages/activity-definition.md',
            'docs/pages/develop/go/activities/timeouts.md',
            'src/api/temporal/api/workflowservice/v1/service.proto'],
    'A04': ['docs/pages/develop/go/activities/asynchronous-activity.md',
            'docs/pages/activity-execution.md',
            'src/api/temporal/api/workflowservice/v1/service.proto'],
    'A06': ['docs/pages/local-activity.md', 'docs/pages/design-patterns/local-activities.md',
            'src/sdk-go/workflow/workflow.go',
            'src/api/temporal/api/command/v1/message.proto'],
    'A07': ['docs/pages/task-queue.md', 'docs/pages/references/dynamic-configuration.md',
            'src/temporal/common/dynamicconfig/constants.go',
            'src/temporal/service/matching/matching_engine.go'],
    'A09': ['docs/pages/activity-operations/reset.md', 'docs/pages/activity-operations.md',
            'src/api/temporal/api/workflowservice/v1/service.proto',
            'src/temporal/service/history/api/resetactivity/api.go'],
    'A10': ['docs/pages/activity-operations/update-options.md', 'docs/pages/activity-operations.md',
            'src/api/temporal/api/workflowservice/v1/service.proto'],
    'A12': ['docs/pages/cli/command-reference/activity.md', 'docs/pages/activity-execution.md',
            'src/api/temporal/api/workflowservice/v1/service.proto',
            'src/cli/internal/temporalcli/commands.activity.go'],
    'Q02': ['docs/pages/task-queue.md', 'docs/pages/cli/command-reference/task-queue.md',
            'src/api/temporal/api/workflowservice/v1/service.proto',
            'src/temporal/service/matching/matching_engine.go'],
    'Q03': ['docs/pages/sticky-execution.md', 'docs/pages/develop/worker-performance.md',
            'src/temporal/service/history/api/resetstickytaskqueue/api.go',
            'src/temporal/service/matching/matching_engine.go'],
    'Q04': ['docs/pages/design-patterns/eager-workflow-start.md',
            'docs/pages/develop/worker-performance.md',
            'src/temporal/service/matching/task_queue_partition_manager.go'],
    'Q06': ['docs/pages/task-queue.md', 'docs/pages/references/dynamic-configuration.md',
            'src/temporal/service/matching/task_queue_partition_manager.go',
            'src/temporal/service/matching/matching_engine.go'],
    'Q07': ['docs/pages/develop/task-queue-priority-fairness.md',
            'docs/pages/design-patterns/priority-task-queues.md',
            'src/temporal/service/matching/task.go',
            'src/temporal/service/matching/matching_engine.go'],
    'Q08': ['docs/pages/develop/task-queue-priority-fairness.md',
            'docs/pages/design-patterns/fairness.md',
            'src/temporal/service/matching/fair_backlog_manager.go',
            'src/temporal/service/matching/fair_task_reader.go'],
    'N02': ['docs/pages/self-hosted-guide/security.md',
            'docs/pages/cloud/manage-access/permissions-reference.md',
            'src/temporal/common/authorization/roles.go',
            'src/temporal/common/authorization/default_authorizer.go',
            'src/temporal/common/authorization/interceptor.go'],
    'S02': ['docs/pages/schedule.md', 'docs/pages/cli/command-reference/schedule.md',
            'docs/pages/develop/go/workflows/schedules.md',
            'src/api/temporal/api/schedule/v1/message.proto',
            'src/temporal/service/worker/scheduler/calendar.go'],
    'S03': ['docs/pages/schedule.md', 'docs/pages/cli/command-reference/schedule.md',
            'src/api/temporal/api/schedule/v1/message.proto',
            'src/temporal/service/worker/scheduler/spec.go'],
    'T03': ['docs/pages/cli/command-reference/server.md',
            'docs/pages/develop/run-a-development-server.md', 'docs/pages/cli.md',
            'src/cli/internal/devserver/server.go',
            'src/cli/internal/temporalcli/commands.server.go'],
    'T12': ['docs/pages/self-hosted-guide/deployment.md',
            'src/temporal/service/history/shard/controller_impl.go',
            'src/temporal/service/history/shard/context_impl.go',
            'src/temporal/service/history/shard/ownership.go'],
    'T19': ['docs/pages/develop/go/workflows/dynamic-workflow.md',
            'docs/pages/develop/go/activities/dynamic-activity.md',
            'docs/pages/dynamic-handler.md'],
    'T24': ['docs/pages/develop/java.md', 'docs/pages/develop/java/workflows.md',
            'docs/pages/develop/java/activities.md', 'docs/pages/develop/java/workers.md',
            'src/sdk-java/README.md'],
    'T26': ['docs/pages/cli/command-reference.md', 'docs/pages/cli/command-reference/activity.md',
            'docs/pages/cli/command-reference/batch.md',
            'src/cli/internal/temporalcli/commands.gen.go',
            'src/cli/internal/temporalcli/commands.yaml'],
    'W32': ['src/api/temporal/api/sdk/v1/event_group_marker.proto',
            'src/api/temporal/api/history/v1/message.proto',
            'docs/pages/workflow-execution/event.md'],
    'A13': ['docs/pages/develop/go/activities/benign-exceptions.md',
            'docs/pages/develop/typescript/activities/benign-exceptions.md'],
    'T28': ['docs/pages/encyclopedia/plugins.md', 'docs/pages/develop/plugins-guide.md',
            'src/sdk-go/client/plugin.go'],
    'T29': ['docs/pages/dual-visibility.md'],
    'Q17': ['src/api/temporal/api/worker/v1/message.proto',
            'src/temporal/service/history/configs/config.go',
            'src/temporal/service/history/api/respondworkflowtaskcompleted/api.go',
            'docs/pages/workflow-execution/event.md'],
    'N08': ['docs/pages/principal-attribution.md',
            'src/temporal/common/authorization/principal.go',
            'src/temporal/service/history/workflow/mutable_state_impl.go'],
}

X_SECTIONS = {
    'X01': '10.1', 'X02': '10.2', 'X03': '10.3', 'X04': '10.4', 'X05': '10.5',
    'X06': '10.6', 'X07': '10.6 cross-cutting', 'X08': '10.7', 'X10': '10.8',
    'X11': '10.7', 'X12': '10.7', 'X13': '10.7', 'X14': '10.7', 'X15': '10.7',
    'X16': '7.28',
}

APPENDICES = {
    'Appendix A': ('docs/prd/26-appendix-a-limits-and-defaults.md §A.1-A.4',
                   ['dynamic-config', 'errors-and-limits'],
                   'dynamic-config rows mapped to Appendix A.1 scopes/defaults and limits tables'),
    'Appendix B': ('docs/prd/27-appendix-b-timeouts-retries-policies.md §B.1-B.6',
                   ['errors-and-limits', 'failure-causes'],
                   'timeouts, retries, policies and failure-model rows mapped to Appendix B'),
    'Appendix C': ('docs/prd/28-appendix-c-event-catalog.md §C.1-C.3',
                   ['events-commands', 'failure-causes'],
                   'event enum and command catalog rows mapped to Appendix C'),
    'Appendix D': ('docs/prd/29-appendix-d-commands-and-failures.md §D.1-D.6',
                   ['events-commands', 'failure-causes', 'errors-and-limits'],
                   'command types, workflow-task errors, failure causes and typed API errors'),
    'Appendix E': ('docs/prd/30-appendix-e-catalog-and-filter.md §E.1-E.4',
                   ['search-attributes'],
                   'system, predefined and reserved catalog attributes plus filter grammar'),
    'Appendix F': ('docs/prd/31-appendix-f-schedules.md §F.1-F.5',
                   ['docs-pages', 'cli'],
                   'schedules, calendar specs, overlap/catch-up and backfill semantics'),
    'Appendix G': ('docs/prd/32-appendix-g-api-catalog.md §G.1-G.4',
                   ['api-rpcs', 'api-messages', 'api-enums'],
                   'service RPCs, message/field catalog and enum catalog'),
    'Appendix H': ('docs/prd/33-appendix-h-cli-catalog.md §H.1-H.5',
                   ['cli'],
                   'CLI command, flag, option-set, environment variable and config-key catalogs'),
    'Appendix I': ('docs/prd/34-appendix-i-metrics-ui-security.md §I.1-I.6',
                   ['metrics', 'ui', 'server-config'],
                   'metrics, UI configuration/routes and security/authorization tables'),
    'Appendix J': ('docs/prd/35-appendix-j-sdk-parity.md §J.1-J.5',
                   ['sdk-go-api', 'sdk-features', 'releases'],
                   'Go SDK API surface, cross-SDK features and release compatibility checklist'),
}


def load_matrix_rows() -> list[tuple[str, str]]:
    matrix = (PRD / '02-parity-matrix-and-scope.md').read_text()
    rows: list[tuple[str, str]] = []
    for block in ('3.1', '3.2'):
        m = re.search(r'### ' + re.escape(block) + r' .*?(?=\n### 3\.|\Z)', matrix, re.S)
        if not m:
            raise SystemExit(f'missing matrix section {block}')
        for rid in re.findall(r'^\| ([A-Z]\d\d) \| .*? \| [123] \|$', m.group(0), re.M):
            rows.append((rid, block))
    return rows


def semantics_map() -> dict[str, list[str]]:
    text = (PRD / '06-execution-semantics-01-14.md').read_text()
    out: dict[str, list[str]] = collections.defaultdict(list)
    for sec, ids in re.findall(r'7\.(\d+): ([A-Z0-9, ]+);', text):
        for rid in re.findall(r'[A-Z]\d\d', ids):
            out[rid].append('docs/prd/06-execution-semantics-01-14.md §7.' + sec)
    # Map section numbers to their source PRD file.
    files = {
        '15': 'docs/prd/07-execution-semantics-15-23.md',
        '16': 'docs/prd/07-execution-semantics-15-23.md',
        '17': 'docs/prd/07-execution-semantics-15-23.md',
        '18': 'docs/prd/07-execution-semantics-15-23.md',
        '19': 'docs/prd/07-execution-semantics-15-23.md',
        '20': 'docs/prd/07-execution-semantics-15-23.md',
        '21': 'docs/prd/07-execution-semantics-15-23.md',
        '22': 'docs/prd/07-execution-semantics-15-23.md',
        '23': 'docs/prd/07-execution-semantics-15-23.md',
        '25': 'docs/prd/08-execution-semantics-24-31.md',
        '26': 'docs/prd/08-execution-semantics-24-31.md',
        '27': 'docs/prd/08-execution-semantics-24-31.md',
        '28': 'docs/prd/08-execution-semantics-24-31.md',
        '29': 'docs/prd/08-execution-semantics-24-31.md',
        '30': 'docs/prd/08-execution-semantics-24-31.md',
        '31': 'docs/prd/08-execution-semantics-24-31.md',
        '32': 'docs/prd/09-execution-semantics-32-37.md',
        '33': 'docs/prd/09-execution-semantics-32-37.md',
        '34': 'docs/prd/09-execution-semantics-32-37.md',
        '35': 'docs/prd/09-execution-semantics-32-37.md',
        '36': 'docs/prd/09-execution-semantics-32-37.md',
        '37': 'docs/prd/09-execution-semantics-32-37.md',
        '38': 'docs/prd/09-execution-semantics-32-37.md',
    }
    # Replace section refs >= 15 with the correct file.
    for rid, locs in list(out.items()):
        fixed = []
        for loc in locs:
            m = re.search(r'§7\.(\d+)$', loc)
            if m and m.group(1) in files:
                fixed.append(files[m.group(1)] + ' §7.' + m.group(1))
            else:
                fixed.append(loc)
        out[rid] = fixed
    return out


def main() -> int:
    cache = CACHE_DEFAULT
    if '--cache-dir' in sys.argv:
        cache = Path(sys.argv[sys.argv.index('--cache-dir') + 1])
    rows_by_file: dict[str, list[dict]] = {}
    for p in sorted(PARITY.glob('*.csv')):
        rows_by_file[p.stem] = list(csv.DictReader(p.open(newline='')))
    matrix_rows = load_matrix_rows()
    sem = semantics_map()
    out_rows: list[dict] = []
    missing_curated: list[str] = []
    missing_paths: list[str] = []

    for rid, section in matrix_rows:
        refs = collections.defaultdict(list)
        for fname, rows in rows_by_file.items():
            for row in rows:
                joined = ' '.join(row.values())
                if re.search(r'\b' + rid + r'\b', joined):
                    refs[fname].append(row)
        count = sum(len(v) for v in refs.values())
        inv_files = '; '.join(f'{k}={len(v)}' for k, v in sorted(refs.items()))
        is_x = rid.startswith('X')
        if is_x:
            sec = X_SECTIONS.get(rid, '10 cross-cutting')
            loc = (f'docs/prd/12-chronos-plus.md §{sec}; docs/prd/02-parity-matrix-and-scope.md '
                   f'§3.2; docs/prd/17-testing-strategy.md §15')
            evidence = 'intentional Chronos+ extra; PRD section 10'
            if refs:
                samples = []
                for fname in sorted(refs):
                    for r in refs[fname][:2]:
                        samples.append(r['source_path_or_url'])
                uniq = list(dict.fromkeys(samples))[:5]
                if uniq:
                    evidence += '; cross-references: ' + ' | '.join(uniq)
            notes = f'Chronos+ extra; inventory cross-references={count}'
        else:
            locs = list(sem.get(rid, []))
            if section == '3.1':
                locs.append('docs/prd/02-parity-matrix-and-scope.md §3.1')
            locs.append('docs/prd/17-testing-strategy.md §15')
            loc = '; '.join(dict.fromkeys(locs))
            if count:
                inv_bits = []
                for fname in sorted(refs):
                    for r in refs[fname]:
                        inv_bits.append(f"{fname}:{r['source_path_or_url']} ({r['status']})")
                uniq = list(dict.fromkeys(inv_bits))
                evidence = 'inventory references: ' + ' | '.join(uniq[:8])
                if len(uniq) > 8:
                    evidence += f' | (+{len(uniq) - 8} more inventory references)'
                notes = f'inventory evidence rows={count}; statuses counted in docs/parity/{"; ".join(sorted(refs))}'
            else:
                paths = CURATED.get(rid)
                if not paths:
                    missing_curated.append(rid)
                    evidence = ''
                    notes = ''
                else:
                    for path in paths:
                        if (cache / path).exists() or (cache / 'src' / path).exists():
                            continue
                        # cached docs paths carry docs/pages prefix; source paths carry src/<repo>.
                        if not (cache / path).exists():
                            missing_paths.append(f'{rid}:{path}')
                    evidence = 'curated pinned references: ' + ' | '.join(paths)
                    notes = 'no inventory row reference; curated documentation/source evidence'
        out_rows.append({
            'row_id': rid,
            'prd_location': loc,
            'inventory_ref_count': str(count),
            'inventory_files': inv_files or 'none (curated evidence)',
            'evidence': evidence,
            'status': 'mapped',
            'notes': notes,
        })

    # Appendices A-J.
    for app in [f'Appendix {c}' for c in 'ABCDEFGHIJ']:
        loc, files, note = APPENDICES[app]
        bits = []
        for fname in files:
            rows = rows_by_file.get(fname, [])
            bits.append(f'{fname}={len(rows)} rows')
        cur_rows = sum(len(rows_by_file.get(fname, [])) for fname in files)
        out_rows.append({
            'row_id': app,
            'prd_location': loc,
            'inventory_ref_count': str(cur_rows),
            'inventory_files': '; '.join(files),
            'evidence': 'generated reference tables and inventory CSVs: ' + ' | '.join(bits),
            'status': 'mapped',
            'notes': note,
        })

    if missing_curated:
        print('missing curated evidence for rows: ' + ', '.join(missing_curated), file=sys.stderr)
        return 1
    if cache.exists() and missing_paths:
        print('curated paths missing from pinned cache: ' + ', '.join(missing_paths), file=sys.stderr)
        return 1
    OUT.parent.mkdir(parents=True, exist_ok=True)
    with OUT.open('w', newline='') as f:
        w = csv.DictWriter(f, fieldnames=COLUMNS, lineterminator='\n')
        w.writeheader()
        w.writerows(out_rows)
    mapped = sum(1 for r in out_rows if r['status'] == 'mapped')
    print(f'wrote {OUT.relative_to(ROOT)}: {len(out_rows)} rows ({mapped} mapped, '
          f'{len(out_rows) - mapped} other); matrix rows={len(matrix_rows)}, appendices=10')
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
