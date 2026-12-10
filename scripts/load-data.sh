#!/usr/bin/env bash
# Load the JSONL files and build the indexes.
#
#   ./scripts/load-data.sh /var/tmp/jsonl
#
# mongoimport writes one collection per file. Two files load at a time: more
# sessions only fight for the same disk. Indexes are created afterwards, which
# is far cheaper than maintaining them for every inserted document.
set -euo pipefail
cd "$(dirname "$0")/.."

DIR=${1:-/var/tmp/jsonl}
PARALLEL=${PARALLEL:-2}
MONGOSH=${MONGOSH:-mongosh}
MONGOIMPORT=${MONGOIMPORT:-mongoimport}
URI=${URI:-mongodb://127.0.0.1:27017}
DB=${DB:-stressdb}
START=$(date +%s)

load_one() {
    local name=$1
    local file="$DIR/$name.jsonl"
    [ -s "$file" ] || { echo "  $name: missing $file"; return 1; }
    local t0=$(date +%s)
    $MONGOIMPORT --uri "$URI" --db "$DB" --collection "$name" \
        --type json --file "$file" --numInsertionWorkers "$PARALLEL" \
        > "/var/tmp/mi-$name.log" 2>&1
    echo "  $name done in $(( $(date +%s) - t0 ))s: $(tail -1 "/var/tmp/mi-$name.log")"
}
export -f load_one
export DIR PARALLEL MONGOIMPORT URI DB

echo "==> importing documents"
printf '%s\n' customers products tickets payments ledger logs orders |
    xargs -I{} -P "$PARALLEL" bash -c 'load_one {}'

# mongoimport prints "0 document(s) failed to import" on success, so match a
# non-zero count or a plain error line, not the word "failed".
for f in /var/tmp/mi-*.log; do
    if grep -qE '[1-9][0-9]* document\(s\) failed to import' "$f" || ! grep -q 'successfully' "$f"; then
        echo "  problem in $f:"; tail -3 "$f"; exit 1
    fi
done

echo "==> indexes"
$MONGOSH --quiet "$URI/$DB" scripts/indexes.js
echo "==> load and index build took $(( $(date +%s) - START ))s"

$MONGOSH --quiet "$URI/$DB" --eval '
const names = db.getCollectionNames().sort();
let total = 0;
for (const n of names) {
  const s = db.getCollection(n).stats();
  total += s.storageSize + s.totalIndexSize;
  print(n.padEnd(12) + " docs " + String(s.count).padEnd(10) +
        " data " + (s.storageSize/1073741824).toFixed(2) + " GB" +
        " index " + (s.totalIndexSize/1073741824).toFixed(2) + " GB");
}
print("total_gb " + (total/1073741824).toFixed(2));
'
