#!/usr/bin/env python3
"""Read every reports/<engine>/ folder and write RESULTS.md.

    python3 scripts/compare.py

One table per scenario, one row per engine, plus a totals table. Every engine
must have been measured with the same worker count and duration; the script
prints what each folder used so a mismatch is visible.
"""

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
REPORTS = ROOT / "reports"
SCENARIOS = ["ticket", "payment", "log", "analytics", "mixed"]

# Written into RESULTS.md so a regenerated page keeps the explanation.
LEGEND = [
    "## How to read these numbers",
    "",
    "- **ops/s** - operations per second: the operations the run finished, divided by the time it took. One operation is one call of the scenario.",
    "- **p50** - the median. Half of the operations were faster than this value and half were slower. It is the speed a typical user gets.",
    "- **p95** - 95 of every 100 operations were faster than this value. One call in 20 was slower. Use this number for a service level.",
    "- **p99** - 99 of every 100 operations were faster. It shows the slow outliers that still happen often.",
    "- **max** - the single slowest operation in the whole run.",
    "- **errors** - operations that failed, or that the client stopped with its own limit (120 s in these runs). The server keeps working after a client timeout.",
]


def main() -> int:
    engines = sorted(p for p in REPORTS.iterdir() if p.is_dir() and p.name != "params") if REPORTS.is_dir() else []
    if not engines:
        print("no report folders yet: run scripts/engine-test.sh", file=sys.stderr)
        return 1

    data = {}
    for engine in engines:
        data[engine.name] = {}
        for scenario in SCENARIOS:
            path = engine / f"{scenario}.json"
            if path.is_file():
                try:
                    data[engine.name][scenario] = json.loads(path.read_text())
                except json.JSONDecodeError:
                    pass

    out = ["# Mongo stress test results", ""]
    out.append("Same documents, same indexes, same generator for every engine. Times are milliseconds, throughput is operations per second.")
    out.append("")
    out.extend(LEGEND)
    out.append("")

    out.append("## Run settings")
    out.append("")
    out.append("| engine | scenario | workers | seconds |")
    out.append("|---|---|---:|---:|")
    for name, per in data.items():
        for scenario, res in per.items():
            out.append(f"| {name} | {scenario} | {res.get('workers', '-')} | {res.get('duration_seconds', 0):.0f} |")
    out.append("")

    for scenario in SCENARIOS:
        rows = [(n, p[scenario]) for n, p in data.items() if scenario in p]
        if not rows:
            continue
        out.append(f"## {scenario}")
        out.append("")
        out.append("| engine | ops | ops/s | errors | p50 | p95 | p99 |")
        out.append("|---|---:|---:|---:|---:|---:|---:|")
        for name, res in rows:
            ops = res.get("ops") or []
            worst = max((o.get("p99_ms", 0) for o in ops), default=0)
            p50 = max((o.get("p50_ms", 0) for o in ops), default=0)
            p95 = max((o.get("p95_ms", 0) for o in ops), default=0)
            out.append(
                f"| {name} | {res.get('total_ops', 0)} | {res.get('ops_per_second', 0):.1f} | "
                f"{res.get('total_errors', 0)} | {p50:.0f} | {p95:.0f} | {worst:.0f} |"
            )
        out.append("")
        out.append("<details><summary>per operation</summary>")
        out.append("")
        out.append("| engine | operation | count | errors | ops/s | p50 | p95 | p99 | max |")
        out.append("|---|---|---:|---:|---:|---:|---:|---:|---:|")
        for name, res in rows:
            for op in res.get("ops") or []:
                out.append(
                    f"| {name} | {op.get('name')} | {op.get('count')} | {op.get('errors')} | "
                    f"{op.get('ops_per_second', 0):.1f} | {op.get('p50_ms', 0):.0f} | {op.get('p95_ms', 0):.0f} | "
                    f"{op.get('p99_ms', 0):.0f} | {op.get('max_ms', 0):.0f} |"
                )
        out.append("")
        out.append("</details>")
        out.append("")

    out.append("## Totals")
    out.append("")
    out.append("| engine | ops | ops/s | errors |")
    out.append("|---|---:|---:|---:|")
    for name, per in data.items():
        ops = sum(r.get("total_ops", 0) for r in per.values())
        err = sum(r.get("total_errors", 0) for r in per.values())
        secs = sum(r.get("duration_seconds", 0) for r in per.values())
        rate = ops / secs if secs else 0
        out.append(f"| {name} | {ops} | {rate:.1f} | {err} |")
    out.append("")

    (ROOT / "RESULTS.md").write_text("\n".join(out))
    print(f"wrote {ROOT / 'RESULTS.md'}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
