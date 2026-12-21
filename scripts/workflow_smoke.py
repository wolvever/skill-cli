"""Exercise the bundled workflows against the compiled local demo."""

import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

from smoke import CLI, DEMO, ROOT, port, wait_ready

SCRIPTS = ROOT / "skills" / "skill-cli" / "scripts"
CREATE_FLAGS = {"creationflags": subprocess.CREATE_NO_WINDOW} if os.name == "nt" else {}


def run(cli, demo):
    with tempfile.TemporaryDirectory(prefix="skill-cli-workflow-smoke-") as directory:
        scratch = Path(directory)
        address = f"127.0.0.1:{port()}"
        base = f"http://{address}"
        providers = {
            "demo": {"type": "mcp", "transport": "http", "url": f"{base}/mcp"},
            "pets": {"type": "openapi", "url": base, "spec": str(ROOT / "examples/petstore.yaml")},
        }
        pagination = json.loads((ROOT / "examples/pagination.json").read_text(encoding="utf-8"))
        provider = pagination["providers"]["recordsapi"]
        providers["recordsapi"] = dict(provider, url=base, spec=str(ROOT / "examples/pagination-api.json"))
        config = scratch / "config.json"
        config.write_text(json.dumps({"providers": providers}), encoding="utf-8")
        env = dict(
            os.environ, SKILL_CLI_BIN=str(cli), SKILL_CLI_CONFIG=str(config),
            SKILL_CLI_HOME=str(scratch / "home"), SKILL_CLI_CACHE_DIR=str(scratch / "cache"),
            SKILL_CLI_PROFILE="", NO_PROXY="127.0.0.1",
        )

        def check(command, expected, *, stored=False):
            result = subprocess.run(
                [sys.executable, "-B", *command], cwd=SCRIPTS, env=env, capture_output=True,
                encoding="utf-8", timeout=20, **CREATE_FLAGS,
            )
            assert result.returncode == (0 if expected["ok"] else 1), result
            assert not result.stderr, result.stderr
            assert len(result.stdout.splitlines()) == 1, result.stdout
            envelope = json.loads(result.stdout)
            if stored:
                result_id = envelope.pop("result_id")
                assert re.fullmatch(r"result_[a-f0-9]{32}", result_id), result_id
                original = subprocess.run(
                    [str(cli), "result", "get", result_id], env=env, capture_output=True,
                    timeout=10, **CREATE_FLAGS,
                )
                assert original.returncode and json.loads(original.stdout)["code"] == "TOOL_ERROR", original
            assert envelope == expected, envelope

        with subprocess.Popen(
            [str(demo), "--listen", address], stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL, **CREATE_FLAGS,
        ) as server:
            try:
                wait_ready(f"{base}/pets/42")
                check(["pet_message.py"], {"ok": True, "data": {"pet": "Mochi"}})
                check(["record_summary.py", "--conf", str(config)], {
                    "ok": True, "data": {"records": 5, "pages": 3},
                })
                check(["record_summary.py", "--max-pages", "1"], {
                    "ok": False, "step": "recordsapi.listRecords", "code": "PAGINATION_LIMIT",
                    "next_action": "review_pagination_limits",
                })
                check(["-c", 'from workflow import SkillCLI, report; '
                             'raise SystemExit(report(lambda: SkillCLI().call("demo.fail", {}, store_result=True)))'], {
                    "ok": False, "step": "demo.fail", "code": "TOOL_ERROR",
                    "next_action": "inspect_outcome",
                }, stored=True)
                requests = [
                    {"action": "call", "target": "pets.getPet", "args": {"id": "42"}},
                    {"action": "call", "target": "demo.add", "args": {"a": 2, "b": 3}},
                    {"action": "call", "target": "demo.add", "args": {"a": 5, "b": 4}},
                ]
                session = subprocess.run(
                    [str(cli), "--conf", str(config), "serve", "--stdio"],
                    input="".join(json.dumps(request) + "\n" for request in requests),
                    env=env, encoding="utf-8", capture_output=True, timeout=20, **CREATE_FLAGS,
                )
                assert session.returncode == 0, session
                replies = [json.loads(line) for line in session.stdout.splitlines()]
                assert len(replies) == 3 and all(reply["ok"] for reply in replies), replies
                assert replies[0]["data"]["body"]["name"] == "Mochi"
                assert replies[1]["data"]["structuredContent"]["sum"] == 5
                assert replies[2]["data"]["structuredContent"]["sum"] == 9
            finally:
                if server.poll() is None:
                    server.terminate()
    print("Workflow smoke passed")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cli", type=Path, default=CLI)
    parser.add_argument("--demo", type=Path, default=DEMO)
    options = parser.parse_args()
    run(options.cli.resolve(), options.demo.resolve())
