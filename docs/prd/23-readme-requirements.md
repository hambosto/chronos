## 21. README Requirements (this is what recruiters read)

In this order: name, one-line pitch, badges (CI, coverage, release, license); live demo link and a 15-second GIF of the dashboard; **Why Chronos** in three bullets; quick start (`docker compose up`, then the 30-line order workflow and a `chronos workflow start` command); a parity summary table generated from `docs/PARITY.md` (Tier 1, 2, 3 counts and links) stating plainly what is and is not supported and the date of the last parity audit; Chronos+ features; benchmark summary linking to the full page; architecture diagram with a short explanation of event sourcing, replay, task claiming and timers; delivery guarantees and idempotency advice; design decisions and trade-offs (why Postgres, why JSONB events, why no shard ownership in Tier 1, known limits); roadmap and contributing.

---

