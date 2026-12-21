## Appendix E. Catalog: Attributes and Filter Language

### E.1 System indexed attributes

System attributes exist in every namespace, are reserved and read-only, and cannot be shadowed by custom attributes. Names are case sensitive.

| Name | Type | Meaning |
| --- | --- | --- |
| WorkflowId | Keyword | Workflow ID |
| RunId | Keyword | Run ID |
| WorkflowType | Keyword | Workflow type name (not set on Direct Activities) |
| ExecutionKind | Keyword | `Workflow`, `Activity` (Direct Activity) or `BridgeCall` |
| ExecutionStatus | Keyword | Workflow: Running, Paused, Completed, Failed, Canceled, Terminated, RolledOver, TimedOut. Direct Activity: Running, Completed, Failed, Canceled, Terminated, TimedOut, Paused |
| TaskQueue | Keyword | Task queue |
| StartTime | Datetime | When the execution started |
| ExecutionTime | Datetime | When it actually begins running (differs from StartTime for cron, retry and start delay); for Direct Activities, when the first activity task is dispatched (a start delay pushes it past StartTime) |
| CloseTime | Datetime | When it closed (present only for closed workflows) |
| ExecutionDuration | Int | Nanoseconds (present only for closed workflows) |
| HistoryLength | Int | Event count (present only for closed workflows) |
| HistorySizeBytes | Long (64-bit integer, stored as bigint) | History size in bytes |
| StateTransitionCount | Int | Number of persisted state changes (present only for closed workflows) |
| ParentWorkflowId | Keyword | Parent workflow ID (not set on Direct Activities) |
| ParentRunId | Keyword | Parent run ID (not set on Direct Activities) |
| RootWorkflowId | Keyword | Root workflow ID (not set on Direct Activities) |
| RootRunId | Keyword | Root run ID (not set on Direct Activities) |
| ChangeVersions | KeywordList | Change ID and version pairs recorded by `VersionGate` |
| ReportedProblems | KeywordList | Current workflow task failure problems (`category=<category> cause=<cause>`) |
| ScheduledById | Keyword | Schedule that started the workflow |
| ScheduledStartTime | Datetime | Time the schedule intended to start it (can be manually triggered) |
| SchedulePaused | Bool | Set on schedules: paused or not |
| Release | Keyword | Release the execution is assigned to |
| Build | Keyword | `<release>:<build>` currently assigned |
| UsedBuilds | KeywordList | All builds that completed workflow tasks (`<release>:<build>`) |
| VersioningBehavior | Keyword | `pinned`, `following` or null |
| BatchNamespace | Keyword | Namespace of the batch operation (reserved batch metadata set on the batch’s own execution) |
| BatchUser | Keyword | User who started a batch operation (set on the batch’s own execution) |
| ActivityId, ActivityType | Keyword | Set on Direct Activities |
| ExternalPayloadCount | Int | Count of payloads externalized by payload offload for the execution (0 when none; updated with offload reference changes) |
| ExternalPayloadSizeBytes | Int | Cumulative serialized size in bytes of payloads externalized for the execution (0 when none) |

Custom attribute types: Bool, Datetime, Double (scaled to four decimal digits), Int (64-bit), Keyword (single value), KeywordList (the only multi-value type), Text. Choose Keyword for exact match on structured identifiers, KeywordList for tags, and Text only for free-form prose. Text values are tokenized (Unicode word boundaries, lowercased; underscore, dot, colon and apostrophe do not split between letters or digits); exact identifiers need Keyword. A DateTime value stored on SQL has microsecond precision.

The attributes `ExecutionKind`, `ActivityId`, `ActivityType` are Chronos extensions for Direct Activities and bridge calls; they are not reference default attributes. `ParentWorkflowId`, `ParentRunId`, `RootWorkflowId` and `RootRunId` are system attributes in the current reference API, and are not set on Direct Activities. `ExternalPayloadCount` and `ExternalPayloadSizeBytes` are system attributes maintained by payload offload (section 7.24) for every execution kind. Event group markers are presentation metadata on history events and are not catalog attributes or filterable; `PauseInfo` is a workflow-scoped pending-activity filter attribute, not a catalog attribute: it is tested only inside a workflow's pending-activity filter (`PauseInfo IS NOT NULL`) and does not appear on catalog rows or in namespace-wide filters. Reference default attributes are mapped one-to-one to the Chronos system names in the table above; the complete reference-to-Chronos attribute mapping is in `docs/PARITY_AUDIT.md`. Reference default attributes also accept a non-prefixed alias in reference server 1.30+ (custom attributes take precedence over aliases, and resolution checks custom attributes before default attributes); Chronos supports the per-namespace `custom_indexed_attribute_aliases` map from field name to alias with the same resolution order, reserves its system attribute names and does not allow custom attributes to shadow them. Legacy binary-checksum/build-ID attributes are deprecated upstream (still present in the v1.33.0 predefined whitelist; removal is a later-release claim not verifiable from the pinned clones): they are not propagated to new workflows, and Chronos does not expose them as system attributes and rejects queries using them unless a custom attribute of that name is registered. Reserved internal names `NamespaceId`, `Annotations`, `AnnotationsEncoding` and `CatalogTaskKey` (the legacy listing task key) are never user-queryable catalog attributes, cannot be registered as custom attributes and are rejected in filters. The namespace-division attribute is a real (internal low-cardinality keyword) attribute upstream — mentioning it disables the implicit division filter — but Chronos catalogs have no namespace divisions until Tier 3, so division filters/groupings are rejected as a documented divergence (DECISIONS §18); `BatchNamespace` and `BatchUser` are reserved batch metadata attributes that custom attributes cannot shadow. `ExecutionStatus` includes `Paused` for workflow pause in Chronos (the reference workflow-status table also lists `Paused`, while some reference status enumerations omit it; the discrepancy is recorded in `docs/PARITY_AUDIT.md`).

### E.2 Filter grammar

```
filter     = [ expr ] [ ORDER BY order { , order } ]
expr       = term { ( AND | OR ) term }
term       = [ NOT ] ( comparison | ( expr ) )
comparison = attr op value
           | attr BETWEEN value AND value
           | attr [ NOT ] IN ( value { , value } )
           | attr [ NOT ] STARTS_WITH string
           | attr IS [ NOT ] NULL
op         = = | != | > | >= | < | <=
order      = attr [ ASC | DESC ]
value      = string | number | bool | datetime | duration | NOW() [ ( + | - ) ( string | integer ) ]
```

- **Quoting and case:** attribute names matching `[A-Za-z0-9_]` may be bare; wrap any other attribute name in backticks. Keywords and operators are case-insensitive in expressions; system attribute names are case-sensitive. String literals use single or double quotes.
- **Operators by type:** Keyword supports `=`, `!=`, `<`, `>`, `<=`, `>=`, `IN`, `NOT IN`, `STARTS_WITH`, `NOT STARTS_WITH`, `BETWEEN`, `ORDER BY`. KeywordList supports `=`, `!=`, `IN`, `NOT IN`. Text supports `=` and `!=` (NOT of the `=` match) with word-level OR matching; it is not orderable and has no IN/BETWEEN/ranges: the query string is tokenized with the same rules as stored values and matches if any query token matches any indexed token (`Description = 'foobar'` matches `my-business-id-foobar`; `Description = 'processing-v2'` matches either token). Text cannot be used in `ORDER BY`. Bool supports `=` and `!=`. Int, Double and Datetime support comparisons, `IN`/`NOT IN`, and `BETWEEN`. `IS NULL` and `IS NOT NULL` apply to nullable attributes.
- **Partial string matching on Keyword:** `STARTS_WITH` matches a prefix, `NOT STARTS_WITH` excludes it, and `BETWEEN` over a prefix range can be used for suffix matching (`WorkflowId BETWEEN 'order-' AND 'order-~'`).
- **Datetime values:** an RFC 3339 string with optional nanoseconds (for example `2026-12-01T00:00:00.236-08:00`) or epoch nanoseconds. Time resolution is 1 microsecond on Postgres.
- **Relative time:** `NOW()` is case-insensitive and resolves once, when the first page of results is fetched; later pages of the same filter use that same instant. Only `+` and `-` are supported, the duration must be quoted, and duration units are lowercase `ns`, `us`/`µs`, `ms`, `s`, `m`, `h`, `d`; decimals are allowed (`'1.5h'`), units combine (`'1h30m'`), and an unquoted integer is nanoseconds. `NOW()` inside quotes is literal text. Example: `StartTime > NOW() - '24h'`; `ExecutionStatus = 'Failed' AND CloseTime > NOW() - '5m'`. Relative-time `NOW()` expressions require reference server 1.33+; Chronos supports them (rolling release: no version gating).
- **ExecutionDuration values:** integer nanoseconds, a Go-style duration (`'1h30m'`), or `'hh:mm:ss'`.
- **Default order:** `CloseTime DESC NULLS FIRST, StartTime DESC`.
- **Scope:** one namespace per query. Pagination uses opaque keyset cursors, and page size is capped at 1,000.
- **Counting:** `CountWorkflows` returns approximate counts (`CountWorkflowExecutions` in the reference, with the older `CountWorkflow` alias). `GROUP BY ExecutionStatus` returns a count per status (V04); the reference additionally groups by the namespace-division attribute (Chronos catalogs have no namespace divisions until Tier 3 shard leases — a division grouping/filter is rejected as a documented divergence, DECISIONS §18); the same applies to Direct Activity count.
- **Pending-activity filter (workflow-scoped):** within a workflow's pending-activity list, the filter accepts the workflow's pending-activity fields and the marker attribute `PauseInfo` (`PauseInfo IS NOT NULL` selects paused pending activities). This filter is never a namespace catalog query and cannot be combined with catalog filters.
- **Direct Activities** are listed with `ListActivities`, which returns Direct Activities only and supports the Direct Activity attributes. Workflow activities have no catalog row; find them through their workflow.
- **Postgres implementation:** typed custom attributes live in `jsonb` with a GIN index plus per-type expression indexes for ordering. Compile every filter through the parser into parameterized SQL.

---

