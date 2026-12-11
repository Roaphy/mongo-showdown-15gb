# MongoDB Community Server 8.0.38: settings to look at

This page is for one build only: the official MongoDB Community Server tarball
(`mongodb-linux-x86_64-rhel93-8.0.38.tgz`), installed at
`/usr/local/mongodb-community`, single-node replica set `rs0`, 15.9 GB of
documents on a 4 vCPU / 7.5 GB host.

The other engine has its own page:
[percona-server-mongodb-8.0.38-16.md](percona-server-mongodb-8.0.38-16.md).

Rules for this page:

- A setting appears only if it can change performance, disk use or safety.
- The default column is the value on **this build**, checked with `mongod --help`
  and `db.adminCommand({getParameter:1,...})`, not copied from a blog post.
- A value is called a gain only when the stress test on this host showed it,
  above the noise.
- "No change" means: leave it where the build put it.

Marks: **bold** = the best value in that row, 🟢 = a proven gain or a pass,
🔴 = a loss or a fail, ⚪ = not tested.

## What this build did under load

16 workers, 60 s per scenario, default `mongod.conf` plus `replSetName`.

| Scenario | ops/s | errors | slowest p50 |
|---|---:|---:|---:|
| ticket | 1.9 | 9 | `ticket_sla_report` 120,001 ms (client timeout) |
| payment | 0.7 | 6 | `payment_settlement_report` in the seconds |
| log | 0.4 | 7 | retention delete |
| analytics | 0.2 | 6 | `$group` rollup |
| mixed | 0.3 | 7 | the reports again |
| **all five** | **0.7** | **35** | |

Point operations are fast on this build: `ticket_open` 4 ms p50 / 48 ms p95,
`ticket_comment` 6 ms p50, `payment_lookup_indexed` 3 ms. The loss is in the
blocking reports.

## Settings to look at, in order

| Setting | Default on this build | Our measurement | Recommendation |
|---|---|---|---|
| `storage.wiredTiger.engineConfig.cacheSizeGB` | half of (RAM − 1 GB) = **3.25 GB** here, not set in the file | the same engine with 1 GB gave 2.6 ops/s on ticket against 7.5 at 3.25 GB; the SLA report timed out at 1 GB | **leave the default on a dedicated host.** Check the live value with `db.serverStatus().wiredTiger.cache` before you change it |
| `storage.wiredTiger.collectionConfig.blockCompressor` | `snappy` | `zstd` and `none` were inside the ±75% run-to-run spread; also only affects new collections | no change |
| `storage.wiredTiger.engineConfig.journalCompressor` | `snappy` | `none` gave 6.2 against 5.9 ops/s on ticket: inside the spread | no change |
| `storage.journal.commitIntervalMs` | `100` | not swept here; a lower value costs write throughput, a higher one loses up to that much on a crash | no change unless your data allows loss |
| `storage.journal.enabled` | **removed in 6.1**, journaling is always on | a file with `journal.enabled: true` makes the server refuse to start | never add it |
| `net.maxIncomingConnections` | `(RLIMIT_NOFILE / 2) × 0.8`; our unit sets `LimitNOFILE=64000` | 16 workers used a few dozen connections | no change; raise `LimitNOFILE` in the systemd unit if you need more |
| `operationProfiling.mode` | `off` | profiling adds one write per slow operation | keep `off`; turn it on only while you debug |
| default read concern | `local` | the reports read the primary; `majority` would make them slower | leave it unless you need the guarantee |
| default write concern | `{w:"majority"}` on a replica set | payment replay and refund are correct at this level | keep it for money data |
| `transactionLifetimeLimitSeconds` | `60` | the refund transaction finishes in milliseconds | no change |
| `maxTransactionLockRequestTimeoutMillis` | `5` | not reached in our payment run | no change |
| WiredTiger tickets | dynamic, maximum 128 read and 128 write | never saturated at 16 workers | no change; fixed ticket counts are a 4.x habit |
| checkpoint interval | `60` s | not measured separately | no change |
| `storage.wiredTiger.engineConfig.directoryForIndexes` | `false` | not measured | no change; a separate disk for indexes is a hardware choice |
| `replication.replSetName` | none (standalone) | a standalone server **rejects** multi-document transactions, so the payment scenario fails | **set it.** `rs0` is enough, and it is the only non-default line in our file |
| `net.bindIp` | `127.0.0.1` when packaged, all interfaces with a bare binary | not measured | bind to the addresses you need, never to all of them on a public host |

Official pages for the rows above:

- Configuration file options: <https://www.mongodb.com/docs/v8.0/reference/configuration-options/>
- Server parameters: <https://www.mongodb.com/docs/v8.0/reference/parameters/>
- Default read and write concern: <https://www.mongodb.com/docs/v8.0/reference/mongodb-defaults/>
- WiredTiger cache and checkpoints: <https://www.mongodb.com/docs/v8.0/core/wiredtiger/>

## What to change if you pick this engine

1. Set `replication.replSetName` and start with `rs.initiate()`. Without it there
   are no transactions.
2. Check the live cache: `db.serverStatus().wiredTiger.cache["maximum bytes configured"]`.
   If it is far below your hot set, raise `cacheSizeGB` on purpose, in GB, and
   measure again.
3. Keep the reports off the transactional primary. On this host no server setting
   made `ticket_sla_report` finish inside 120 s.
4. Add an index for every query that filters or sorts on a growing field. The
   queue, the trace search and the recent-errors read are milliseconds with an
   index and seconds without one.

## What not to put in `mongod.conf`

| Line you still see | Reality in 8.0 | What happens |
|---|---|---|
| `cacheSizeGB: 1` "to be safe" | default is 3.25 GB here | the SLA report times out (measured: 7 timeouts in the ticket run) |
| `storage.journal.enabled: true` | removed in 6.1 | the server refuses to start |
| `wiredTigerConcurrentReadTransactions: 128` | renamed in 6.0, tickets are dynamic | no gain, and MongoDB warns against it |
| `blockCompressor: snappy` | already the default | no change |
| `operationProfiling.mode: slowOp` | default `off` | extra write on every slow operation while you test |
| `wiredTigerEngineRuntimeConfig` in the file | runtime parameter only | the server does not start (we hit this) |
| `storageEngine: inMemory` | not in the Community build | the server refuses to start |

Some rows differ from Percona. The [Percona page](percona-server-mongodb-8.0.38-16.md)
lists what that build adds.
