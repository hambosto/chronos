## Appendix A. Limits and Defaults

Every value is a dynamic configuration key (D01) with this default. Warning thresholds log a warning and set a flag. Error thresholds reject the operation or fail the task. Payload-size caps apply in pipeline order and never stack ambiguously: (1) transport — the 4 MiB single-API-request hard cap bounds the whole RPC message; (2) converter/codec — after decode, each individual payload is measured against the warn 512 KiB / error 2 MiB single-payload limits (an over-limit inline payload is rejected here and never reaches offload); (3) offload — payloads at/over the offload threshold (section 9.4: 256 KiB default) are stored behind claims instead of inline, so the 2 MiB inline error does not fire for offloaded bytes, while the retrieved/offloaded payload ceiling (50 MiB, offload row below) bounds the stored object itself; a payload that is both inline-required (no offload driver configured) and over 2 MiB fails at step 2. Engine-transaction 4 MiB bounds the event+task write set of one transaction, independent of the transport cap.

| Limit | Default |
| --- | --- |
| Single payload size | warn at 512 KiB, error at 2 MiB (per payload; configurable) |
| Single API request message | 4 MiB hard cap |
| One engine transaction (all events and tasks written together) | 4 MiB |
| History size | warn at 10 MiB, error at 50 MiB (the execution is terminated) |
| History event count | warn at 10,240, error at 51,200 (the execution is terminated) |
| Total updates recorded in history per execution | 2,000 (new update rejected above; execution continues) |
| Signals received per execution | 10,000 (new signal rejected above; execution continues) |
| In-flight updates per execution | 10 |
| Pending activities per workflow | 2,000 |
| Pending child workflows per workflow | 2,000 |
| Pending outgoing signals to other workflows | 2,000 |
| Pending outgoing cancel requests to other workflows | 2,000 |
| Pending bridge calls per workflow | 30 (documented default; no `bridge`/`pending` dynamic-config key exists at the pinned v1.33.0 snapshot — `common/dynamicconfig/constants.go` searched: hits only QPS/links/cache lines — so the earlier "newer source 2,000" note is unverified at the pin and Chronos keeps the documented 30; see DECISIONS audit entry) |
| Completion callbacks attached per workflow | 32 (`system.maxCallbacksPerWorkflow` default 32; allowed update kinds default `[bridge]`, `workflow.enabledCallbackKinds`) |
| Completion callbacks per Direct Activity or Direct bridge call | 2,000 max and 2 MiB total per execution (`callback.maxPerExecution` 2,000; `callback.totalMaxSizePerExecution` 2 MiB); callback URL at most 1,000 bytes; accumulated callback headers at most 8 KiB; Direct Activity callback kinds default `[bridge]` (`activity.enabledCallbackKinds`) when `activity.enableCallbacks` is true |
| Callback source context and total callback size | 1 MiB per callback (`callback.bridgeHandler.sourceContext.maxSize`); 2 MiB total per execution; callback request timeout 10 seconds; bridge handler callback kinds off by default (`bridge.enabledCallbackKinds` default empty; adding `bridgeHandler` enables worker callbacks; standalone bridge calls enabled by default by `bridge.enableStandalone`) |
| Bridge operation handler and completion callbacks (T35, T36) | handler deadline 10 seconds; at most one async backing per invocation; one signal per invocation through the bridge-aware workflow client; query-backed sync operations require reference server 1.33.0; update-backed operations require 1.32.0 and update cancellation returns `NOT_IMPLEMENTED`; handler validation errors return retryable `INTERNAL`; Direct Activity backing requires activity ID plus start-to-close or schedule-to-close timeout; callback target same namespace only with task queue/service/operation; callback notification returns empty acknowledgement; at-least-once delivery |
| Event groups (W32) | explicit group ID nonempty and stored verbatim (never codec-encoded); label decoded text at most 400 bytes default; explicit/per-command groups additive with first-ID-wins; update handler implicit `inbound-update:<updateID>` group replaces ambient explicit scope; no limit on event type or dedicated capability field |
| Links | at most 10 links per API request; 4,000 bytes per link; at most 2,000 links and 2 MiB total per Direct Activity or Direct bridge call |
| Activity rules (W28) | 10 rules per namespace by default (`frontend.maxWorkflowRulesPerNamespace`=10 reference key; Chronos product spelling `rule.maxActivityRulesPerNamespace`); feature flag default false |
| Virtual time (W29) | workflow and schedule feature flags both default false; default max skips per session 200; maximum accumulated skipped duration 10 years (3,650 days); fast-forward duration must be positive and below the accumulated cap; schedule enabling requires a bounded fast-forward |
| Worker settings (Q14) | feature flag default true; workflow cache size and simple (`max_pollers`) or autoscaling (`min_pollers` >= 1, `max_pollers` >= min, `initial_pollers` between min and max) poller behavior |
| Namespace soft delete and restore (N09) | soft-delete flag `frontend.enableNamespaceSoftDelete` default false (Chronos-product key: no v1.33.0 server setting exists — the pinned server handler is unimplemented; API fields only); restore convergence wait 5s (`frontend.namespaceRestoreConvergenceWait`), convergence poll 200ms; restore job page size 1,000; refresh rate 100 requests/second (`worker.namespaceRestoreRefreshRPS`); refresh concurrency 20 (`worker.namespaceRestoreRefreshConcurrency`); activity heartbeat timeout 1 minute with heartbeat checkpoint every 15 seconds and after each page; refresh activity retry initial 10s, coefficient 1.7, max 5m; per-cluster refresh retry 1s doubling to max 1m; one restore record per namespace |
| Session workers (Q15) | single-session flag `frontend.enableSingleSessionWorkers` default false; multi-session flag `frontend.enableMultiSessionWorkers` default false; single-session loaded queues cluster-wide limit 1,000 per namespace (`matching.maxLoadedSingleSessionQueuesGlobal`, divided by node count rounded down per node, non-positive disables); dead multi-session queue drain max 100 requests/second (`matching.sessionWorkerQueueDrainMaxRatePerSecond`); exclusive single-session binding is never replaced and is cleared only for reported bound-worker loss; bound workflows' affinity schedule-to-start timeout equals the workflow run timeout; a failed drain is not retried |
| Completion pagination (Q16) | flag `history.enableWorkflowTaskCompletionPagination` default false; 0-indexed pages, max 1,024 pages; intermediate page requires at least one command; per-workflow buffer 40 MiB (`history.workflowTaskCompletionBufferSizeLimit`, 0 disables per-workflow limit), process total 1 GiB (`history.workflowTaskCompletionBufferTotalSizeLimit`, 0 disables), namespace share 0.5 (`history.workflowTaskCompletionBufferNamespaceRatio`), new-pagination admission ratio 0.75 (`history.workflowTaskCompletionBufferNewPaginationRatio`, values outside `(0,1]` treated as 1); non-paginated request cap 4 MiB; per-workflow overflow clears buffer, fails task with `RequestTooLarge` and terminates only on attempt 1 (later attempts return `InvalidArgument` and time out); SDK page cap 3.5 MiB, at most 3 concurrent intermediate pages, buffer-lost retry 100ms doubling capped 5s |
| Speculative workflow tasks (W31) | in-memory schedule-to-start timeout 5s on normal/session queues and affinity queue schedule-to-start timeout on affinity queues; in-memory start-to-close timeout = workflow task timeout (default 10s, extended on retry attempts by workflow task retry backoff); discard allowed only for no commands/force-new/heartbeat and only update rejections; without capability discard only when no interleaved events beyond last completed started event + 2; with capability commit when extra interleaved events exceed `history.discardSpeculativeWorkflowTaskMaximumEventsCount` default 10; `history.sendTransientOrSpeculativeWorkflowTaskEvents` default true |
| Early workflow task heartbeat (Q17) | experimental best-effort notification; rollout `history.workflowHeartbeatNotificationRolloutPercent` default 0 (stable hash of namespace and workflow ID; 0 none, 100 all); dispatch timeout `history.workflowHeartbeatNotificationDispatchTimeout` default 600ms; at most one attempt for the first eligible buffered input or first admitted update per started workflow task; requires worker capability and control queue |
| Update completion callbacks (W30) | flag `history.enableUpdateCallbacks` default false; namespace capability true only when callback subsystem enabled and flag true; allowed workflow callback kinds default `[bridge]` (`workflow.enabledCallbackKinds`); callbacks require non-empty request ID and are aggregated across pending/in-flight updates; 32 callbacks per workflow and 2 MiB total; callback URL at most 1,000 bytes; callback headers at most 8 KiB total; existing callbacks still fire when flag disabled |
| Poller scaling and poller groups (Q18) | `poller_autoscaling` capability always true; automatic enrollment flag `frontend.pollerAutoscalingAutoEnroll` default false; auto-enrolled default autoscaling initial 5, min 1, max 100; scale-down wait `matching.pollerScalingWaitTime` default 5s for tasks not from the database backlog (check precedes rate limit); scale-up decision rate limit `matching.pollerScalingDecisionsPerSecond` default 10 per second per poller per physical queue manager; scale-up delay threshold `matching.pollerScalingMinimumBacklog` default 200ms; add/dispatch ratio `matching.pollerScalingTaskAddToDispatchRatio` default 1.05; decision metrics enabled true; v2 scaling signals enabled true; poller groups weighted snapshots with version monotonic check and at least one pending poll per advertised group (even weight 0) |
| Worker control channel | dedicated per-worker control queue (`chronos-system/worker-control/<namespace>/<groupingKey>`), poll kind `worker_control`; activity-cancel command flag `system.enableCancelActivityWorkerCommand` default false; ordinary command dispatch timeout `system.workerCommandsDispatchTimeout` default 5s (with debug multiplier); transport retry attempts 30; early heartbeat direct dispatch timeout `history.workflowHeartbeatNotificationDispatchTimeout` default 600ms; Matching uses `matching.latencySensitiveMinDispatchTimeout` default 100ms for worker-command queues |
| Activity binding changes (Q10) | heartbeat `activity_info` carries cumulative `ADD`/`REMOVE` task-token operations since last acknowledged version; only when capability `automatic_activity_rescheduling` is true and only on `RecordWorkerHeartbeat`; lease expiry while bound may fail the attempt without waiting for activity timeout; `worker.durableHeartbeatsEnabled` (Chronos-product key, no v1.33.0 setting) default false, minimum heartbeat timeout 2 minutes, group retention 24h |
| Standalone activity feature flags | `activity.enableStandalone` true; `activity.startDelayEnabled` true; `activity.enableEagerStart` true; `activity.enableCallbacks` false; `activity.enabledCallbackKinds` default `[bridge]` (reference kind mapping in the audit); `history.enableStandaloneActivityOperatorCommands` (default false) default false; batch operations for standalone activities and standalone bridge calls default false |
| Host sessions (A14) | `CreationTimeout` and `ExecutionTimeout` required (no default); `HeartbeatTimeout` default 20 seconds; heartbeat interval capped at 10 seconds; `MaxConcurrentSessionExecutionSize` default 1,000 |
| Identifier length (workflow ID, workflow type, activity ID and type, timer ID, signal, query and update names and IDs, task queue name, indexed attribute names, namespace, failure reason, identity, request ID) | 1,000 characters (`limit.maxIDLength`); a deployment may lower it (the reference development sample sets 255) |
| Failure reason and identity strings | bounded by the identifier limit (1,000 characters) |
| Indexed attribute value size | 2 KiB, with at most 255 characters for a string value |
| Total indexed attribute size per execution | 40 KiB |
| Custom indexed attributes per namespace (per type) | Bool 3, Datetime 3, Double 3, Int 3, Keyword 10, KeywordList 3, Text 3 (configurable, raise them freely on Postgres) |
| Namespace retention after close | default 72 hours; minimum 1 hour for a local namespace and 24 hours for a global namespace; 0 selects the 72h default (DECISIONS §64) |
| Catalog page size | capped at 1,000 per page |
| Long-poll duration | 60 seconds |
| Workflow task timeout | default 10 seconds, maximum 120 seconds |
| Workflow task retry backoff cap | 10 minutes |
| Affinity schedule-to-start timeout | 5 seconds |
| Heartbeat throttle (SDK) | 80% of the heartbeat timeout; inline activity workflow-task heartbeat at about 80% of the 10-second workflow task timeout |
| Task queue partitions | 4 read and 4 write partitions per task queue by default |
| Task queue poller expiry | removed after 5 minutes without a poll; last access over 1 minute may indicate a worker at capacity or shutting down |
| Service request-rate limits (RPS, per host) | gateway total `frontend.rps` 2,400 requests/second; gateway per-namespace `frontend.namespaceRPS` 2,400; concurrent long-running requests (long polls and queries) `frontend.namespaceCount` 1,200 per namespace per host per API method (0 fails all long-running requests); `frontend.globalNamespaceRPS` default 0 means unset, and when set applies per namespace across all hosts and overrides the per-host namespace RPS; internal gateway `internal-frontend.globalNamespaceRPS` default 0 (unset); history service `history.rps` 3,000; dispatcher `matching.rps` 1,200 |
| Persistence QPS limits (per host) | gateway `frontend.persistenceMaxQPS` 2,000; history `history.persistenceMaxQPS` 9,000; dispatcher `matching.persistenceMaxQPS` 3,000; background worker `worker.persistenceMaxQPS` 500; catalog/listing store read 9,000 and write 9,000. A per-namespace override of `0` uses the host limit |
| Dynamic configuration refresh | poll interval default 10 seconds, configured minimum 5 seconds |
| Batch operation concurrency | 1 batch job at a time per namespace by default in self-hosted mode |
| Release builds per release | 100; when creating the 101st, garbage-collect the oldest drained build with no pollers in the last 5 minutes, otherwise fail with `ReleaseLimits` |
| On-demand worker controller instances | 100 per namespace by default (Chronos-product key `workercontroller.maxInstances`; no such v1.33.0 setting found — nearest upstream limits are `matching.maxDeployments`=100 and `matching.maxVersionsInDeployment`=100, which are different limits); on-demand scaling is disabled by default and enabled by dynamic config |
| Payload offload threshold (D02) | 256 KiB default; a serialized payload at or above the threshold is offloaded (0 is interpreted as the 256 KiB default; a threshold of 1 offloads every payload); maximum payload size 50 MiB |
| External payload catalog attributes (D02) | `ExternalPayloadCount` (Int) and `ExternalPayloadSizeBytes` (Int) are maintained on the catalog execution in the same transaction as offload reference changes; both are 0 when no payload is externalized |
| Release controller resources (T15) | release name and build ID at most 63 characters; worker-group name at most 24 characters (`default` reserved); generated Kubernetes Deployment names at most 47 characters (hash-shortened); rollback detection window defaults to 1h (`0s` disables, `Manual` suppresses); sunset scale-down delay defaults to 1h and delete delay to 24h after drained |
| Priority key (Q07) | 1 to 5, default 3, lower runs first |
| Fairness key and weight (Q08) | key up to 64 bytes, weight > 0 (server rejects weight ≤ 0; no 0.001 floor or 1000 ceiling upstream — 1,000 is the overrides-count cap), default 1; fairness-key weight overrides up to 1,000 per task queue (Q12) |
| Live streams (W26) | batch interval 2s, publisher dedupe TTL 15 minutes, publish retry window 10 minutes (must be below the TTL), poll response cap about 1 MiB, poll cooldown 100ms, one stream per workflow |
| Schedule catch-up window (S03) | default 1 year, minimum 10 seconds, measured from the jitter-adjusted action time |
| Schedule description lists | next 10 action times, last 10 actions; jitter random 0 to max bounded by the next action |
| Bridge call limits (T13, T14) | single request timeout 10 seconds; minimum remaining request timeout 1.5 seconds; minimum remaining dispatch timeout 1 second; 30 concurrent pending operations per workflow (documented default; newer source default 2,000 noted above); service and operation names at most 1,000 bytes; operation token at most 4,096 bytes; total headers at most 8,192 bytes; request headers `request-timeout` and server-disallowed headers rejected; retry initial 1 second, max 1 hour, no expiration; synchronous handler deadline 10s; schedule-to-close maximum default 0 = unlimited (Chronos configurable; managed reference caps it at 60 days); schedule-to-start and start-to-close default none (zero); handler callback deadline 10s; callback retries unlimited until success, non-retryable error or retention; callback source context 1 MiB per callback and 2 MiB total per execution; circuit breaker opens after 5 consecutive retryable errors, stays open 60s, allows 1 probe |
| Worker registry (Q10) | heartbeat interval default 60 seconds (client option 1s–60s inclusive or negative to disable); entry TTL 5 minutes, eviction scan 1 minute, minimum eviction age 1 minute, maximum 1,000,000 entries across namespaces; durable heartbeat flags off by default with minimum heartbeat timeout 2 minutes and group retention 24 hours |
| Schedule idle auto-deletion (S01/S04) | default idle wait 7 days (`scheduler.tweakables.idleTime` (a field of the typed tweakables setting, 7 days upstream)); deadline anchored to last event time; paused schedules and pending backfills hold it open; create, update, trigger or action restarts the wait |
| Workflow pause flag (W20) | default false |
| Fairness flag (Q08) | default false |
| Release build limit (Q05) | default 100 (`matching.maxVersionsInDeployment`) |
| User metadata (W23) | static summary at most 400 bytes (single line); static details at most 20,000 bytes (multi-line); activity and timer summary at most 400 bytes |

---

<!-- BEGIN GENERATED A.1 DYNAMIC CONFIG -->
### A.1 Dynamic configuration reference (D01)

Every key defined in the reference `common/dynamicconfig/constants.go` (683 covered + 1 excluded Postgres-only key; keys defined by the reference's CHASM/HSM component configs are specified in their owning sections of Appendix A/7.x and are not generated here) is a Chronos dynamic configuration key with its scope and default. Keys may be overridden by file or `dynamic_config` table entries, constrained by `namespace`, `taskQueueName` and `taskType` (`workflow` or `activity`) with most-specific constraint winning. A deployment that lowers an error threshold rejects operations or fails tasks with the corresponding cause in Appendix D; warning thresholds log and set a flag. The one reference key excluded for using a non-PostgreSQL listing backend is recorded in `docs/parity/dynamic-config.csv` with its exclusion reason and is rejected at startup (DECISIONS §21).

| Key | Scope | Default |
| --- | --- | --- |
| `admin.enableDescribeMutableStateRateLimit` | global | `false; classification=user-facing` |
| `admin.enableListHistoryTasks` | global | `true; classification=user-facing` |
| `admin.matchingNamespaceTaskqueueToPartitionDispatchRate` | task queue | `1000; classification=user-facing` |
| `admin.matchingNamespaceToPartitionDispatchRate` | namespace | `10000; classification=user-facing` |
| `chasm.maxLinksPerComponent` | namespace | `2000; classification=user-facing` |
| `dynamicconfig.subscriptionPollInterval` | global | `1m; classification=internal` |
| `frontend.ListWorkersEnabled` | namespace | `true; classification=user-facing` |
| `frontend.MaxConcurrentAdminBatchOperation` | global | `10; classification=user-facing` |
| `frontend.MaxConcurrentAdminBatchOperationPerNamespace` | namespace | `1; classification=user-facing` |
| `frontend.MaxConcurrentBatchOperationPerNamespace` | namespace | `1; classification=user-facing` |
| `frontend.MaxExecutionCountBatchOperationPerNamespace` | namespace | `1000; classification=user-facing` |
| `frontend.WorkerCommandsEnabled` | namespace | `false; classification=user-facing` |
| `frontend.WorkerHeartbeatsEnabled` | namespace | `true; classification=user-facing` |
| `frontend.WorkflowPauseEnabled` | namespace | `false; classification=user-facing` |
| `frontend.allowDeleteNamespaceIfBridgeEndpointTarget` | global | `false; classification=user-facing` |
| `frontend.allowedExperiments` | namespace | `empty list; classification=operational-tuning` |
| `frontend.blockOldVersioningPollers` | namespace | `false; classification=user-facing` |
| `frontend.bridgeForwardRequestUseEndpointDispatch` | global | `false; classification=user-facing` |
| `frontend.bridgeRequestHeadersBlacklist` | global | `built-in header denylist (matches all host/authority headers by default); classification=user-facing` |
| `frontend.callbackHeaderMaxLength` | namespace | `8*1024; classification=user-facing` |
| `frontend.callbackURLMaxLength` | namespace | `1000; classification=user-facing` |
| `frontend.catalogArchivalQueryMaxPageSize` | global | `10000; classification=user-facing` |
| `frontend.catalogMaxPageSize` | namespace | `1000; classification=user-facing` |
| `frontend.contextMetadataSetTrailer` | global | `false; classification=operational-tuning` |
| `frontend.deleteNamespaceConcurrentDeleteExecutionsActivities` | global | `4; classification=user-facing` |
| `frontend.deleteNamespaceDeleteActivityRPS` | global | `100; classification=user-facing` |
| `frontend.deleteNamespaceDeletePageSize` | global | `1000; classification=user-facing` |
| `frontend.deleteNamespaceNamespaceDeleteDelay` | global | `0*1h; classification=user-facing` |
| `frontend.deleteNamespacePagesPerExecution` | global | `256; classification=user-facing` |
| `frontend.deleteNamespaceUseChasmDeleteExecution` | global | `false; classification=user-facing` |
| `frontend.disableListCatalogByFilter` | namespace | `false; classification=user-facing` |
| `frontend.disabledScheduleValidations` | namespace | `empty list; classification=user-facing` |
| `frontend.enableBatchOperationsForStandaloneActivities` | namespace | `false; classification=user-facing` |
| `frontend.enableBatcher` | namespace | `true; classification=user-facing` |
| `frontend.enableCancelWorkerPollsOnShutdown` | namespace | `true; classification=user-facing` |
| `frontend.enableMatchingFanOutForPollCancellation` | namespace | `true; classification=user-facing` |
| `frontend.enablePrincipalHeader` | namespace | `true; classification=user-facing` |
| `frontend.enablePrincipalPropagation` | namespace | `false; classification=user-facing` |
| `frontend.enableSchedules` | namespace | `true; classification=user-facing` |
| `frontend.enableServerVersionCheck` | global | `os.Getenv("Chronos_VERSION_CHECK_DISABLED") == ""; classification=user-facing` |
| `frontend.enableTokenNamespaceEnforcement` | global | `true; classification=user-facing` |
| `frontend.enableUpdateWorkflowExecution` | namespace | `true; classification=user-facing` |
| `frontend.enableUpdateWorkflowExecutionAsyncAccepted` | namespace | `true; classification=user-facing` |
| `frontend.exposeAuthorizerErrors` | global | `false; classification=operational-tuning` |
| `frontend.globalInternalPerNSNamespaceCount` | namespace | `0; classification=internal` |
| `frontend.globalNamespaceCount` | namespace | `0; classification=user-facing` |
| `frontend.globalNamespaceRPS` | namespace | `0; classification=user-facing` |
| `frontend.globalNamespaceRPS.catalog` | namespace | `0; classification=user-facing` |
| `frontend.globalNamespaceRPS.namespaceReplicationInducingAPIs` | namespace | `10; classification=user-facing` |
| `frontend.globalNamespaceWorkerDeploymentReadBurstRatio` | namespace | `10; classification=user-facing` |
| `frontend.globalNamespaceWorkerDeploymentReadRPS` | namespace | `50; classification=user-facing` |
| `frontend.globalRPS` | global | `0; classification=user-facing` |
| `frontend.historyHostErrorPercentage` | global | `0.5; classification=user-facing` |
| `frontend.historyMaxPageSize` | namespace | `primitives.GetHistoryMaxPageSize; classification=user-facing` |
| `frontend.httpAllowedHosts` | global | `match-anything (MatchAnythingRE); classification=operational-tuning` |
| `frontend.indexed_attributesNumberOfKeysLimit` | namespace | `100; classification=user-facing` |
| `frontend.indexed_attributesSizeOfValueLimit` | namespace | `2*1024; classification=user-facing` |
| `frontend.indexed_attributesTotalSizeLimit` | namespace | `40*1024; classification=user-facing` |
| `frontend.internalPerNSNamespaceCount` | namespace | `1200; classification=internal` |
| `frontend.keepAliveMaxConnectionAge` | global | `5*1m; classification=user-facing` |
| `frontend.keepAliveMaxConnectionAgeGrace` | global | `70*1s; classification=user-facing` |
| `frontend.keepAliveMaxConnectionIdle` | global | `2*1m; classification=user-facing` |
| `frontend.keepAliveMinTime` | global | `10*1s; classification=user-facing` |
| `frontend.keepAlivePermitWithoutStream` | global | `true; classification=operational-tuning` |
| `frontend.keepAliveTime` | global | `1*1m; classification=operational-tuning` |
| `frontend.keepAliveTimeout` | global | `10*1s; classification=user-facing` |
| `frontend.linkMaxSize` | namespace | `4000; classification=user-facing` |
| `frontend.maskInternalErrorDetails` | namespace | `true; classification=internal` |
| `frontend.maxBadBinaries` | namespace | `10; classification=user-facing` |
| `frontend.maxWorkflowRulesPerNamespace` | namespace | `10; classification=user-facing` |
| `frontend.maxlinksPerRequest` | namespace | `10; classification=user-facing` |
| `frontend.namespaceBurstRatio` | namespace | `2; classification=user-facing` |
| `frontend.namespaceBurstRatio.catalog` | namespace | `1; classification=user-facing` |
| `frontend.namespaceBurstRatio.namespaceReplicationInducingAPIs` | namespace | `10; classification=user-facing` |
| `frontend.namespaceCount` | namespace | `1200; classification=user-facing` |
| `frontend.namespaceRPS` | namespace | `2400; classification=user-facing` |
| `frontend.namespaceRPS.catalog` | namespace | `10; classification=user-facing` |
| `frontend.namespaceRPS.namespaceReplicationInducingAPIs` | namespace | `1; classification=user-facing` |
| `frontend.persistenceDynamicRateLimitingParams` | global | `DefaultDynamicRateLimitingParams; classification=user-facing` |
| `frontend.persistenceGlobalMaxQPS` | global | `0; classification=user-facing` |
| `frontend.persistenceGlobalNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `frontend.persistenceMaxQPS` | global | `2000; classification=user-facing` |
| `frontend.persistenceNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `frontend.pollerAutoscalingAutoEnroll` | namespace | `false; classification=user-facing` |
| `frontend.reachabilityQuerySetDurationSinceDefault` | global | `5*1m; classification=user-facing` |
| `frontend.resourceExhaustedRetryDelayFloor` | namespace | `0; classification=operational-tuning` |
| `frontend.rps` | global | `2400; classification=user-facing` |
| `frontend.rps.namespaceReplicationInducingAPIs` | global | `20; classification=user-facing` |
| `frontend.sendRawWorkflowHistory` | namespace | `false; classification=user-facing` |
| `frontend.shutdownDrainDuration` | global | `0*1s; classification=user-facing` |
| `frontend.shutdownFailHealthCheckDuration` | global | `0*1s; classification=user-facing` |
| `frontend.throttledLogRPS` | global | `20; classification=user-facing` |
| `frontend.workerVersioningDataAPIs` | namespace | `false; classification=user-facing` |
| `frontend.workerVersioningRuleAPIs` | namespace | `false; classification=user-facing` |
| `frontend.workerVersioningWorkflowAPIs` | namespace | `true; classification=user-facing` |
| `frontend.workflowRulesAPIsEnabled` | namespace | `false; classification=user-facing` |
| `history.ChasmStandbyTaskDiscardDelay` | engine task type | `24*1h; classification=user-facing` |
| `history.EnableHistoryReplicationRateLimiter` | namespace | `HistoryReplicationRateLimiterSettings{} (enabled=false); classification=user-facing` |
| `history.EnableReplicationReaderGroup` | global | `false; classification=user-facing` |
| `history.EnableReplicationReceiverSlowSubmissionFlowControl` | global | `false; classification=user-facing` |
| `history.EnableReplicationTaskBatching` | global | `false; classification=user-facing` |
| `history.EnableReplicationTaskTieredProcessing` | global | `false; classification=user-facing` |
| `history.MaxBufferedQueryCount` | global | `1; classification=user-facing` |
| `history.ReplicationDLQMaxRetryAttempts` | global | `0; classification=user-facing` |
| `history.ReplicationEnableDLQMetrics` | global | `true; classification=user-facing` |
| `history.ReplicationEnableRateLimit` | global | `true; classification=user-facing` |
| `history.ReplicationEnableRateLimitShadowMode` | global | `false; classification=user-facing` |
| `history.ReplicationEnableUpdateWithNewTaskMerge` | global | `false; classification=user-facing` |
| `history.ReplicationExecutableTaskErrorRetryBackoffCoefficient` | global | `1.2; classification=user-facing` |
| `history.ReplicationExecutableTaskErrorRetryExpiration` | global | `10*1m; classification=user-facing` |
| `history.ReplicationExecutableTaskErrorRetryMaxAttempts` | global | `80; classification=user-facing` |
| `history.ReplicationExecutableTaskErrorRetryMaxInterval` | global | `5*1s; classification=user-facing` |
| `history.ReplicationExecutableTaskErrorRetryWait` | global | `1*1s; classification=user-facing` |
| `history.ReplicationLowPriorityProcessorSchedulerWorkerCount` | global | `128; classification=user-facing` |
| `history.ReplicationLowPriorityTaskParallelism` | global | `1; classification=user-facing` |
| `history.ReplicationMultipleBatches` | global | `false; classification=user-facing` |
| `history.ReplicationProcessorSchedulerQueueSize` | global | `128; classification=user-facing` |
| `history.ReplicationProcessorSchedulerWorkerCount` | global | `512; classification=user-facing` |
| `history.ReplicationProgressCacheMaxSize` | global | `128000; classification=user-facing` |
| `history.ReplicationProgressCacheTTL` | global | `1h; classification=user-facing` |
| `history.ReplicationReceiverLivenessMultiplier` | global | `3; classification=user-facing` |
| `history.ReplicationReceiverMaxOutstandingTaskCount` | global | `500; classification=user-facing` |
| `history.ReplicationReceiverSlowSubmissionWindow` | global | `10*1s; classification=user-facing` |
| `history.ReplicationReceiverSubmissionLatencyThreshold` | global | `1*1s; classification=user-facing` |
| `history.ReplicationResendMaxBatchCount` | global | `10; classification=user-facing` |
| `history.ReplicationStreamEventLoopRetryMaxAttempts` | global | `100; classification=user-facing` |
| `history.ReplicationStreamMaxLifetime` | global | `0; classification=user-facing` |
| `history.ReplicationStreamMaxLifetimeJitter` | global | `0.1; classification=user-facing` |
| `history.ReplicationStreamReadBufferSize` | global | `0; classification=user-facing` |
| `history.ReplicationStreamSendEmptyTaskDuration` | global | `1m; classification=user-facing` |
| `history.ReplicationStreamSenderErrorRetryBackoffCoefficient` | global | `1.2; classification=user-facing` |
| `history.ReplicationStreamSenderErrorRetryExpiration` | global | `3*1m; classification=user-facing` |
| `history.ReplicationStreamSenderErrorRetryMaxAttempts` | global | `80; classification=user-facing` |
| `history.ReplicationStreamSenderErrorRetryMaxInterval` | global | `3*1s; classification=user-facing` |
| `history.ReplicationStreamSenderErrorRetryWait` | global | `1*1s; classification=user-facing` |
| `history.ReplicationStreamSenderHighPriorityQPS` | global | `100; classification=user-facing` |
| `history.ReplicationStreamSenderLivenessMultiplier` | global | `10; classification=user-facing` |
| `history.ReplicationStreamSenderLowPriorityQPS` | global | `100; classification=user-facing` |
| `history.ReplicationStreamSenderSkipStuckTask` | global | `false; classification=user-facing` |
| `history.ReplicationStreamSyncStatusDuration` | global | `1*1s; classification=user-facing` |
| `history.ReplicationTaskApplyTimeout` | global | `20*1s; classification=user-facing` |
| `history.ReplicationTaskConverterLowPriorityLockMaxAttempts` | global | `3; classification=user-facing` |
| `history.ReplicationTaskFetcherAggregationInterval` | global | `2*1s; classification=user-facing` |
| `history.ReplicationTaskFetcherErrorRetryWait` | global | `1s; classification=user-facing` |
| `history.ReplicationTaskFetcherParallelism` | global | `4; classification=user-facing` |
| `history.ReplicationTaskFetcherTimerJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.ReplicationTaskProcessorCleanupInterval` | shard ID | `1*1m; classification=user-facing` |
| `history.ReplicationTaskProcessorCleanupJitterCoefficient` | shard ID | `0.15; classification=user-facing` |
| `history.ReplicationTaskProcessorErrorRetryBackoffCoefficient` | shard ID | `1.2; classification=user-facing` |
| `history.ReplicationTaskProcessorErrorRetryExpiration` | shard ID | `5*1m; classification=user-facing` |
| `history.ReplicationTaskProcessorErrorRetryMaxAttempts` | shard ID | `80; classification=user-facing` |
| `history.ReplicationTaskProcessorErrorRetryMaxInterval` | shard ID | `5*1s; classification=user-facing` |
| `history.ReplicationTaskProcessorErrorRetryWait` | shard ID | `1*1s; classification=user-facing` |
| `history.ReplicationTaskProcessorHostQPS` | global | `1500; classification=user-facing` |
| `history.ReplicationTaskProcessorNoTaskInitialWait` | shard ID | `2*1s; classification=user-facing` |
| `history.ReplicationTaskProcessorShardQPS` | global | `30; classification=user-facing` |
| `history.SkipReapplicationByNamespaceID` | namespace ID | `false; classification=user-facing` |
| `history.TaskDLQEnabled` | global | `true; classification=user-facing` |
| `history.TaskDLQErrorPattern` | global | `""; classification=user-facing` |
| `history.TaskDLQInternalErrors` | global | `false; classification=internal` |
| `history.TaskDLQUnexpectedErrorAttempts` | global | `70; classification=user-facing` |
| `history.acquireShardConcurrency` | global | `10; classification=user-facing` |
| `history.acquireShardInterval` | global | `1m; classification=user-facing` |
| `history.alignMembershipChange` | global | `0*1s; classification=user-facing` |
| `history.allowResetWithPendingChildren` | namespace | `true; classification=user-facing` |
| `history.archivalBackendMaxRPS` | global | `10000.0; classification=user-facing` |
| `history.archivalProcessorArchiveDelay` | global | `5*1m; classification=user-facing` |
| `history.archivalProcessorMaxPollHostRPS` | global | `0; classification=user-facing` |
| `history.archivalProcessorMaxPollInterval` | global | `5*1m; classification=user-facing` |
| `history.archivalProcessorMaxPollIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.archivalProcessorMaxPollRPS` | global | `20; classification=user-facing` |
| `history.archivalProcessorPollBackoffInterval` | global | `5*1s; classification=user-facing` |
| `history.archivalProcessorSchedulerWorkerCount` | global | `512; classification=user-facing` |
| `history.archivalProcessorUpdateAckInterval` | global | `30*1s; classification=user-facing` |
| `history.archivalProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.archivalQueueMaxReaderCount` | global | `2; classification=user-facing` |
| `history.archivalTaskBatchSize` | global | `100; classification=user-facing` |
| `history.businessIDReuseBurstRatio` | namespace | `1.0; classification=user-facing` |
| `history.businessIDReuseLimiterCacheSize` | global | `10000; classification=user-facing` |
| `history.businessIDReuseLimiterCacheTTL` | global | `60*1s; classification=user-facing` |
| `history.businessIDReuseRate` | namespace | `0; classification=user-facing` |
| `history.cacheBackgroundEvict` | global | `DefaultHistoryCacheBackgroundEvictSettings; classification=user-facing` |
| `history.cacheNonUserContextLockTimeout` | global | `500*1ms; classification=user-facing` |
| `history.cacheSizeBasedLimit` | global | `false; classification=user-facing` |
| `history.cacheTTL` | global | `1h; classification=user-facing` |
| `history.catalogProcessorEnableCloseWorkflowCleanup` | namespace | `false; classification=user-facing` |
| `history.catalogProcessorEnsureCloseBeforeDelete` | global | `false; classification=user-facing` |
| `history.catalogProcessorMaxPollHostRPS` | global | `0; classification=user-facing` |
| `history.catalogProcessorMaxPollInterval` | global | `1*1m; classification=user-facing` |
| `history.catalogProcessorMaxPollIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.catalogProcessorMaxPollRPS` | global | `20; classification=user-facing` |
| `history.catalogProcessorPollBackoffInterval` | global | `5*1s; classification=user-facing` |
| `history.catalogProcessorRelocateAttributesMinBlobSize` | namespace | `0; classification=user-facing` |
| `history.catalogProcessorSchedulerActiveRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.catalogProcessorSchedulerStandbyRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.catalogProcessorSchedulerWorkerCount` | global | `512; classification=user-facing` |
| `history.catalogProcessorUpdateAckInterval` | global | `30*1s; classification=user-facing` |
| `history.catalogProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.catalogQueueMaxReaderCount` | global | `2; classification=user-facing` |
| `history.catalogTaskBatchSize` | global | `100; classification=user-facing` |
| `history.chasmDLQScheduledPureTaskOnValidation` | namespace | `false; classification=user-facing` |
| `history.chasmLogicalTaskCountAlertThreshold` | engine task type | `0; classification=user-facing` |
| `history.chasmMaxInMemoryPureTasks` | global | `32; classification=user-facing` |
| `history.chasmSchedulerCreationRolloutPercent` | namespace | `0; classification=user-facing` |
| `history.chasmSchedulerMigrationRolloutPercent` | namespace | `0; classification=user-facing` |
| `history.clientOwnershipCachingEnabled` | global | `false; classification=user-facing` |
| `history.clientOwnershipCachingUnusedTTL` | global | `30*1s; classification=user-facing` |
| `history.connectionCloseDelay` | global | `60*1s; classification=user-facing` |
| `history.defaultActivityRetryPolicy` | namespace | `retrypolicy.DefaultDefaultRetrySettings; classification=user-facing` |
| `history.defaultWorkflowRetryPolicy` | namespace | `retrypolicy.DefaultDefaultRetrySettings; classification=user-facing` |
| `history.defaultWorkflowTaskTimeout` | namespace | `primitives.DefaultWorkflowTaskTimeout; classification=user-facing` |
| `history.disableFetchRelocatableAttributesFromCatalog` | namespace | `false; classification=user-facing` |
| `history.discardSpeculativeWorkflowTaskMaximumEventsCount` | global | `10; classification=user-facing` |
| `history.emitImmediateQueueBacklogAge` | global | `true; classification=user-facing` |
| `history.emitReplicationLifecycleEvents` | global | `false; classification=user-facing` |
| `history.emitShardLagLog` | global | `false; classification=user-facing` |
| `history.enableAsyncParentWorkflowResend` | global | `false; classification=user-facing` |
| `history.enableBestEffortDeleteTasksOnWorkflowUpdate` | global | `false; classification=user-facing` |
| `history.enableCHASMCallbacks` | namespace | `true; classification=user-facing` |
| `history.enableCHASMSchedulerCreation` | namespace | `false; classification=user-facing` |
| `history.enableCHASMSchedulerMigration` | namespace | `false; classification=user-facing` |
| `history.enableCHASMSchedulerMigrationWithRunningWorkflows` | namespace | `false; classification=user-facing` |
| `history.enableCHASMSchedulerRouting` | namespace | `true; classification=user-facing` |
| `history.enableCHASMSchedulerSentinels` | namespace | `true; classification=user-facing` |
| `history.enableCHASMSignalBacklinks` | namespace | `false; classification=user-facing` |
| `history.enableCHASMSkipPersistence` | namespace | `false; classification=user-facing` |
| `history.enableCHASMWorkflowRootOnStart` | namespace | `true; classification=user-facing` |
| `history.enableCatalogArchivalRecordDeduplication` | namespace | `false; classification=user-facing` |
| `history.enableChasm` | namespace | `true; classification=user-facing` |
| `history.enableChasmRequestIDDataNode` | namespace | `true; classification=user-facing` |
| `history.enableChildWorkflowCompletionRecovery` | namespace | `true; classification=user-facing` |
| `history.enableChildWorkflowResend` | global | `false; classification=user-facing` |
| `history.enableCloseInboundReplicationStreamOnShutdown` | global | `true; classification=user-facing` |
| `history.enableCrossRunRequestIDDedup` | namespace | `false; classification=user-facing` |
| `history.enableDropRepeatedWorkflowTaskFailures` | namespace | `false; classification=user-facing` |
| `history.enableHistoryNodeTransactionIDValidation` | global | `false; classification=user-facing` |
| `history.enableHistoryReplicationDLQV2` | global | `true; classification=user-facing` |
| `history.enableHostLevelEventsCache` | global | `true; classification=user-facing` |
| `history.enableOrphanedChildWorkflowReplacement` | namespace | `false; classification=user-facing` |
| `history.enableOutboundTaskThrottleController` | global | `false; classification=user-facing` |
| `history.enablePaginationTokenBranchReplacement` | global | `true; classification=user-facing` |
| `history.enablePaginationTokenBranchValidation` | global | `true; classification=user-facing` |
| `history.enablePaginationTokenBranchValidationShadowMode` | global | `false; classification=user-facing` |
| `history.enableParentClosePolicy` | namespace | `true; classification=user-facing` |
| `history.enableReplicationGradualConnect` | global | `false; classification=user-facing` |
| `history.enableReplicationStream` | global | `true; classification=user-facing` |
| `history.enableResetWorkflowRequestIdDeduplication` | namespace | `true; classification=user-facing` |
| `history.enableSeparateReplicationEnableFlag` | global | `false; classification=user-facing` |
| `history.enableSignalWithStartFromWorkflow` | namespace | `false; classification=user-facing` |
| `history.enableSignalWithStartRequestIdDeduplication` | namespace | `true; classification=user-facing` |
| `history.enableSignalWithStartWorkflowTaskBackoff` | namespace | `false; classification=user-facing` |
| `history.enableTransitionHistory` | namespace | `true; classification=user-facing` |
| `history.enableUpdateCallbacks` | namespace | `false; classification=user-facing` |
| `history.enableUpdateWithStartRetryOnClosedWorkflowAbort` | namespace | `true; classification=user-facing` |
| `history.enableUpdateWithStartRetryableErrorOnClosedWorkflowAbort` | namespace | `true; classification=user-facing` |
| `history.enableUpdateWorkflowModeIgnoreCurrent` | global | `true; classification=user-facing` |
| `history.enableVersionReactivationSignals` | global | `true; classification=user-facing` |
| `history.enableWorkflowExecutionTimeoutTimer` | global | `true; classification=user-facing` |
| `history.enableWorkflowIdReuseStartTimeValidation` | namespace | `false; classification=user-facing` |
| `history.enableWorkflowTaskCompletionPagination` | namespace | `false; classification=user-facing` |
| `history.enableWorkflowTaskStampIncrementOnFailure` | global | `false; classification=user-facing` |
| `history.eventsCacheMaxSizeBytes` | global | `512*1024; classification=user-facing` |
| `history.eventsCacheTTL` | global | `1h; classification=user-facing` |
| `history.eventsHostLevelCacheMaxSizeBytes` | global | `512*512*1024; classification=user-facing` |
| `history.externalPayloadsEnabled` | namespace | `true; classification=user-facing` |
| `history.healthHistoryInitializationTime` | global | `60*1s; classification=user-facing` |
| `history.healthPersistenceErrorRatio` | global | `0.90; classification=user-facing` |
| `history.healthPersistenceLatencyFailure` | global | `500; classification=user-facing` |
| `history.healthRPCErrorRatio` | global | `0.90; classification=user-facing` |
| `history.healthRPCLatencyFailure` | global | `500; classification=user-facing` |
| `history.historyMaxAutoResetPoints` | namespace | `primitives.DefaultHistoryMaxAutoResetPoints; classification=user-facing` |
| `history.hostLevelCacheMaxSize` | global | `128000; classification=user-facing` |
| `history.hostLevelCacheMaxSizeBytes` | global | `256000*4*1024; classification=user-facing` |
| `history.longPollExpirationInterval` | namespace | `1s*20; classification=user-facing` |
| `history.maxInFlightUpdatePayloads` | namespace | `20*1024*1024; classification=user-facing` |
| `history.maxInFlightUpdates` | namespace | `10; classification=user-facing` |
| `history.maxLocalParentWorkflowVerificationDuration` | global | `5*1m; classification=user-facing` |
| `history.maxTotalUpdates` | namespace | `2000; classification=user-facing` |
| `history.maxTotalUpdates.suggestRolloverThreshold` | namespace | `0.9; classification=user-facing` |
| `history.maximumBufferedEventsBatch` | global | `100; classification=user-facing` |
| `history.maximumBufferedEventsSizeInBytes` | global | `2*1024*1024; classification=user-facing` |
| `history.maximumEventBatchSizeInBytes` | global | `0; classification=user-facing` |
| `history.maximumRequestIDsInChasmDataNode` | namespace | `50; classification=user-facing` |
| `history.maximumRequestIDsPerExecution` | namespace | `25; classification=user-facing` |
| `history.maximumSignalsPerExecution` | namespace | `10000; classification=user-facing` |
| `history.memoryTimerProcessorSchedulerWorkerCount` | global | `64; classification=user-facing` |
| `history.mutableStateChecksumGenProbability` | namespace | `0; classification=user-facing` |
| `history.mutableStateChecksumInvalidateBefore` | global | `0; classification=user-facing` |
| `history.mutableStateChecksumVerifyProbability` | namespace | `0; classification=user-facing` |
| `history.namespaceRPS` | namespace | `0; classification=user-facing` |
| `history.numParentClosePolicySystemWorkflows` | global | `1000; classification=user-facing` |
| `history.outboundProcessorMaxPollHostRPS` | global | `0; classification=user-facing` |
| `history.outboundProcessorMaxPollInterval` | global | `1*1m; classification=user-facing` |
| `history.outboundProcessorMaxPollIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.outboundProcessorMaxPollRPS` | global | `20; classification=user-facing` |
| `history.outboundProcessorPollBackoffInterval` | global | `5*1s; classification=user-facing` |
| `history.outboundProcessorUpdateAckInterval` | global | `30*1s; classification=user-facing` |
| `history.outboundProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.outboundQueue.circuitBreakerSettings` | destination | `CircuitBreakerSettings{}; classification=user-facing` |
| `history.outboundQueue.groupLimiter.bufferSize` | destination | `100; classification=user-facing` |
| `history.outboundQueue.groupLimiter.concurrency` | destination | `100; classification=user-facing` |
| `history.outboundQueue.hostScheduler.maxTaskRPS` | destination | `100.0; classification=user-facing` |
| `history.outboundQueue.standbyTaskMissingEventsDestinationDownErr` | destination | `true; classification=user-facing` |
| `history.outboundQueue.standbyTaskMissingEventsDiscardDelay` | destination | `math.MaxInt64; classification=user-facing` |
| `history.outboundQueueMaxPredicateSize` | global | `10*1024; classification=user-facing` |
| `history.outboundQueueMaxReaderCount` | global | `4; classification=user-facing` |
| `history.outboundQueuePendingTaskCriticalCount` | global | `9000; classification=user-facing` |
| `history.outboundQueuePendingTasksMaxCount` | global | `10000; classification=user-facing` |
| `history.outboundTaskBatchSize` | global | `100; classification=user-facing` |
| `history.parentClosePolicyThreshold` | namespace | `10; classification=user-facing` |
| `history.persistenceDynamicRateLimitingParams` | global | `DefaultDynamicRateLimitingParams; classification=user-facing` |
| `history.persistenceGlobalMaxQPS` | global | `0; classification=user-facing` |
| `history.persistenceGlobalNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `history.persistenceMaxQPS` | global | `9000; classification=user-facing` |
| `history.persistenceNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `history.persistencePerShardNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `history.queueCriticalSlicesCount` | global | `50; classification=user-facing` |
| `history.queueMaxPredicateSize` | global | `10*1024; classification=user-facing` |
| `history.queueMoveGroupTaskCountBase` | global | `500; classification=user-facing` |
| `history.queueMoveGroupTaskCountMultiplier` | global | `3.0; classification=user-facing` |
| `history.queuePendingTaskCriticalCount` | global | `9000; classification=user-facing` |
| `history.queuePendingTasksMaxCount` | global | `10000; classification=user-facing` |
| `history.queueRangeCompleteBatchSize` | global | `0; classification=user-facing` |
| `history.queueRangeCompleteTimeout` | global | `5*1s; classification=user-facing` |
| `history.queueReaderStuckCriticalAttempts` | global | `3; classification=user-facing` |
| `history.queueReaderStuckShadowMode` | global | `false; classification=user-facing` |
| `history.queueShrinkPredicateMaxPendingKeys` | global | `10; classification=user-facing` |
| `history.replicatorMaxSkipTaskCount` | global | `250; classification=user-facing` |
| `history.replicatorProcessorMaxPollInterval` | global | `1*1m; classification=user-facing` |
| `history.replicatorProcessorMaxPollIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.replicatorTaskBatchSize` | global | `100; classification=user-facing` |
| `history.requestIDMaxAge` | namespace | `7*24*1h; classification=user-facing` |
| `history.retentionTimerJitterDuration` | global | `30*1m; classification=user-facing` |
| `history.routingInfoCacheMaxSize` | global | `10000; classification=user-facing` |
| `history.routingInfoCacheTTL` | global | `1*1s; classification=user-facing` |
| `history.rps` | global | `3000; classification=user-facing` |
| `history.sendRawHistoryBetweenInternalServices` | global | `false; classification=internal` |
| `history.sendRawHistoryBytesToMatchingService` | global | `false; classification=user-facing` |
| `history.sendTransientOrSpeculativeWorkflowTaskEvents` | namespace | `true; classification=user-facing` |
| `history.shardFinalizerTimeout` | global | `2*1s; classification=user-facing` |
| `history.shardFirstUpdateInterval` | global | `10*1s; classification=user-facing` |
| `history.shardIOConcurrency` | global | `1; classification=user-facing` |
| `history.shardIOTimeout` | global | `5*1s*debug.TimeoutMultiplier; classification=user-facing` |
| `history.shardLingerOwnershipCheckQPS` | global | `4; classification=user-facing` |
| `history.shardLingerTimeLimit` | global | `0; classification=user-facing` |
| `history.shardSyncMinInterval` | global | `5*1m; classification=user-facing` |
| `history.shardUpdateMinInterval` | global | `5*1m; classification=user-facing` |
| `history.shardUpdateMinTasksCompleted` | global | `1000; classification=user-facing` |
| `history.shutdownDrainDuration` | global | `0*1s; classification=user-facing` |
| `history.standbyClusterDelay` | global | `5*1m; classification=user-facing` |
| `history.standbyTaskMissingEventsDiscardDelay` | task type | `15*1m; classification=user-facing` |
| `history.standbyTaskMissingEventsResendDelay` | task type | `10*1m; classification=user-facing` |
| `history.standbyTaskReReplicationContextTimeout` | namespace ID | `30*1s; classification=user-facing` |
| `history.startupMembershipJoinDelay` | global | `0*1s; classification=user-facing` |
| `history.taskSchedulerEnableExecutionQueueScheduler` | global | `false; classification=user-facing` |
| `history.taskSchedulerEnableRateLimiter` | global | `false; classification=user-facing` |
| `history.taskSchedulerEnableRateLimiterShadowMode` | global | `true; classification=user-facing` |
| `history.taskSchedulerExecutionQueueSchedulerMaxQueues` | global | `500; classification=user-facing` |
| `history.taskSchedulerExecutionQueueSchedulerQueueConcurrency` | global | `2; classification=user-facing` |
| `history.taskSchedulerExecutionQueueSchedulerQueueTTL` | global | `5*1s; classification=user-facing` |
| `history.taskSchedulerGlobalMaxQPS` | global | `0; classification=user-facing` |
| `history.taskSchedulerGlobalNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `history.taskSchedulerInactiveChannelDeletionDelay` | global | `1h; classification=user-facing` |
| `history.taskSchedulerMaxQPS` | global | `0; classification=user-facing` |
| `history.taskSchedulerNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `history.taskSchedulerRateLimiterStartupDelay` | global | `5*1s; classification=user-facing` |
| `history.taskThrottleController` | global | `DefaultTaskThrottleControllerSettings; classification=user-facing` |
| `history.throttledLogRPS` | global | `4; classification=user-facing` |
| `history.timerProcessorMaxPollHostRPS` | global | `0; classification=user-facing` |
| `history.timerProcessorMaxPollInterval` | global | `5*1m; classification=user-facing` |
| `history.timerProcessorMaxPollIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.timerProcessorMaxPollRPS` | global | `20; classification=user-facing` |
| `history.timerProcessorMaxTimeShift` | global | `1*1s; classification=user-facing` |
| `history.timerProcessorPollBackoffInterval` | global | `5*1s; classification=user-facing` |
| `history.timerProcessorSchedulerActiveRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.timerProcessorSchedulerStandbyRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.timerProcessorSchedulerWorkerCount` | global | `512; classification=user-facing` |
| `history.timerProcessorUpdateAckInterval` | global | `30*1s; classification=user-facing` |
| `history.timerProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.timerQueueMaxReaderCount` | global | `2; classification=user-facing` |
| `history.timerTaskBatchSize` | global | `100; classification=user-facing` |
| `history.transferProcessorEnsureCloseBeforeDelete` | global | `true; classification=user-facing` |
| `history.transferProcessorMaxPollHostRPS` | global | `0; classification=user-facing` |
| `history.transferProcessorMaxPollInterval` | global | `1*1m; classification=user-facing` |
| `history.transferProcessorMaxPollIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.transferProcessorMaxPollRPS` | global | `20; classification=user-facing` |
| `history.transferProcessorPollBackoffInterval` | global | `5*1s; classification=user-facing` |
| `history.transferProcessorSchedulerActiveRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.transferProcessorSchedulerStandbyRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.transferProcessorSchedulerWorkerCount` | global | `512; classification=user-facing` |
| `history.transferProcessorUpdateAckInterval` | global | `30*1s; classification=user-facing` |
| `history.transferProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.transferQueueMaxReaderCount` | global | `2; classification=user-facing` |
| `history.transferTaskBatchSize` | global | `100; classification=user-facing` |
| `history.validateReplicationTaskSourceCluster` | global | `true; classification=user-facing` |
| `history.versionMembershipCacheMaxSize` | global | `10000; classification=user-facing` |
| `history.versionMembershipCacheTTL` | global | `1*1s; classification=user-facing` |
| `history.workflowIdReuseMinimalInterval` | namespace | `1*1s; classification=user-facing` |
| `history.workflowResendHostMaxInFlight` | global | `16; classification=user-facing` |
| `history.workflowTaskCompletionBufferNamespaceRatio` | namespace | `0.5; classification=user-facing` |
| `history.workflowTaskCompletionBufferNewPaginationRatio` | namespace | `0.75; classification=user-facing` |
| `history.workflowTaskCompletionBufferSizeLimit` | namespace | `40*1024*1024; classification=user-facing` |
| `history.workflowTaskCompletionBufferTotalSizeLimit` | global | `1024*1024*1024; classification=user-facing` |
| `history.workflowTaskCriticalAttempt` | global | `10; classification=user-facing` |
| `history.workflowTaskHeartbeatTimeout` | namespace | `1m*30; classification=user-facing` |
| `history.workflowTaskRetryMaxInterval` | global | `1m*10; classification=user-facing` |
| `history.xdcCacheMaxSizeBytes` | global | `8*1024*1024; classification=user-facing` |
| `internal-frontend.globalNamespaceRPS` | namespace | `0; classification=internal` |
| `internal-frontend.globalNamespaceRPS.catalog` | namespace | `0; classification=internal` |
| `limit.blobSize.error` | namespace | `2*1024*1024; classification=user-facing` |
| `limit.blobSize.warn` | namespace | `512*1024; classification=user-facing` |
| `limit.endpointDescriptionMaxSize` | namespace | `20000; classification=user-facing` |
| `limit.endpointExternalURLMaxLength` | global | `4*1024; classification=user-facing` |
| `limit.endpointListDefaultPageSize` | global | `100; classification=user-facing` |
| `limit.endpointListMaxPageSize` | global | `1000; classification=user-facing` |
| `limit.endpointNameMaxLength` | global | `200; classification=user-facing` |
| `limit.historyCount.error` | namespace | `50*1024; classification=user-facing` |
| `limit.historyCount.suggestRollover` | namespace | `4*1024; classification=user-facing` |
| `limit.historyCount.warn` | namespace | `10*1024; classification=user-facing` |
| `limit.historyMaxPageSize` | namespace | `primitives.GetHistoryMaxPageSize; classification=user-facing` |
| `limit.historySize.error` | namespace | `50*1024*1024; classification=user-facing` |
| `limit.historySize.suggestRollover` | namespace | `4*1024*1024; classification=user-facing` |
| `limit.historySize.warn` | namespace | `10*1024*1024; classification=user-facing` |
| `limit.maxIDLength` | global | `1000; classification=user-facing` |
| `limit.memoSize.error` | namespace | `2*1024*1024; classification=user-facing` |
| `limit.memoSize.warn` | namespace | `2*1024; classification=user-facing` |
| `limit.mutableStateActivityFailureSize.error` | namespace | `4*1024; classification=user-facing` |
| `limit.mutableStateActivityFailureSize.warn` | namespace | `2*1024; classification=user-facing` |
| `limit.mutableStateActivityFailureTotalSize.error` | namespace | `4*1024*1024; classification=user-facing` |
| `limit.mutableStateActivityFailureTotalSize.warn` | namespace | `2*1024*1024; classification=user-facing` |
| `limit.mutableStateSize.error` | global | `8*1024*1024; classification=user-facing` |
| `limit.mutableStateSize.warn` | global | `1*1024*1024; classification=user-facing` |
| `limit.mutableStateTombstoneCountLimit` | global | `16; classification=user-facing` |
| `limit.numPendingActivities.error` | namespace | `2000; classification=user-facing` |
| `limit.numPendingCancelRequests.error` | namespace | `2000; classification=user-facing` |
| `limit.numPendingChildExecutions.error` | namespace | `2000; classification=user-facing` |
| `limit.numPendingSignals.error` | namespace | `2000; classification=user-facing` |
| `limit.reachabilityQueryBuildIds` | global | `5; classification=user-facing` |
| `limit.reachabilityTaskQueueScan` | global | `20; classification=user-facing` |
| `limit.taskQueuesPerBuildId` | namespace | `20; classification=user-facing` |
| `limit.userMetadataDetailsSize` | namespace | `20000; classification=user-facing` |
| `limit.userMetadataSummarySize` | namespace | `400; classification=user-facing` |
| `limit.versionBuildIdLimitPerQueue` | namespace | `100; classification=user-facing` |
| `limit.versionCompatibleSetLimitPerQueue` | namespace | `10; classification=user-facing` |
| `limit.workerBuildIdSize` | global | `255; classification=user-facing` |
| `limit.wv.AssignmentRuleLimitPerQueue` | namespace | `100; classification=user-facing` |
| `limit.wv.RedirectRuleLimitPerQueue` | namespace | `500; classification=user-facing` |
| `limit.wv.RedirectRuleMaxUpstreamBuildIDsPerQueue` | namespace | `50; classification=user-facing` |
| `matching.PollerHistoryTTL` | namespace | `5*1m; classification=user-facing` |
| `matching.TaskQueueInfoByBuildIdTTL` | task queue | `5*1s; classification=user-facing` |
| `matching.alignMembershipChange` | global | `0*1s; classification=operational-tuning` |
| `matching.backlogMetricsEmitInterval` | task queue | `1m; classification=operational-tuning` |
| `matching.backlogNegligibleAge` | task queue | `5*1s; classification=operational-tuning` |
| `matching.backlogTaskForwardTimeout` | task queue | `60*1s; classification=user-facing` |
| `matching.bridgeEndpointsRefreshInterval` | global | `10*1s; classification=user-facing` |
| `matching.connectionCloseDelay` | global | `30*1s; classification=operational-tuning` |
| `matching.deploymentVersionMonitorGracePeriod` | task queue | `5*1m; classification=operational-tuning` |
| `matching.deploymentVersionMonitorInterval` | task queue | `1m; classification=operational-tuning` |
| `matching.deploymentWorkflowVersion` | namespace | `2; classification=user-facing` |
| `matching.emitTaskDispatchLatencyAtPoll` | task queue | `true; classification=operational-tuning` |
| `matching.enableFairness` | task queue | `StaticGradualChange(false); classification=user-facing` |
| `matching.enablePollerAutoscalingMetrics` | global | `false; classification=user-facing` |
| `matching.enablePollerScalingDecisionMetrics` | task queue | `true; classification=user-facing` |
| `matching.enableTaskQueueUserDataRevisionMerge` | namespace | `true; classification=user-facing` |
| `matching.enableWorkerConfigEvents` | namespace | `false; classification=user-facing` |
| `matching.enableWorkerDeploymentVersionDemotionSignal` | global | `false; classification=user-facing` |
| `matching.enableWorkerMetricsEvents` | namespace | `false; classification=user-facing` |
| `matching.enableWorkerPluginMetrics` | global | `false; classification=user-facing` |
| `matching.ephemeralDataUpdateInterval` | task queue | `5*1s; classification=user-facing` |
| `matching.fairnessCounter` | task queue | `counter.DefaultCounterParams; classification=user-facing` |
| `matching.fairnessKeyRateLimitCacheSize` | task queue | `2000; classification=user-facing` |
| `matching.fairnessPassDither` | task queue | `false; classification=user-facing` |
| `matching.forwardPollRetryMaxInterval` | task queue | `10*1s; classification=user-facing` |
| `matching.forwarderMaxChildrenPerNode` | task queue | `20; classification=user-facing` |
| `matching.forwarderMaxOutstandingPolls` | task queue | `1; classification=user-facing` |
| `matching.forwarderMaxOutstandingTasks` | task queue | `1; classification=user-facing` |
| `matching.forwarderMaxRatePerSecond` | task queue | `10; classification=user-facing` |
| `matching.getTasksBatchSize` | task queue | `1000; classification=user-facing` |
| `matching.getTasksReloadAt` | task queue | `100; classification=operational-tuning` |
| `matching.getUserDataLongPollTimeout` | global | `5*1m-10*1s; classification=user-facing` |
| `matching.getUserDataRefresh` | global | `5*1m; classification=operational-tuning` |
| `matching.gradualMembershipChange` | global | `0*1s; classification=operational-tuning` |
| `matching.historyMaxPageSize` | namespace | `primitives.GetHistoryMaxPageSize; classification=user-facing` |
| `matching.listBridgeEndpointsLongPollTimeout` | global | `5*1m-10*1s; classification=user-facing` |
| `matching.longPollExpirationInterval` | task queue | `1m; classification=user-facing` |
| `matching.maxDeployments` | namespace | `100; classification=user-facing` |
| `matching.maxFairnessKeyWeightOverrides` | task queue | `1000; classification=user-facing` |
| `matching.maxTaskBatchSize` | task queue | `100; classification=user-facing` |
| `matching.maxTaskDeleteBatchSize` | task queue | `100; classification=user-facing` |
| `matching.maxTaskQueueIdleTime` | task queue | `5*1m; classification=user-facing` |
| `matching.maxTaskQueuesInDeployment` | namespace | `1000; classification=user-facing` |
| `matching.maxTaskQueuesInDeploymentVersion` | namespace | `100; classification=user-facing` |
| `matching.maxVersionsInDeployment` | namespace | `100; classification=user-facing` |
| `matching.maxVersionsInTaskQueue` | namespace | `200; classification=user-facing` |
| `matching.maxWaitForPollerBeforeFwd` | task queue | `200*1ms; classification=user-facing` |
| `matching.membershipUnloadDelay` | global | `500*1ms; classification=operational-tuning` |
| `matching.metadataUpdateOnAppendInterval` | task queue | `5*1s; classification=user-facing` |
| `matching.namespaceRPS` | namespace | `0; classification=user-facing` |
| `matching.numTaskqueueReadPartitions` | task queue | `defaultNumTaskQueuePartitions; classification=user-facing` |
| `matching.numTaskqueueWritePartitions` | task queue | `defaultNumTaskQueuePartitions; classification=user-facing` |
| `matching.outstandingTaskAppendsThreshold` | task queue | `250; classification=operational-tuning` |
| `matching.partitionScaleAllowedDrift` | task queue | `PartitionScaleAllowedDrift{ Delta: 1, Ratio: 1.5, }; classification=user-facing` |
| `matching.partitionScaleManager` | task queue | `PartitionScaleManagerSettings{ Enabled: false, MaxRate: 0.33, ShrinkRatio: 0.1, ShrinkDelta: 8, BatchSize: 100, BackgroundInterval: 23 * 1s, DrainBufferTime: 15 * 1s, ShadowModeLogInterval: 30 * 1s, }; classification=user-facing` |
| `matching.partitionScaler` | task queue | `SimplePartitionScalerSettings{} (empty/default); classification=user-facing` |
| `matching.persistenceDynamicRateLimitingParams` | global | `DefaultDynamicRateLimitingParams; classification=user-facing` |
| `matching.persistenceGlobalMaxQPS` | global | `0; classification=user-facing` |
| `matching.persistenceGlobalNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `matching.persistenceMaxQPS` | global | `3000; classification=user-facing` |
| `matching.persistenceNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `matching.pollerScalingDecisionsPerSecond` | task queue | `10; classification=user-facing` |
| `matching.pollerScalingMinimumBacklog` | task queue | `200*1ms; classification=user-facing` |
| `matching.pollerScalingTaskAddToDispatchRatio` | task queue | `1.05; classification=user-facing` |
| `matching.pollerScalingWaitTime` | task queue | `5*1s; classification=user-facing` |
| `matching.priorityBacklogForwarding` | task queue | `true; classification=user-facing` |
| `matching.priorityLevels` | task queue | `5; classification=user-facing` |
| `matching.queryPollerUnavailableWindow` | global | `20*1s; classification=user-facing` |
| `matching.queryWorkflowTaskTimeoutLogRate` | task queue | `0.0; classification=user-facing` |
| `matching.rps` | global | `1200; classification=user-facing` |
| `matching.shutdownDrainDuration` | global | `0*1s; classification=user-facing` |
| `matching.spreadRoutingBatchSize` | global | `StaticGradualChange[int](0); classification=user-facing` |
| `matching.taskDeleteInterval` | task queue | `15*1s; classification=operational-tuning` |
| `matching.throttledLogRPS` | global | `20; classification=user-facing` |
| `matching.updateAckInterval` | task queue | `1 * 1m; classification=user-facing` |
| `matching.useSignalsV2ForPollerScaling` | task queue | `true; classification=user-facing` |
| `matching.validatorBatchSize` | task queue | `10; classification=user-facing` |
| `matching.validatorValidationThreshold` | task queue | `600*1s; classification=operational-tuning` |
| `matching.workerControllerNoPollerHookWindow` | global | `5*1s; classification=user-facing` |
| `matching.workerMetricsEventInterval` | namespace | `5*1m; classification=user-facing` |
| `matching.workerRegistryEntryTTL` | global | `5*1m; classification=user-facing` |
| `matching.workerRegistryEvictionInterval` | global | `1*1m; classification=user-facing` |
| `matching.workerRegistryMaxEntries` | global | `1_000_000; classification=user-facing` |
| `matching.workerRegistryMinEvictAge` | global | `1*1m; classification=user-facing` |
| `matching.workerRegistryNumBuckets` | global | `10; classification=user-facing` |
| `matching.wv.DeletedRuleRetentionTime` | namespace | `14*24*1h; classification=user-facing` |
| `matching.wv.ReachabilityBuildIdCatalogGracePeriod` | namespace | `3*1m; classification=user-facing` |
| `matching.wv.VersionDrainageStatusCatalogGracePeriod` | namespace | `3*1m; classification=user-facing` |
| `matching.wv.VersionDrainageStatusRefreshInterval` | namespace | `3*1m; classification=operational-tuning` |
| `matching.wv.reachabilityCacheClosedWFsTTL` | global | `10*1m; classification=user-facing` |
| `matching.wv.reachabilityCacheOpenWFsTTL` | global | `1m; classification=user-facing` |
| `metrics.breakdownByBuildID` | task queue | `true; classification=operational-tuning` |
| `metrics.breakdownByPartition` | task queue | `true; classification=user-facing` |
| `metrics.breakdownByTaskQueue` | task queue | `true; classification=user-facing` |
| `rpc.slowRequestLoggingThreshold` | global | `5*1s; classification=operational-tuning` |
| `scheduler.specMaxIterations` | global | `2*7*24*60*60; classification=user-facing` |
| `scheduler.specWarnIterations` | global | `24*60*60; classification=user-facing` |
| `system.bridgeReadThroughCacheSize` | global | `100; classification=user-facing` |
| `system.bridgeReadThroughCacheTTL` | global | `30*1s; classification=user-facing` |
| `system.catalogAllowList` | namespace | `false; classification=user-facing` |
| `system.catalogArchivalState` | global | `""; classification=user-facing` |
| `system.catalogDisableOrderByClause` | namespace | `true; classification=user-facing` |
| `system.catalogEnableManualPagination` | namespace | `true; classification=user-facing` |
| `system.catalogEnableShadowReadMode` | global | `false; classification=user-facing` |
| `system.catalogPersistenceMaxReadQPS` | global | `9000; classification=user-facing` |
| `system.catalogPersistenceMaxWriteQPS` | global | `9000; classification=user-facing` |
| `system.catalogPersistenceSlowQueryThreshold` | global | `1s; classification=user-facing` |
| `system.chasmSchedulerTimeSkippingEnabled` | namespace | `false; classification=user-facing` |
| `system.clusterMetadataRefreshInterval` | global | `1m; classification=operational-tuning` |
| `system.deadlock.AbortProcess` | global | `false; classification=operational-tuning` |
| `system.deadlock.DumpGoroutines` | global | `true; classification=operational-tuning` |
| `system.deadlock.FailHealthCheck` | global | `false; classification=operational-tuning` |
| `system.deadlock.Interval` | global | `60*1s; classification=operational-tuning` |
| `system.deadlock.MaxWorkersPerRoot` | global | `10; classification=user-facing` |
| `system.disableStreamingAuthorizer` | global | `false; classification=user-facing` |
| `system.disallowQuery` | namespace | `false; classification=user-facing` |
| `system.emitNamespaceLifecycleEvents` | global | `false; classification=user-facing` |
| `system.enableActivityEagerDispatchCheck` | namespace | `false; classification=user-facing` |
| `system.enableActivityEagerExecution` | namespace | `true; classification=user-facing` |
| `system.enableActivityRetryStampIncrement` | global | `false; classification=user-facing` |
| `system.enableAffinityQuery` | namespace | `true; classification=user-facing` |
| `system.enableCancelActivityWorkerCommand` | namespace | `false; classification=user-facing` |
| `system.enableCrossNamespaceCommands` | global | `false; classification=user-facing` |
| `system.enableDataLossMetrics` | global | `false; classification=user-facing` |
| `system.enableDeploymentVersions` | namespace | `true; classification=user-facing` |
| `system.enableDeployments` | namespace | `false; classification=user-facing` |
| `system.enableEagerWorkflowStart` | namespace | `true; classification=user-facing` |
| `system.enableInternodeClientKeepAlive` | global | `false; classification=user-facing` |
| `system.enableInternodeServerKeepAlive` | global | `false; classification=user-facing` |
| `system.enableNamespaceNotActiveAutoForwarding` | namespace | `true; classification=user-facing` |
| `system.enableParentClosePolicyWorker` | global | `true; classification=user-facing` |
| `system.enableReadFromCatalogArchival` | global | `false; classification=user-facing` |
| `system.enableReadFromHistoryArchival` | global | `false; classification=user-facing` |
| `system.enableReadFromSecondaryCatalog` | namespace | `false; classification=user-facing` |
| `system.enableRingpopTLS` | global | `false; classification=user-facing` |
| `system.enableSendTargetVersionChanged` | namespace | `true; classification=user-facing` |
| `system.enableSuggestCaNOnNewTargetVersion` | namespace | `false; classification=user-facing` |
| `system.enableWorkflowEagerDispatchCheck` | namespace | `false; classification=user-facing` |
| `system.forceBridgeEndpointRefreshOnRead` | global | `false; classification=user-facing` |
| `system.forceIndexedAttributesCacheRefreshOnRead` | global | `false; classification=user-facing` |
| `system.forceNamespaceSelectedAPIAutoForwarding` | namespace | `false; classification=user-facing` |
| `system.healthCheckHistoryGRPCSettings` | global | `health.Settings{}; classification=user-facing` |
| `system.historyArchivalState` | global | `""; classification=user-facing` |
| `system.historyHealthSignalLatencyWindowCount` | global | `10; classification=user-facing` |
| `system.historyHealthSignalLatencyWindowSize` | global | `5*1s; classification=user-facing` |
| `system.historyHealthSignalMetricsEnabled` | global | `true; classification=user-facing` |
| `system.historyHealthSignalPercentileLatencySettings` | global | `LatencyHealthChecksPerPercentile{}; classification=user-facing` |
| `system.historyHealthSignalUsePercentiles` | global | `false; classification=user-facing` |
| `system.logAllReqErrors` | namespace | `false; classification=operational-tuning` |
| `system.maxCallbacksPerWorkflow` | namespace | `32; classification=user-facing` |
| `system.maxServiceErrorMessageLength` | global | `4000; classification=user-facing` |
| `system.namespaceCacheRefreshInterval` | global | `2*1s; classification=user-facing` |
| `system.namespaceMinRetentionGlobal` | global | `24*1h; classification=user-facing` |
| `system.namespaceMinRetentionLocal` | global | `1h; classification=user-facing` |
| `system.namespaceReplicationTransportMode` | global | `legacy; classification=user-facing` |
| `system.numConsecutiveWorkflowTaskProblemsToTriggerIndexedAttribute` | namespace | `5; classification=user-facing` |
| `system.operatorRPSRatio` | global | `0.2; classification=user-facing` |
| `system.persistenceHealthSignalAggregationEnabled` | global | `true; classification=user-facing` |
| `system.persistenceHealthSignalBufferSize` | global | `5000; classification=user-facing` |
| `system.persistenceHealthSignalLatencyWindowCount` | global | `10; classification=user-facing` |
| `system.persistenceHealthSignalLatencyWindowSize` | global | `5*1s; classification=user-facing` |
| `system.persistenceHealthSignalMetricsEnabled` | global | `true; classification=user-facing` |
| `system.persistenceHealthSignalPercentileLatencySettings` | global | `LatencyHealthChecksPerPercentile{}; classification=user-facing` |
| `system.persistenceHealthSignalPercentilesEnabled` | global | `false; classification=user-facing` |
| `system.persistenceHealthSignalWindowSize` | global | `10*1s; classification=user-facing` |
| `system.persistenceQPSBurstRatio` | global | `1.0; classification=user-facing` |
| `system.pollWaitForNamespaceRateLimitToken` | namespace | `false; classification=user-facing` |
| `system.refreshBridgeEndpointsLongPollTimeout` | global | `5*1m; classification=user-facing` |
| `system.refreshBridgeEndpointsMinWait` | global | `1*1s; classification=user-facing` |
| `system.retryUnboundedOnSystemResourceExhausted` | global | `false; classification=operational-tuning` |
| `system.ringpopApproximateMaxPropagationTime` | global | `3*1s; classification=user-facing` |
| `system.ringpopReplicaPoints` | global | `100; classification=operational-tuning` |
| `system.secondaryCatalogWritingMode` | global | `"off"; classification=user-facing` |
| `system.suppressErrorSetSystemIndexedAttribute` | namespace | `false; classification=user-facing` |
| `system.timeSkippingMaxAccumulatedDuration` | global | `10*365*24*1h; classification=user-facing` |
| `system.timeSkippingMaxSkipPerSession` | namespace | `200; classification=user-facing` |
| `system.transactionSizeLimit` | global | `primitives.DefaultTransactionSizeLimit; classification=user-facing` |
| `system.useRevisionNumberForWorkerVersioning` | namespace | `true; classification=user-facing` |
| `system.workerCommandsDispatchTimeout` | global | `5*1s*debug.TimeoutMultiplier; classification=user-facing` |
| `system.workerCommandsMaxAttempts` | global | `30; classification=user-facing` |
| `system.workflowTimeSkippingEnabled` | namespace | `false; classification=user-facing` |
| `worker.ESProcessorAckTimeout` | global | `30*1s; classification=user-facing` |
| `worker.ESProcessorBulkActions` | global | `500; classification=user-facing` |
| `worker.ESProcessorBulkSize` | global | `16*1024*1024; classification=user-facing` |
| `worker.ESProcessorFlushInterval` | global | `1*1s; classification=user-facing` |
| `worker.ESProcessorNumOfWorkers` | global | `2; classification=user-facing` |
| `worker.ParentCloseMaxConcurrentActivityExecutionSize` | global | `1000; classification=user-facing` |
| `worker.ParentCloseMaxConcurrentActivityTaskPollers` | global | `4; classification=user-facing` |
| `worker.ParentCloseMaxConcurrentWorkflowTaskExecutionSize` | global | `1000; classification=user-facing` |
| `worker.ParentCloseMaxConcurrentWorkflowTaskPollers` | global | `4; classification=user-facing` |
| `worker.ScannerMaxConcurrentActivityExecutionSize` | global | `10; classification=user-facing` |
| `worker.ScannerMaxConcurrentActivityTaskPollers` | global | `8; classification=user-facing` |
| `worker.ScannerMaxConcurrentWorkflowTaskExecutionSize` | global | `10; classification=user-facing` |
| `worker.ScannerMaxConcurrentWorkflowTaskPollers` | global | `8; classification=user-facing` |
| `worker.adminBatcherGlobalRPS` | global | `0; classification=user-facing` |
| `worker.adminBatcherHostRPS` | global | `100; classification=user-facing` |
| `worker.affinityCacheSize` | global | `0; classification=user-facing` |
| `worker.batcherConcurrency` | namespace | `5; classification=user-facing` |
| `worker.batcherRPS` | namespace | `50; classification=user-facing` |
| `worker.buildIdScavengerCatalogRPS` | global | `1.0; classification=user-facing` |
| `worker.buildIdScavengerEnabled` | global | `false; classification=user-facing` |
| `worker.deleteNamespaceActivityLimitsConfig` | global | `sdkworker.Options{}; classification=user-facing` |
| `worker.enableHistoryRateLimiter` | global | `false; classification=user-facing` |
| `worker.enableNamespaceBatcher` | namespace | `true; classification=user-facing` |
| `worker.enableScheduler` | namespace | `true; classification=user-facing` |
| `worker.executionDataDurationBuffer` | global | `1h*24*90; classification=user-facing` |
| `worker.executionEnableHistoryEventIdValidator` | global | `true; classification=user-facing` |
| `worker.executionScannerPerHostQPS` | global | `10; classification=user-facing` |
| `worker.executionScannerPerShardQPS` | global | `1; classification=user-facing` |
| `worker.executionScannerWorkerCount` | global | `8; classification=user-facing` |
| `worker.executionsScannerEnabled` | global | `false; classification=user-facing` |
| `worker.generateMigrationTaskViaFrontend` | global | `false; classification=user-facing` |
| `worker.historyScannerDataMinAge` | global | `60*24*1h; classification=user-facing` |
| `worker.historyScannerEnabled` | global | `true; classification=user-facing` |
| `worker.historyScannerVerifyRetention` | global | `true; classification=user-facing` |
| `worker.indexerConcurrency` | global | `100; classification=user-facing` |
| `worker.perNamespaceWorkerCount` | namespace | `1; classification=user-facing` |
| `worker.perNamespaceWorkerOptions` | namespace | `sdkworker.Options{}; classification=user-facing` |
| `worker.perNamespaceWorkerStartRate` | global | `10.0; classification=user-facing` |
| `worker.persistenceDynamicRateLimitingParams` | global | `DefaultDynamicRateLimitingParams; classification=user-facing` |
| `worker.persistenceGlobalMaxQPS` | global | `0; classification=user-facing` |
| `worker.persistenceGlobalNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `worker.persistenceMaxQPS` | global | `500; classification=user-facing` |
| `worker.persistenceNamespaceMaxQPS` | namespace | `0; classification=user-facing` |
| `worker.protectedNamespaces` | global | `([]string)(nil); classification=user-facing` |
| `worker.reactivationSignalDedupCacheMaxSize` | global | `10000; classification=user-facing` |
| `worker.removableBuildIdDurationSinceDefault` | global | `1h; classification=user-facing` |
| `worker.scannerPersistenceMaxQPS` | global | `100; classification=user-facing` |
| `worker.scheduleInvariantsScannerOptions` | global | `DefaultScheduleInvariantsScannerParams; classification=user-facing` |
| `worker.schedulerLocalActivitySleepLimit` | namespace | `5*1s; classification=user-facing` |
| `worker.schedulerNamespaceStartWorkflowRPS` | namespace | `30.0; classification=user-facing` |
| `worker.schedulerV1VersionCeiling` | namespace | `-1; classification=user-facing` |
| `worker.schedulerV1VersionOverride` | namespace | `-1; classification=user-facing` |
| `worker.taskQueueScannerEnabled` | global | `true; classification=user-facing` |
| `worker.throttledLogRPS` | global | `20; classification=user-facing` |
| `frontend.allowDeleteNamespaceIfNexusEndpointTarget` | global | `false; classification=user-facing` |
| `frontend.disableListVisibilityByFilter` | namespace | `false; classification=user-facing` |
| `frontend.globalNamespaceRPS.visibility` | namespace | `0; classification=user-facing` |
| `frontend.namespaceBurstRatio.visibility` | namespace | `1; classification=user-facing` |
| `frontend.namespaceRPS.visibility` | namespace | `10; classification=user-facing` |
| `frontend.nexusForwardRequestUseEndpointDispatch` | global | `false; classification=user-facing` |
| `frontend.nexusRequestHeadersBlacklist` | global | `built-in header denylist (matches all host/authority headers by default); classification=user-facing` |
| `frontend.searchAttributesNumberOfKeysLimit` | namespace | `100; classification=user-facing` |
| `frontend.searchAttributesSizeOfValueLimit` | namespace | `2*1024; classification=user-facing` |
| `frontend.searchAttributesTotalSizeLimit` | namespace | `40*1024; classification=user-facing` |
| `frontend.visibilityArchivalQueryMaxPageSize` | global | `10000; classification=user-facing` |
| `frontend.visibilityMaxPageSize` | namespace | `1000; classification=user-facing` |
| `history.disableFetchRelocatableAttributesFromVisibility` | namespace | `false; classification=user-facing` |
| `history.enableVisibilityArchivalRecordDeduplication` | namespace | `false; classification=user-facing` |
| `history.maxTotalUpdates.suggestContinueAsNewThreshold` | namespace | `0.9; classification=user-facing` |
| `history.visibilityProcessorEnableCloseWorkflowCleanup` | namespace | `false; classification=user-facing` |
| `history.visibilityProcessorEnsureCloseBeforeDelete` | global | `false; classification=user-facing` |
| `history.visibilityProcessorMaxPollHostRPS` | global | `0; classification=user-facing` |
| `history.visibilityProcessorMaxPollInterval` | global | `1*1m; classification=user-facing` |
| `history.visibilityProcessorMaxPollIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.visibilityProcessorMaxPollRPS` | global | `20; classification=user-facing` |
| `history.visibilityProcessorPollBackoffInterval` | global | `5*1s; classification=user-facing` |
| `history.visibilityProcessorRelocateAttributesMinBlobSize` | namespace | `0; classification=user-facing` |
| `history.visibilityProcessorSchedulerActiveRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.visibilityProcessorSchedulerStandbyRoundRobinWeights` | namespace | `nil; classification=user-facing` |
| `history.visibilityProcessorSchedulerWorkerCount` | global | `512; classification=user-facing` |
| `history.visibilityProcessorUpdateAckInterval` | global | `30*1s; classification=user-facing` |
| `history.visibilityProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15; classification=user-facing` |
| `history.visibilityQueueMaxReaderCount` | global | `2; classification=user-facing` |
| `history.visibilityTaskBatchSize` | global | `100; classification=user-facing` |
| `internal-frontend.globalNamespaceRPS.visibility` | namespace | `0; classification=user-facing` |
| `limit.historyCount.suggestContinueAsNew` | namespace | `4*1024; classification=user-facing` |
| `limit.historySize.suggestContinueAsNew` | namespace | `4*1024*1024; classification=user-facing` |
| `matching.listNexusEndpointsLongPollTimeout` | global | `5*1m-10*1s; classification=user-facing` |
| `matching.nexusEndpointsRefreshInterval` | global | `10*1s; classification=user-facing` |
| `matching.wv.ReachabilityBuildIdVisibilityGracePeriod` | namespace | `3*1m; classification=user-facing` |
| `matching.wv.VersionDrainageStatusVisibilityGracePeriod` | namespace | `3*1m; classification=user-facing` |
| `system.enableReadFromSecondaryVisibility` | namespace | `false; classification=user-facing` |
| `system.enableReadFromVisibilityArchival` | global | `false; classification=user-facing` |
| `system.enableStickyQuery` | namespace | `true; classification=user-facing` |
| `system.forceNexusEndpointRefreshOnRead` | global | `false; classification=user-facing` |
| `system.forceSearchAttributesCacheRefreshOnRead` | global | `false; classification=user-facing` |
| `system.nexusReadThroughCacheSize` | global | `100; classification=user-facing` |
| `system.nexusReadThroughCacheTTL` | global | `30*1s; classification=user-facing` |
| `system.numConsecutiveWorkflowTaskProblemsToTriggerSearchAttribute` | namespace | `5; classification=user-facing` |
| `system.refreshNexusEndpointsLongPollTimeout` | global | `5*1m; classification=user-facing` |
| `system.refreshNexusEndpointsMinWait` | global | `1*1s; classification=user-facing` |
| `system.secondaryVisibilityWritingMode` | global | `"off"; classification=user-facing` |
| `system.suppressErrorSetSystemSearchAttribute` | namespace | `false; classification=user-facing` |
| `system.visibilityAllowList` | namespace | `false; classification=user-facing` |
| `system.visibilityArchivalState` | global | `""; classification=user-facing` |
| `system.visibilityDisableOrderByClause` | namespace | `true; classification=user-facing` |
| `system.visibilityEnableManualPagination` | namespace | `true; classification=user-facing` |
| `system.visibilityEnableShadowReadMode` | global | `false; classification=user-facing` |
| `system.visibilityPersistenceMaxReadQPS` | global | `9000; classification=user-facing` |
| `system.visibilityPersistenceMaxWriteQPS` | global | `9000; classification=user-facing` |
| `system.visibilityPersistenceSlowQueryThreshold` | global | `1s; classification=user-facing` |
| `worker.buildIdScavengerVisibilityRPS` | global | `1.0; classification=user-facing` |
| `worker.stickyCacheSize` | global | `0; classification=user-facing` |
<!-- END GENERATED A.1 DYNAMIC CONFIG -->
