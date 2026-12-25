## Appendix C.

Envelope fields: `user_metadata` and event-group markers ride on the command/history-event envelopes, not inside individual attribute messages.
 Event Catalog

Every event has `event_id`, `event_time`, `event_type`, `version` and `task_id`, and may carry `event_group_markers` (explicit label, inbound event reference or inbound update reference), links, user metadata and the server-computed principal (type, name, optional opaque `authentication_context`). Section 5 abbreviates names by group; the full name adds the group prefix (`ExecutionStarted` is the workflow event, `ChildStarted` is `ChildWorkflowStarted`, and so on). Implement all of these.

| Event | Key attributes |
| --- | --- |
| ExecutionStarted | workflow\_type, task\_queue, input, execution, run and task timeouts, attempt, retry\_policy, cron\_schedule, first\_task\_backoff, parent (namespace, workflow\_id, run\_id, initiated\_event\_id), root execution, continued\_from\_run\_id, original and first run IDs, annotations, indexed\_attributes, header, identity, inherited build, build override, priority, completion callbacks, links, virtual\_time\_config, virtual\_time\_state\_propagation (initial skipped duration, fast-forward target time, initial skip count), propagated bridge serialization context |
| ExecutionCompleted | result, workflow\_task\_completed\_event\_id, new\_run\_id |
| ExecutionFailed | failure, retry\_state, workflow\_task\_completed\_event\_id, new\_run\_id |
| ExecutionTimedOut | retry\_state, new\_run\_id |
| ExecutionCancelRequested | cause/reason, external\_initiated\_event\_id, external execution, identity |
| ExecutionCanceled | details, workflow\_task\_completed\_event\_id |
| ExecutionTerminated | reason, details, identity; termination may target first execution run ID |
| ExecutionRolledOver | new\_run\_id, workflow\_type, task\_queue, input, timeouts, backoff\_start\_interval, initiator (workflow, retry, cron), failure, last\_completion\_result, header, annotations, indexed\_attributes, inherit\_build, initial behavior |
| ExecutionSignaled | signal\_name, input, identity, header, external execution, skip\_generate\_workflow\_task, links |
| ExecutionPaused, ExecutionUnpaused | identity, reason, request\_id |
| ExecutionOptionsUpdated | build\_override (behavior, release, build) or unset\_build\_override flag, priority, attached\_request\_id, attached\_completion\_callbacks, virtual\_time\_config, virtual\_time\_config\_updated, identity |
| ExecutionVirtualTimeTransitioned | target\_time, disabled\_after\_fast\_forward, wall\_clock\_time (event type number 60; appended for each virtual-time skip) |
| AnnotationsModified | upserted annotations; an empty payload value deletes the key |
| IndexedAttributesUpserted | indexed\_attributes, workflow\_task\_completed\_event\_id |
| UpdateAdmitted | request (including request ID, completion callbacks, links and propagated bridge serialization context), origin (reapplied by reset or replication) |
| UpdateAccepted | protocol\_instance\_id, accepted\_request\_message\_id, sequencing event ID, request (including completion callbacks, links and propagated bridge serialization context; attachment references live in callback state/links, not in the event attributes) |
| UpdateCompleted | meta (update ID, identity), accepted\_event\_id, outcome (success or failure); attached update completion callbacks fire on the terminal outcome |
| WorkflowTaskScheduled | task\_queue (normal or affinity), start\_to\_close\_timeout, attempt; speculative tasks may hold this event only in memory until converted to normal |
| WorkflowTaskStarted | scheduled\_event\_id, identity, request\_id, suggest\_rollover, suggest\_rollover\_reasons, target\_build\_changed, history\_size\_bytes, build redirect counter, session\_info (`exclusive_worker`, `worker_queue` when bound to a session worker) |
| WorkflowTaskCompleted | scheduled and started IDs, identity, SDK metadata (name, version, used flags), metering, release, build, versioning behavior |
| WorkflowTaskTimedOut | scheduled and started IDs, timeout\_type (reset linkage belongs to `WorkflowTaskFailed`, not this event) |
| WorkflowTaskFailed | scheduled and started IDs, cause, failure, identity, reset linkage (base\_run\_id, new\_run\_id, fork\_event\_version) |
| ActivityScheduled | activity\_id, activity\_type, task\_queue, header, input, four timeouts, retry\_policy, workflow\_task\_completed\_event\_id, use\_workflow\_build, priority, session\_placement (`workflow_session` or unset) |
| ActivityStarted | scheduled\_event\_id, identity, request\_id, attempt, last\_failure |
| ActivityCompleted | result, scheduled and started IDs, identity |
| ActivityFailed | failure, scheduled and started IDs, identity, retry\_state |
| ActivityTimedOut | failure, scheduled and started IDs, retry\_state |
| ActivityCancelRequested | scheduled\_event\_id, workflow\_task\_completed\_event\_id |
| ActivityCanceled | details, latest\_cancel\_requested\_event\_id, scheduled and started IDs, identity |
| ActivityPropertiesUpdated | scheduled\_event\_id, new retry policy (attempt count kept). This catalog event exists for compatibility with external property changes; normal activity pause, unpause, reset and option updates emit no history event |
| TimerStarted | timer\_id, start\_to\_fire\_timeout, workflow\_task\_completed\_event\_id |
| TimerFired | timer\_id, started\_event\_id |
| TimerCanceled | timer\_id, started\_event\_id, workflow\_task\_completed\_event\_id, identity |
| ChildWorkflowStartInitiated | namespace, workflow\_id, workflow\_type, task\_queue, input, timeouts, parent\_close\_policy, control, workflow\_task\_completed\_event\_id, id\_reuse\_policy, retry\_policy, cron\_schedule, header, annotations, indexed\_attributes, inherit\_build, priority, virtual\_time\_config, virtual\_time\_state\_propagation |
| ChildWorkflowStartFailed | cause, workflow\_id, workflow\_type, initiated\_event\_id, control |
| ChildWorkflowStarted | initiated\_event\_id, execution, workflow\_type, header |
| ChildWorkflowCompleted | result, initiated and started IDs |
| ChildWorkflowFailed, ChildWorkflowTimedOut | failure, retry\_state, initiated and started IDs |
| ChildWorkflowCanceled | details, initiated and started IDs |
| ChildWorkflowTerminated | initiated and started IDs |
| ExternalCancelInitiated | namespace, execution, control, child\_workflow\_only, reason |
| ExternalCancelFailed | cause, initiated\_event\_id |
| ExternalCancelRequested | initiated\_event\_id, execution |
| ExternalSignalInitiated | namespace, execution, signal\_name, input, control, child\_workflow\_only, header |
| ExternalSignalFailed | cause, initiated\_event\_id |
| ExternalSignaled | initiated\_event\_id, execution |
| BridgeCallScheduled | endpoint, endpoint\_id, service, call, input, schedule\_to\_close\_timeout, schedule\_to\_start\_timeout, start\_to\_close\_timeout, headers, request\_id, workflow\_task\_completed\_event\_id |
| BridgeCallStarted | scheduled\_event\_id, operation\_token, request\_id |
| BridgeCallCompleted | result, scheduled ID, request\_id |
| BridgeCallFailed, BridgeCallCanceled | failure, scheduled ID |
| BridgeCallTimedOut | failure wrapping canceled-failure info, scheduled ID |
| BridgeCallCancelRequested | scheduled\_event\_id (requested), workflow\_task\_completed\_event\_id |
| BridgeCallCancelRequestCompleted, BridgeCallCancelRequestFailed | scheduled\_event\_id (requested), completion event ID (no failure on completed) |
| MarkerRecorded | marker name (`VersionGate`, `RecordedEffect`, `RefreshableEffect`, `InlineActivity`), details, header, failure |

Updates that are rejected by a validator produce no event. Activity pause, unpause, reset and option updates produce no event (state is in mutable state); activity-rule-triggered pause likewise produces no event and records a rule source in `PauseInfo`. An update request can carry completion callbacks and links (W30); the callbacks are attached at update acceptance or on attachment to an already admitted/accepted update, their attachment event reference is retained, and the completion callback's link points to that attachment event. Rejection of an update by a validator stores the rejection failure and still fires attached callbacks; workflow close/rollover fires any remaining attached callbacks. A Direct Activity (A11) has no event history: it is a mutable-state record with principal fields, pause and reset state, callbacks/links and terminal status. A Direct bridge call (T14) has no event history either; its callbacks (of kind `bridge` or `bridgeHandler`), links and states live in its record and are exposed by describe. Event group markers are attached to events generated by workflow commands and are not a standalone event type; an update handler's implicit inbound-update marker references the update ID because its acceptance event ID is not known while the task runs.

---

**Enum compatibility and legacy mappings.** `UpdateRejectedCompatibility` exists in the event-type enumeration but is never written to history: a validator rejection is returned in the update response and stored on the update record so attached callbacks fire, while history records `UpdateAdmitted`, `UpdateAccepted` and `UpdateCompleted` only. `AnnotationsModifiedExternallyCompatibility` is the compatibility enum for legacy external workflow-property modification; normal workflow commands emit `AnnotationsModified`, and execution-option changes emit `ExecutionOptionsUpdated` or rollover/start events as applicable. `ActivityPropertiesUpdated` is the compatibility catalog event for externally modified activity properties (new retry policy, attempt count kept); normal activity pause, unpause, reset and update-options emit no history event, and the compatibility value is recorded only for that external compatibility path. `ExecutionVirtualTimeTransitioned` is event type 60. The complete enum values, including reserved sentinel 0, are listed in C.1.

<!-- BEGIN GENERATED C.1 EVENT TYPES -->
### C.1 Complete event type enumeration

All 61 event-type enum values from the pinned API are listed with their Chronos event name and number. Descriptions and attributes of the events used in history are in the table above. `UpdateRejectedCompatibility` is never written to history; `AnnotationsModifiedExternallyCompatibility` and `ActivityPropertiesUpdated` are compatibility-only entries whose product behavior is described above and in section 7.15/7.16; event 60 is the virtual-time transition.

| # | Event | Note |
| --- | --- | --- |
| 0 | `Unspecified` | Reserved enum sentinel; never emitted in history. |
| 1 | `ExecutionStarted` |  |
| 2 | `ExecutionCompleted` |  |
| 3 | `ExecutionFailed` |  |
| 4 | `ExecutionTimedOut` |  |
| 5 | `WorkflowTaskScheduled` |  |
| 6 | `WorkflowTaskStarted` |  |
| 7 | `WorkflowTaskCompleted` |  |
| 8 | `WorkflowTaskTimedOut` |  |
| 9 | `WorkflowTaskFailed` |  |
| 10 | `ActivityScheduled` |  |
| 11 | `ActivityStarted` |  |
| 12 | `ActivityCompleted` |  |
| 13 | `ActivityFailed` |  |
| 14 | `ActivityTimedOut` |  |
| 15 | `ActivityCancelRequested` |  |
| 16 | `ActivityCanceled` |  |
| 17 | `TimerStarted` |  |
| 18 | `TimerFired` |  |
| 19 | `TimerCanceled` |  |
| 20 | `ExecutionCancelRequested` |  |
| 21 | `ExecutionCanceled` |  |
| 22 | `ExternalCancelInitiated` |  |
| 23 | `ExternalCancelFailed` |  |
| 24 | `ExternalCancelRequested` |  |
| 25 | `MarkerRecorded` |  |
| 26 | `ExecutionSignaled` |  |
| 27 | `ExecutionTerminated` |  |
| 28 | `ExecutionRolledOver` |  |
| 29 | `ChildWorkflowStartInitiated` |  |
| 30 | `ChildWorkflowStartFailed` |  |
| 31 | `ChildWorkflowStarted` |  |
| 32 | `ChildWorkflowCompleted` |  |
| 33 | `ChildWorkflowFailed` |  |
| 34 | `ChildWorkflowCanceled` |  |
| 35 | `ChildWorkflowTimedOut` |  |
| 36 | `ChildWorkflowTerminated` |  |
| 37 | `ExternalSignalInitiated` |  |
| 38 | `ExternalSignalFailed` |  |
| 39 | `ExternalSignaled` |  |
| 40 | `IndexedAttributesUpserted` |  |
| 41 | `UpdateAccepted` |  |
| 42 | `UpdateRejectedCompatibility` | Compatibility enum value only; validator rejections produce no event and are returned in the update response and stored on the update record so attached callbacks can fire. |
| 43 | `UpdateCompleted` |  |
| 44 | `AnnotationsModifiedExternallyCompatibility` | Compatibility enum value for legacy external workflow-property modification; normal property changes use `AnnotationsModified` and execution options updates. |
| 45 | `ActivityPropertiesUpdated` | Compatibility catalog event for external activity-property changes; normal activity pause, unpause, reset and update-options emit no history event. |
| 46 | `AnnotationsModified` |  |
| 47 | `UpdateAdmitted` |  |
| 48 | `BridgeCallScheduled` |  |
| 49 | `BridgeCallStarted` |  |
| 50 | `BridgeCallCompleted` |  |
| 51 | `BridgeCallFailed` |  |
| 52 | `BridgeCallCanceled` |  |
| 53 | `BridgeCallTimedOut` |  |
| 54 | `BridgeCallCancelRequested` |  |
| 55 | `ExecutionOptionsUpdated` |  |
| 56 | `BridgeCallCancelRequestCompleted` |  |
| 57 | `BridgeCallCancelRequestFailed` |  |
| 58 | `ExecutionPaused` |  |
| 59 | `ExecutionUnpaused` |  |
| 60 | `ExecutionVirtualTimeTransitioned` | Event type 60; appended for each virtual-time skip with target time, disabled-after-fast-forward flag and wall-clock time. |
<!-- END GENERATED C.1 EVENT TYPES -->
