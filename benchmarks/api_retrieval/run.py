"""Measure local API retrieval in one Go test process per method and size."""

import argparse
from dataclasses import asdict
import json
import math
import os
from pathlib import Path
import subprocess
import tempfile

from fixture import ROOT, SIZES, corpus, operations, selected_queries, verify_fixture

REPO = ROOT.parents[1]
PACKAGE = REPO / "internal" / "capability"
WINDOWS_CLOCK = """
package capability
import ("unsafe"; "golang.org/x/sys/windows")
var benchKernel = windows.NewLazySystemDLL("kernel32.dll")
var benchCounter = benchKernel.NewProc("QueryPerformanceCounter")
var benchHz = func() float64 {
    var value int64
    ok, _, err := benchKernel.NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&value)))
    if ok == 0 || value == 0 { panic(err) }
    return float64(value)
}()
func benchClock() float64 {
    var value int64
    ok, _, err := benchCounter.Call(uintptr(unsafe.Pointer(&value)))
    if ok == 0 { panic(err) }
    return float64(value) * 1000 / benchHz
}
"""
OTHER_CLOCK = """
package capability
import "time"
var benchStart = time.Now()
func benchClock() float64 { return float64(time.Since(benchStart)) / float64(time.Millisecond) }
"""


def summarize(deck, collected):
    labeled = {q.index: q for q in deck if q.split != "dev"}
    rows = {r["Query"]: r for r in collected["Samples"] if r["Query"] in labeled}
    positive = [q for q in labeled.values() if q.accepted]
    negative = [q for q in labeled.values() if not q.accepted]
    first = sum(any(i in q.accepted for i in rows[q.index]["IDs"][:1]) for q in positive)
    recall = sum(len(set(q.accepted).intersection(rows[q.index]["IDs"])) / len(q.accepted)
                 for q in positive)
    false = sum(bool(rows[q.index]["IDs"]) for q in negative)
    times = sorted(r["MS"] for r in rows.values())
    return {
        "positives": len(positive), "negatives": len(negative),
        "hit1": first / len(positive), "recall5": recall / len(positive),
        "negative_return_rate": false / len(negative),
        "p95_ms": times[math.ceil(.95 * len(times)) - 1],
        "build_ms": collected["BuildMS"],
    }


def run(options):
    verify_fixture()
    scratch = options.scratch.resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix="api-retrieval-", dir=scratch) as temp:
        work = Path(temp)
        overlay = work / "overlay.json"
        clock = work / "clock.go"
        clock.write_text(WINDOWS_CLOCK if os.name == "nt" else OTHER_CLOCK, encoding="utf-8")
        overlay.write_text(json.dumps({"Replace": {
            str(PACKAGE / "api_measure_overlay_test.go"): str(ROOT / "measure.go.txt"),
            str(PACKAGE / "api_clock_overlay_test.go"): str(clock),
        }}), encoding="utf-8")
        binary = work / ("measure.test.exe" if os.name == "nt" else "measure.test")
        go_tmp = work / "go-tmp"
        go_tmp.mkdir()
        env = dict(os.environ, GOCACHE=str(scratch / "go-cache"), GOTMPDIR=str(go_tmp),
                   TMP=str(go_tmp), TEMP=str(go_tmp), GOTELEMETRY="off")
        subprocess.run([options.go, "test", "-vet=off", "-overlay", str(overlay), "-c", "-o",
                        str(binary), "./internal/capability"], env=env, cwd=REPO, check=True)
        result = {}
        data, output = work / "input.json", work / "output.json"
        masked = {tool.id for tool in operations()[::4][:16]}
        for size in options.sizes:
            deck = selected_queries(size)
            docs = [dict(asdict(tool), dropMetadata=tool.id in masked) for tool in corpus(size)]
            data.write_text(json.dumps({"tools": docs, "queries": [asdict(q) for q in deck]},
                                       ensure_ascii=False), encoding="utf-8")
            measured = result[size] = {}
            for mode in options.modes:
                print(f"{mode}, {size:,} tools", flush=True)
                subprocess.run([str(binary), "-test.run", "^TestAPIIndexMeasurement$",
                                "-test.timeout", "15m"], cwd=work, check=True, timeout=930,
                               env=dict(env, SKILL_CLI_BENCH_INPUT=str(data),
                                        SKILL_CLI_BENCH_OUTPUT=str(output),
                                        SKILL_CLI_BENCH_MODE=mode))
                collected = json.loads(output.read_text(encoding="utf-8"))
                stats = summarize(deck, collected)
                measured[mode] = dict(stats, samples=collected["Samples"])
                print(json.dumps(stats), flush=True)
                options.output.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n",
                                          encoding="utf-8")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--go", default="go")
    parser.add_argument("--scratch", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--sizes", nargs="+", type=int, choices=SIZES, default=SIZES)
    parser.add_argument("--modes", nargs="+", choices=("api", "ranked", "dropout", "runtime"),
                        default=("api", "ranked"))
    run(parser.parse_args())
