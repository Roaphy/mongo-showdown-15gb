# Which settings to look at, by project type

This page answers one question: **I run this kind of system on MongoDB, what do I
configure first?**

Rules for this page:

- A setting is listed only when the official default differs from the value
  given, or when it is a functional need.
- A value is called a gain only when the stress test showed it.
- The numbers come from one 4 vCPU, 7.5 GB VM with one virtual disk and a 15.9 GB
  dataset (55.6M documents). Treat them as a starting point and measure on your
  own host.

Defaults for both builds are in [PARAMETERS.md](PARAMETERS.md). Engine numbers
are in [RESULTS.md](RESULTS.md). The workload types are defined in
[README.md](README.md) ("The five workload types tested").

| Workload type | Section below |
|---|---|
| Standard & Financial OLTP (normalized + JSON) | Session store, ticketing, write-heavy document traffic; Payments and transactions |
| Append-Only / Ingestion (time-partitioned) | Logs and append-heavy writes |
| Read-Heavy / Search (`$text`) | inside "Session store, ticketing, write-heavy document traffic" (the text index) |
| OLAP / Batch Integration (wide tables, bulk) | Analytics and reporting |
| HTAP / Mixed (live OLTP writes + heavy OLAP/JSON scans) | Mixed production traffic |

Marks: **bold** = the best value in that row. Bold on its own only means "best
here".

---

## The one setting that matters: the WiredTiger cache

`storage.wiredTiger.engineConfig.cacheSizeGB` defaults to **half of (RAM - 1 GB)**.
On this 7.5 GB host that is **3.25 GB**, measured on both builds. It is not a
value we set.

The test with the same Percona binary and only `cacheSizeGB: 1` showed how much
this one number moves the result:

| Run | ticket ops/s | SLA report p50 | Timeouts |
|---|---:|---:|---:|
| 3.25 GB (default) | 7.5 | 54 s | 0 |
| 1 GB | 2.6 | over 120 s | 7 |

**So: do not lower the cache "to be safe", and size it up before you blame the
engine.** On a big host the default already gives you half the RAM.

---

## Session store, ticketing, write-heavy document traffic

What the test does: 3.2M tickets with 4 embedded events, open/comment/close,
agent queue, text search, a 30-day SLA report.

| Look at | Value | Reason |
|---|---|---|
| `cacheSizeGB` | the default, or more if the host is dedicated | the working set is the whole ticket collection |
| Index on the fields the queue filters and sorts | yes | the queue query is the one that grows with data size |
| A text index on the search field | yes | `$text` search is an index lookup, not a scan |
| Single-document writes | nothing to change | open and comment stay at 3-6 ms on both engines |

## Payments and transactions

What the test does: 6.4M payments, 12.8M ledger rows, idempotent replay on a
unique index, refund in a multi-document transaction, settlement report.

| Look at | Value | Reason |
|---|---|---|
| `replication.replSetName` | set it (a single-node replica set is enough in a lab) | a standalone server rejects multi-document transactions. This is the one non-default line in our file |
| Write concern | leave `majority` | the default on a replica set, and the safe one for money |
| A unique index on the idempotency key | yes | the replay relies on a duplicate-key error, and it took 3-8 ms |
| Journal settings | nothing to change | journaling is always on since 6.1, and `storage.journal.enabled` no longer exists |

## Logs and append-heavy writes

What the test does: 19.2M log lines, `insertMany` of 50, recent errors, count by
level, trace prefix search, retention delete.

| Look at | Value | Reason |
|---|---|---|
| Index on the time field | yes | the recent-errors query reads the tail of the collection |
| Index or prefix on the trace field | yes | the trace search is 2-3 ms with an index |
| Retention | a delete by range, or a collection per day | the range delete of old lines is the slowest log operation we measured |
| `blockCompressor` | leave `snappy` | the default; this test shows no gain from `zstd` over `snappy` on this host, and `zstd` costs CPU |

## Analytics and reporting

What the test does: 12.8M orders, 1M customers, 200k products, `$lookup` join,
`$group` rollup, `$setWindowFields` rank.

| Look at | Value | Reason |
|---|---|---|
| Worker count for reports | 2-4, not 16 | at 16 workers every report queues and the run measures the queue |
| `cacheSizeGB` | as large as the host allows | the 1 GB test made the same report time out |
| Pre-aggregated collection refreshed on a schedule | yes | the live `$group` and the window rank are the blocking operations |

Expect 0.2 ops/s on this scenario on a 4 vCPU host. That is one report per
5 seconds, not a capacity number.

## Mixed production traffic

`mixed` runs all four systems at once: 0.3 ops/s on both engines. Both logged
only client timeouts on the blocking operations.

For a real mixed system: **keep the reports off the transactional primary.** On
one small host, the reports take the cache and the CPU from the writes, and no
server setting in our sweep fixed that.

---

## What not to put in `mongod.conf`

Every line below was tested or checked against the 8.0 manual:

| Line you still see | Reality in 8.0 | What happens |
|---|---|---|
| `cacheSizeGB: 1` "to be safe" | default is 3.25 GB here | the SLA report times out (measured) |
| `storage.journal.enabled: true` | removed in 6.1 | the server refuses to start |
| `wiredTigerConcurrentReadTransactions: 128` | renamed in 6.0, tickets are dynamic | no gain |
| `storage.wiredTiger.engineConfig.blockCompressor: snappy` | that is the default | no change |
| `operationProfiling.mode: slowOp` | default is `off` | extra work on every slow operation |
| `wiredTigerEngineRuntimeConfig` in the file | runtime parameter only | the server does not start (we hit this) |

## Where the test is weak

The parameter sweep on one config per change found nothing bigger than the
run-to-run difference: the
same baseline ran at 5.9 and 1.5 ops/s on `ticket` (a 75% spread), so no storage
setting can be ranked on this host. The cache test above is the exception,
because 3.25 GB against 1 GB is far outside that spread.

Use this page for the direction, and run the battery in [README.md](README.md)
on your own hardware for the value.
