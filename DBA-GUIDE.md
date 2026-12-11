# DBA guide (MongoDB)

Runbook for the person who runs these tests and reads the numbers. It mirrors the
SQL project's guide: install, load, run, read, and the mistakes that waste a day.

## 1. What this measures

Four document workloads on one host: ticketing (embedded event arrays),
payments (nested objects, unique index, multi-document transactions), logs
(append-heavy, time queries, retention delete) and analytics (`$lookup`,
`$group`, `$setWindowFields`).

The five workload types these cover are listed in [README.md](README.md)
("The five workload types tested").

It does not measure replication lag, elections, oplog size or backup time. It is
one workload on one host, not a sizing tool.

## 2. Host and time budget

| Item | Value |
|---|---|
| OS in the SQL project | Rocky Linux 9.9, 4 vCPU, 7.5 GB RAM, single virtual disk |
| Free space needed | about 30 GB (17 GB of JSONL plus 9 GB of data and indexes) |
| Document generation | `mongoseed`, single process, 11 minutes for the committed set |
| Import | `mongoimport` with two collections at a time, 65 minutes for 17 GB |
| Index build | after the import, 25 minutes for all 15 indexes |
| Full battery | 5 scenarios, about 12-15 minutes at 16 workers (the timeouts set the length) |

Adjust `-logs` and `-orders` in `mongoseed` if the disk is smaller, and then do
not compare your numbers with the committed ones.

## 3. Install one engine

Everything comes from the official tarball, because the host firewall on the lab
machine blocks some package repositories.

```bash
./scripts/install-mongo.sh mongodb-community /root/mongodb-linux-x86_64-rhel93-8.0.38.tgz
./scripts/install-mongo.sh percona-mongodb   /root/percona-mongodb-8.0.38-16.tar.gz
```

The Percona tarball on `downloads.percona.com` was blocked by the antivirus on
the Windows host that this VM runs on (`HTTP 499`, a Kaspersky block page). The
same build is on Percona's yum repository and that download worked. Unpack the
RPM instead of installing it, so no dependency can change the host:

```bash
curl -k -O https://repo.percona.com/psmdb-80/yum/release/9/RPMS/x86_64/\
percona-server-mongodb-server-8.0.38-16.el9.x86_64.rpm
mkdir psmdb-root && cd psmdb-root && rpm2cpio ../percona-server-mongodb-server-8.0.38-16.el9.x86_64.rpm | cpio -idm
cd .. && mkdir -p percona-mongodb/bin && cp psmdb-root/usr/bin/mongod percona-mongodb/bin/
tar -czf percona-mongodb-8.0.38-16.tar.gz percona-mongodb
```

The archive must hold `percona-mongodb/bin/mongod`: the install script strips
one path component.

The script stops the old server, wipes `/var/lib/mongo`, unpacks the tarball into
`/usr/local/<name>`, writes `/etc/mongod.conf`, installs a systemd unit, starts
the server and makes it a **single-node replica set** named `rs0`.

Why a replica set: multi-document transactions need one. A standalone `mongod`
returns `Transaction numbers are only allowed on a replica set member or mongos`
for `payment_refund_tx`. Both engines get the same setup, so the comparison stays
fair.

Base configuration (`/etc/mongod.conf`) used for the comparison:

```yaml
storage:
  dbPath: /var/lib/mongo
systemLog:
  destination: file
  path: /var/log/mongo/mongod.log
  logAppend: true
net:
  bindIp: 127.0.0.1
  port: 27017
processManagement:
  fork: false
  pidFilePath: /var/run/mongodb/mongod.pid
replication:
  replSetName: rs0
```

There is no `cacheSizeGB` in the file, and that is deliberate. The default is
half of RAM minus 1 GB, which is 3.25 GB on this 7.5 GB host. That is the value
MongoDB ships, so both engines run with it and nobody has to guess.

The server tarballs do not contain the shell. Install `mongosh` separately, once,
and use the same shell for both engines:

```bash
mkdir -p /usr/local/lib/mongosh && \
    tar -xzf mongosh-2.5.2-linux-x64.tgz -C /usr/local/lib/mongosh --strip-components=1
ln -sf /usr/local/lib/mongosh/bin/mongosh /usr/local/bin/mongosh
```

`mongoimport` comes from the separate MongoDB Database Tools tarball, `mongosh`
from its own archive or from the Percona tarball.

## 4. Build and load

```bash
go build -o mongostress ./cmd/mongostress
go build -o mongoseed ./cmd/mongoseed
./mongoseed -dir /var/tmp/jsonl
./scripts/load-data.sh /var/tmp/jsonl
```

`load-data.sh` imports with `mongoimport` (two collections at a time) and then
runs `scripts/indexes.js`. Indexes come after the import: maintaining a text
index and a unique index for every inserted document is much slower.

Keep the JSONL files. Reloading is minutes; generating again is the same, but
keeping them guarantees every engine got identical bytes.

**Go modules on this host.** `go mod tidy` failed through the module proxy with
`x509: certificate signed by unknown authority` (the host firewall inspects
TLS). It worked with `GOPROXY=direct go mod tidy`, which fetches from GitHub.
Use that, or vendor the modules.

## 5. Run the battery

```bash
./scripts/engine-test.sh mongodb-community 16 60
python3 scripts/compare.py
```

Reports land in `reports/<name>/`. Restart the server, or reboot the host,
before each engine so the WiredTiger cache and the page cache start empty.

**The workload writes.** Open tickets, payments, ledger rows, log lines and
orders are added, and `log_retention_delete` removes old log lines, so the data
changes during a run. Always start an engine from a fresh load.

## 6. Read the numbers

- `payment_lookup_indexed` against `payment_path_scan` is the price of an
  unindexed query on this dataset. If the gap is small, something is wrong with
  the index build.
- `log_count_by_level_day` and `order_star_join_report` are blocking
  aggregations. Watch their memory: WiredTiger limits and the 100 MB aggregation
  stage limit decide whether they finish or fail.
- `context deadline exceeded` means one operation passed `-op-timeout`. That is a
  client timeout, not a server fault.
- A single run is not a result. The SQL project measured a 33% spread between two
  runs of the same configuration on this host. Repeat, or take the median of
  three.

## 7. Trouble that has cost time already

| Symptom | Cause | Fix |
|---|---|---|
| `Transaction numbers are only allowed on a replica set member or mongos` | standalone `mongod` | start as `rs0` (the install script does) |
| `go mod tidy` fails with `x509: certificate signed by unknown authority` | TLS inspection on the host | `GOPROXY=direct go mod tidy` |
| `mongoimport` writes nothing and exits 0 | wrong `--type` or a `.json` file with one array | one JSON document per line, `--type json` |
| index build takes minutes and memory jumps | unique or text index over millions of docs | build after the import, and check free RAM |
| aggregation fails at 100 MB | blocking stage limit (`allowDiskUse`) | add `allowDiskUse: true` or shrink the match |
| the previous engine still answers | old `mongod` process | `systemctl stop mongod`, `pkill -x mongod`, then reboot |

## 8. Parameter sweep

`PARAMETERS.md` lists the defaults of this build, the source for each one, and
what the sweep measured. The sweep itself:

```bash
ENGINE_DIR=config/params/percona-mongodb WORKERS=8 SECS=40 OPTO=60s \
    ./scripts/param-sweep.sh
python3 scripts/param-compare.py percona-mongodb
```

`param-sweep.sh` writes `base.conf` plus one overlay to `/etc/mongod.conf`,
restarts `mongod`, records the live cache size, runs `ticket` and `log` at 8
workers for 40 s, and puts the original file back at the end. One folder per
config lands in `reports/params/<engine>/`. A folder that already has
`summary.txt` is skipped, so a broken sweep can be continued.

The overlay only replaces the sections it defines: the script drops the same
top-level section from the base file, because YAML does not allow the same key
twice.

## 9. Checklist

1. Install from the tarball, empty data directory, single-node replica set.
2. Same `mongod.conf` for both engines (except settings one engine does not have).
3. Same JSONL files, same import script, same index script.
4. Reboot, then `./scripts/engine-test.sh <name> 16 60`.
5. Commit `reports/<name>/`, then `python3 scripts/compare.py`.

## 10. Safety

- Only the `stressdb` database is touched.
- The load is real: millions of inserts, large deletes and full scans.
- Never point `-uri` at a production deployment, and never run the install script
  on a host that has data in `/var/lib/mongo`: it wipes that directory.
