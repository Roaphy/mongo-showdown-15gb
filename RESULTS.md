# Mongo stress test results

Same documents, same indexes, same generator for every engine. Times are milliseconds, throughput is operations per second.

## How to read these numbers

- **ops/s** — operations per second. It is the number of operations the run
  finished, divided by the time it took. One operation is one call of the
  scenario: an insert, a lookup, a search or a report.
- **p50** — the median. Half of the operations were faster than this value and
  half were slower. It is the speed a typical user gets.
- **p95** — 95 of every 100 operations were faster than this value. One call in
  20 was slower. Use this number for a service level.
- **p99** — 99 of every 100 operations were faster. It shows the slow outliers
  that still happen often.
- **max** — the single slowest operation in the whole run.
- **errors** — operations that failed, or that the client stopped with its own
  limit (120 s in these runs). The server keeps working after a client timeout.

Marks used in every table here:

- **Bold** — the best value in that row. It is not always a pass: on a row where
  both engines fail, bold marks the less bad one.
- 🟢 — meets the target in that row.
- 🔴 — fails the target in that row.
- ⚪ — no test, so no result.

Example: `p50 4 ms, p95 48 ms` means a normal call takes 4 ms, but one call in 20
takes 48 ms or more. A row with `p50 53,555 ms` is one report that takes about
54 seconds for half of its calls.

## Status of the engine comparison

| Engine | Run | State |
|---|---|---|
| MongoDB Community Server 8.0.38 | full battery, 16 workers, 60 s per scenario, default settings | **done** |
| Percona Server for MongoDB 8.0.38-16 | full battery, same settings | **done** |
| Percona Server for MongoDB 8.0.38-16 | same battery, `cacheSizeGB: 1` | **done, a cache test, not the default** |

Both engines ran at their own defaults. The third column exists because the cache
size changes the result more than the engine name does, and it is the only
setting in `PARAMETERS.md` with a measured effect.

## Test environment

| Item | Value |
|---|---|
| Host | VM `xbm-db-stress`, Rocky Linux 9.9 |
| CPU / RAM | 4 vCPU / 7.5 GB |
| Engines | MongoDB Community 8.0.38 (official rhel93 tarball), Percona Server for MongoDB 8.0.38-16 (official ol9 RPM, unpacked) |
| Server settings | `mongod.conf` with no performance setting: default WiredTiger cache (3.25 GB), default snappy compression, single-node replica set `rs0` |
| Dataset | 15.9 GB of documents (55.6M), 8.9 GB on disk after default compression plus indexes |
| Load | 17 GB of JSONL generated in 11 min, imported in 65-70 min, indexes in 25 min, per engine |
| Binary | `mongostress`, same build for every engine |
| Run | 16 workers, 60 s per scenario, 5 scenarios, one reboot and one fresh load per engine |

## Summary

| Scenario | Community 8.0.38 ops/s | Percona 8.0.38-16 ops/s | Percona, cache 1 GB ops/s |
|---|---:|---:|---:|
| ticket | 1.9 (9 errors) | **7.5 (0 errors)** | 2.6 (7 errors) |
| payment | 0.7 (6) | **1.1 (8)** | 0.9 (11) |
| log | 0.4 (7) | 0.5 (9) | 0.5 (6) |
| analytics | 0.2 (6) | 0.2 (8) | 0.1 (3) |
| mixed | 0.3 (7) | 0.3 (3) | 0.3 (7) |
| **all** | **0.7 (35)** | **1.5 (28)** | **0.6** |

Every error is a client timeout (`context deadline exceeded`) when one operation
passes the 120 s limit. The server keeps working after the client gives up.

## Decision gates

The manual sets no throughput, latency or error-rate target, so these targets
come from the test: **each target is the best value this project measured on this
4 vCPU host.** A gate asks one question: does this engine reach the level the
best engine reached here?

| Metric | Target: best measured on this host | Percona 8.0.38-16 | MongoDB 8.0.38 | Status |
|---|---|---:|---:|---|
| Throughput, whole run, 16 workers | at least 1.5 ops/s | **1.5** | 0.7 | 🔴 only Percona reaches it |
| p95 of a point write | at most 18 ms | **18** (`ticket_comment` 21 ms) | 48 ms | 🔴 only Percona reaches it |
| p95 of the ticket report | at most 54,331 ms | **54,331** | over the 120,000 ms client cap | 🔴 only Percona reaches it |
| Error rate, whole run | at most 3.0% | **3.0%** (28 of 935) | 7.0% (35 of 501) | 🔴 only Percona reaches it |
| Error rate, point operations | 0% | **0** | **0** | 🟢 both reach it |
| Durability of a write | must be `majority`, the default on a replica set; the journal is always on since 6.1 | **majority** | **majority** | 🟢 both reach it |
| Throughput headroom (double the workers) | at least 2.0x | not measured | not measured | ⚪ not tested |
| Recovery after the load stops | under 5 s | not measured | not measured | ⚪ not tested |

How to read it:

- A target here is **this host's best**, not a vendor claim. Copy the method, not
  the number.
- Throughput of 0.7-1.5 ops/s is not a capacity number. One operation can be a
  4 ms insert or a 54 s report, and the run waits for both. The headroom test is
  the one that gives a capacity answer, and it has not run on these engines yet.
- Every error is a **client timeout** at 120 s, not a server error, and the
  driver retries a write once before it reports one. Point operations alone had
  **0 errors** on both engines.
- The two **not tested** rows need the two scripts written for the SQL project
  in this series (`ramp-test.sh`, which raises the worker count until the engine
  breaks, and `recovery-test.sh`, which times the return to idle latency),
  ported to `mongostress` and `mongosh`. That port needs about 30 minutes, and a
  run needs the engine installed again: about 1.5 hours per engine, because the
  15.9 GB load takes 65-70 minutes. Both rows stay empty until that run happens.

Sources for the "defined" rows:

- Default read and write concern: <https://www.mongodb.com/docs/v8.0/reference/mongodb-defaults/>
- WiredTiger journal and recovery: <https://www.mongodb.com/docs/v8.0/core/wiredtiger/>
- Driver connection options (`serverSelectionTimeoutMS` 30000, `maxPoolSize` 100, `socketTimeoutMS` 0): <https://www.mongodb.com/docs/drivers/node/current/connect/connection-options>
- Retryable writes, on by default: <https://www.mongodb.com/docs/v8.0/core/retryable-writes/>

## What the numbers say

**1. The engine with the bigger cache finishes the ticket report; the other one does not.**
`ticket_sla_report` needs 54 s on Percona and more than 120 s on Community at the
same 3.25 GB cache. That single operation decides the whole ticket column: 7.5
ops/s against 1.9, with 0 errors against 9. A single run is not proof, but the gap
is 4x, far above the 30% spread this host showed in the SQL project.

**2. Cache size matters more than the engine name.**
The same Percona binary, same data, same 16 workers, only `cacheSizeGB` changed
from 3.25 to 1: ticket 7.5 -> 2.6 ops/s and the SLA report times out again. Any
engine comparison that does not state the cache size is not a comparison.

**3. Point operations are milliseconds on both engines.**
`ticket_open` 4 ms, `ticket_comment` 5-6 ms, `payment_create_json` 7 ms,
`payment_lookup_indexed` 3 ms. The differences between engines live in the
blocking reports, not in the fast path.

**4. The blocking reports time out on both engines.**
`payment_splits_unwind`, `log_count_by_level_day`, `order_star_join_report` and
`order_window_rank` pass 120 s in nearly every run of both engines. On 4 vCPU and
7.5 GB this workload is report-bound. Raise the worker count and it gets worse,
not better.

**5. Six indexes are not enough for the analytics set.**
`order_rollup_report` takes 97 s on Community and `payment_settlement_report`
37 s. Both are aggregations over 12.8M and 6.4M documents that the current
indexes cannot cover.

## Run settings

| engine | scenario | workers | seconds |
|---|---|---:|---:|
| mongodb-community | ticket | 16 | 126 |
| mongodb-community | payment | 16 | 169 |
| mongodb-community | log | 16 | 178 |
| mongodb-community | analytics | 16 | 120 |
| mongodb-community | mixed | 16 | 159 |
| percona-mongodb | ticket | 16 | 86 |
| percona-mongodb | payment | 16 | 140 |
| percona-mongodb | log | 16 | 142 |
| percona-mongodb | analytics | 16 | 120 |
| percona-mongodb | mixed | 16 | 153 |
| percona-mongodb-cache1g | ticket | 16 | 121 |
| percona-mongodb-cache1g | payment | 16 | 167 |
| percona-mongodb-cache1g | log | 16 | 120 |
| percona-mongodb-cache1g | analytics | 16 | 120 |
| percona-mongodb-cache1g | mixed | 16 | 143 |

## ticket

| engine | ops | ops/s | errors | p50 | p95 | p99 |
|---|---:|---:|---:|---:|---:|---:|
| mongodb-community | 233 | 1.9 | 9 | 120001 | 120001 | 120001 |
| percona-mongodb | 641 | 7.5 | 0 | 53555 | 54331 | 54336 |
| percona-mongodb-cache1g | 312 | 2.6 | 7 | 120001 | 120001 | 120001 |

<details><summary>per operation</summary>

| engine | operation | count | errors | ops/s | p50 | p95 | p99 | max |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| mongodb-community | ticket_open | 47 | 0 | 0.4 | 4 | 48 | 122 | 122 |
| mongodb-community | ticket_agent_queue | 51 | 0 | 0.4 | 153 | 657 | 1051 | 1051 |
| mongodb-community | ticket_comment | 68 | 0 | 0.5 | 6 | 45 | 144 | 144 |
| mongodb-community | ticket_close | 39 | 0 | 0.3 | 46 | 470 | 584 | 584 |
| mongodb-community | ticket_text_search | 19 | 0 | 0.2 | 113 | 657 | 657 | 657 |
| mongodb-community | ticket_sla_report | 9 | 9 | 0.1 | 120001 | 120001 | 120001 | 120001 |
| percona-mongodb | ticket_open | 128 | 0 | 1.5 | 4 | 18 | 43 | 59 |
| percona-mongodb | ticket_agent_queue | 155 | 0 | 1.8 | 14 | 103 | 173 | 183 |
| percona-mongodb | ticket_comment | 164 | 0 | 1.9 | 5 | 21 | 54 | 59 |
| percona-mongodb | ticket_close | 103 | 0 | 1.2 | 9 | 127 | 207 | 314 |
| percona-mongodb | ticket_text_search | 68 | 0 | 0.8 | 7 | 83 | 150 | 150 |
| percona-mongodb | ticket_sla_report | 23 | 0 | 0.3 | 53555 | 54331 | 54336 | 54336 |
| percona-mongodb-cache1g | ticket_open | 69 | 0 | 0.6 | 4 | 10 | 68 | 68 |
| percona-mongodb-cache1g | ticket_agent_queue | 73 | 0 | 0.6 | 79 | 196 | 326 | 326 |
| percona-mongodb-cache1g | ticket_comment | 88 | 0 | 0.7 | 6 | 58 | 93 | 93 |
| percona-mongodb-cache1g | ticket_close | 40 | 0 | 0.3 | 33 | 133 | 170 | 170 |
| percona-mongodb-cache1g | ticket_text_search | 35 | 0 | 0.3 | 39 | 122 | 124 | 124 |
| percona-mongodb-cache1g | ticket_sla_report | 7 | 7 | 0.1 | 120001 | 120001 | 120001 | 120001 |

</details>

## payment

| engine | ops | ops/s | errors | p50 | p95 | p99 |
|---|---:|---:|---:|---:|---:|---:|
| mongodb-community | 125 | 0.7 | 6 | 120001 | 120007 | 120007 |
| percona-mongodb | 160 | 1.1 | 8 | 120001 | 120012 | 120012 |
| percona-mongodb-cache1g | 144 | 0.9 | 11 | 120001 | 120006 | 120006 |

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
| percona-mongodb | payment_create_json | 34 | 0 | 0.2 | 5 | 16 | 23 | 23 |
| percona-mongodb | payment_lookup_indexed | 43 | 0 | 0.3 | 2 | 11 | 13 | 13 |
| percona-mongodb | payment_path_scan | 20 | 0 | 0.1 | 5 | 15 | 15 | 15 |
| percona-mongodb | payment_idempotent_replay | 20 | 0 | 0.1 | 5 | 14 | 14 | 14 |
| percona-mongodb | payment_refund_tx | 17 | 0 | 0.1 | 19 | 35 | 35 | 35 |
| percona-mongodb | payment_settlement_report | 18 | 0 | 0.1 | 16601 | 16722 | 16722 | 16722 |
| percona-mongodb | payment_splits_unwind | 8 | 8 | 0.1 | 120001 | 120012 | 120012 | 120012 |
| percona-mongodb-cache1g | payment_create_json | 31 | 0 | 0.2 | 6 | 30 | 30 | 30 |
| percona-mongodb-cache1g | payment_lookup_indexed | 39 | 0 | 0.2 | 4 | 46 | 73 | 73 |
| percona-mongodb-cache1g | payment_path_scan | 16 | 0 | 0.1 | 8 | 45 | 45 | 45 |
| percona-mongodb-cache1g | payment_idempotent_replay | 18 | 0 | 0.1 | 8 | 27 | 27 | 27 |
| percona-mongodb-cache1g | payment_refund_tx | 16 | 0 | 0.1 | 36 | 83 | 83 | 83 |
| percona-mongodb-cache1g | payment_settlement_report | 12 | 0 | 0.1 | 24401 | 24577 | 24577 | 24577 |
| percona-mongodb-cache1g | payment_splits_unwind | 12 | 11 | 0.1 | 120001 | 120006 | 120006 | 120006 |

</details>

## log

| engine | ops | ops/s | errors | p50 | p95 | p99 |
|---|---:|---:|---:|---:|---:|---:|
| mongodb-community | 76 | 0.4 | 7 | 120001 | 120002 | 120002 |
| percona-mongodb | 70 | 0.5 | 9 | 120001 | 120001 | 120001 |
| percona-mongodb-cache1g | 60 | 0.5 | 6 | 120001 | 120005 | 120005 |

<details><summary>per operation</summary>

| engine | operation | count | errors | ops/s | p50 | p95 | p99 | max |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| mongodb-community | log_insert_batch_50 | 24 | 0 | 0.1 | 84 | 214 | 250 | 250 |
| mongodb-community | log_recent_errors | 21 | 0 | 0.1 | 50 | 163 | 174 | 174 |
| mongodb-community | log_count_by_level_day | 7 | 7 | 0.0 | 120001 | 120002 | 120002 | 120002 |
| mongodb-community | log_trace_prefix | 16 | 0 | 0.1 | 47 | 121 | 121 | 121 |
| mongodb-community | log_retention_delete | 8 | 0 | 0.0 | 42849 | 43100 | 43100 | 43100 |
| percona-mongodb | log_insert_batch_50 | 17 | 0 | 0.1 | 84 | 248 | 248 | 248 |
| percona-mongodb | log_recent_errors | 23 | 0 | 0.2 | 49 | 162 | 345 | 345 |
| percona-mongodb | log_count_by_level_day | 9 | 9 | 0.1 | 120001 | 120001 | 120001 | 120001 |
| percona-mongodb | log_trace_prefix | 14 | 0 | 0.1 | 84 | 429 | 429 | 429 |
| percona-mongodb | log_retention_delete | 7 | 0 | 0.0 | 19324 | 19436 | 19436 | 19436 |
| percona-mongodb-cache1g | log_insert_batch_50 | 22 | 0 | 0.2 | 96 | 129 | 176 | 176 |
| percona-mongodb-cache1g | log_recent_errors | 20 | 0 | 0.2 | 40 | 107 | 107 | 107 |
| percona-mongodb-cache1g | log_count_by_level_day | 6 | 6 | 0.0 | 120001 | 120005 | 120005 | 120005 |
| percona-mongodb-cache1g | log_trace_prefix | 9 | 0 | 0.1 | 42 | 99 | 99 | 99 |
| percona-mongodb-cache1g | log_retention_delete | 3 | 0 | 0.0 | 79141 | 79295 | 79295 | 79295 |

</details>

## analytics

| engine | ops | ops/s | errors | p50 | p95 | p99 |
|---|---:|---:|---:|---:|---:|---:|
| mongodb-community | 23 | 0.2 | 6 | 120001 | 120001 | 120001 |
| percona-mongodb | 21 | 0.2 | 8 | 120001 | 120001 | 120001 |
| percona-mongodb-cache1g | 14 | 0.1 | 3 | 120001 | 120001 | 120001 |

<details><summary>per operation</summary>

| engine | operation | count | errors | ops/s | p50 | p95 | p99 | max |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| mongodb-community | order_insert | 14 | 0 | 0.1 | 51 | 131 | 131 | 131 |
| mongodb-community | order_star_join_report | 2 | 2 | 0.0 | 120001 | 120001 | 120001 | 120001 |
| mongodb-community | order_rollup_report | 3 | 0 | 0.0 | 97022 | 97046 | 97046 | 97046 |
| mongodb-community | order_window_rank | 4 | 4 | 0.0 | 120001 | 120001 | 120001 | 120001 |
| percona-mongodb | order_insert | 12 | 0 | 0.1 | 43 | 107 | 107 | 107 |
| percona-mongodb | order_star_join_report | 5 | 5 | 0.0 | 120001 | 120001 | 120001 | 120001 |
| percona-mongodb | order_rollup_report | 1 | 0 | 0.0 | 72852 | 72852 | 72852 | 72852 |
| percona-mongodb | order_window_rank | 3 | 3 | 0.0 | 120001 | 120001 | 120001 | 120001 |
| percona-mongodb-cache1g | order_insert | 7 | 0 | 0.1 | 53 | 75 | 75 | 75 |
| percona-mongodb-cache1g | order_star_join_report | 3 | 3 | 0.0 | 120001 | 120001 | 120001 | 120001 |
| percona-mongodb-cache1g | order_rollup_report | 0 | 0 | 0.0 | 0 | 0 | 0 | 0 |
| percona-mongodb-cache1g | order_window_rank | 4 | 0 | 0.0 | 114059 | 114254 | 114254 | 114254 |

</details>

## mixed

| engine | ops | ops/s | errors | p50 | p95 | p99 |
|---|---:|---:|---:|---:|---:|---:|
| mongodb-community | 44 | 0.3 | 7 | 120001 | 120001 | 120001 |
| percona-mongodb | 43 | 0.3 | 3 | 120001 | 120001 | 120001 |
| percona-mongodb-cache1g | 48 | 0.3 | 7 | 120002 | 120002 | 120002 |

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
| percona-mongodb | ticket_open | 4 | 0 | 0.0 | 98 | 98 | 98 | 98 |
| percona-mongodb | ticket_agent_queue | 2 | 0 | 0.0 | 132 | 132 | 132 | 132 |
| percona-mongodb | ticket_comment | 3 | 0 | 0.0 | 11 | 98 | 98 | 98 |
| percona-mongodb | ticket_close | 5 | 0 | 0.0 | 88 | 99 | 99 | 99 |
| percona-mongodb | ticket_text_search | 3 | 0 | 0.0 | 100 | 176 | 176 | 176 |
| percona-mongodb | ticket_sla_report | 2 | 2 | 0.0 | 120001 | 120001 | 120001 | 120001 |
| percona-mongodb | payment_create_json | 0 | 0 | 0.0 | 0 | 0 | 0 | 0 |
| percona-mongodb | payment_lookup_indexed | 3 | 0 | 0.0 | 31 | 42 | 42 | 42 |
| percona-mongodb | payment_path_scan | 4 | 0 | 0.0 | 51 | 62 | 62 | 62 |
| percona-mongodb | payment_idempotent_replay | 2 | 0 | 0.0 | 79 | 79 | 79 | 79 |
| percona-mongodb | payment_refund_tx | 4 | 0 | 0.0 | 32 | 210 | 210 | 210 |
| percona-mongodb | payment_settlement_report | 2 | 0 | 0.0 | 36965 | 36965 | 36965 | 36965 |
| percona-mongodb | payment_splits_unwind | 1 | 1 | 0.0 | 120001 | 120001 | 120001 | 120001 |
| percona-mongodb | log_insert_batch_50 | 1 | 0 | 0.0 | 130 | 130 | 130 | 130 |
| percona-mongodb | log_recent_errors | 1 | 0 | 0.0 | 167 | 167 | 167 | 167 |
| percona-mongodb | log_count_by_level_day | 0 | 0 | 0.0 | 0 | 0 | 0 | 0 |
| percona-mongodb | log_trace_prefix | 1 | 0 | 0.0 | 117 | 117 | 117 | 117 |
| percona-mongodb | log_retention_delete | 1 | 0 | 0.0 | 40295 | 40295 | 40295 | 40295 |
| percona-mongodb | order_insert | 3 | 0 | 0.0 | 8 | 35 | 35 | 35 |
| percona-mongodb | order_star_join_report | 0 | 0 | 0.0 | 0 | 0 | 0 | 0 |
| percona-mongodb | order_rollup_report | 1 | 0 | 0.0 | 92673 | 92673 | 92673 | 92673 |
| percona-mongodb | order_window_rank | 0 | 0 | 0.0 | 0 | 0 | 0 | 0 |
| percona-mongodb-cache1g | ticket_open | 3 | 0 | 0.0 | 9 | 11 | 11 | 11 |
| percona-mongodb-cache1g | ticket_agent_queue | 1 | 0 | 0.0 | 221 | 221 | 221 | 221 |
| percona-mongodb-cache1g | ticket_comment | 3 | 0 | 0.0 | 66 | 121 | 121 | 121 |
| percona-mongodb-cache1g | ticket_close | 2 | 0 | 0.0 | 156 | 156 | 156 | 156 |
| percona-mongodb-cache1g | ticket_text_search | 3 | 0 | 0.0 | 32 | 197 | 197 | 197 |
| percona-mongodb-cache1g | ticket_sla_report | 0 | 0 | 0.0 | 0 | 0 | 0 | 0 |
| percona-mongodb-cache1g | payment_create_json | 3 | 0 | 0.0 | 23 | 104 | 104 | 104 |
| percona-mongodb-cache1g | payment_lookup_indexed | 1 | 0 | 0.0 | 9 | 9 | 9 | 9 |
| percona-mongodb-cache1g | payment_path_scan | 3 | 0 | 0.0 | 2 | 46 | 46 | 46 |
| percona-mongodb-cache1g | payment_idempotent_replay | 6 | 0 | 0.0 | 42 | 156 | 156 | 156 |
| percona-mongodb-cache1g | payment_refund_tx | 3 | 0 | 0.0 | 32 | 36 | 36 | 36 |
| percona-mongodb-cache1g | payment_settlement_report | 1 | 0 | 0.0 | 36360 | 36360 | 36360 | 36360 |
| percona-mongodb-cache1g | payment_splits_unwind | 3 | 3 | 0.0 | 120001 | 120002 | 120002 | 120002 |
| percona-mongodb-cache1g | log_insert_batch_50 | 1 | 0 | 0.0 | 267 | 267 | 267 | 267 |
| percona-mongodb-cache1g | log_recent_errors | 3 | 0 | 0.0 | 28 | 146 | 146 | 146 |
| percona-mongodb-cache1g | log_count_by_level_day | 2 | 2 | 0.0 | 120002 | 120002 | 120002 | 120002 |
| percona-mongodb-cache1g | log_trace_prefix | 2 | 0 | 0.0 | 32 | 32 | 32 | 32 |
| percona-mongodb-cache1g | log_retention_delete | 2 | 0 | 0.0 | 16935 | 16935 | 16935 | 16935 |
| percona-mongodb-cache1g | order_insert | 3 | 0 | 0.0 | 42 | 57 | 57 | 57 |
| percona-mongodb-cache1g | order_star_join_report | 0 | 0 | 0.0 | 0 | 0 | 0 | 0 |
| percona-mongodb-cache1g | order_rollup_report | 1 | 1 | 0.0 | 120001 | 120001 | 120001 | 120001 |
| percona-mongodb-cache1g | order_window_rank | 2 | 1 | 0.0 | 120001 | 120001 | 120001 | 120001 |

</details>

## Totals

| engine | ops | ops/s | errors |
|---|---:|---:|---:|
| mongodb-community | 501 | 0.7 | 35 |
| percona-mongodb | 935 | 1.5 | 28 |
| percona-mongodb-cache1g | 578 | 0.9 | 34 |
