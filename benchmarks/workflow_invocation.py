"""Measure process startup and session reuse for repeated local MCP calls."""

import argparse
import http.client
import json
import math
import os
from pathlib import Path
import platform
import statistics
import subprocess
import tempfile
import time

from harness import CLI, CREATE_FLAGS, ReplayMetrics, compact, replay, serve

TOOL = "bench.read"
SNAPSHOT = {
    "catalogs": {
        "bench": [{
            "id": TOOL,
            "description": "Read a fixed record",
            "inputSchema": {"type": "object", "additionalProperties": False},
        }],
    },
}
RESULT = {"content": [{"type": "text", "text": "ready"}], "structuredContent": {"status": "ready"}}


def cli_request(binary, env, *args):
    result = subprocess.run(
        [str(binary), *args], env=env, capture_output=True, timeout=15, **CREATE_FLAGS,
    )
    if result.returncode:
        raise RuntimeError(f"CLI exited with status {result.returncode}")
    return json.loads(result.stdout)


def http_request(connection, token):
    connection.request(
        "POST", "/v1/invoke", compact({"action": "call", "target": TOOL, "args": {}}),
        {"Authorization": f"Bearer {token}", "Content-Type": "application/json"},
    )
    with connection.getresponse() as response:
        if response.status != 200:
            raise RuntimeError(f"serve returned HTTP {response.status}")
        return json.loads(response.read())


def measure(modes, warmup, repeats, metrics):
    samples = {name: [] for name in modes}
    counts = {name: {"initialize": 0, "tools/list": 0, "tools/call": 0} for name in modes}
    for index in range(warmup + repeats):
        order = list(modes)
        offset = index % len(order)
        for name in order[offset:] + order[:offset]:
            before = metrics.snapshot()["methods"]
            start = time.perf_counter()
            envelope = modes[name]()
            elapsed = (time.perf_counter() - start) * 1_000
            if envelope.get("ok") is not True or (
                name != "version" and envelope["data"].get("structuredContent") != RESULT["structuredContent"]
            ):
                raise RuntimeError(f"{name} returned an unexpected result")
            if index >= warmup:
                samples[name].append(elapsed)
                after = metrics.snapshot()["methods"]
                for method in counts[name]:
                    counts[name][method] += after.get(method, 0) - before.get(method, 0)
    expected_initializes = {"version": 0, "direct_cli": repeats, "serve_cli": 0, "serve_http": 0}
    for name, expected in expected_initializes.items():
        if counts[name]["initialize"] != expected:
            raise RuntimeError(f"{name}: unexpected MCP initialize count")
        if counts[name]["tools/call"] != (0 if name == "version" else repeats):
            raise RuntimeError(f"{name}: unexpected MCP call count")
    return {
        name: {
            "p50_ms": round(statistics.median(latencies), 3),
            "p95_ms": round(sorted(latencies)[math.ceil(0.95 * repeats) - 1], 3),
            "mcp_requests": counts[name],
        }
        for name, latencies in samples.items()
    }


def run(binary, warmup, repeats):
    with tempfile.TemporaryDirectory(prefix="skill-cli-invocation-") as directory:
        env = dict(
            os.environ,
            SKILL_CLI_HOME=str(Path(directory) / "home"),
            SKILL_CLI_CACHE_DIR=str(Path(directory) / "cache"),
            SKILL_CLI_PROFILE="",
            NO_PROXY="127.0.0.1",
        )
        metrics = ReplayMetrics()
        with replay(SNAPSHOT, directory, metrics=metrics, tool_results={TOOL: RESULT}) as config:
            with serve(config, binary=binary, env=env) as (endpoint, service_env):
                connection = http.client.HTTPConnection(endpoint.removeprefix("http://"), timeout=10)
                try:
                    modes = {
                        "version": lambda: cli_request(binary, env, "version"),
                        "direct_cli": lambda: cli_request(binary, env, "--conf", str(config), "call", TOOL),
                        "serve_cli": lambda: cli_request(binary, service_env, "--gateway", endpoint, "call", TOOL),
                        "serve_http": lambda: http_request(connection, service_env["SKILL_CLI_GATEWAY_TOKEN"]),
                    }
                    rows = measure(modes, warmup, repeats, metrics)
                finally:
                    connection.close()
        total_inits = metrics.snapshot()["methods"].get("initialize", 0)
        if total_inits != warmup + repeats + 1:
            raise RuntimeError("the shared Runtime did not initialize exactly once")
    return {
        "platform": platform.platform(),
        "warmup_per_mode": warmup,
        "samples_per_mode": repeats,
        "total_mcp_initializes_including_warmup": total_inits,
        "modes": rows,
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cli", type=Path, default=CLI, help="Path to a built skill-cli")
    parser.add_argument("--warmup", type=int, default=3)
    parser.add_argument("--repeats", type=int, default=40)
    options = parser.parse_args()
    if options.warmup < 1 or options.repeats < 1:
        parser.error("--warmup and --repeats must be at least 1")
    print(json.dumps(run(options.cli.resolve(), options.warmup, options.repeats), indent=2))
