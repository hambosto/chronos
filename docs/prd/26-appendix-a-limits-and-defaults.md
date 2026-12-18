## Appendix A. Limits and Defaults

Every value is a dynamic configuration key (D01) with this default. Warning thresholds log a warning and set a flag. Error thresholds reject the operation or fail the task.

| Limit | Default |
| --- | --- |
| Single payload size | warn at 512 KiB, error at 2 MiB (per payload; configurable) |
| Single API request message | 4 MiB hard cap |
| One engine transaction (all events and tasks written together) | 4 MiB |
| History size | warn at 10 MiB, error at 50 MiB (the execution is terminated) |
| History event count | warn at 10,240, error at 51,200 (the execution is terminated) |
| Total updates recorded in history per execution | 2,000 (terminates above) |
| Signals received per execution | 10,000 (terminates above) |
| In-flight updates per execution | 10 |
| Pending activities per workflow | 2,000 |
| Pending child workflows per workflow | 2,000 |
| Pending outgoing signals to other workflows | 2,000 |
| Pending outgoing cancel requests to other workflows | 2,000 |
| Pending bridge calls per workflow | 30 (documented default; current newer workflow-state configuration uses 2,000 as its default, so Chronos uses the documented 30 as the safer legacy-compatible default and records the source divergence in the audit/decisions) |
| Completion callbacks attached per workflow | 32 (`system.maxCallbacksPerWorkflow` default 32; allowed update kinds default `[bridge]`, `workflow.enabledCallbackKinds`) |
| Completion callbacks per Direct Activity or Direct bridge call | 2,000 max and 2 MiB total per execution (`callback.maxPerExecution` 2,000; `callback.totalMaxSizePerExecution` 2 MiB); callback URL at most 1,000 bytes; accumulated callback headers at most 8 KiB; Direct Activity callback kinds default `[bridge]` (`activity.enabledCallbackKinds`) when `activity.enableCallbacks` is true |
| Callback source context and total callback size | 1 MiB per callback (`callback.bridgeHandler.sourceContext.maxSize`); 2 MiB total per execution; callback request timeout 10 seconds; bridge handler callback kinds off by default (`bridge.enabledCallbackKinds` default empty; adding `bridgeHandler` enables worker callbacks; standalone bridge calls enabled by default by `bridge.enableStandalone`) |
| Bridge operation handler and completion callbacks (T35, T36) | handler deadline 10 seconds; at most one async backing per invocation; one signal per invocation through the bridge-aware workflow client; query-backed sync operations require reference server 1.33.0; update-backed operations require 1.32.0 and update cancellation returns `NOT_IMPLEMENTED`; handler validation errors return retryable `INTERNAL`; Direct Activity backing requires activity ID plus start-to-close or schedule-to-close timeout; callback target same namespace only with task queue/service/operation; callback notification returns empty acknowledgement; at-least-once delivery |
| Event groups (W32) | explicit group ID nonempty and stored verbatim (never codec-encoded); label decoded text at most 400 bytes default; explicit/per-command groups additive with first-ID-wins; update handler implicit `inbound-update:<updateID>` group replaces ambient explicit scope; no limit on event type or dedicated capability field |
| Links | at most 10 links per API request; 4,000 bytes per link; at most 2,000 links and 2 MiB total per Direct Activity or Direct bridge call |
| Activity rules (W28) | 10 rules per namespace by default (`rule.maxActivityRulesPerNamespace`; reference default 10); feature flag default false |
| Virtual time (W29) | workflow and schedule feature flags both default false; default max skips per session 200; maximum accumulated skipped duration 10 years (3,650 days); fast-forward duration must be positive and below the accumulated cap; schedule enabling requires a bounded fast-forward |
| Worker settings (Q14) | feature flag default true; workflow cache size and simple (`max_pollers`) or autoscaling (`min_pollers` >= 1, `max_pollers` >= min, `initial_pollers` between min and max) poller behavior |
| Namespace soft delete and restore (N09) | soft-delete flag `frontend.enableNamespaceSoftDelete` default false; restore convergence wait 5s (`frontend.namespaceRestoreConvergenceWait`), convergence poll 200ms; restore job page size 1,000; refresh rate 100 requests/second (`worker.namespaceRestoreRefreshRPS`); refresh concurrency 20 (`worker.namespaceRestoreRefreshConcurrency`); activity heartbeat timeout 1 minute with heartbeat checkpoint every 15 seconds and after each page; refresh activity retry initial 10s, coefficient 1.7, max 5m; per-cluster refresh retry 1s doubling to max 1m; one restore record per namespace |
| Session workers (Q15) | single-session flag `frontend.enableSingleSessionWorkers` default false; multi-session flag `frontend.enableMultiSessionWorkers` default false; single-session loaded queues cluster-wide limit 1,000 per namespace (`matching.maxLoadedSingleSessionQueuesGlobal`, divided by node count rounded down per node, non-positive disables); dead multi-session queue drain max 100 requests/second (`matching.sessionWorkerQueueDrainMaxRatePerSecond`); exclusive single-session binding is never replaced and is cleared only for reported bound-worker loss; bound workflows' affinity schedule-to-start timeout equals the workflow run timeout; a failed drain is not retried |
| Completion pagination (Q16) | flag `history.enableWorkflowTaskCompletionPagination` default false; 0-indexed pages, max 1,024 pages; intermediate page requires at least one command; per-workflow buffer 40 MiB (`history.workflowTaskCompletionBufferSizeLimit`, 0 disables per-workflow limit), process total 1 GiB (`history.workflowTaskCompletionBufferTotalSizeLimit`, 0 disables), namespace share 0.5 (`history.workflowTaskCompletionBufferNamespaceRatio`), new-pagination admission ratio 0.75 (`history.workflowTaskCompletionBufferNewPaginationRatio`, values outside `(0,1]` treated as 1); non-paginated request cap 4 MiB; per-workflow overflow clears buffer, fails task with `RequestTooLarge` and terminates only on attempt 1 (later attempts return `InvalidArgument` and time out); SDK page cap 3.5 MiB, at most 3 concurrent intermediate pages, buffer-lost retry 100ms doubling capped 5s |
| Speculative workflow tasks (W31) | in-memory schedule-to-start timeout 5s on normal/session queues and affinity queue schedule-to-start timeout on affinity queues; in-memory start-to-close timeout = workflow task timeout (default 10s, extended on retry attempts by workflow task retry backoff); discard allowed only for no commands/force-new/heartbeat and only update rejections; without capability discard only when no interleaved events beyond last completed started event + 2; with capability commit when extra interleaved events exceed `history.discardSpeculativeWorkflowTaskMaximumEventsCount` default 10; `history.sendTransientOrSpeculativeWorkflowTaskEvents` default true |
| Early workflow task heartbeat (Q17) | experimental best-effort notification; rollout `history.workflowHeartbeatNotificationRolloutPercent` default 0 (stable hash of namespace and workflow ID; 0 none, 100 all); dispatch timeout `history.workflowHeartbeatNotificationDispatchTimeout` default 600ms; at most one attempt for the first eligible buffered input or first admitted update per started workflow task; requires worker capability and control queue |
| Update completion callbacks (W30) | flag `history.enableUpdateCallbacks` default false; namespace capability true only when callback subsystem enabled and flag true; allowed workflow callback kinds default `[bridge]` (`workflow.enabledCallbackKinds`); callbacks require non-empty request ID and are aggregated across pending/in-flight updates; 32 callbacks per workflow and 2 MiB total; callback URL at most 1,000 bytes; callback headers at most 8 KiB total; existing callbacks still fire when flag disabled |
| Poller scaling and poller groups (Q18) | `poller_autoscaling` capability always true; automatic enrollment flag `frontend.pollerAutoscalingAutoEnroll` default false; auto-enrolled default autoscaling initial 5, min 1, max 100; scale-down wait `matching.pollerScalingWaitTime` default 5s for tasks not from the database backlog (check precedes rate limit); scale-up decision rate limit `matching.pollerScalingDecisionsPerSecond` default 10 per second per poller per physical queue manager; scale-up delay threshold `matching.pollerScalingMinimumBacklog` default 200ms; add/dispatch ratio `matching.pollerScalingTaskAddToDispatchRatio` default 1.05; decision metrics enabled true; v2 scaling signals enabled true; poller groups weighted snapshots with version monotonic check and at least one pending poll per advertised group (even weight 0) |
| Worker control channel | dedicated per-worker control queue (`chronos-system/worker-control/<namespace>/<groupingKey>`), poll kind `worker_control`; activity-cancel command flag `system.enableCancelActivityWorkerCommand` default true; ordinary command dispatch timeout `system.workerCommandsDispatchTimeout` default 5s (with debug multiplier); transport retry attempts 30; early heartbeat direct dispatch timeout `history.workflowHeartbeatNotificationDispatchTimeout` default 600ms; Matching uses `matching.latencySensitiveMinDispatchTimeout` default 100ms for worker-command queues |
| Activity binding changes (Q10) | heartbeat `activity_info` carries cumulative `ADD`/`REMOVE` task-token operations since last acknowledged version; only when capability `automatic_activity_rescheduling` is true and only on `RecordWorkerHeartbeat`; lease expiry while bound may fail the attempt without waiting for activity timeout; `worker.durableHeartbeatsEnabled` default false, minimum heartbeat timeout 2 minutes, group retention 24h |
| Standalone activity feature flags | `activity.enableStandalone` true; `activity.startDelayEnabled` true; `activity.enableEagerStart` true; `activity.enableCallbacks` false; `activity.enabledCallbackKinds` default `[bridge]` (reference kind mapping in the audit); `engine.standaloneActivityOperatorCommandsEnabled` default false; batch operations for standalone activities and standalone bridge calls default false |
| Host sessions (A14) | `CreationTimeout` and `ExecutionTimeout` required (no default); `HeartbeatTimeout` default 20 seconds; heartbeat interval capped at 10 seconds; `MaxConcurrentSessionExecutionSize` default 1,000 |
| Identifier length (workflow ID, workflow type, activity ID and type, timer ID, signal, query and update names and IDs, task queue name, indexed attribute names, namespace, failure reason, identity, request ID) | 1,000 characters (`limit.maxIDLength`); a deployment may lower it (the reference development sample sets 255) |
| Failure reason and identity strings | bounded by the identifier limit (1,000 characters) |
| Indexed attribute value size | 2 KiB, with at most 255 characters for a string value |
| Total indexed attribute size per execution | 40 KiB |
| Custom indexed attributes per namespace (per type) | Bool 3, Datetime 3, Double 3, Int 3, Keyword 10, KeywordList 3, Text 3 (configurable, raise them freely on Postgres) |
| Namespace retention after close | default 72 hours; minimum 1 hour for a local namespace and 24 hours for a global namespace; 0 is rejected |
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
| On-demand worker controller instances | 100 per namespace by default (`workercontroller.maxInstances`, constrainable per namespace); on-demand scaling is disabled by default and enabled by dynamic config |
| Payload offload threshold (D02) | 256 KiB default; a serialized payload at or above the threshold is offloaded (0 is interpreted as the 256 KiB default; a threshold of 1 offloads every payload); maximum payload size 50 MiB |
| External payload catalog attributes (D02) | `ExternalPayloadCount` (Int) and `ExternalPayloadSizeBytes` (Int) are maintained on the catalog execution in the same transaction as offload reference changes; both are 0 when no payload is externalized |
| Release controller resources (T15) | release name and build ID at most 63 characters; worker-group name at most 24 characters (`default` reserved); generated Kubernetes Deployment names at most 47 characters (hash-shortened); rollback detection window defaults to 1h (`0s` disables, `Manual` suppresses); sunset scale-down delay defaults to 1h and delete delay to 24h after drained |
| Priority key (Q07) | 1 to 5, default 3, lower runs first |
| Fairness key and weight (Q08) | key up to 64 bytes, weight 0.001 to 1000, default 1; fairness-key weight overrides up to 1,000 per task queue (Q12) |
| Live streams (W26) | batch interval 2s, publisher dedupe TTL 15 minutes, publish retry window 10 minutes (must be below the TTL), poll response cap about 1 MiB, poll cooldown 100ms, one stream per workflow |
| Schedule catch-up window (S03) | default 1 year, minimum 10 seconds, measured from the jitter-adjusted action time |
| Schedule description lists | next 10 action times, last 10 actions; jitter random 0 to max bounded by the next action |
| Bridge call limits (T13, T14) | single request timeout 10 seconds; minimum remaining request timeout 1.5 seconds; minimum remaining dispatch timeout 1 second; 30 concurrent pending operations per workflow (documented default; newer source default 2,000 noted above); service and operation names at most 1,000 bytes; operation token at most 4,096 bytes; total headers at most 8,192 bytes; request headers `request-timeout` and server-disallowed headers rejected; retry initial 1 second, max 1 hour, no expiration; synchronous handler deadline 10s; schedule-to-close maximum default 0 = unlimited (Chronos configurable; managed reference caps it at 60 days); schedule-to-start and start-to-close default none (zero); handler callback deadline 10s; callback retries unlimited until success, non-retryable error or retention; callback source context 1 MiB per callback and 2 MiB total per execution; circuit breaker opens after 5 consecutive retryable errors, stays open 60s, allows 1 probe |
| Worker registry (Q10) | heartbeat interval default 60 seconds (client option 1s–60s inclusive or negative to disable); entry TTL 5 minutes, eviction scan 1 minute, minimum eviction age 1 minute, maximum 1,000,000 entries across namespaces; durable heartbeat flags off by default with minimum heartbeat timeout 2 minutes and group retention 24 hours |
| Schedule idle auto-deletion (S01/S04) | default idle wait 7 days (`scheduler.idleTime`); deadline anchored to last event time; paused schedules and pending backfills hold it open; create, update, trigger or action restarts the wait |
| Workflow pause flag (W20) | default false |
| Fairness flag (Q08) | default false |
| Release build limit (Q05) | default 100 (`matching.maxVersionsInDeployment`) |
| User metadata (W23) | static summary at most 200 bytes (single line); static details at most 20,000 bytes (multi-line); activity and timer summary at most 200 bytes |

---

<!-- BEGIN GENERATED A.1 DYNAMIC CONFIG -->
### A.1 Dynamic configuration reference (D01)

Every key is a Chronos dynamic configuration key with its scope and default. Keys may be overridden by file or `dynamic_config` table entries, constrained by `namespace`, `taskQueueName` and `taskType` (`workflow` or `activity`) with most-specific constraint winning. A deployment that lowers an error threshold rejects operations or fails tasks with the corresponding cause in Appendix D; warning thresholds log and set a flag. The one reference key excluded for using a non-PostgreSQL listing backend is recorded in `docs/parity/dynamic-config.csv` with its exclusion reason.

| Key | Scope | Default |
| --- | --- | --- |
| `admin.enableDescribeMutableStateRateLimit` | global | `false` |
| `admin.enableListHistoryTasks` | global | `true` |
| `admin.matchingNamespaceTaskqueueToPartitionDispatchRate` | task queue | `1000` |
| `admin.matchingNamespaceToPartitionDispatchRate` | namespace | `10000` |
| `chasm.maxLinksPerComponent` | namespace | `2000` |
| `dynamicconfig.subscriptionPollInterval` | global | `1m` |
| `frontend.ListWorkersEnabled` | namespace | `true` |
| `frontend.MaxConcurrentAdminBatchOperation` | global | `10` |
| `frontend.MaxConcurrentAdminBatchOperationPerNamespace` | namespace | `1` |
| `frontend.MaxConcurrentBatchOperationPerNamespace` | namespace | `1` |
| `frontend.MaxExecutionCountBatchOperationPerNamespace` | namespace | `1000` |
| `frontend.WorkerCommandsEnabled` | namespace | `false` |
| `frontend.WorkerHeartbeatsEnabled` | namespace | `true` |
| `frontend.WorkflowPauseEnabled` | namespace | `false` |
| `frontend.allowDeleteNamespaceIfBridgeEndpointTarget` | global | `false` |
| `frontend.allowedExperiments` | namespace | `empty list` |
| `frontend.blockOldVersioningPollers` | namespace | `false` |
| `frontend.bridgeForwardRequestUseEndpointDispatch` | global | `false` |
| `frontend.bridgeRequestHeadersBlacklist` | global | `ConvertWildcardStringListToRegexp` |
| `frontend.callbackHeaderMaxLength` | namespace | `8*1024` |
| `frontend.callbackURLMaxLength` | namespace | `1000` |
| `frontend.catalogArchivalQueryMaxPageSize` | global | `10000` |
| `frontend.catalogMaxPageSize` | namespace | `1000` |
| `frontend.contextMetadataSetTrailer` | global | `false` |
| `frontend.deleteNamespaceConcurrentDeleteExecutionsActivities` | global | `4` |
| `frontend.deleteNamespaceDeleteActivityRPS` | global | `100` |
| `frontend.deleteNamespaceDeletePageSize` | global | `1000` |
| `frontend.deleteNamespaceNamespaceDeleteDelay` | global | `0*1h` |
| `frontend.deleteNamespacePagesPerExecution` | global | `256` |
| `frontend.deleteNamespaceUseChasmDeleteExecution` | global | `false` |
| `frontend.disableListCatalogByFilter` | namespace | `false` |
| `frontend.disabledScheduleValidations` | namespace | `empty list` |
| `frontend.enableBatchOperationsForStandaloneActivities` | namespace | `false` |
| `frontend.enableBatcher` | namespace | `true` |
| `frontend.enableCancelWorkerPollsOnShutdown` | namespace | `true` |
| `frontend.enableMatchingFanOutForPollCancellation` | namespace | `true` |
| `frontend.enablePrincipalHeader` | namespace | `true` |
| `frontend.enablePrincipalPropagation` | namespace | `false` |
| `frontend.enableSchedules` | namespace | `true` |
| `frontend.enableServerVersionCheck` | global | `os.Getenv("Chronos_VERSION_CHECK_DISABLED") == ""` |
| `frontend.enableTokenNamespaceEnforcement` | global | `true` |
| `frontend.enableUpdateWorkflowExecution` | namespace | `true` |
| `frontend.enableUpdateWorkflowExecutionAsyncAccepted` | namespace | `true` |
| `frontend.exposeAuthorizerErrors` | global | `false` |
| `frontend.globalInternalPerNSNamespaceCount` | namespace | `0` |
| `frontend.globalNamespaceCount` | namespace | `0` |
| `frontend.globalNamespaceRPS` | namespace | `0` |
| `frontend.globalNamespaceRPS.catalog` | namespace | `0` |
| `frontend.globalNamespaceRPS.namespaceReplicationInducingAPIs` | namespace | `10` |
| `frontend.globalNamespaceWorkerDeploymentReadBurstRatio` | namespace | `10` |
| `frontend.globalNamespaceWorkerDeploymentReadRPS` | namespace | `50` |
| `frontend.globalRPS` | global | `0` |
| `frontend.historyHostErrorPercentage` | global | `0.5` |
| `frontend.historyMaxPageSize` | namespace | `primitives.GetHistoryMaxPageSize` |
| `frontend.httpAllowedHosts` | global | `ConvertWildcardStringListToRegexp` |
| `frontend.indexed_attributesNumberOfKeysLimit` | namespace | `100` |
| `frontend.indexed_attributesSizeOfValueLimit` | namespace | `2*1024` |
| `frontend.indexed_attributesTotalSizeLimit` | namespace | `40*1024` |
| `frontend.internalPerNSNamespaceCount` | namespace | `1200` |
| `frontend.keepAliveMaxConnectionAge` | global | `5*1m` |
| `frontend.keepAliveMaxConnectionAgeGrace` | global | `70*1s` |
| `frontend.keepAliveMaxConnectionIdle` | global | `2*1m` |
| `frontend.keepAliveMinTime` | global | `10*1s` |
| `frontend.keepAlivePermitWithoutStream` | global | `true` |
| `frontend.keepAliveTime` | global | `1*1m` |
| `frontend.keepAliveTimeout` | global | `10*1s` |
| `frontend.linkMaxSize` | namespace | `4000` |
| `frontend.maskInternalErrorDetails` | namespace | `true` |
| `frontend.maxBadBinaries` | namespace | `10` |
| `frontend.maxWorkflowRulesPerNamespace` | namespace | `10` |
| `frontend.maxlinksPerRequest` | namespace | `10` |
| `frontend.namespaceBurstRatio` | namespace | `2` |
| `frontend.namespaceBurstRatio.catalog` | namespace | `1` |
| `frontend.namespaceBurstRatio.namespaceReplicationInducingAPIs` | namespace | `10` |
| `frontend.namespaceCount` | namespace | `1200` |
| `frontend.namespaceRPS` | namespace | `2400` |
| `frontend.namespaceRPS.catalog` | namespace | `10` |
| `frontend.namespaceRPS.namespaceReplicationInducingAPIs` | namespace | `1` |
| `frontend.persistenceDynamicRateLimitingParams` | global | `DefaultDynamicRateLimitingParams` |
| `frontend.persistenceGlobalMaxQPS` | global | `0` |
| `frontend.persistenceGlobalNamespaceMaxQPS` | namespace | `0` |
| `frontend.persistenceMaxQPS` | global | `2000` |
| `frontend.persistenceNamespaceMaxQPS` | namespace | `0` |
| `frontend.pollerAutoscalingAutoEnroll` | namespace | `false` |
| `frontend.reachabilityQuerySetDurationSinceDefault` | global | `5*1m` |
| `frontend.resourceExhaustedRetryDelayFloor` | namespace | `0` |
| `frontend.rps` | global | `2400` |
| `frontend.rps.namespaceReplicationInducingAPIs` | global | `20` |
| `frontend.sendRawWorkflowHistory` | namespace | `false` |
| `frontend.shutdownDrainDuration` | global | `0*1s` |
| `frontend.shutdownFailHealthCheckDuration` | global | `0*1s` |
| `frontend.throttledLogRPS` | global | `20` |
| `frontend.workerVersioningDataAPIs` | namespace | `false` |
| `frontend.workerVersioningRuleAPIs` | namespace | `false` |
| `frontend.workerVersioningWorkflowAPIs` | namespace | `true` |
| `frontend.workflowRulesAPIsEnabled` | namespace | `false` |
| `history.ChasmStandbyTaskDiscardDelay` | engine task type | `24*1h` |
| `history.EnableHistoryReplicationRateLimiter` | namespace | `convertHistoryReplicationRateLimiterSettings` |
| `history.EnableReplicationReaderGroup` | global | `false` |
| `history.EnableReplicationReceiverSlowSubmissionFlowControl` | global | `false` |
| `history.EnableReplicationTaskBatching` | global | `false` |
| `history.EnableReplicationTaskTieredProcessing` | global | `false` |
| `history.MaxBufferedQueryCount` | global | `1` |
| `history.ReplicationDLQMaxRetryAttempts` | global | `0` |
| `history.ReplicationEnableDLQMetrics` | global | `true` |
| `history.ReplicationEnableRateLimit` | global | `true` |
| `history.ReplicationEnableRateLimitShadowMode` | global | `false` |
| `history.ReplicationEnableUpdateWithNewTaskMerge` | global | `false` |
| `history.ReplicationExecutableTaskErrorRetryBackoffCoefficient` | global | `1.2` |
| `history.ReplicationExecutableTaskErrorRetryExpiration` | global | `10*1m` |
| `history.ReplicationExecutableTaskErrorRetryMaxAttempts` | global | `80` |
| `history.ReplicationExecutableTaskErrorRetryMaxInterval` | global | `5*1s` |
| `history.ReplicationExecutableTaskErrorRetryWait` | global | `1*1s` |
| `history.ReplicationLowPriorityProcessorSchedulerWorkerCount` | global | `128` |
| `history.ReplicationLowPriorityTaskParallelism` | global | `1` |
| `history.ReplicationMultipleBatches` | global | `false` |
| `history.ReplicationProcessorSchedulerQueueSize` | global | `128` |
| `history.ReplicationProcessorSchedulerWorkerCount` | global | `512` |
| `history.ReplicationProgressCacheMaxSize` | global | `128000` |
| `history.ReplicationProgressCacheTTL` | global | `1h` |
| `history.ReplicationReceiverLivenessMultiplier` | global | `3` |
| `history.ReplicationReceiverMaxOutstandingTaskCount` | global | `500` |
| `history.ReplicationReceiverSlowSubmissionWindow` | global | `10*1s` |
| `history.ReplicationReceiverSubmissionLatencyThreshold` | global | `1*1s` |
| `history.ReplicationResendMaxBatchCount` | global | `10` |
| `history.ReplicationStreamEventLoopRetryMaxAttempts` | global | `100` |
| `history.ReplicationStreamMaxLifetime` | global | `0` |
| `history.ReplicationStreamMaxLifetimeJitter` | global | `0.1` |
| `history.ReplicationStreamReadBufferSize` | global | `0` |
| `history.ReplicationStreamSendEmptyTaskDuration` | global | `1m` |
| `history.ReplicationStreamSenderErrorRetryBackoffCoefficient` | global | `1.2` |
| `history.ReplicationStreamSenderErrorRetryExpiration` | global | `3*1m` |
| `history.ReplicationStreamSenderErrorRetryMaxAttempts` | global | `80` |
| `history.ReplicationStreamSenderErrorRetryMaxInterval` | global | `3*1s` |
| `history.ReplicationStreamSenderErrorRetryWait` | global | `1*1s` |
| `history.ReplicationStreamSenderHighPriorityQPS` | global | `100` |
| `history.ReplicationStreamSenderLivenessMultiplier` | global | `10` |
| `history.ReplicationStreamSenderLowPriorityQPS` | global | `100` |
| `history.ReplicationStreamSenderSkipStuckTask` | global | `false` |
| `history.ReplicationStreamSyncStatusDuration` | global | `1*1s` |
| `history.ReplicationTaskApplyTimeout` | global | `20*1s` |
| `history.ReplicationTaskConverterLowPriorityLockMaxAttempts` | global | `3` |
| `history.ReplicationTaskFetcherAggregationInterval` | global | `2*1s` |
| `history.ReplicationTaskFetcherErrorRetryWait` | global | `1s` |
| `history.ReplicationTaskFetcherParallelism` | global | `4` |
| `history.ReplicationTaskFetcherTimerJitterCoefficient` | global | `0.15` |
| `history.ReplicationTaskProcessorCleanupInterval` | shard ID | `1*1m` |
| `history.ReplicationTaskProcessorCleanupJitterCoefficient` | shard ID | `0.15` |
| `history.ReplicationTaskProcessorErrorRetryBackoffCoefficient` | shard ID | `1.2` |
| `history.ReplicationTaskProcessorErrorRetryExpiration` | shard ID | `5*1m` |
| `history.ReplicationTaskProcessorErrorRetryMaxAttempts` | shard ID | `80` |
| `history.ReplicationTaskProcessorErrorRetryMaxInterval` | shard ID | `5*1s` |
| `history.ReplicationTaskProcessorErrorRetryWait` | shard ID | `1*1s` |
| `history.ReplicationTaskProcessorHostQPS` | global | `1500` |
| `history.ReplicationTaskProcessorNoTaskInitialWait` | shard ID | `2*1s` |
| `history.ReplicationTaskProcessorShardQPS` | global | `30` |
| `history.SkipReapplicationByNamespaceID` | namespace ID | `false` |
| `history.TaskDLQEnabled` | global | `true` |
| `history.TaskDLQErrorPattern` | global | `""` |
| `history.TaskDLQInternalErrors` | global | `false` |
| `history.TaskDLQUnexpectedErrorAttempts` | global | `70` |
| `history.acquireShardConcurrency` | global | `10` |
| `history.acquireShardInterval` | global | `1m` |
| `history.alignMembershipChange` | global | `0*1s` |
| `history.allowResetWithPendingChildren` | namespace | `true` |
| `history.archivalBackendMaxRPS` | global | `10000.0` |
| `history.archivalProcessorArchiveDelay` | global | `5*1m` |
| `history.archivalProcessorMaxPollHostRPS` | global | `0` |
| `history.archivalProcessorMaxPollInterval` | global | `5*1m` |
| `history.archivalProcessorMaxPollIntervalJitterCoefficient` | global | `0.15` |
| `history.archivalProcessorMaxPollRPS` | global | `20` |
| `history.archivalProcessorPollBackoffInterval` | global | `5*1s` |
| `history.archivalProcessorSchedulerWorkerCount` | global | `512` |
| `history.archivalProcessorUpdateAckInterval` | global | `30*1s` |
| `history.archivalProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15` |
| `history.archivalQueueMaxReaderCount` | global | `2` |
| `history.archivalTaskBatchSize` | global | `100` |
| `history.businessIDReuseBurstRatio` | namespace | `1.0` |
| `history.businessIDReuseLimiterCacheSize` | global | `10000` |
| `history.businessIDReuseLimiterCacheTTL` | global | `60*1s` |
| `history.businessIDReuseRate` | namespace | `0` |
| `history.cacheBackgroundEvict` | global | `DefaultHistoryCacheBackgroundEvictSettings` |
| `history.cacheNonUserContextLockTimeout` | global | `500*1ms` |
| `history.cacheSizeBasedLimit` | global | `false` |
| `history.cacheTTL` | global | `1h` |
| `history.catalogProcessorEnableCloseWorkflowCleanup` | namespace | `false` |
| `history.catalogProcessorEnsureCloseBeforeDelete` | global | `false` |
| `history.catalogProcessorMaxPollHostRPS` | global | `0` |
| `history.catalogProcessorMaxPollInterval` | global | `1*1m` |
| `history.catalogProcessorMaxPollIntervalJitterCoefficient` | global | `0.15` |
| `history.catalogProcessorMaxPollRPS` | global | `20` |
| `history.catalogProcessorPollBackoffInterval` | global | `5*1s` |
| `history.catalogProcessorRelocateAttributesMinBlobSize` | namespace | `0` |
| `history.catalogProcessorSchedulerActiveRoundRobinWeights` | namespace | `nil` |
| `history.catalogProcessorSchedulerStandbyRoundRobinWeights` | namespace | `nil` |
| `history.catalogProcessorSchedulerWorkerCount` | global | `512` |
| `history.catalogProcessorUpdateAckInterval` | global | `30*1s` |
| `history.catalogProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15` |
| `history.catalogQueueMaxReaderCount` | global | `2` |
| `history.catalogTaskBatchSize` | global | `100` |
| `history.chasmDLQScheduledPureTaskOnValidation` | namespace | `false` |
| `history.chasmLogicalTaskCountAlertThreshold` | engine task type | `0` |
| `history.chasmMaxInMemoryPureTasks` | global | `32` |
| `history.chasmSchedulerCreationRolloutPercent` | namespace | `0` |
| `history.chasmSchedulerMigrationRolloutPercent` | namespace | `0` |
| `history.clientOwnershipCachingEnabled` | global | `false` |
| `history.clientOwnershipCachingUnusedTTL` | global | `30*1s` |
| `history.connectionCloseDelay` | global | `60*1s` |
| `history.defaultActivityRetryPolicy` | namespace | `retrypolicy.DefaultDefaultRetrySettings` |
| `history.defaultWorkflowRetryPolicy` | namespace | `retrypolicy.DefaultDefaultRetrySettings` |
| `history.defaultWorkflowTaskTimeout` | namespace | `primitives.DefaultWorkflowTaskTimeout` |
| `history.disableFetchRelocatableAttributesFromCatalog` | namespace | `false` |
| `history.discardSpeculativeWorkflowTaskMaximumEventsCount` | global | `10` |
| `history.emitImmediateQueueBacklogAge` | global | `true` |
| `history.emitReplicationLifecycleEvents` | global | `false` |
| `history.emitShardLagLog` | global | `false` |
| `history.enableAsyncParentWorkflowResend` | global | `false` |
| `history.enableBestEffortDeleteTasksOnWorkflowUpdate` | global | `false` |
| `history.enableCHASMCallbacks` | namespace | `true` |
| `history.enableCHASMSchedulerCreation` | namespace | `false` |
| `history.enableCHASMSchedulerMigration` | namespace | `false` |
| `history.enableCHASMSchedulerMigrationWithRunningWorkflows` | namespace | `false` |
| `history.enableCHASMSchedulerRouting` | namespace | `true` |
| `history.enableCHASMSchedulerSentinels` | namespace | `true` |
| `history.enableCHASMSignalBacklinks` | namespace | `false` |
| `history.enableCHASMSkipPersistence` | namespace | `false` |
| `history.enableCHASMWorkflowRootOnStart` | namespace | `true` |
| `history.enableCatalogArchivalRecordDeduplication` | namespace | `false` |
| `history.enableChasm` | namespace | `true` |
| `history.enableChasmRequestIDDataNode` | namespace | `true` |
| `history.enableChildWorkflowCompletionRecovery` | namespace | `true` |
| `history.enableChildWorkflowResend` | global | `false` |
| `history.enableCloseInboundReplicationStreamOnShutdown` | global | `true` |
| `history.enableCrossRunRequestIDDedup` | namespace | `false` |
| `history.enableDropRepeatedWorkflowTaskFailures` | namespace | `false` |
| `history.enableHistoryNodeTransactionIDValidation` | global | `false` |
| `history.enableHistoryReplicationDLQV2` | global | `true` |
| `history.enableHostLevelEventsCache` | global | `true` |
| `history.enableOrphanedChildWorkflowReplacement` | namespace | `false` |
| `history.enableOutboundTaskThrottleController` | global | `false` |
| `history.enablePaginationTokenBranchReplacement` | global | `true` |
| `history.enablePaginationTokenBranchValidation` | global | `true` |
| `history.enablePaginationTokenBranchValidationShadowMode` | global | `false` |
| `history.enableParentClosePolicy` | namespace | `true` |
| `history.enableReplicationGradualConnect` | global | `false` |
| `history.enableReplicationStream` | global | `true` |
| `history.enableResetWorkflowRequestIdDeduplication` | namespace | `true` |
| `history.enableSeparateReplicationEnableFlag` | global | `false` |
| `history.enableSignalWithStartFromWorkflow` | namespace | `false` |
| `history.enableSignalWithStartRequestIdDeduplication` | namespace | `true` |
| `history.enableSignalWithStartWorkflowTaskBackoff` | namespace | `false` |
| `history.enableTransitionHistory` | namespace | `true` |
| `history.enableUpdateCallbacks` | namespace | `false` |
| `history.enableUpdateWithStartRetryOnClosedWorkflowAbort` | namespace | `true` |
| `history.enableUpdateWithStartRetryableErrorOnClosedWorkflowAbort` | namespace | `true` |
| `history.enableUpdateWorkflowModeIgnoreCurrent` | global | `true` |
| `history.enableVersionReactivationSignals` | global | `true` |
| `history.enableWorkflowExecutionTimeoutTimer` | global | `true` |
| `history.enableWorkflowIdReuseStartTimeValidation` | namespace | `false` |
| `history.enableWorkflowTaskCompletionPagination` | namespace | `false` |
| `history.enableWorkflowTaskStampIncrementOnFailure` | global | `false` |
| `history.eventsCacheMaxSizeBytes` | global | `512*1024` |
| `history.eventsCacheTTL` | global | `1h` |
| `history.eventsHostLevelCacheMaxSizeBytes` | global | `512*512*1024` |
| `history.externalPayloadsEnabled` | namespace | `true` |
| `history.healthHistoryInitializationTime` | global | `60*1s` |
| `history.healthPersistenceErrorRatio` | global | `0.90` |
| `history.healthPersistenceLatencyFailure` | global | `500` |
| `history.healthRPCErrorRatio` | global | `0.90` |
| `history.healthRPCLatencyFailure` | global | `500` |
| `history.historyMaxAutoResetPoints` | namespace | `primitives.DefaultHistoryMaxAutoResetPoints` |
| `history.hostLevelCacheMaxSize` | global | `128000` |
| `history.hostLevelCacheMaxSizeBytes` | global | `256000*4*1024` |
| `history.longPollExpirationInterval` | namespace | `1s*20` |
| `history.maxInFlightUpdatePayloads` | namespace | `20*1024*1024` |
| `history.maxInFlightUpdates` | namespace | `10` |
| `history.maxLocalParentWorkflowVerificationDuration` | global | `5*1m` |
| `history.maxTotalUpdates` | namespace | `2000` |
| `history.maxTotalUpdates.suggestRolloverThreshold` | namespace | `0.9` |
| `history.maximumBufferedEventsBatch` | global | `100` |
| `history.maximumBufferedEventsSizeInBytes` | global | `2*1024*1024` |
| `history.maximumEventBatchSizeInBytes` | global | `0` |
| `history.maximumRequestIDsInChasmDataNode` | namespace | `50` |
| `history.maximumRequestIDsPerExecution` | namespace | `25` |
| `history.maximumSignalsPerExecution` | namespace | `10000` |
| `history.memoryTimerProcessorSchedulerWorkerCount` | global | `64` |
| `history.mutableStateChecksumGenProbability` | namespace | `0` |
| `history.mutableStateChecksumInvalidateBefore` | global | `0` |
| `history.mutableStateChecksumVerifyProbability` | namespace | `0` |
| `history.namespaceRPS` | namespace | `0` |
| `history.numParentClosePolicySystemWorkflows` | global | `1000` |
| `history.outboundProcessorMaxPollHostRPS` | global | `0` |
| `history.outboundProcessorMaxPollInterval` | global | `1*1m` |
| `history.outboundProcessorMaxPollIntervalJitterCoefficient` | global | `0.15` |
| `history.outboundProcessorMaxPollRPS` | global | `20` |
| `history.outboundProcessorPollBackoffInterval` | global | `5*1s` |
| `history.outboundProcessorUpdateAckInterval` | global | `30*1s` |
| `history.outboundProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15` |
| `history.outboundQueue.circuitBreakerSettings` | destination | `CircuitBreakerSettings{}` |
| `history.outboundQueue.groupLimiter.bufferSize` | destination | `100` |
| `history.outboundQueue.groupLimiter.concurrency` | destination | `100` |
| `history.outboundQueue.hostScheduler.maxTaskRPS` | destination | `100.0` |
| `history.outboundQueue.standbyTaskMissingEventsDestinationDownErr` | destination | `true` |
| `history.outboundQueue.standbyTaskMissingEventsDiscardDelay` | destination | `math.MaxInt64` |
| `history.outboundQueueMaxPredicateSize` | global | `10*1024` |
| `history.outboundQueueMaxReaderCount` | global | `4` |
| `history.outboundQueuePendingTaskCriticalCount` | global | `9000` |
| `history.outboundQueuePendingTasksMaxCount` | global | `10000` |
| `history.outboundTaskBatchSize` | global | `100` |
| `history.parentClosePolicyThreshold` | namespace | `10` |
| `history.persistenceDynamicRateLimitingParams` | global | `DefaultDynamicRateLimitingParams` |
| `history.persistenceGlobalMaxQPS` | global | `0` |
| `history.persistenceGlobalNamespaceMaxQPS` | namespace | `0` |
| `history.persistenceMaxQPS` | global | `9000` |
| `history.persistenceNamespaceMaxQPS` | namespace | `0` |
| `history.persistencePerShardNamespaceMaxQPS` | namespace | `0` |
| `history.queueCriticalSlicesCount` | global | `50` |
| `history.queueMaxPredicateSize` | global | `10*1024` |
| `history.queueMoveGroupTaskCountBase` | global | `500` |
| `history.queueMoveGroupTaskCountMultiplier` | global | `3.0` |
| `history.queuePendingTaskCriticalCount` | global | `9000` |
| `history.queuePendingTasksMaxCount` | global | `10000` |
| `history.queueRangeCompleteBatchSize` | global | `0` |
| `history.queueRangeCompleteTimeout` | global | `5*1s` |
| `history.queueReaderStuckCriticalAttempts` | global | `3` |
| `history.queueReaderStuckShadowMode` | global | `false` |
| `history.queueShrinkPredicateMaxPendingKeys` | global | `10` |
| `history.replicatorMaxSkipTaskCount` | global | `250` |
| `history.replicatorProcessorMaxPollInterval` | global | `1*1m` |
| `history.replicatorProcessorMaxPollIntervalJitterCoefficient` | global | `0.15` |
| `history.replicatorTaskBatchSize` | global | `100` |
| `history.requestIDMaxAge` | namespace | `7*24*1h` |
| `history.retentionTimerJitterDuration` | global | `30*1m` |
| `history.routingInfoCacheMaxSize` | global | `10000` |
| `history.routingInfoCacheTTL` | global | `1*1s` |
| `history.rps` | global | `3000` |
| `history.sendRawHistoryBetweenInternalServices` | global | `false` |
| `history.sendRawHistoryBytesToMatchingService` | global | `false` |
| `history.sendTransientOrSpeculativeWorkflowTaskEvents` | namespace | `true` |
| `history.shardFinalizerTimeout` | global | `2*1s` |
| `history.shardFirstUpdateInterval` | global | `10*1s` |
| `history.shardIOConcurrency` | global | `1` |
| `history.shardIOTimeout` | global | `5*1s*debug.TimeoutMultiplier` |
| `history.shardLingerOwnershipCheckQPS` | global | `4` |
| `history.shardLingerTimeLimit` | global | `0` |
| `history.shardSyncMinInterval` | global | `5*1m` |
| `history.shardUpdateMinInterval` | global | `5*1m` |
| `history.shardUpdateMinTasksCompleted` | global | `1000` |
| `history.shutdownDrainDuration` | global | `0*1s` |
| `history.standbyClusterDelay` | global | `5*1m` |
| `history.standbyTaskMissingEventsDiscardDelay` | task type | `15*1m` |
| `history.standbyTaskMissingEventsResendDelay` | task type | `10*1m` |
| `history.standbyTaskReReplicationContextTimeout` | namespace ID | `30*1s` |
| `history.startupMembershipJoinDelay` | global | `0*1s` |
| `history.taskSchedulerEnableExecutionQueueScheduler` | global | `false` |
| `history.taskSchedulerEnableRateLimiter` | global | `false` |
| `history.taskSchedulerEnableRateLimiterShadowMode` | global | `true` |
| `history.taskSchedulerExecutionQueueSchedulerMaxQueues` | global | `500` |
| `history.taskSchedulerExecutionQueueSchedulerQueueConcurrency` | global | `2` |
| `history.taskSchedulerExecutionQueueSchedulerQueueTTL` | global | `5*1s` |
| `history.taskSchedulerGlobalMaxQPS` | global | `0` |
| `history.taskSchedulerGlobalNamespaceMaxQPS` | namespace | `0` |
| `history.taskSchedulerInactiveChannelDeletionDelay` | global | `1h` |
| `history.taskSchedulerMaxQPS` | global | `0` |
| `history.taskSchedulerNamespaceMaxQPS` | namespace | `0` |
| `history.taskSchedulerRateLimiterStartupDelay` | global | `5*1s` |
| `history.taskThrottleController` | global | `DefaultTaskThrottleControllerSettings` |
| `history.throttledLogRPS` | global | `4` |
| `history.timerProcessorMaxPollHostRPS` | global | `0` |
| `history.timerProcessorMaxPollInterval` | global | `5*1m` |
| `history.timerProcessorMaxPollIntervalJitterCoefficient` | global | `0.15` |
| `history.timerProcessorMaxPollRPS` | global | `20` |
| `history.timerProcessorMaxTimeShift` | global | `1*1s` |
| `history.timerProcessorPollBackoffInterval` | global | `5*1s` |
| `history.timerProcessorSchedulerActiveRoundRobinWeights` | namespace | `nil` |
| `history.timerProcessorSchedulerStandbyRoundRobinWeights` | namespace | `nil` |
| `history.timerProcessorSchedulerWorkerCount` | global | `512` |
| `history.timerProcessorUpdateAckInterval` | global | `30*1s` |
| `history.timerProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15` |
| `history.timerQueueMaxReaderCount` | global | `2` |
| `history.timerTaskBatchSize` | global | `100` |
| `history.transferProcessorEnsureCloseBeforeDelete` | global | `true` |
| `history.transferProcessorMaxPollHostRPS` | global | `0` |
| `history.transferProcessorMaxPollInterval` | global | `1*1m` |
| `history.transferProcessorMaxPollIntervalJitterCoefficient` | global | `0.15` |
| `history.transferProcessorMaxPollRPS` | global | `20` |
| `history.transferProcessorPollBackoffInterval` | global | `5*1s` |
| `history.transferProcessorSchedulerActiveRoundRobinWeights` | namespace | `nil` |
| `history.transferProcessorSchedulerStandbyRoundRobinWeights` | namespace | `nil` |
| `history.transferProcessorSchedulerWorkerCount` | global | `512` |
| `history.transferProcessorUpdateAckInterval` | global | `30*1s` |
| `history.transferProcessorUpdateAckIntervalJitterCoefficient` | global | `0.15` |
| `history.transferQueueMaxReaderCount` | global | `2` |
| `history.transferTaskBatchSize` | global | `100` |
| `history.validateReplicationTaskSourceCluster` | global | `true` |
| `history.versionMembershipCacheMaxSize` | global | `10000` |
| `history.versionMembershipCacheTTL` | global | `1*1s` |
| `history.workflowIdReuseMinimalInterval` | namespace | `1*1s` |
| `history.workflowResendHostMaxInFlight` | global | `16` |
| `history.workflowTaskCompletionBufferNamespaceRatio` | namespace | `0.5` |
| `history.workflowTaskCompletionBufferNewPaginationRatio` | namespace | `0.75` |
| `history.workflowTaskCompletionBufferSizeLimit` | namespace | `40*1024*1024` |
| `history.workflowTaskCompletionBufferTotalSizeLimit` | global | `1024*1024*1024` |
| `history.workflowTaskCriticalAttempt` | global | `10` |
| `history.workflowTaskHeartbeatTimeout` | namespace | `1m*30` |
| `history.workflowTaskRetryMaxInterval` | global | `1m*10` |
| `history.xdcCacheMaxSizeBytes` | global | `8*1024*1024` |
| `internal-frontend.globalNamespaceRPS` | namespace | `0` |
| `internal-frontend.globalNamespaceRPS.catalog` | namespace | `0` |
| `limit.blobSize.error` | namespace | `2*1024*1024` |
| `limit.blobSize.warn` | namespace | `512*1024` |
| `limit.endpointDescriptionMaxSize` | namespace | `20000` |
| `limit.endpointExternalURLMaxLength` | global | `4*1024` |
| `limit.endpointListDefaultPageSize` | global | `100` |
| `limit.endpointListMaxPageSize` | global | `1000` |
| `limit.endpointNameMaxLength` | global | `200` |
| `limit.historyCount.error` | namespace | `50*1024` |
| `limit.historyCount.suggestRollover` | namespace | `4*1024` |
| `limit.historyCount.warn` | namespace | `10*1024` |
| `limit.historyMaxPageSize` | namespace | `primitives.GetHistoryMaxPageSize` |
| `limit.historySize.error` | namespace | `50*1024*1024` |
| `limit.historySize.suggestRollover` | namespace | `4*1024*1024` |
| `limit.historySize.warn` | namespace | `10*1024*1024` |
| `limit.maxIDLength` | global | `1000` |
| `limit.memoSize.error` | namespace | `2*1024*1024` |
| `limit.memoSize.warn` | namespace | `2*1024` |
| `limit.mutableStateActivityFailureSize.error` | namespace | `4*1024` |
| `limit.mutableStateActivityFailureSize.warn` | namespace | `2*1024` |
| `limit.mutableStateActivityFailureTotalSize.error` | namespace | `4*1024*1024` |
| `limit.mutableStateActivityFailureTotalSize.warn` | namespace | `2*1024*1024` |
| `limit.mutableStateSize.error` | global | `8*1024*1024` |
| `limit.mutableStateSize.warn` | global | `1*1024*1024` |
| `limit.mutableStateTombstoneCountLimit` | global | `16` |
| `limit.numPendingActivities.error` | namespace | `2000` |
| `limit.numPendingCancelRequests.error` | namespace | `2000` |
| `limit.numPendingChildExecutions.error` | namespace | `2000` |
| `limit.numPendingSignals.error` | namespace | `2000` |
| `limit.reachabilityQueryBuildIds` | global | `5` |
| `limit.reachabilityTaskQueueScan` | global | `20` |
| `limit.taskQueuesPerBuildId` | namespace | `20` |
| `limit.userMetadataDetailsSize` | namespace | `20000` |
| `limit.userMetadataSummarySize` | namespace | `400` |
| `limit.versionBuildIdLimitPerQueue` | namespace | `100` |
| `limit.versionCompatibleSetLimitPerQueue` | namespace | `10` |
| `limit.workerBuildIdSize` | global | `255` |
| `limit.wv.AssignmentRuleLimitPerQueue` | namespace | `100` |
| `limit.wv.RedirectRuleLimitPerQueue` | namespace | `500` |
| `limit.wv.RedirectRuleMaxUpstreamBuildIDsPerQueue` | namespace | `50` |
| `matching.PollerHistoryTTL` | namespace | `5*1m` |
| `matching.TaskQueueInfoByBuildIdTTL` | task queue | `5*1s` |
| `matching.alignMembershipChange` | global | `0*1s` |
| `matching.backlogMetricsEmitInterval` | task queue | `1m` |
| `matching.backlogNegligibleAge` | task queue | `5*1s` |
| `matching.backlogTaskForwardTimeout` | task queue | `60*1s` |
| `matching.bridgeEndpointsRefreshInterval` | global | `10*1s` |
| `matching.connectionCloseDelay` | global | `30*1s` |
| `matching.deploymentVersionMonitorGracePeriod` | task queue | `5*1m` |
| `matching.deploymentVersionMonitorInterval` | task queue | `1m` |
| `matching.deploymentWorkflowVersion` | namespace | `2` |
| `matching.emitTaskDispatchLatencyAtPoll` | task queue | `true` |
| `matching.enableFairness` | task queue | `ConvertGradualChange(false)` |
| `matching.enablePollerAutoscalingMetrics` | global | `false` |
| `matching.enablePollerScalingDecisionMetrics` | task queue | `true` |
| `matching.enableTaskQueueUserDataRevisionMerge` | namespace | `true` |
| `matching.enableWorkerConfigEvents` | namespace | `false` |
| `matching.enableWorkerDeploymentVersionDemotionSignal` | global | `false` |
| `matching.enableWorkerMetricsEvents` | namespace | `false` |
| `matching.enableWorkerPluginMetrics` | global | `false` |
| `matching.ephemeralDataUpdateInterval` | task queue | `5*1s` |
| `matching.fairnessCounter` | task queue | `counter.DefaultCounterParams` |
| `matching.fairnessKeyRateLimitCacheSize` | task queue | `2000` |
| `matching.fairnessPassDither` | task queue | `false` |
| `matching.forwardPollRetryMaxInterval` | task queue | `10*1s` |
| `matching.forwarderMaxChildrenPerNode` | task queue | `20` |
| `matching.forwarderMaxOutstandingPolls` | task queue | `1` |
| `matching.forwarderMaxOutstandingTasks` | task queue | `1` |
| `matching.forwarderMaxRatePerSecond` | task queue | `10` |
| `matching.getTasksBatchSize` | task queue | `1000` |
| `matching.getTasksReloadAt` | task queue | `100` |
| `matching.getUserDataLongPollTimeout` | global | `5*1m-10*1s` |
| `matching.getUserDataRefresh` | global | `5*1m` |
| `matching.gradualMembershipChange` | global | `0*1s` |
| `matching.historyMaxPageSize` | namespace | `primitives.GetHistoryMaxPageSize` |
| `matching.listBridgeEndpointsLongPollTimeout` | global | `5*1m-10*1s` |
| `matching.longPollExpirationInterval` | task queue | `1m` |
| `matching.maxDeployments` | namespace | `100` |
| `matching.maxFairnessKeyWeightOverrides` | task queue | `1000` |
| `matching.maxTaskBatchSize` | task queue | `100` |
| `matching.maxTaskDeleteBatchSize` | task queue | `100` |
| `matching.maxTaskQueueIdleTime` | task queue | `5*1m` |
| `matching.maxTaskQueuesInDeployment` | namespace | `1000` |
| `matching.maxTaskQueuesInDeploymentVersion` | namespace | `100` |
| `matching.maxVersionsInDeployment` | namespace | `100` |
| `matching.maxVersionsInTaskQueue` | namespace | `200` |
| `matching.maxWaitForPollerBeforeFwd` | task queue | `200*1ms` |
| `matching.membershipUnloadDelay` | global | `500*1ms` |
| `matching.metadataUpdateOnAppendInterval` | task queue | `5*1s` |
| `matching.namespaceRPS` | namespace | `0` |
| `matching.numTaskqueueReadPartitions` | task queue | `defaultNumTaskQueuePartitions` |
| `matching.numTaskqueueWritePartitions` | task queue | `defaultNumTaskQueuePartitions` |
| `matching.outstandingTaskAppendsThreshold` | task queue | `250` |
| `matching.partitionScaleAllowedDrift` | task queue | `PartitionScaleAllowedDrift{ Delta: 1, Ratio: 1.5, }` |
| `matching.partitionScaleManager` | task queue | `PartitionScaleManagerSettings{ Enabled: false, MaxRate: 0.33, ShrinkRatio: 0.1, ShrinkDelta: 8, BatchSize: 100, BackgroundInterval: 23 * 1s, DrainBufferTime: 15 * 1s, ShadowModeLogInterval: 30 * 1s, }` |
| `matching.partitionScaler` | task queue | `ConvertSimplePartitionScalerSettings` |
| `matching.persistenceDynamicRateLimitingParams` | global | `DefaultDynamicRateLimitingParams` |
| `matching.persistenceGlobalMaxQPS` | global | `0` |
| `matching.persistenceGlobalNamespaceMaxQPS` | namespace | `0` |
| `matching.persistenceMaxQPS` | global | `3000` |
| `matching.persistenceNamespaceMaxQPS` | namespace | `0` |
| `matching.pollerScalingDecisionsPerSecond` | task queue | `10` |
| `matching.pollerScalingMinimumBacklog` | task queue | `200*1ms` |
| `matching.pollerScalingTaskAddToDispatchRatio` | task queue | `1.05` |
| `matching.pollerScalingWaitTime` | task queue | `5*1s` |
| `matching.priorityBacklogForwarding` | task queue | `true` |
| `matching.priorityLevels` | task queue | `5` |
| `matching.queryPollerUnavailableWindow` | global | `20*1s` |
| `matching.queryWorkflowTaskTimeoutLogRate` | task queue | `0.0` |
| `matching.rps` | global | `1200` |
| `matching.shutdownDrainDuration` | global | `0*1s` |
| `matching.spreadRoutingBatchSize` | global | `ConvertGradualChange[int](0)` |
| `matching.taskDeleteInterval` | task queue | `15*1s` |
| `matching.throttledLogRPS` | global | `20` |
| `matching.updateAckInterval` | task queue | `1 * 1m` |
| `matching.useSignalsV2ForPollerScaling` | task queue | `true` |
| `matching.validatorBatchSize` | task queue | `10` |
| `matching.validatorValidationThreshold` | task queue | `600*1s` |
| `matching.workerControllerNoPollerHookWindow` | global | `5*1s` |
| `matching.workerMetricsEventInterval` | namespace | `5*1m` |
| `matching.workerRegistryEntryTTL` | global | `5*1m` |
| `matching.workerRegistryEvictionInterval` | global | `1*1m` |
| `matching.workerRegistryMaxEntries` | global | `1_000_000` |
| `matching.workerRegistryMinEvictAge` | global | `1*1m` |
| `matching.workerRegistryNumBuckets` | global | `10` |
| `matching.wv.DeletedRuleRetentionTime` | namespace | `14*24*1h` |
| `matching.wv.ReachabilityBuildIdCatalogGracePeriod` | namespace | `3*1m` |
| `matching.wv.VersionDrainageStatusCatalogGracePeriod` | namespace | `3*1m` |
| `matching.wv.VersionDrainageStatusRefreshInterval` | namespace | `3*1m` |
| `matching.wv.reachabilityCacheClosedWFsTTL` | global | `10*1m` |
| `matching.wv.reachabilityCacheOpenWFsTTL` | global | `1m` |
| `metrics.breakdownByBuildID` | task queue | `true` |
| `metrics.breakdownByPartition` | task queue | `true` |
| `metrics.breakdownByTaskQueue` | task queue | `true` |
| `rpc.slowRequestLoggingThreshold` | global | `5*1s` |
| `scheduler.specMaxIterations` | global | `2*7*24*60*60` |
| `scheduler.specWarnIterations` | global | `24*60*60` |
| `system.bridgeReadThroughCacheSize` | global | `100` |
| `system.bridgeReadThroughCacheTTL` | global | `30*1s` |
| `system.catalogAllowList` | namespace | `false` |
| `system.catalogArchivalState` | global | `""` |
| `system.catalogDisableOrderByClause` | namespace | `true` |
| `system.catalogEnableManualPagination` | namespace | `true` |
| `system.catalogEnableShadowReadMode` | global | `false` |
| `system.catalogPersistenceMaxReadQPS` | global | `9000` |
| `system.catalogPersistenceMaxWriteQPS` | global | `9000` |
| `system.catalogPersistenceSlowQueryThreshold` | global | `1s` |
| `system.chasmSchedulerTimeSkippingEnabled` | namespace | `false` |
| `system.clusterMetadataRefreshInterval` | global | `1m` |
| `system.deadlock.AbortProcess` | global | `false` |
| `system.deadlock.DumpGoroutines` | global | `true` |
| `system.deadlock.FailHealthCheck` | global | `false` |
| `system.deadlock.Interval` | global | `60*1s` |
| `system.deadlock.MaxWorkersPerRoot` | global | `10` |
| `system.disableStreamingAuthorizer` | global | `false` |
| `system.disallowQuery` | namespace | `false` |
| `system.emitNamespaceLifecycleEvents` | global | `false` |
| `system.enableActivityEagerDispatchCheck` | namespace | `false` |
| `system.enableActivityEagerExecution` | namespace | `true` |
| `system.enableActivityRetryStampIncrement` | global | `false` |
| `system.enableAffinityQuery` | namespace | `true` |
| `system.enableCancelActivityWorkerCommand` | namespace | `false` |
| `system.enableCrossNamespaceCommands` | global | `false` |
| `system.enableDataLossMetrics` | global | `false` |
| `system.enableDeploymentVersions` | namespace | `true` |
| `system.enableDeployments` | namespace | `false` |
| `system.enableEagerWorkflowStart` | namespace | `true` |
| `system.enableInternodeClientKeepAlive` | global | `false` |
| `system.enableInternodeServerKeepAlive` | global | `false` |
| `system.enableNamespaceNotActiveAutoForwarding` | namespace | `true` |
| `system.enableParentClosePolicyWorker` | global | `true` |
| `system.enableReadFromCatalogArchival` | global | `false` |
| `system.enableReadFromHistoryArchival` | global | `false` |
| `system.enableReadFromSecondaryCatalog` | namespace | `false` |
| `system.enableRingpopTLS` | global | `false` |
| `system.enableSendTargetVersionChanged` | namespace | `true` |
| `system.enableSuggestCaNOnNewTargetVersion` | namespace | `false` |
| `system.enableWorkflowEagerDispatchCheck` | namespace | `false` |
| `system.forceBridgeEndpointRefreshOnRead` | global | `false` |
| `system.forceIndexedAttributesCacheRefreshOnRead` | global | `false` |
| `system.forceNamespaceSelectedAPIAutoForwarding` | namespace | `false` |
| `system.healthCheckHistoryGRPCSettings` | global | `health.Settings{}` |
| `system.historyArchivalState` | global | `""` |
| `system.historyHealthSignalLatencyWindowCount` | global | `10` |
| `system.historyHealthSignalLatencyWindowSize` | global | `5*1s` |
| `system.historyHealthSignalMetricsEnabled` | global | `true` |
| `system.historyHealthSignalPercentileLatencySettings` | global | `LatencyHealthChecksPerPercentile{}` |
| `system.historyHealthSignalUsePercentiles` | global | `false` |
| `system.logAllReqErrors` | namespace | `false` |
| `system.maxCallbacksPerWorkflow` | namespace | `32` |
| `system.maxServiceErrorMessageLength` | global | `4000` |
| `system.namespaceCacheRefreshInterval` | global | `2*1s` |
| `system.namespaceMinRetentionGlobal` | global | `24*1h` |
| `system.namespaceMinRetentionLocal` | global | `1h` |
| `system.namespaceReplicationTransportMode` | global | `convertStringEnum([]string{NamespaceReplicationTransportModeLegacy, NamespaceReplicationTransportModeShadow, NamespaceReplicationTransportModeCHASM})` |
| `system.numConsecutiveWorkflowTaskProblemsToTriggerIndexedAttribute` | namespace | `5` |
| `system.operatorRPSRatio` | global | `0.2` |
| `system.persistenceHealthSignalAggregationEnabled` | global | `true` |
| `system.persistenceHealthSignalBufferSize` | global | `5000` |
| `system.persistenceHealthSignalLatencyWindowCount` | global | `10` |
| `system.persistenceHealthSignalLatencyWindowSize` | global | `5*1s` |
| `system.persistenceHealthSignalMetricsEnabled` | global | `true` |
| `system.persistenceHealthSignalPercentileLatencySettings` | global | `LatencyHealthChecksPerPercentile{}` |
| `system.persistenceHealthSignalPercentilesEnabled` | global | `false` |
| `system.persistenceHealthSignalWindowSize` | global | `10*1s` |
| `system.persistenceQPSBurstRatio` | global | `1.0` |
| `system.pollWaitForNamespaceRateLimitToken` | namespace | `false` |
| `system.refreshBridgeEndpointsLongPollTimeout` | global | `5*1m` |
| `system.refreshBridgeEndpointsMinWait` | global | `1*1s` |
| `system.retryUnboundedOnSystemResourceExhausted` | global | `false` |
| `system.ringpopApproximateMaxPropagationTime` | global | `3*1s` |
| `system.ringpopReplicaPoints` | global | `100` |
| `system.secondaryCatalogWritingMode` | global | `convertStringEnum([]string{"off", "on", "dual"})` |
| `system.suppressErrorSetSystemIndexedAttribute` | namespace | `false` |
| `system.timeSkippingMaxAccumulatedDuration` | global | `10*365*24*1h` |
| `system.timeSkippingMaxSkipPerSession` | namespace | `200` |
| `system.transactionSizeLimit` | global | `primitives.DefaultTransactionSizeLimit` |
| `system.useRevisionNumberForWorkerVersioning` | namespace | `true` |
| `system.workerCommandsDispatchTimeout` | global | `5*1s*debug.TimeoutMultiplier` |
| `system.workerCommandsMaxAttempts` | global | `30` |
| `system.workflowTimeSkippingEnabled` | namespace | `false` |
| `worker.ESProcessorAckTimeout` | global | `30*1s` |
| `worker.ESProcessorBulkActions` | global | `500` |
| `worker.ESProcessorBulkSize` | global | `16*1024*1024` |
| `worker.ESProcessorFlushInterval` | global | `1*1s` |
| `worker.ESProcessorNumOfWorkers` | global | `2` |
| `worker.ParentCloseMaxConcurrentActivityExecutionSize` | global | `1000` |
| `worker.ParentCloseMaxConcurrentActivityTaskPollers` | global | `4` |
| `worker.ParentCloseMaxConcurrentWorkflowTaskExecutionSize` | global | `1000` |
| `worker.ParentCloseMaxConcurrentWorkflowTaskPollers` | global | `4` |
| `worker.ScannerMaxConcurrentActivityExecutionSize` | global | `10` |
| `worker.ScannerMaxConcurrentActivityTaskPollers` | global | `8` |
| `worker.ScannerMaxConcurrentWorkflowTaskExecutionSize` | global | `10` |
| `worker.ScannerMaxConcurrentWorkflowTaskPollers` | global | `8` |
| `worker.adminBatcherGlobalRPS` | global | `0` |
| `worker.adminBatcherHostRPS` | global | `100` |
| `worker.affinityCacheSize` | global | `0` |
| `worker.batcherConcurrency` | namespace | `5` |
| `worker.batcherRPS` | namespace | `50` |
| `worker.buildIdScavengerCatalogRPS` | global | `1.0` |
| `worker.buildIdScavengerEnabled` | global | `false` |
| `worker.deleteNamespaceActivityLimitsConfig` | global | `sdkworker.Options{}` |
| `worker.enableHistoryRateLimiter` | global | `false` |
| `worker.enableNamespaceBatcher` | namespace | `true` |
| `worker.enableScheduler` | namespace | `true` |
| `worker.executionDataDurationBuffer` | global | `1h*24*90` |
| `worker.executionEnableHistoryEventIdValidator` | global | `true` |
| `worker.executionScannerPerHostQPS` | global | `10` |
| `worker.executionScannerPerShardQPS` | global | `1` |
| `worker.executionScannerWorkerCount` | global | `8` |
| `worker.executionsScannerEnabled` | global | `false` |
| `worker.generateMigrationTaskViaFrontend` | global | `false` |
| `worker.historyScannerDataMinAge` | global | `60*24*1h` |
| `worker.historyScannerEnabled` | global | `true` |
| `worker.historyScannerVerifyRetention` | global | `true` |
| `worker.indexerConcurrency` | global | `100` |
| `worker.perNamespaceWorkerCount` | namespace | `1` |
| `worker.perNamespaceWorkerOptions` | namespace | `sdkworker.Options{}` |
| `worker.perNamespaceWorkerStartRate` | global | `10.0` |
| `worker.persistenceDynamicRateLimitingParams` | global | `DefaultDynamicRateLimitingParams` |
| `worker.persistenceGlobalMaxQPS` | global | `0` |
| `worker.persistenceGlobalNamespaceMaxQPS` | namespace | `0` |
| `worker.persistenceMaxQPS` | global | `500` |
| `worker.persistenceNamespaceMaxQPS` | namespace | `0` |
| `worker.protectedNamespaces` | global | `([]string)(nil)` |
| `worker.reactivationSignalDedupCacheMaxSize` | global | `10000` |
| `worker.removableBuildIdDurationSinceDefault` | global | `1h` |
| `worker.scannerPersistenceMaxQPS` | global | `100` |
| `worker.scheduleInvariantsScannerOptions` | global | `DefaultScheduleInvariantsScannerParams` |
| `worker.schedulerLocalActivitySleepLimit` | namespace | `5*1s` |
| `worker.schedulerNamespaceStartWorkflowRPS` | namespace | `30.0` |
| `worker.schedulerV1VersionCeiling` | namespace | `-1` |
| `worker.schedulerV1VersionOverride` | namespace | `-1` |
| `worker.taskQueueScannerEnabled` | global | `true` |
| `worker.throttledLogRPS` | global | `20` |
<!-- END GENERATED A.1 DYNAMIC CONFIG -->
