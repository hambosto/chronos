## 16. Benchmarks (portfolio centerpiece)

`chronos bench` and `/bench` produce `docs/BENCHMARKS.md` with machine specs, Postgres version and settings, and the commit hash. Scenarios: (a) workflow start throughput, (b) end-to-end throughput of a workflow with 5 sequential no-op activities, (c) fan-out of 1,000 parallel activities, (d) timer-heavy load (100,000 workflows each sleeping 1 to 60 seconds) with timer lag, (e) signal throughput, (f) replay cost versus history length (100, 1,000, 10,000 events) with and without affinity routing, (g) jobs fast path throughput versus workflows, (h) fairness under a noisy tenant. Include a tuning section: indexes, `fillfactor` and autovacuum settings for hot tables, pool sizing, batch sizes, and what the bottleneck was in each scenario. Never include numbers you did not measure. Compare against other systems only if you can run them yourself fairly.

---

