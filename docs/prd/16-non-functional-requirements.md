## 14. Non-Functional Requirements

| Area | Requirement |
| --- | --- |
| Durability | A committed state change survives crashes of any server or worker. No event loss and no duplicate event IDs. |
| Consistency | Strong: catalog, history and mutable state change in one transaction. |
| Delivery | Workflows effectively exactly-once through replay; activities at-least-once; jobs at-least-once. |
| Throughput targets (4 vCPU, Postgres in Docker, report honest results) | 1,000 workflow starts per second; 2,000 workflow tasks per second; 3,000 activity completions per second; 10,000 jobs per second on the fast path |
| Latency | Idle schedule-to-start p99 under 50ms with NOTIFY wakeups; timer firing within 100ms of due time under normal load |
| Replay | Replaying a 10,000-event history in the Go SDK takes under 500ms |
| Security | Hashed API keys with scopes, constant-time compare, request size limits, no payload logging, codec-based encryption, SQL built only from parameterized queries |
| Operations | Config by env vars, flags and file, validated at startup. Graceful shutdown drains in under 30s. Postgres 15, 16, 17 in the CI matrix. Zero-downtime rolling restarts of server replicas. |

---

