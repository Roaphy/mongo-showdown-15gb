# Mongo stress test results

Same documents, same indexes, same generator for every engine. Times are milliseconds, throughput is operations per second.

## Status of the engine comparison

| Engine | Run | State |
|---|---|---|
| MongoDB Community Server 8.0.38 | full battery, 16 workers, 60 s per scenario | **done, results below** |
| Percona Server for MongoDB 8.0.38-16 | - | **not run yet** |

Only MongoDB Community has numbers so far. Do not read this page as a verdict
on the pair: it is one column of that table.

## Test environment

| Item | Value |
|---|---|
| Host | VM `xbm-db-stress`, Rocky Linux 9.9 |
| CPU / RAM | 4 vCPU / 7.5 GB |
| Engine | MongoDB Community Server 8.0.38, official rhel93 tarball |
| Server settings | `mongod.conf` with no performance settings at all: default WiredTiger cache (3.25 GB on this host), default snappy compression, single-node replica set `rs0` |
| Dataset | 15.9 GB of documents (55.6M), 8.93 GB on disk after default compression plus indexes |
| Load time | 17 GB of JSONL generated in 11 min, imported in 65 min, indexes in 25 min |
| Binary | `mongostress`, same build for every engine |
| Run | 16 workers, 60 s per scenario, 5 scenarios, fresh boot before the run |

## Summary of the MongoDB Community 8.0.38 run

| Scenario | ops | ops/s | errors | worst p50 |
|---|---:|---:|---:|---:|
| ticket | 233 | 1.9 | 9 | 120001 ms |
| payment | 125 | 0.7 | 6 | 120001 ms |
| log | 76 | 0.4 | 7 | 120001 ms |
| analytics | 23 | 0.2 | 6 | 120001 ms |
| mixed | 44 | 0.3 | 7 | 120001 ms |
| **all** | **501** | **0.7** | **35** | - |

## What the numbers say

**1. Point operations are fast; the reports set the score.**
`ticket_open` p50 3.7 ms, `ticket_comment` 5.8 ms, `payment_create_json`
7 ms, `payment_lookup_indexed` 3 ms. The same run has 6 blocking reports that
never finish inside the 120 s client timeout.

**2. Six operations pass the 120 s timeout on a 15.9 GB dataset.**
`ticket_sla_report` (9 of 9), `payment_splits_unwind` (6 of 6),
`log_count_by_level_day` (7 of 7), `order_star_join_report` (2 of 2),
`order_window_rank` (4 of 4) and, in the mixed run, the same operations again.
All 35 errors are client timeouts (`context deadline exceeded`), not server
errors: the server keeps working after the client gives up.

**3. The two reports that do finish are still slow.**
`payment_settlement_report` p50 37 s (15 calls), `log_retention_delete` p50 43 s
(8 calls), `order_rollup_report` p50 97 s (3 calls). Only the small,
index-backed paths stay in the milliseconds.

**4. 16 workers is more than this host can feed.**
The fast operations only reach 0.1-0.5 ops/s because every worker is blocked on
a report. Reduce the worker count, or run the heavy scenarios alone, before you
conclude anything about the engine.

## Run settings

| engine | scenario | workers | seconds |
|---|---|---:|---:|
| mongodb-community | ticket | 16 | 126 |
| mongodb-community | payment | 16 | 169 |
| mongodb-community | log | 16 | 178 |
| mongodb-community | analytics | 16 | 120 |
| mongodb-community | mixed | 16 | 159 |

## ticket

| engine | ops | ops/s | errors | p50 | p95 | p99 |
|---|---:|---:|---:|---:|---:|---:|
| mongodb-community | 233 | 1.9 | 9 | 120001 | 120001 | 120001 |

<details><summary>per operation</summary>

| engine | operation | count | errors | ops/s | p50 | p95 | p99 | max |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| mongodb-community | ticket_open | 47 | 0 | 0.4 | 4 | 48 | 122 | 122 |
| mongodb-community | ticket_agent_queue | 51 | 0 | 0.4 | 153 | 657 | 1051 | 1051 |
| mongodb-community | ticket_comment | 68 | 0 | 0.5 | 6 | 45 | 144 | 144 |
| mongodb-community | ticket_close | 39 | 0 | 0.3 | 46 | 470 | 584 | 584 |
| mongodb-community | ticket_text_search | 19 | 0 | 0.2 | 113 | 657 | 657 | 657 |
| mongodb-community | ticket_sla_report | 9 | 9 | 0.1 | 120001 | 120001 | 120001 | 120001 |

</details>

## payment

| engine | ops | ops/s | errors | p50 | p95 | p99 |
|---|---:|---:|---:|---:|---:|---:|
| mongodb-community | 125 | 0.7 | 6 | 120001 | 120007 | 120007 |

<details><summary>per operation</summary>

| engine | operation | count | errors | ops/s | p50 | p95 | p99 | max |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| mongodb-community | payment_create_json | 33 | 0 | 0.2 | 7 | 37 | 43 | 43 |
| mongodb-community | payment_lookup_indexed | 30 | 0 | 0.2 | 3 | 31 | 43 | 43 |
| mongodb-community | payment_path_scan | 13 | 0 | 0.1 | 4 | 34 | 34 | 34 |
| mongodb-community | payment_idempotent_replay | 16 | 0 | 0.1 | 7 | 33 | 33 | 33 |
| mongodb-community | payment_refund_tx | 12 | 0 | 0.1 | 27 | 93 | 93 | 93 |
| mongodb-community | payment_settlement_report | 15 | 0 | 0.1 | 37201 | 37262 | 37262 | 37262 |
| mongodb-community | payment_splits_unwind | 6 | 6 | 0.0 | 120001 | 120007 | 120007 | 120007 |

</details>

## log

| engine | ops | ops/s | errors | p50 | p95 | p99 |
|---|---:|---:|---:|---:|---:|---:|
| mongodb-community | 76 | 0.4 | 7 | 120001 | 120002 | 120002 |

<details><summary>per operation</summary>

| engine | operation | count | errors | ops/s | p50 | p95 | p99 | max |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| mongodb-community | log_insert_batch_50 | 24 | 0 | 0.1 | 84 | 214 | 250 | 250 |
| mongodb-community | log_recent_errors | 21 | 0 | 0.1 | 50 | 163 | 174 | 174 |
| mongodb-community | log_count_by_level_day | 7 | 7 | 0.0 | 120001 | 120002 | 120002 | 120002 |
| mongodb-community | log_trace_prefix | 16 | 0 | 0.1 | 47 | 121 | 121 | 121 |
| mongodb-community | log_retention_delete | 8 | 0 | 0.0 | 42849 | 43100 | 43100 | 43100 |

</details>

## analytics

| engine | ops | ops/s | errors | p50 | p95 | p99 |
|---|---:|---:|---:|---:|---:|---:|
| mongodb-community | 23 | 0.2 | 6 | 120001 | 120001 | 120001 |

<details><summary>per operation</summary>

| engine | operation | count | errors | ops/s | p50 | p95 | p99 | max |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| mongodb-community | order_insert | 14 | 0 | 0.1 | 51 | 131 | 131 | 131 |
| mongodb-community | order_star_join_report | 2 | 2 | 0.0 | 120001 | 120001 | 120001 | 120001 |
| mongodb-community | order_rollup_report | 3 | 0 | 0.0 | 97022 | 97046 | 97046 | 97046 |
| mongodb-community | order_window_rank | 4 | 4 | 0.0 | 120001 | 120001 | 120001 | 120001 |

</details>

## mixed

| engine | ops | ops/s | errors | p50 | p95 | p99 |
|---|---:|---:|---:|---:|---:|---:|
| mongodb-community | 44 | 0.3 | 7 | 120001 | 120001 | 120001 |

<details><summary>per operation</summary>

| engine | operation | count | errors | ops/s | p50 | p95 | p99 | max |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| mongodb-community | ticket_open | 4 | 0 | 0.0 | 126 | 169 | 169 | 169 |
| mongodb-community | ticket_agent_queue | 5 | 0 | 0.0 | 199 | 245 | 245 | 245 |
| mongodb-community | ticket_comment | 0 | 0 | 0.0 | 0 | 0 | 0 | 0 |
| mongodb-community | ticket_close | 3 | 0 | 0.0 | 165 | 171 | 171 | 171 |
| mongodb-community | ticket_text_search | 1 | 0 | 0.0 | 138 | 138 | 138 | 138 |
| mongodb-community | ticket_sla_report | 2 | 2 | 0.0 | 120001 | 120001 | 120001 | 120001 |
| mongodb-community | payment_create_json | 1 | 0 | 0.0 | 7 | 7 | 7 | 7 |
| mongodb-community | payment_lookup_indexed | 3 | 0 | 0.0 | 49 | 60 | 60 | 60 |
| mongodb-community | payment_path_scan | 1 | 0 | 0.0 | 64 | 64 | 64 | 64 |
| mongodb-community | payment_idempotent_replay | 5 | 0 | 0.0 | 8 | 50 | 50 | 50 |
| mongodb-community | payment_refund_tx | 3 | 0 | 0.0 | 242 | 244 | 244 | 244 |
| mongodb-community | payment_settlement_report | 0 | 0 | 0.0 | 0 | 0 | 0 | 0 |
| mongodb-community | payment_splits_unwind | 1 | 1 | 0.0 | 120001 | 120001 | 120001 | 120001 |
| mongodb-community | log_insert_batch_50 | 0 | 0 | 0.0 | 0 | 0 | 0 | 0 |
| mongodb-community | log_recent_errors | 2 | 0 | 0.0 | 86 | 86 | 86 | 86 |
| mongodb-community | log_count_by_level_day | 1 | 1 | 0.0 | 120001 | 120001 | 120001 | 120001 |
| mongodb-community | log_trace_prefix | 2 | 0 | 0.0 | 88 | 88 | 88 | 88 |
| mongodb-community | log_retention_delete | 5 | 0 | 0.0 | 14564 | 14765 | 14765 | 14765 |
| mongodb-community | order_insert | 1 | 0 | 0.0 | 76 | 76 | 76 | 76 |
| mongodb-community | order_star_join_report | 0 | 0 | 0.0 | 0 | 0 | 0 | 0 |
| mongodb-community | order_rollup_report | 2 | 1 | 0.0 | 120000 | 120000 | 120000 | 120000 |
| mongodb-community | order_window_rank | 2 | 2 | 0.0 | 120001 | 120001 | 120001 | 120001 |

</details>

## Totals

| engine | ops | ops/s | errors |
|---|---:|---:|---:|
| mongodb-community | 501 | 0.7 | 35 |
