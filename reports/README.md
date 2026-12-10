# Reports

One folder per engine, written by `scripts/engine-test.sh`.

| File | Content |
|---|---|
| `system.txt` | version, cores, memory, collection sizes, data directory size |
| `<scenario>.json` | raw result |
| `<scenario>.txt` | the same result as printed |

`python3 scripts/compare.py` reads every folder and writes `RESULTS.md`.

Rules for a fair comparison: same host, same `mongod.conf`, same JSONL files, an
empty data directory per engine, the same binary and worker count, and a reboot
between engines.
