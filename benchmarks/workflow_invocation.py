"""Measure process startup and session reuse for repeated local MCP calls."""

import argparse
from contextlib import contextmanager
import http.client
import json
import math
import os
from pathlib import Path
import platform
import queue
import statistics
import subprocess
import tempfile
import threading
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


class CallMetrics(ReplayMetrics):
    dispatched_at = None

    def record(self, provider, method):
        if method == "tools/call":
            self.dispatched_at = time.perf_counter()
        super().record(provider, method)


@contextmanager
def stdio_session(binary, config, env):
    command = [str(binary), "--conf", str(config), "serve", "--stdio"]
    with subprocess.Popen(
        command, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
        env=env, **CREATE_FLAGS,
    ) as process:
        replies = queue.Queue()
        def read_replies():
            for line in process.stdout:
                replies.put(line)
            replies.put(None)

        reader = threading.Thread(target=read_replies, daemon=True)
        reader.start()

        def request(payload):
            process.stdin.write(compact(payload).encode("utf-8") + b"\n")
            process.stdin.flush()
            line = replies.get(timeout=15)
            if line is None:
                raise RuntimeError("stdio session closed without a reply")
            return json.loads(line)

        try:
            yield request
        finally:
            process.stdin.close()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()
            reader.join(timeout=2)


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
    control_modes = {"version", "stdio_list"}
    samples = {name: [] for name in modes}
    dispatches = {name: [] for name in modes}
    counts = {name: {"initialize": 0, "tools/list": 0, "tools/call": 0} for name in modes}
    for index in range(warmup + repeats):
        order = list(modes)
        offset = index % len(order)
        for name in order[offset:] + order[:offset]:
            before = metrics.snapshot()["methods"]
            start = time.perf_counter()
            envelope = modes[name]()
            elapsed = (time.perf_counter() - start) * 1_000
            if envelope.get("ok") is not True:
                raise RuntimeError(f"{name} returned a failed result")
            if name not in control_modes and envelope["data"].get("structuredContent") != RESULT["structuredContent"]:
                raise RuntimeError(f"{name} returned an unexpected result")
            if name == "stdio_list" and envelope["data"] != [{"name": "bench", "type": "mcp"}]:
                raise RuntimeError("stdio metadata query returned unexpected providers")
            if index >= warmup:
                samples[name].append(elapsed)
                if name not in control_modes:
                    dispatch = metrics.dispatched_at
                    if dispatch is None or dispatch < start:
                        raise RuntimeError(f"{name} did not dispatch")
                    dispatches[name].append((dispatch - start) * 1_000)
                after = metrics.snapshot()["methods"]
                for method in counts[name]:
                    counts[name][method] += after.get(method, 0) - before.get(method, 0)
    for name in modes:
        if counts[name]["initialize"] != (repeats if name == "direct_cli" else 0):
            raise RuntimeError(f"{name}: unexpected MCP initialize count")
        if counts[name]["tools/call"] != (0 if name in control_modes else repeats):
            raise RuntimeError(f"{name}: unexpected MCP call count")
    return {
        name: {
            "p50_ms": round(statistics.median(latencies), 3),
            "p95_ms": round(sorted(latencies)[math.ceil(0.95 * repeats) - 1], 3),
            "dispatch_p50_ms": round(statistics.median(dispatches[name]), 3) if dispatches[name] else None,
            "dispatch_p95_ms": round(sorted(dispatches[name])[math.ceil(.95 * repeats) - 1], 3) if dispatches[name] else None,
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
        metrics = CallMetrics()
        with replay(SNAPSHOT, directory, metrics=metrics, tool_results={TOOL: RESULT}, keep_alive=True) as config:
            with serve(config, binary=binary, env=env) as (endpoint, service_env), stdio_session(binary, config, env) as stdio:
                connection = http.client.HTTPConnection(endpoint.removeprefix("http://"), timeout=10)
                try:
                    modes = {
                        "version": lambda: cli_request(binary, env, "version"),
                        "direct_cli": lambda: cli_request(binary, env, "--conf", str(config), "call", TOOL),
                        "serve_cli": lambda: cli_request(binary, service_env, "--gateway", endpoint, "call", TOOL),
                        "serve_http": lambda: http_request(connection, service_env["SKILL_CLI_GATEWAY_TOKEN"]),
                        "serve_stdio": lambda: stdio({"action": "call", "target": TOOL, "args": {}}),
                        "stdio_list": lambda: stdio({"action": "list"}),
                    }
                    rows = measure(modes, warmup, repeats, metrics)
                finally:
                    connection.close()
        total_inits = metrics.snapshot()["methods"].get("initialize", 0)
        if total_inits != warmup + repeats + 2:
            raise RuntimeError("each shared Runtime must initialize exactly once")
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
