#!/usr/bin/env bash
# Run every scenario against the running engine and write one report folder.
#
#   ./scripts/engine-test.sh mongodb-community 16 60
set -euo pipefail
cd "$(dirname "$0")/.."

NAME=${1:?usage: engine-test.sh <report-name> [workers] [seconds]}
WORKERS=${2:-16}
SECS=${3:-60}
URI=${URI:-mongodb://127.0.0.1:27017}
MONGOSH=${MONGOSH:-mongosh}
OUT=reports/$NAME
mkdir -p "$OUT"

echo "==> system record"
{
    date -u
    echo
    $MONGOSH --quiet "$URI" --eval 'db.version()' 2>&1
    echo
    echo "cores $(nproc)"
    free -m | sed -n 2p
    echo
    $MONGOSH --quiet "$URI/stressdb" --eval '
      for (const n of db.getCollectionNames().sort()) {
        const s = db.getCollection(n).stats();
        print(n.padEnd(12) + " docs " + String(s.count).padEnd(10) +
              " data_mb " + (s.storageSize/1048576).toFixed(0) +
              " index_mb " + (s.totalIndexSize/1048576).toFixed(0));
      }
      const gb = db.getCollectionNames().reduce((a,n) => {
        const s = db.getCollection(n).stats(); return a + s.storageSize + s.totalIndexSize; }, 0);
      print("total_gb " + (gb/1073741824).toFixed(2));' 2>&1
    echo
    du -sh /var/lib/mongo 2>/dev/null || true
    grep -E 'cacheSizeGB|replSetName|bindIp' /etc/mongod.conf 2>/dev/null || true
} > "$OUT/system.txt" 2>&1

for scenario in ticket payment log analytics mixed; do
    echo "===== $scenario ($WORKERS workers, ${SECS}s)"
    ./mongostress -uri "$URI" -scenario "$scenario" -workers "$WORKERS" \
        -duration "${SECS}s" -out "$OUT/$scenario.json" | tee "$OUT/$scenario.txt"
done

echo "==> report in $OUT"
