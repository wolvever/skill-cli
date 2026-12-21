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
