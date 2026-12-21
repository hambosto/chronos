## Appendix D. Command Catalog and Failure Causes

### D.1 Commands

A workflow task completion carries zero or more commands. Every command may carry `event_group_markers` (plus an implicit inbound-update marker for update-handler commands); the server copies them to the resulting event. The engine validates each command.

| Command | Key attributes and rules |
| --- | --- |
| ScheduleActivity | activity\_id (unique per run), activity\_type, task\_queue, header, input, timeouts, retry\_policy, priority, use\_workflow\_build, session\_placement (`workflow_session` requires equal activity and workflow task queues, otherwise `BadScheduleActivityAttributes`). Fails if neither start-to-close nor schedule-to-close is set, the ID is a duplicate, or the input exceeds the payload limit |
| RequestCancelActivity | scheduled\_event\_id |
| StartTimer | timer\_id (unique per run), start\_to\_fire\_timeout, user\_metadata |
| CancelTimer | timer\_id |
| CompleteWorkflow | result (payload limit applies) |
| FailWorkflow | failure (size limit applies) |
| CancelWorkflow | details |
| Rollover | workflow\_type, task\_queue, input, timeouts, backoff\_start\_interval, retry\_policy, initiator, failure, last\_completion\_result, header, annotations, indexed\_attributes, inherit\_build, initial behavior. Every indexed attribute must be registered |
| StartChildWorkflow | namespace, workflow\_id, workflow\_type, task\_queue, input, timeouts, parent\_close\_policy, control, id\_reuse\_policy, retry\_policy, cron\_schedule, header, annotations, indexed\_attributes, inherit\_build, priority. A task cannot both start a child and request its cancellation |
| RequestCancelExternal | namespace, workflow\_id, run\_id, control, child\_workflow\_only, reason |
| SignalExternal | namespace, execution, signal\_name, input, control, child\_workflow\_only, header |
| RecordMarker | marker\_name (required), details, header, failure |
| UpsertIndexedAttributes | indexed\_attributes (registered, typed, within limits) |
| ModifyAnnotations | upserted annotations (size-limited); an empty payload value deletes the key; merges with existing annotations |
| UpdateResponse | carries the update protocol messages: acceptance, rejection and response, each with a message ID and sequencing event ID |
| UpdateProtocol | ordered update protocol message batch; sequencing event ID keeps update messages ordered relative to workflow commands |
| ScheduleBridgeCall | endpoint (must exist), service, call, input, schedule\_to\_close\_timeout, headers; pending bridge calls limited to 30 (there is no cancellation-type field on this command) |
| RequestCancelBridgeCall | scheduled\_event\_id |

### D.2 Workflow task failure causes

The engine records `WorkflowTaskFailed` with one of these causes, retries the task, and keeps the execution open unless stated otherwise. The latest causes also feed the `ReportedProblems` indexed attribute (format `category=<category> cause=<cause>`).

- **Bad command attributes:** BadCancelTimerAttributes, BadCancelWorkflowAttributes, BadCompleteWorkflowAttributes, BadRolloverAttributes, BadFailWorkflowAttributes, BadModifyAnnotationsAttributes, BadRecordMarkerAttributes, BadRequestCancelActivityAttributes, BadRequestCancelExternalAttributes, BadRequestCancelBridgeCallAttributes, BadScheduleActivityAttributes, BadScheduleBridgeCallAttributes, BadIndexedAttributes, BadSignalInputSize, BadSignalExternalAttributes, BadStartChildAttributes, BadStartTimerAttributes, BadUpdateMessage.
- **Duplicate IDs:** ScheduleActivityDuplicateId, StartTimerDuplicateId.
- **Pending limits:** PendingActivitiesLimitExceeded (2,000), PendingChildrenLimitExceeded (2,000), PendingBridgeCallsLimitExceeded (30), PendingCancelRequestsLimitExceeded (2,000), PendingSignalsLimitExceeded (2,000).
- **Size limits:** GrpcMessageTooLarge (non-paginated completion over 4 MiB: the engine terminates the execution because replay would produce the same request), RequestTooLarge (per-workflow pagination buffer overflow clears the buffer, fails the workflow task with this cause and terminates the execution on attempt 1; on a later attempt the server returns `InvalidArgument` without recording failure or termination and the task times out. The SDK proactively sends a task failure with this cause when paginated command bytes exceed the advertised namespace completion size limit, only on attempt 1; later attempts time out), PayloadsTooLarge (the execution stays open).
- **Payload offload:** OffloadFailure (payload offload upload or download failed during task completion or execution; the task fails and retries; maps the reference external-storage failure cause `EXTERNAL_STORAGE_FAILURE`; the resulting failure has application-error type `ExternalStorageError` and the failed-task metric reason `ExternalStorageError`).
- **Workflow code and worker:** NonDeterministicError, WorkerUnhandledFailure, UnhandledCommand (events such as signals arrived while the task was closing the workflow; the engine fails the task, schedules a new one that includes the events, and rejects new signals as busy meanwhile), UnhandledUpdate (defined for completeness; the current server never fails a workflow task with this cause, because updates are rejected through their own protocol path), BadBuild (the worker’s binary/build is marked bad), Unspecified.
- **Caused by the service:** ResetWorkflow, ResetAffinityQueue (next task goes to the normal queue), FailoverCloseCommand, ForceCloseCommand, FeatureDisabled, WorkflowPauseRequestedBeforeTaskStarted (a pause requested while a workflow task is scheduled but not yet started fails that task; the task attempt is reset so unpause creates a normal immediate task).
- **Activity task failure causes:** PayloadsTooLarge, OffloadFailure, ActivityWorkerUnhandledFailure (plus the unspecified sentinel).
- **Child workflow start, cancel-external and signal-external failure causes:** WorkflowAlreadyExists, NamespaceNotFound, InvalidVersioningOverride; ExternalWorkflowExecutionNotFound, NamespaceNotFound; ExternalWorkflowExecutionNotFound, NamespaceNotFound, SignalCountLimitExceeded.
- **Complete catalog:** every enum value from the pinned API, including sentinels and these corrected additions, is listed in D.4 and D.5 below.

**Transient completion errors:** `CompletionBufferLost` (API detail `WorkflowTaskCompletionBufferLostFailure`) is returned by paginated workflow-task completion when a page is missing or gapped, the workflow task/attempt/version is wrong, or the completion buffer was lost or hit process/namespace admission/memory limits. It consumes no history event and no task attempt; the SDK resends all pages from page 0 with backoff. It is not recorded as a `WorkflowTaskFailed` event.

### D.3 Resource exhaustion causes

The gateway returns `ResourceExhausted` with one of these causes. SDKs retry automatically.

`ActionsPerSecondLimit`, `BusyWorkflow` (lock wait timed out, signal arrived while a closing task retries, or an update arrived while the workflow rolled over), `CircuitBreakerOpen`, `ConcurrentLimit` (too many concurrent requests such as polls), `OperationsLimit`, `PersistenceLimit`, `PersistenceStorageLimit`, `RequestsPerSecondLimit`, `SystemOverloaded`, `ReleaseLimits` (maximum releases per namespace or builds per release, including a 101st build when none can be garbage-collected), `BandwidthLimit`, `CallerRpsLimit`, `ShardPersistenceLimit`, `QuotaExceeded` (Chronos X14 quota), `Unspecified`. Resource-exhaustion scopes are `Namespace` and `System`. The complete cause/scope catalog with numbers is in D.5.

---

<!-- BEGIN GENERATED D.4 D.6 ENUMS AND FAILURES -->
### D.4 Complete command type enumeration

All 18 command-type enum values from the pinned API are listed with their Chronos command name and number; number 15 is not present in the pinned enum. `UpdateResponse` in D.1 is the single-message internal form of the one `UpdateProtocol` wire command type, not a separate enum value. Attribute and validation rules for the commands are in D.1.

| # | Command | Note |
| --- | --- | --- |
| 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| 1 | `ScheduleActivity` |  |
| 2 | `RequestCancelActivity` |  |
| 3 | `StartTimer` |  |
| 4 | `CompleteWorkflow` |  |
| 5 | `FailWorkflow` |  |
| 6 | `CancelTimer` |  |
| 7 | `CancelWorkflow` |  |
| 8 | `RequestCancelExternal` |  |
| 9 | `RecordMarker` |  |
| 10 | `Rollover` |  |
| 11 | `StartChildWorkflow` |  |
| 12 | `SignalExternal` |  |
| 13 | `UpsertIndexedAttributes` | Upserts registered typed indexed attributes. |
| 14 | `UpdateProtocol` | Wire protocol-message command; Chronos models its messages with the `UpdateResponse` (one acceptance, rejection or response) and `UpdateProtocol` (ordered batch) internal forms in D.1, both mapped to this single wire command type in T10. |
| 16 | `ModifyAnnotations` | Merges annotations; an empty payload value deletes the key. |
| 17 | `ScheduleBridgeCall` | Schedules a bridge operation call. |
| 18 | `RequestCancelBridgeCall` | Requests cancellation of a scheduled bridge call. |

### D.5 Complete failure-cause and resource-exhaustion catalog

Every workflow-task, activity-task, child-workflow-start, cancel-external and signal-external failure cause and every gateway resource-exhaustion cause and scope from the pinned API is listed by category, number and Chronos name. The workflow-task, activity, child-start and signal-external additions recorded as corrected in the audit are included here; the workflow-task cause `WorkflowPauseRequestedBeforeTaskStarted` is emitted when a pause is requested while a workflow task is scheduled but not yet started, and the task is recreated fresh on unpause.

| Category | # | Cause | Note |
| --- | --- | --- | --- |
| Workflow task failure cause | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Workflow task failure cause | 1 | `UnhandledCommand` |  |
| Workflow task failure cause | 2 | `BadScheduleActivityAttributes` |  |
| Workflow task failure cause | 3 | `BadRequestCancelActivityAttributes` |  |
| Workflow task failure cause | 4 | `BadStartTimerAttributes` |  |
| Workflow task failure cause | 5 | `BadCancelTimerAttributes` |  |
| Workflow task failure cause | 6 | `BadRecordMarkerAttributes` |  |
| Workflow task failure cause | 7 | `BadCompleteWorkflowAttributes` |  |
| Workflow task failure cause | 8 | `BadFailWorkflowAttributes` |  |
| Workflow task failure cause | 9 | `BadCancelWorkflowAttributes` |  |
| Workflow task failure cause | 10 | `BadRequestCancelExternalAttributes` |  |
| Workflow task failure cause | 11 | `BadRolloverAttributes` |  |
| Workflow task failure cause | 12 | `StartTimerDuplicateId` |  |
| Workflow task failure cause | 13 | `ResetAffinityQueue` |  |
| Workflow task failure cause | 14 | `WorkerUnhandledFailure` |  |
| Workflow task failure cause | 15 | `BadSignalExternalAttributes` |  |
| Workflow task failure cause | 16 | `BadStartChildAttributes` |  |
| Workflow task failure cause | 17 | `ForceCloseCommand` |  |
| Workflow task failure cause | 18 | `FailoverCloseCommand` |  |
| Workflow task failure cause | 19 | `BadSignalInputSize` |  |
| Workflow task failure cause | 20 | `ResetWorkflow` |  |
| Workflow task failure cause | 21 | `BadBuild` |  |
| Workflow task failure cause | 22 | `ScheduleActivityDuplicateId` |  |
| Workflow task failure cause | 23 | `BadIndexedAttributes` |  |
| Workflow task failure cause | 24 | `NonDeterministicError` |  |
| Workflow task failure cause | 25 | `BadModifyAnnotationsAttributes` |  |
| Workflow task failure cause | 26 | `PendingChildrenLimitExceeded` |  |
| Workflow task failure cause | 27 | `PendingActivitiesLimitExceeded` |  |
| Workflow task failure cause | 28 | `PendingSignalsLimitExceeded` |  |
| Workflow task failure cause | 29 | `PendingCancelRequestsLimitExceeded` |  |
| Workflow task failure cause | 30 | `BadUpdateMessage` |  |
| Workflow task failure cause | 31 | `UnhandledUpdate` |  |
| Workflow task failure cause | 32 | `BadScheduleBridgeCallAttributes` |  |
| Workflow task failure cause | 33 | `PendingBridgeCallsLimitExceeded` |  |
| Workflow task failure cause | 34 | `BadRequestCancelBridgeCallAttributes` |  |
| Workflow task failure cause | 35 | `FeatureDisabled` |  |
| Workflow task failure cause | 36 | `GrpcMessageTooLarge` |  |
| Workflow task failure cause | 37 | `PayloadsTooLarge` |  |
| Workflow task failure cause | 38 | `OffloadFailure` |  |
| Workflow task failure cause | 39 | `WorkflowPauseRequestedBeforeTaskStarted` | A pause requested while a workflow task is scheduled but not yet started fails that task; the task attempt is reset so unpause creates a normal immediate task. |
| Workflow task failure cause | 40 | `RequestTooLarge` |  |
| Activity task failure cause | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Activity task failure cause | 1 | `PayloadsTooLarge` | Corrected in this pass: added to the catalog. |
| Activity task failure cause | 2 | `OffloadFailure` | Corrected in this pass: added to the catalog. |
| Activity task failure cause | 3 | `ActivityWorkerUnhandledFailure` | Corrected in this pass: added to the catalog. |
| Child workflow start failure cause | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Child workflow start failure cause | 1 | `WorkflowAlreadyExists` | Corrected in this pass: added to the catalog. |
| Child workflow start failure cause | 2 | `NamespaceNotFound` | Corrected in this pass: added to the catalog. |
| Child workflow start failure cause | 3 | `InvalidVersioningOverride` | Child start fails when the versioning override structure is invalid. |
| Cancel-external failure cause | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Cancel-external failure cause | 1 | `ExternalWorkflowExecutionNotFound` | Corrected in this pass: added to the catalog. |
| Cancel-external failure cause | 2 | `NamespaceNotFound` | Corrected in this pass: added to the catalog. |
| Signal-external failure cause | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Signal-external failure cause | 1 | `ExternalWorkflowExecutionNotFound` | Corrected in this pass: added to the catalog. |
| Signal-external failure cause | 2 | `NamespaceNotFound` | Corrected in this pass: added to the catalog. |
| Signal-external failure cause | 3 | `SignalCountLimitExceeded` | External signal fails when the target execution signal count limit is exceeded. |
| Resource-exhaustion cause | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Resource-exhaustion cause | 1 | `RequestsPerSecondLimit` |  |
| Resource-exhaustion cause | 2 | `ConcurrentLimit` |  |
| Resource-exhaustion cause | 3 | `SystemOverloaded` |  |
| Resource-exhaustion cause | 4 | `PersistenceLimit` |  |
| Resource-exhaustion cause | 5 | `BusyWorkflow` |  |
| Resource-exhaustion cause | 6 | `ActionsPerSecondLimit` |  |
| Resource-exhaustion cause | 7 | `PersistenceStorageLimit` |  |
| Resource-exhaustion cause | 8 | `CircuitBreakerOpen` |  |
| Resource-exhaustion cause | 9 | `OperationsLimit` |  |
| Resource-exhaustion cause | 10 | `ReleaseLimits` |  |
| Resource-exhaustion cause | 11 | `BandwidthLimit` | Resource-exhaustion cause added in this pass. |
| Resource-exhaustion cause | 12 | `CallerRpsLimit` | Resource-exhaustion cause added in this pass. |
| Resource-exhaustion cause | 13 | `ShardPersistenceLimit` | Resource-exhaustion cause added in this pass. |
| Resource-exhaustion scope | 0 | `Unspecified` | Reserved enum sentinel; never emitted. |
| Resource-exhaustion scope | 1 | `Namespace` |  |
| Resource-exhaustion scope | 2 | `System` |  |

### D.6 Typed API error details catalog

The 20 typed error-detail messages returned alongside Connect status errors are listed below. Each detail carries the structured fields of its message; `WorkflowTaskCompletionBufferLostFailure` is the transient pagination detail from Q16 and `MultiOperationExecutionFailure` carries per-operation failures for update-or-start.

| Error detail | Purpose |
| --- | --- |
| `NotFoundFailure` | Typed API error detail with message-specific structured fields. |
| `WorkflowExecutionAlreadyStartedFailure` | ID, namespace or execution conflict on a create/start request. |
| `NamespaceNotActiveFailure` | Namespace state, activity, availability or lookup failure. |
| `NamespaceUnavailableFailure` | Namespace state, activity, availability or lookup failure. |
| `NamespaceInvalidStateFailure` | Namespace state, activity, availability or lookup failure. |
| `NamespaceNotFoundFailure` | Namespace state, activity, availability or lookup failure. |
| `NamespaceAlreadyExistsFailure` | ID, namespace or execution conflict on a create/start request. |
| `ClientVersionNotSupportedFailure` | Typed API error detail with message-specific structured fields. |
| `ServerVersionNotSupportedFailure` | Typed API error detail with message-specific structured fields. |
| `CancellationAlreadyRequestedFailure` | Typed API error detail with message-specific structured fields. |
| `QueryFailedFailure` | Query rejected or failed with a reject condition or worker failure. |
| `PermissionDeniedFailure` | Typed API error detail with message-specific structured fields. |
| `ResourceExhaustedFailure` | Structured resource-exhaustion cause and scope. |
| `SystemWorkflowFailure` | Typed API error detail with message-specific structured fields. |
| `WorkflowNotReadyFailure` | Typed API error detail with message-specific structured fields. |
| `NewerBuildExistsFailure` | Typed API error detail with message-specific structured fields. |
| `MultiOperationExecutionFailure` | Per-operation failure detail for update-or-start (W19). |
| `ActivityExecutionAlreadyStartedFailure` | ID, namespace or execution conflict on a create/start request. |
| `BridgeOperationExecutionAlreadyStartedFailure` | ID, namespace or execution conflict on a create/start request. |
| `WorkflowTaskCompletionBufferLostFailure` | Transient completion-pagination buffer/page loss (Q16). |
<!-- END GENERATED D.4 D.6 ENUMS AND FAILURES -->
