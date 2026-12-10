#!/usr/bin/env bash
# Change one mongod.conf setting at a time and measure what changes.
#
#   ENGINE_DIR=config/params/percona-mongodb WORKERS=8 SECS=40 ./scripts/param-sweep.sh
#
# For every .conf in the engine folder the script:
#   1. writes base.conf plus that overlay to /etc/mongod.conf,
#   2. restarts mongod and waits until it answers,
#   3. records the live cache size and the config (summary.txt),
#   4. runs the scenarios and writes one JSON per scenario,
#   5. at the end puts the original /etc/mongod.conf back and restarts.
#
# A folder that already holds summary.txt is skipped, so a broken run can be
# continued without losing the finished ones.
#
# Environment:
#   ENGINE_DIR  folder with base.conf and the overlays (required)
#   WORKERS     workers per scenario, default 8
#   SECS        seconds per scenario, default 40
#   OPTO        per-operation timeout, default 60s
#   SCENARIOS   scenarios to run, default "ticket log"
#   URI         connection string
set -euo pipefail
cd "$(dirname "$0")/.."

ENGINE_DIR=${ENGINE_DIR:?set ENGINE_DIR, for example config/params/percona-mongodb}
ENGINE=$(basename "$ENGINE_DIR")
WORKERS=${WORKERS:-8}
SECS=${SECS:-40}
OPTO=${OPTO:-60s}
SCENARIOS=${SCENARIOS:-"ticket log"}
URI=${URI:-mongodb://127.0.0.1:27017}
MONGOSH=${MONGOSH:-mongosh}
OUT="reports/params/$ENGINE"
CONF=/etc/mongod.conf
SAVE=/var/tmp/mongod.conf.before-sweep

mkdir -p "$OUT"
cp "$CONF" "$SAVE"
restore() {
    cp "$SAVE" "$CONF"
    systemctl restart mongod || true
    echo "==> restored $CONF"
}
trap restore EXIT

wait_up() {
    for _ in $(seq 1 60); do
        if $MONGOSH --quiet --eval 'db.adminCommand({ping:1}).ok' >/dev/null 2>&1; then
            # the replica set needs a moment to take writes again
            sleep 5
            return 0
        fi
        sleep 2
    done
    return 1
}

for overlay in "$ENGINE_DIR"/*.conf; do
    cfg=$(basename "$overlay" .conf)
    if [ "$cfg" = "base" ]; then continue; fi
    dir="$OUT/$cfg"
    if [ -s "$dir/summary.txt" ]; then
        echo "== $cfg (already done, skipped)"
        continue
    fi
    echo "== $cfg"
    mkdir -p "$dir"
    cp "$overlay" "$dir/overlay.conf"
    # YAML does not allow the same key twice, so drop from the base every
    # top-level section that the overlay defines again, then append the overlay.
    keys=$(grep -E '^[A-Za-z]' "$overlay" | cut -d: -f1 | sort -u | tr '\n' ' ' || true)
    awk -v keys="$keys" '
        BEGIN { n = split(keys, k, " "); for (i = 1; i <= n; i++) drop[k[i]] = 1 }
        /^[A-Za-z]/ { sec = $0; sub(/:.*/, "", sec); skip = (sec in drop) }
        !skip { print }
    ' "$ENGINE_DIR/base.conf" > "$CONF"
    { echo; cat "$overlay"; } >> "$CONF"

    if ! systemctl restart mongod || ! wait_up; then
        echo "mongod did not start with $cfg" > "$dir/summary.txt"
        continue
    fi

    {
        date -u
        echo
        echo "workers $WORKERS, ${SECS}s per scenario, op timeout $OPTO"
        echo
        echo "overlay:"
        sed 's/^/  /' "$overlay"
        echo
        $MONGOSH --quiet --eval '
          const s = db.serverStatus();
          print("version " + db.version());
          print("cache_gb " + (s.wiredTiger.cache["maximum bytes configured"]/1073741824).toFixed(2));
        ' 2>&1
    } > "$dir/summary.txt"

    for scenario in $SCENARIOS; do
        ./mongostress -uri "$URI" -scenario "$scenario" -workers "$WORKERS" \
            -duration "${SECS}s" -op-timeout "$OPTO" \
            -out "$dir/$scenario.json" > "$dir/$scenario.txt" 2>&1 || true
    done

    echo "   done: $(grep -h '^total' "$dir"/*.txt | tr '\n' ';')"
done

echo "==> sweep finished, reports in $OUT"
