#!/usr/bin/env bash
# Install one MongoDB build from its official tarball and start it as a
# single-node replica set (transactions need a replica set, even on one host).
#
#   ./scripts/install-mongo.sh mongodb-community /root/mongodb-linux-x86_64-rhel90-8.0.38.tgz
#   ./scripts/install-mongo.sh percona-mongodb   /root/percona-server-mongodb-8.0.38-16-x86_64.ol9.tar.gz
#
# Run as root on a lab host. It stops and removes the previous engine first, so
# every engine starts from an empty data directory.
set -euo pipefail

NAME=${1:?usage: install-mongo.sh <name> <tarball>}
TARBALL=${2:?usage: install-mongo.sh <name> <tarball>}
PREFIX=/usr/local/$NAME
DBPATH=/var/lib/mongo
CONF=/etc/mongod.conf
# The server tarballs do not ship the shell, so mongosh comes from PATH
# (see DBA-GUIDE.md). Use the same shell for every engine.
MONGOSH=${MONGOSH:-mongosh}

echo "==> stopping any running mongod"
systemctl stop mongod 2>/dev/null || true
pkill -x mongod 2>/dev/null || true
sleep 2

echo "==> unpacking $TARBALL"
rm -rf "$PREFIX"
mkdir -p "$PREFIX"
case "$TARBALL" in
    *.tar.gz|*.tgz) tar -xzf "$TARBALL" -C "$PREFIX" --strip-components=1 ;;
    *.tar.xz)       tar -xJf "$TARBALL" -C "$PREFIX" --strip-components=1 ;;
    *) echo "unknown archive type: $TARBALL"; exit 1 ;;
esac

id mongod >/dev/null 2>&1 || useradd -r -s /bin/false mongod
mkdir -p "$DBPATH" /var/log/mongo /var/run/mongodb
rm -rf "${DBPATH:?}"/*
chown -R mongod:mongod "$DBPATH" /var/log/mongo /var/run/mongodb "$PREFIX"

cat > "$CONF" <<'CNF'
storage:
  dbPath: /var/lib/mongo
  # No cacheSizeGB on purpose: the default is 50% of (RAM - 1 GB).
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
CNF

cat > /etc/systemd/system/mongod.service <<UNIT
[Unit]
Description=MongoDB ($NAME)
After=network.target

[Service]
User=mongod
Group=mongod
# /var/run is a tmpfs: systemd must recreate and own it on every boot, or
# mongod cannot write its pid file after a reboot.
RuntimeDirectory=mongodb
RuntimeDirectoryMode=0755
ExecStart=$PREFIX/bin/mongod --config $CONF
# Percona's TCMalloc needs rseq off; the same unit is used for both engines.
Environment="GLIBC_TUNABLES=glibc.pthread.rseq=0"
LimitNOFILE=64000
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
UNIT

systemctl daemon-reload
systemctl enable mongod
systemctl start mongod

echo "==> waiting for the server"
for _ in $(seq 1 60); do
    if $MONGOSH --quiet --eval 'db.adminCommand({ping:1}).ok' >/dev/null 2>&1; then break; fi
    sleep 2
done

echo "==> enabling the replica set (needed for transactions)"
$MONGOSH --quiet --eval '
try { rs.status() } catch (e) { rs.initiate({_id:"rs0", members:[{_id:0, host:"127.0.0.1:27017"}]}) }
' || true
sleep 5
$MONGOSH --quiet --eval 'printjson(db.hello())' | head -12
echo "==> $NAME is up"
