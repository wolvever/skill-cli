"""Run skill-cli calls inside a Python workflow and print one agent summary."""

import json
import os
import re
import subprocess


class StepError(Exception):
    def __init__(self, step, code, next_action, *, result_id=None):
        super().__init__(f"{step}: {code}")
        self.step = step
        self.code = code
        self.next_action = next_action
        self.result_id = result_id


def next_action_for(code):
    if code in {"AUTH_REQUIRED", "AUTH_FAILED", "AUTH_AMBIGUOUS"}:
        return "check_provider_auth"
    if code == "PERMISSION_DENIED":
        return "check_provider_permissions"
    if code in {"INVALID_ARGUMENT", "NOT_FOUND", "CONTRACT_CHANGED"}:
        return "inspect_contract"
    if code == "PAGINATION_LIMIT":
        return "review_pagination_limits"
    return "inspect_outcome"


class SkillCLI:
    def __init__(self, *, binary=None, conf=None, profile=None, timeout=30):
        self.command = [binary or os.getenv("SKILL_CLI_BIN") or "skill-cli"]
        conf = conf or os.getenv("SKILL_CLI_CONFIG")
        if conf:
            self.command.extend(["--conf", conf])
        if profile:
            self.command.extend(["--profile", profile])
        self.command.extend(["--timeout", f"{timeout}s"])
        self.timeout = timeout

    def call(self, operation, args, *, select=None, expect_contract=None, store_result=False):
        flags = []
        if select is not None:
            flags.extend(["--select", select])
        if expect_contract is not None:
            flags.extend(["--expect-contract", expect_contract])
        if store_result:
            flags.append("--store-result")
        return self._invoke(operation, args, flags)

    def pages(self, operation, args, *, max_pages, max_items):
        """Fetch bounded pages of a configured OpenAPI GET operation."""
        flags = ["--paginate", "--max-pages", str(max_pages), "--max-items", str(max_items)]
        data = self._invoke(operation, args, flags)
        if not isinstance(data, dict) or data.get("complete") is not True:
            raise StepError(operation, "INCOMPLETE_RESULT", "inspect_outcome")
        return data

    def _invoke(self, operation, args, flags):
        command = [*self.command, "call", "--args", "-", *flags, "--", operation]
        try:
            result = subprocess.run(
                command, input=json.dumps(args).encode("utf-8"), capture_output=True,
                timeout=self.timeout + 5,
            )
        except subprocess.TimeoutExpired:
            raise StepError(operation, "CLI_TIMEOUT", "inspect_outcome") from None
        except OSError:
            raise StepError(operation, "CLI_START_FAILED", "check_cli_path") from None
        try:
            reply = json.loads(result.stdout)
        except ValueError:
            raise StepError(operation, "INVALID_CLI_RESPONSE", "inspect_outcome") from None
        if not isinstance(reply, dict) or type(reply.get("ok")) is not bool:
            raise StepError(operation, "INVALID_CLI_RESPONSE", "inspect_outcome")
        if result.returncode or not reply["ok"]:
            code = reply.get("code")
            if not isinstance(code, str) or not re.fullmatch(r"[A-Z][A-Z0-9_]{0,47}", code):
                code = "CALL_FAILED"
            data = reply.get("data")
            ref = data.get("ref") if "--store-result" in flags and isinstance(data, dict) else None
            result_id = ref if isinstance(ref, str) and re.fullmatch(r"result_[a-f0-9]{32}", ref) else None
            raise StepError(operation, code, next_action_for(code), result_id=result_id)
        if "data" not in reply:
            raise StepError(operation, "INVALID_CLI_RESPONSE", "inspect_outcome")
        return reply["data"]


def add_cli_options(parser):
    parser.add_argument("--cli", help="Path to the skill-cli executable")
    parser.add_argument("--conf", help="Use a specific installed config, file, or URL")
    parser.add_argument("--profile", help="Use a specific skill-cli profile")


def report(run):
    """Print one JSON line and return a shell exit status."""
    try:
        summary = {"ok": True, "data": run()}
    except StepError as error:
        summary = {
            "ok": False,
            "step": error.step,
            "code": error.code,
            "next_action": error.next_action,
        }
        if error.result_id is not None:
            summary["result_id"] = error.result_id
    print(json.dumps(summary, separators=(",", ":")))
    return 0 if summary["ok"] else 1
