# Server settings: the defaults, and what the stress test showed

This page is a separate test from the engine comparison. It changes **one
`mongod.conf` setting at a time** on the same host, the same 15.9 GB dataset and
the same `mongostress` binary, and it measures whether the change helps.

The rule is the same as in the SQL project: a setting is only written here as an
improvement when the tested value **differs from the official default** and the
stress test shows a gain larger than the difference between two runs of the same
test on this host (30-75%, see the repeat row below). A value that already is the
default cannot help, so it is listed as "no change needed".

One page per engine, with the settings to look at and a recommendation for each:
[engines/mongodb-community-8.0.38.md](engines/mongodb-community-8.0.38.md) and
[engines/percona-server-mongodb-8.0.38-16.md](engines/percona-server-mongodb-8.0.38-16.md).

The workload types are defined in [README.md](README.md) ("The five workload
types tested"); [TUNING-BY-WORKLOAD.md](TUNING-BY-WORKLOAD.md) maps each
setting to its workload type.

## Where the defaults come from

Three sources, all for the two builds on the test host:

1. The binary: `mongod --help` of `/usr/local/mongodb-community/bin/mongod`
   (8.0.38) and of `/usr/local/percona-mongodb/bin/mongod` (8.0.38-16). The two
   help texts differ only in the Percona extras: encryption at rest, Vault and
   KMIP keys, log redaction, a rate limiter. No storage default differs.
2. The official manual for 8.0, linked per row below.
3. The running server: `db.serverStatus().wiredTiger.cache` and
   `db.adminCommand({getParameter:1, ...})`. On this 7.5 GB host the cache is
   **3.25 GB** on both builds, which is the documented formula and not a value
   we set.

## Defaults on these builds

| Setting | Default in 8.0.38 | In our base file | Is our value the default? |
|---|---|---|---|
| `storage.wiredTiger.engineConfig.cacheSizeGB` | half of (RAM - 1 GB), at least 0.256 GB: **3.25 GB here**, measured on both builds | not set | yes |
| `storage.wiredTiger.collectionConfig.blockCompressor` | `snappy` | not set | yes |
| `storage.wiredTiger.engineConfig.journalCompressor` | `snappy` | not set | yes |
| `storage.journal.commitIntervalMs` | `100` | not set | yes |
| `storage.journal.enabled` | removed in 6.1, journaling is always on | not set | yes |
| `storage.wiredTiger.engineConfig.directoryForIndexes` | `false` | not set | yes |
| `net.maxIncomingConnections` | Linux: `(RLIMIT_NOFILE / 2) * 0.8`; our unit sets `LimitNOFILE=64000` | not set | yes |
| `operationProfiling.mode` | `off` | not set | yes |
| default read concern | `local` | client default | yes |
| default write concern | `{w:"majority"}` on a replica set | client default | yes |
| `transactionLifetimeLimitSeconds` | `60` | not set | yes |
| `maxTransactionLockRequestTimeoutMillis` | `5` | not set | yes |
| WiredTiger concurrency tickets | dynamic, maximum 128 read and 128 write | not set | yes |
| WiredTiger checkpoint interval | `60` s | not set | yes |
| `replication.replSetName` | none (standalone) | `rs0` | **no**, needed for transactions |
| `net.bindIp` | `127.0.0.1` on a packaged install, all interfaces on a bare binary | `127.0.0.1` | yes |

Sources:

- All `mongod` settings: <https://www.mongodb.com/docs/v8.0/reference/configuration-options/>
- Server parameters: <https://www.mongodb.com/docs/v8.0/reference/parameters/>
- Read and write concern defaults: <https://www.mongodb.com/docs/v8.0/reference/mongodb-defaults/>
- WiredTiger cache and checkpoints: <https://www.mongodb.com/docs/v8.0/core/wiredtiger/>

`replication.replSetName` is the one line in the file that is not a default. A
standalone server rejects multi-document transactions, and the payment scenario
uses one. Both engines run the same single-node replica set, so the comparison
stays fair.

## Settings that older guides push, and you should not add

| Advice you still see | Reality in 8.0 | Consequence |
|---|---|---|
| `cacheSizeGB: 1` "to be safe" | default is 3.25 GB on this host | the SLA report goes from 54 s to over 120 s (measured below) |
| `blockCompressor: snappy` | that is the default | no change |
| `journalCompressor: snappy` | that is the default | no change |
| `storage.journal.enabled: true` | option removed in 6.1 | server refuses to start |
| `wiredTigerConcurrentReadTransactions: 128` | renamed in 6.0, and tickets are dynamic | no gain, MongoDB warns against it |
| `operationProfiling.mode: slowOp` | default `off` | extra work on every slow operation while you test |
| `wiredTigerEngineRuntimeConfig` in the file | it is a runtime parameter only | **the server does not start** (we hit this) |

## How the sweep runs

```bash
# on the database host, as root
ENGINE_DIR=config/params/percona-mongodb WORKERS=8 SECS=40 OPTO=60s \
    ./scripts/param-sweep.sh
python3 scripts/param-compare.py percona-mongodb
```

`param-sweep.sh` writes `base.conf` plus one overlay to `/etc/mongod.conf`,
restarts `mongod`, records the live cache size, runs `ticket` and `log` at 8
workers for 40 s with a 60 s operation cap, and puts the original file back at the
end. One folder per config lands in `reports/params/percona-mongodb/`. The
overlay replaces whole top-level sections, because YAML does not allow the same
key twice.

## Measured effect

Percona Server for MongoDB 8.0.38-16, 15.9 GB dataset, 8 workers, 40 s per
scenario, one restart per config. Numbers are ops/s, and errors are client
timeouts.

**How to read the Result column**

- **Reference** — the base file with no change. Every other row is compared to it.
- **No gain** — the difference is smaller than the run-to-run spread. Row
  `05-repeat` measures that spread: the same file, run twice, lost 75%, because
  one report either ends inside the 60 s client cap or does not.
- **No change** — the numbers came out identical.
- **Gain; needs a second test** — the row moved more than the spread.

| Config | Change against the base file | `ticket` ops/s | `log` ops/s | Result |
|---|---|---:|---:|---|
| `00-baseline` | none | 5.9 | 0.8 | Reference |
| `05-repeat` | **none, a second run of the same file** | 1.5 | 0.8 | **Repeatability check: -75%** |
| `10-cache-4g` | cache 3.25 GB -> 4 GB | 7.5 | 0.3 | No gain |
| `20-block-none` | block compression snappy -> none | 2.8 | 1.1 | No gain |
| `30-block-zstd` | block compression snappy -> zstd | 4.1 | 0.5 | No gain |
| `40-journal-none` | journal compression snappy -> none | 6.2 | 0.9 | No change |

**The repeat run decides what the table can say.** The same file, unchanged, gave
5.9 ops/s on ticket and then 1.5: a 75% spread, because the ticket scenario is
dominated by one 28-60 s report that either makes the 60 s client cap or does
not. No config in this sweep beats that spread, so **none of these settings is
recommended**. `blockCompressor` also only affects new collections, which is
another reason it cannot show a gain on a database that is already loaded.

### The one setting with a real measured effect

The full battery (16 workers) ran the same Percona build twice on the same data,
once at the default 3.25 GB cache and once with `cacheSizeGB: 1`:

| Setting | ticket | ticket errors | all scenarios |
|---|---:|---:|---:|
| default cache, 3.25 GB | **7.5 ops/s** | **0** | 1.5 ops/s |
| `cacheSizeGB: 1` | 2.6 ops/s | 7 | 0.6 ops/s |

That is a factor of 3 on the ticket scenario, far outside the spread above. The
cache size is a **capacity** decision, not a tuning trick: size it for the hot
part of your working set, and check it with `db.serverStatus().wiredTiger.cache`
instead of trusting a value from a blog post.

## What a DBA should take from this

1. Do not add storage settings to `mongod.conf` that are already the default.
2. Measure twice. On a 4 vCPU host with 15.9 GB of data, the same config differed
   by 75% between two runs.
3. Set `cacheSizeGB` on purpose, from the size of the hot set, not from a habit.
4. Use `db.serverStatus()` and `mongod --help` to confirm a value on the build you
   have. Do not trust a default written for another version.
