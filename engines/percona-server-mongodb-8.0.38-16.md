# Percona Server for MongoDB 8.0.38-16: settings to look at

This page is for one build only: the official Percona `ol9` RPM of Percona Server
for MongoDB 8.0.38-16, unpacked to `/usr/local/percona-mongodb`, single-node
replica set `rs0`, 15.9 GB of documents on a 4 vCPU / 7.5 GB host.

The other engine has its own page:
[mongodb-community-8.0.38.md](mongodb-community-8.0.38.md).

Rules for this page:

- A setting appears only if it can change performance, disk use or safety.
- The default column is the value on **this build**, checked with `mongod --help`
  and `db.adminCommand({getParameter:1,...})`.
- A value is called a gain only when the stress test on this host showed it,
  above the noise.
- "No change" means: leave it where the build put it.

Marks: **bold** = the best value in that row, 🟢 = a proven gain or a pass,
🔴 = a loss or a fail, ⚪ = not tested.

## What this build did under load

16 workers, 60 s per scenario, default `mongod.conf` plus `replSetName`.

| Scenario | ops/s | errors | slowest p50 |
|---|---:|---:|---:|
| ticket | **7.5** | **0** | `ticket_sla_report` 53,555 ms (finishes) |
| payment | **1.1** | 8 | settlement report in the seconds |
| log | 0.5 | 9 | retention delete |
| analytics | 0.2 | 8 | `$group` rollup |
| mixed | 0.3 | 3 | the reports again |
| **all five** | **1.5** | **28** | |

Point operations are the same speed as on Community: `ticket_open` 4 ms p50 /
18 ms p95, `ticket_comment` 5 ms p50, `payment_lookup_indexed` 3 ms. The single
difference that decided the comparison is the SLA report: 54 s here, over 120 s
on Community at the same 3.25 GB cache.

## Settings to look at, in order

| Setting | Default on this build | Our measurement | Recommendation |
|---|---|---|---|
| `storage.wiredTiger.engineConfig.cacheSizeGB` | half of (RAM − 1 GB) = **3.25 GB** here, not set in the file | with `cacheSizeGB: 1` the same binary fell from 7.5 to 2.6 ops/s on ticket and timed out 7 times | **leave the default on a dedicated host.** Raise it on purpose, in GB, and re-measure |
| `storage.wiredTiger.collectionConfig.blockCompressor` | `snappy` | `zstd` 4.1 and `none` 2.8 against 5.9 ops/s baseline: inside the ±75% spread | no change |
| `storage.wiredTiger.engineConfig.journalCompressor` | `snappy` | `none` gave 6.2 against 5.9 ops/s: no change | no change |
| `storage.journal.commitIntervalMs` | `100` | not swept here | no change unless your data allows loss |
| `storage.journal.enabled` | **removed in 6.1** | the server refuses to start with it | never add it |
| `net.maxIncomingConnections` | `(RLIMIT_NOFILE / 2) × 0.8`; our unit sets `LimitNOFILE=64000` | 16 workers never came near it | no change |
| `operationProfiling.mode` | `off` | profiling adds one write per slow operation | keep `off` |
| `operationProfiling.rateLimit` | `1` (Percona only) | not measured; it only matters when profiling is on | leave it |
| default read concern | `local` | the reports read the primary | leave it unless you need the guarantee |
| default write concern | `{w:"majority"}` on a replica set | payment replay and refund are correct at this level | keep it for money data |
| `transactionLifetimeLimitSeconds` | `60` | the refund finishes in milliseconds | no change |
| `maxTransactionLockRequestTimeoutMillis` | `5` | not reached in our payment run | no change |
| WiredTiger tickets | dynamic, maximum 128 read and 128 write | never saturated at 16 workers | no change |
| checkpoint interval | `60` s | not measured separately | no change |
| `replication.replSetName` | none (standalone) | a standalone server rejects multi-document transactions | **set it.** `rs0`. Only non-default line in our file |
| `net.bindIp` | `127.0.0.1` when packaged, all interfaces with a bare binary | not measured | bind to the addresses you need only |

Official pages for the rows above:

- Percona Server for MongoDB 8.0 documentation: <https://docs.percona.com/percona-server-for-mongodb/8.0/>
- Configuration file options (shared with MongoDB 8.0): <https://www.mongodb.com/docs/v8.0/reference/configuration-options/>
- Server parameters: <https://www.mongodb.com/docs/v8.0/reference/parameters/>
- WiredTiger cache and checkpoints: <https://www.mongodb.com/docs/v8.0/core/wiredtiger/>

## What this build adds that Community does not have

All of these are off or absent by default. None of them showed a performance
effect, because our workload does not use them. The names are from
`mongod --help` of this build.

| Feature | Flag / section | When to turn it on | Cost |
|---|---|---|---|
| Encryption at rest with a local key | `security.enableEncryption: true`, `security.encryptionKeyFile`, `security.encryptionCipherMode` | a disk or a backup you do not control | a few percent on writes, and a key you must not lose |
| Key management through Vault | `security.vault.serverName`, `port`, `tokenFile`, `secret`, `serverCAFile` | you already run Vault | one more service in the write path at startup |
| Key management through KMIP | `security.kmip.serverName`, `port`, `keyIdentifier`, `clientCertificateFile` | you already run a KMIP server | same as above |
| Master key rotation | `--vaultRotateMasterKey`, `--kmipRotateMasterKey` | on a schedule your policy sets | a maintenance window |
| Log redaction | `security.redactClientLogData: true` | the log leaves the host, or holds personal data | log lines lose field values, which makes support harder |
| Profiling rate limiter | `operationProfiling.rateLimit` | you profile in production | none when profiling is off |
| In-memory storage engine | `storage.engine: inMemory`, `storage.inMemory.sizeGB` | a pure cache, with no disk copy of the data | data is lost on restart, and it must fit in RAM |
| Hot backup | `percona-backup-mongodb` tools | you need a consistent backup of a running replica set | disk time during the backup |

The same storage defaults as Community apply, so every "no change" row above is
the same on both builds.

## What to change if you pick this engine

1. Set `replication.replSetName` and run `rs.initiate()`. Without it there are no
   transactions.
2. Check the live cache: `db.serverStatus().wiredTiger.cache["maximum bytes configured"]`.
   Our whole 4x gap between the engines disappeared when this number fell to 1 GB.
3. Keep the reports off the transactional primary, even here. 54 s for one SLA
   report is still far too long for a request path.
4. Turn on encryption at rest only with a key plan. A lost key is a lost database.
5. Use the Percona backup tool if you want a backup without stopping writes.

## What not to put in `mongod.conf`

| Line you still see | Reality in 8.0 | What happens |
|---|---|---|
| `cacheSizeGB: 1` "to be safe" | default is 3.25 GB here | ticket 7.5 → 2.6 ops/s, 7 timeouts (measured) |
| `storage.journal.enabled: true` | removed in 6.1 | the server refuses to start |
| `wiredTigerConcurrentReadTransactions: 128` | renamed in 6.0, tickets are dynamic | no gain |
| `blockCompressor: snappy` | already the default | no change |
| `operationProfiling.mode: slowOp` | default `off` | extra write on every slow operation |
| `wiredTigerEngineRuntimeConfig` in the file | runtime parameter only | the server does not start (we hit this) |
| `security.enableEncryption: true` with no key file | — | the server does not start |
