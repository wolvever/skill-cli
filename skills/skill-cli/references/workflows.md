# Run a workflow from Claude Code or Codex

Use one shell call for a sequence with known inputs and permission. The Python process captures each CLI response, uses only the fields it needs, and prints one JSON summary for the agent. For a recurring workflow, keep the script with the skill so the agent can run the same command again.

## Run the examples

Use Python 3 and put `skill-cli` on PATH. From the repository root, start the demo fixture in a separate terminal. Scripts can call real remote providers directly.

```sh
go run ./examples/demo-server --listen 127.0.0.1:8080
```

Run either example. The commands work in Bash and PowerShell.

```sh
python skills/skill-cli/scripts/pet_message.py --conf examples/demo.json --id 42
python skills/skill-cli/scripts/record_summary.py --conf examples/pagination.json
```

The first example selects `/body/name` from the OpenAPI result and sends it as the MCP tool's `message`.

```json
{"ok":true,"data":{"pet":"Mochi"}}
```

The second example reads a maximum of three pages and ten records. It returns counts.

```json
{"ok":true,"data":{"records":5,"pages":3}}
```

Set `--max-pages 1` to test how it reports incomplete pagination. A failed step exits with status 1 and returns a step ID, code, and suggested next action.

```json
{"ok":false,"step":"recordsapi.listRecords","code":"PAGINATION_LIMIT","next_action":"review_pagination_limits"}
```

## Write a script

Place your script next to [workflow.py](../scripts/workflow.py) or import the helper through your normal Python module path. The helper uses the standard library. Run `skill-cli describe ID --compact` once for each new operation. Load the full contract if needed. Keep operation IDs, flags, and field selectors in the script.

- Use `SkillCLI(conf=..., profile=...)` to select an existing config and profile. Omit them to use normal CLI defaults. The helper also reads `SKILL_CLI_BIN` and `SKILL_CLI_CONFIG` when explicit values are absent. The CLI resolves provider credentials.
- Use `cli.call(ID, args, select="/body/id")` to get one field relative to `data`. To check a supplier-specific success code, read the full result or select the whole body, check the status, and extract the field in Python. A CLI success can still contain a business failure. Use a trusted mapping for provider errors and raise `StepError` with a fixed code and next action.
- Use `cli.pages(ID, args, max_pages=..., max_items=...)` for an OpenAPI GET with configured pagination. A partial response stops the workflow. Use real upstream IDs and receipts in the summary when the agent needs to check progress.
- Use `cli.call(ID, args, store_result=True)` when the user needs the original result later. On success, return `{"result_id": receipt["ref"]}` from the workflow. On failure, the helper includes a result ID if the CLI stored the error. Use `skill-cli result get ID` with the same profile on the same host. Read stored results only when needed.
- Use `report(lambda: run(...))` as the script's entry point. Return the fields the agent needs. The helper leaves subprocess stdout, stderr, and raw error payloads out of the summary. Avoid printing response rows, headers, or credentials from your script.

## Handle a failure

Read the failed step and keep any known operation, task, or upstream ID. `inspect_contract` calls for checking the named operation and its inputs. For `check_provider_auth` or `check_provider_permissions`, check the user's existing provider identity and ask the user to complete authorization if needed. For `inspect_outcome`, use a read-only check before repeating a write. If detailed diagnostics are needed after a write, use the existing ID or result. Repeating the call can repeat its effect.

A sequence runs each CLI call in its own process. Start with this mode. The [local invocation benchmark](../../../benchmarks/README.md#workflow-invocation) measures when a warm `serve` process reduces repeated MCP setup.

## Reuse one process for many calls

A script can start `skill-cli --conf FILE serve --stdio` as a child. It sends one JSON request per line and reads one compact JSON reply per line. The first request may start a provider or load its definition. The same child reuses that state for later calls. Close stdin to release the runtime and its connections.

```python
import json
import subprocess

with subprocess.Popen(
    ["skill-cli", "--conf", "examples/demo.json", "serve", "--stdio"],
    stdin=subprocess.PIPE, stdout=subprocess.PIPE,
    text=True, encoding="utf-8", bufsize=1,
) as session:
    def call(target, args):
        req = {"action": "call", "target": target, "args": args}
        session.stdin.write(json.dumps(req) + "\n")
        session.stdin.flush()
        reply = json.loads(session.stdout.readline())
        if not reply["ok"]:
            raise SystemExit(reply.get("code", "CALL_FAILED"))
        return reply["data"]["structuredContent"]

    subtotal = call("demo.add", {"a": 2, "b": 3})["sum"]
    print(json.dumps(call("demo.add", {"a": subtotal, "b": 4})))
```

Run the demo provider first. The result is `{"sum":9}`. The child uses the config and credentials selected at startup and opens no listener. Each request uses the normal runtime limits and provider permissions. The interface handles runtime operations such as `list`, `search`, `describe`, `plan`, `call`, and configured HTTP `request`. Handle per-request failures using `ok` and `code`. Filter responses in the calling script.
