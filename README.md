# mongo-showdown-15gb

This repo answers one question for a DBA: **on the same hardware, with the same
15 GB of documents, does Percona Server for MongoDB do the same work faster or
slower than MongoDB Community Server?**

The short answer, measured on one 4 vCPU host: **yes, on reports.** Both engines
are equal on single-document reads and writes. Percona finishes one heavy
report that Community cannot finish inside the client timeout, and that one
report decides the whole ticket scenario.

Everything here is repeatable: same documents, same indexes, same load
generator, same server settings, one engine at a time, from an empty data
directory, with a reboot in between.

The sibling project for the SQL engines is
[mysql-showdown-15gb](https://github.com/Roaphy/mysql-showdown-15gb).

## 1. The result in one table

Both engines ran with their own default settings. 16 workers, 60 s per scenario.

| Scenario | MongoDB Community 8.0.38 | Percona Server for MongoDB 8.0.38-16 |
|---|---|---|
| ticket | 1.9 ops/s, 9 timeouts | **7.5 ops/s, 0 timeouts** |
| payment | 0.7 ops/s | **1.1 ops/s** |
| log | 0.4 ops/s | 0.5 ops/s |
| analytics | 0.2 ops/s | 0.2 ops/s |
| mixed | 0.3 ops/s | 0.3 ops/s |
| Operations that timed out (whole run) | 35 | 28 |

In every table of this project: **bold** = the best value in that row. Bold alone
means "best here", so on a row where every engine fails the target, the bold
value is only the least bad.

A timeout means a query took longer than 120 s in this test. Most apps stop
waiting at 30 s, so any query over 30 s is already too slow for production. The
server keeps working after the client stops waiting. A timeout is a slow report,
not a crash. Only the ticket row shows a count: ticket_sla_report is the heavy
report. The other scenarios finish in time. The 'Operations that timed out (whole
run)' row counts them at the 120 s limit: 35 on MongoDB Community, 28 on
Percona. All come from the ticket scenario. To count at 30 s, re-run with
`-op-timeout 30s`.

Full tables, per operation and per percentile: [RESULTS.md](RESULTS.md).

## 2. How to decide with these numbers

**Pick Percona if** your workload has heavy reports over millions of documents,
and you saw something like `ticket_sla_report` here: a group-by over an embedded
array with a range filter. On this host it takes 54 s on Percona and more than
120 s on Community.

**Do not pick either engine for the fast path.** `ticket_open` 4 ms,
`ticket_comment` 5-6 ms, `payment_create_json` 7 ms, `payment_lookup_indexed`
3 ms. The engines do not differ there. Do not move a whole platform for 1 ms.

**Check your cache size before you blame the engine.** The same Percona binary,
same data, same workers, only `cacheSizeGB` changed from 3.25 GB to 1 GB: the
ticket scenario fell from 7.5 to 2.6 ops/s and the report timed out again. On a
small host the cache size moves the result more than the product name.

**Do not size a server from these ops/s numbers.** Every scenario here is
dominated by one blocking report, so the number is "how many reports this host
can finish", not "how many users this server can serve".

## 3. What was tested

| Item | Value |
|---|---|
| Host | one VM, Rocky Linux 9.9, 4 vCPU, 7.5 GB RAM, one disk |
| Engines | MongoDB Community 8.0.38 and Percona Server for MongoDB 8.0.38-16, both official builds, same 8.0 line |
| Settings | `mongod.conf` with no performance setting; default WiredTiger cache 3.25 GB on both; single-node replica set `rs0`; default write concern `majority` |
| Data | 55.6M documents: 15.9 GB of document data (17 GB of JSONL), 8.9 GB on disk after default snappy compression plus indexes |
| Load | generated in 11 min, imported in 65-70 min, indexes in 25 min, per engine |
| Run | 16 workers, 60 s per scenario, 5 scenarios, one fresh load and one reboot per engine |

The five workload types tested (the data is 55.6M documents, 15.9 GB):

One "operation" is not the same amount of work in each row. Compare a row across
the two engines. Do not compare one row with another row. The numbers are in
section 1 of this page.

| Workload type | Example systems for this workload (scenario in this repo) | What to measure (pass/fail) | Key parameters to test & tune (MongoDB) |
|---|---|---|---|
| Standard & Financial OLTP (normalized + JSON) | session store, ticketing, payments (`ticket`, `payment`) | P95 and P99 latency, TPS, lock wait time | `cacheSizeGB`, connection pool (`maxPoolSize`), text index, unique index on the idempotency key, write concern `majority` |
| Append-Only / Ingestion (time-partitioned) | logs, events, metrics (`log`) | sustained inserts/s, checkpoint stall duration | index on the time field, index on the trace prefix, retention by collection per day, block compressor |
| Read-Heavy / Search (`$text`) | product catalog search, knowledge base (part of `ticket`) | P99 query time, cache hit ratio, index memory footprint | `cacheSizeGB`, text index on the search field |
| OLAP / Batch Integration (wide tables, bulk) | reporting, analytics (`analytics`) | total elapsed wall-clock time, temp/disk spill, sequential I/O | `cacheSizeGB`, 2-4 workers (not 16), pre-aggregated collection refreshed on a schedule |
| HTAP / Mixed (live OLTP writes + heavy OLAP/JSON scans) | mixed production traffic (`mixed`) | OLTP P99 degradation %, cache eviction rate | keep reports off the transactional primary, `cacheSizeGB`, read-replica routing |

Two operations exist to be compared, not to be fast: `payment_lookup_indexed`
uses an indexed path, `payment_path_scan` uses a filter with no index. The gap
between them is the real cost of an unplanned query on your data.

`analytics` is the warehouse alone, with no application writes. `mixed` runs all
four systems at once, so its rate is lower by design.

Per-operation detail is in [RESULTS.md](RESULTS.md). Settings by project type
are in [TUNING-BY-WORKLOAD.md](TUNING-BY-WORKLOAD.md).

## 4. Read the result honestly

- **ops/s** — operations per second. It is the number of operations the run
  finished, divided by the time it took. One operation is one call of the
  scenario: an insert, a lookup, a search or a report. A scenario's ops/s is set
  by its slowest operation, so a high number means the blocking report finished,
  not that the server is idle.
- **One run per engine.** The SQL project measured a 30% spread between two runs
  of the same config on this host. The ticket gap here is 4x, far above that, so
  the direction is safe. A 10% difference would not be.
- **The parameter sweep found nothing to tune.** The same config twice differed
  by 75% on ticket, so no storage setting in that test is recommended. The page
  that lists the defaults of both builds is [PARAMETERS.md](PARAMETERS.md).
- **Which setting to look at for your project type:**
  [TUNING-BY-WORKLOAD.md](TUNING-BY-WORKLOAD.md) gives one section per workload
  (session store, payments, logs, analytics, mixed) with the setting, the value
  and the measured reason, plus the lines that must not go into `mongod.conf`.
- **This is one workload on one host.** It does not measure replication, elections,
  backup time, index build time or memory footprint at scale.

## 5. Check it on your own host

You will get a number you can defend only on your own hardware and your own
data shape. The short path:

```bash
# 1. build the tools
go build -o mongostress ./cmd/mongostress
go build -o mongoseed   ./cmd/mongoseed

# 2. generate about 17 GB of JSON documents
./mongoseed -dir /var/tmp/jsonl

# 3. install one engine as a single-node replica set and load the data
./scripts/install-mongo.sh mongodb-community /path/to/mongodb-linux-x86_64.tgz
./scripts/load-data.sh /var/tmp/jsonl

# 4. run every scenario
./scripts/engine-test.sh mongodb-community 16 60

# 5. repeat with the other engine, then put the numbers side by side
python3 scripts/compare.py
```

Then read two things first: the errors, and the slowest `p50`. A high ops/s
number with timeouts on a report means the report is failing, not that the
server is fast.

Full runbook, time budget and the traps that cost time: [DBA-GUIDE.md](DBA-GUIDE.md).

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
            ticket_open    128       0    1.5      3.9ms     18.3ms     43.1ms
 ticket_agent_queue    ...
 ticket_sla_report     23       0    0.3   53555ms   54331ms   54336ms

total 641 operations in 85.9s = 7.5 ops/s, 0 errors
```

Every scenario writes the same fields, so `scripts/compare.py` can put the
engines side by side in `RESULTS.md`.

## 6. Fair comparison rules

1. Same host, same cores, same memory, same `mongod.conf` values.
2. Same JSONL files, loaded with the same script, into an **empty data directory**.
3. Same `mongostress` binary, same worker count, same duration.
4. Reboot between engines, so the page cache and the WiredTiger cache start cold.
5. One change at a time. Repeat a config before you believe a small difference.

## 7. Server settings used

The default `mongod.conf` plus `replSetName` is used for the comparison. See
[PARAMETERS.md](PARAMETERS.md) for the defaults of both builds and the settings
to look at.

## 8. Versions

| Engine | Version used | Note |
|---|---|---|
| MongoDB Community Server | 8.0.38 | official rhel93 tarball |
| Percona Server for MongoDB | 8.0.38-16 | official ol9 RPM |

Both engines share the 8.0 line, so their numbers are directly comparable.

## 9. Layout

```
cmd/mongostress/     load generator CLI
cmd/mongoseed/       document generator (JSONL)
internal/bench/      worker pool, latency histogram, result type
internal/workload/   one function per scenario
scripts/             install, load, battery, compare, parameter sweep
config/              mongod.conf files for the sweeps
reports/             one folder per engine, one per parameter config
```

| Page | What it holds |
|---|---|
| [RESULTS.md](RESULTS.md) | every number, per scenario and per operation |
| [PARAMETERS.md](PARAMETERS.md) | defaults of both builds, with the manual page for each, and what the sweep measured |
| [TUNING-BY-WORKLOAD.md](TUNING-BY-WORKLOAD.md) | which setting to change for your project type, and which lines never to add |
| [engines/mongodb-community-8.0.38.md](engines/mongodb-community-8.0.38.md) | MongoDB Community: every setting that matters, its default on this build, our measurement, and what to do |
| [engines/percona-server-mongodb-8.0.38-16.md](engines/percona-server-mongodb-8.0.38-16.md) | the same for Percona, plus the features only Percona has (encryption, Vault, KMIP, log redaction, hot backup) |
| [DBA-GUIDE.md](DBA-GUIDE.md) | the runbook: install, load, run, read, and the mistakes that waste a day |

## 10. Safety

- It only touches the `stressdb` database.
- The load is real: millions of inserts, large deletes and full scans.
- Never point `-uri` at a production deployment.
- `install-mongo.sh` wipes `/var/lib/mongo` before it starts a server. Run it on a
  lab host only.

## 11. License

MIT, see `LICENSE`.
