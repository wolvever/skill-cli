"""Read a pet name from OpenAPI and use it as an MCP tool input."""

import argparse

from workflow import SkillCLI, StepError, add_cli_options, report


def run(cli, pet_id):
    name = cli.call("pets.getPet", {"id": pet_id}, select="/body/name")
    if not isinstance(name, str):
        raise StepError("pets.getPet", "UNEXPECTED_RESULT", "inspect_contract")
    message = cli.call("demo.echo", {"message": name}, select="/structuredContent/message")
    if message != name:
        raise StepError("demo.echo", "UNEXPECTED_RESULT", "inspect_contract")
    return {"pet": message}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    add_cli_options(parser)
    parser.add_argument("--id", default="42", help="Pet ID as text")
    options = parser.parse_args()
    client = SkillCLI(binary=options.cli, conf=options.conf, profile=options.profile)
    raise SystemExit(report(lambda: run(client, options.id)))
