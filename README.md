# mongo-showdown-15gb

A stress test that looks like real application traffic on a large document
dataset, built to compare **MongoDB Community Server** with **Percona Server for
MongoDB** on one host.

Same documents, same indexes, same binary, same server settings, same core count.
One engine at a time, from an empty data directory, with a reboot in between.

The sibling project for the SQL engines is
[sql-showdown-15gb](https://github.com/Roaphy/sql-showdown-15gb).

---

## What it covers

| System | Collection | Documents in the 15 GB set | Operations | What it stresses |
|---|---|---|---|---|
| Ticketing | `tickets` | 3.2M tickets with 4 embedded events each | open, agent queue, comment (`$push`), close, `$text` search, SLA report | embedded arrays, working set size, text index, day-group aggregation |
| Payments | `payments`, `ledger` | 6.4M payments, 12.8M ledger rows | create with nested JSON, indexed path lookup, unindexed path scan, idempotent replay on a unique index, refund in a multi-document transaction, settlement report, `$unwind` of splits | nested documents, unique index, transactions on a replica set, money aggregation |
| Logs | `logs` | 19.2M lines | `insertMany` of 50, recent errors, count by level, trace prefix search, retention delete | append-heavy writes, time index, regex on an index, large deletes |
| Analytics | `orders`, `customers`, `products` | 12.8M orders, 1M customers, 200k products | order insert, `$lookup` star join, `$group` rollup, `$setWindowFields` rank | joins without a query planner to help, memory limits on blocking operators |

`mixed` runs all four at once with production-like weights.

The committed set is 55.6M documents: 15.9 GB of document data and 17 GB of
JSONL, which the default snappy compression stores in 8.9 GB including indexes.

Two operations exist to be compared, not to be fast:

- `payment_lookup_indexed` uses `method.card.network`, which has an index.
- `payment_path_scan` uses `$expr` on `amount`, which has **no** index. The gap
  between the two is the real cost of an unplanned query on your dataset.

---

## Results so far

Both engines are measured at their defaults. The full tables are in
[RESULTS.md](RESULTS.md), built from `reports/<engine>/` by
`scripts/compare.py`.

| Engine | Version | Run |
|---|---|---|
| MongoDB Community Server | 8.0.38 | **done**: 0.7 ops/s overall, 35 client timeouts |
| Percona Server for MongoDB | 8.0.38-16 | **done**: 1.5 ops/s overall, 28 client timeouts |
| Percona Server for MongoDB, `cacheSizeGB: 1` | 8.0.38-16 | **done**: 0.6 ops/s, the cache test |

The head line: point reads and writes stay at 3-7 ms on both engines. The score
is set by six blocking operations (the SLA report, the split `$unwind`, the log
level count, the `$lookup` join, the `$setWindowFields` rank). Percona finishes
the SLA report in 54 s where Community passes the 120 s client timeout, so the
ticket scenario runs at 7.5 ops/s against 1.9. The same Percona binary with a
1 GB cache falls back to 2.6 ops/s: the cache size moves the result more than
the engine name.

The version pairing rule from the SQL project carries over: compare the **same
8.0 line** on both sides. Percona also ships 8.3, which has no matching
community build in this project yet.

Server settings are a separate page: [PARAMETERS.md](PARAMETERS.md) lists the
defaults of both builds from their own `--help` and the manual, and the sweep
that tested each candidate.

---

## Quick start

On a lab host only. See [DBA-GUIDE.md](DBA-GUIDE.md) for the full path and the
time budget.

```bash
# 1. build
go build -o mongostress ./cmd/mongostress
go build -o mongoseed   ./cmd/mongoseed

# 2. documents (about 15 GB, plain JSONL)
./mongoseed -dir /var/tmp/jsonl

# 3. install one engine, start it as a single-node replica set, then load
./scripts/install-mongo.sh mongodb-community /path/to/mongodb-linux-x86_64.tgz
./scripts/load-data.sh /var/tmp/jsonl

# 4. run every scenario and keep the numbers
./scripts/engine-test.sh mongodb-community 16 60

# 5. compare the engines
python3 scripts/compare.py
```

### Flags

| Flag | Default | Meaning |
|---|---|---|
| `-uri` | `mongodb://127.0.0.1:27017` | connection string |
| `-db` | `stressdb` | database name |
| `-scenario` | `mixed` | `ticket`, `payment`, `log`, `analytics`, `mixed` or `list` |
| `-workers` | `16` | concurrent workers |
| `-duration` | `60s` | run time |
| `-think` | `0` | maximum pause between operations of one worker |
| `-op-timeout` | `2m` | give up on one operation after this long |
| `-out` | empty | write the result as JSON |

### Output

```
mongodb 8.0.38   database stressdb
scenario ticketing   workers 16   duration 1m0s

              operation  count  errors  ops/s        p50        p95         p99
            ticket_open    258       0    4.1    13.90ms   204.48ms    351.19ms
 ticket_agent_queue    ...

total 1325 operations in 63.4s = 20.9 ops/s, 0 errors
```

Every scenario writes the same fields, so `scripts/compare.py` can put the
engines side by side.

---

## Fair comparison rules

1. Same host, same cores, same memory, same `mongod.conf` values.
2. Same JSONL files, loaded with the same script, into an **empty data
   directory**.
3. Same `mongostress` binary, same worker count, same duration.
4. Restart (or reboot) between engines, so page cache and the WiredTiger cache
   start cold.
5. One change at a time, and three runs per config if the difference is small:
   the SQL project measured a 30% spread between two runs of the same config.

---

## Layout

```
cmd/mongostress/     load generator CLI
cmd/mongoseed/       document generator (JSONL)
internal/bench/      worker pool, latency histogram, result type
internal/workload/   one function per scenario
scripts/             install, load, battery, compare, parameter sweep
config/              mongod.conf files for the engine comparison and sweeps
reports/             one folder per engine
```

## Safety

- It only touches the `stressdb` database.
- The load is real: 15 GB of inserts, deletes and aggregations.
- Do not point `-uri` at a production deployment.

## License

MIT, see `LICENSE`.
